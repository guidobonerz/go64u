package streams

import (
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/asticode/go-astiav"
)

type audioMsg struct {
	buf     []byte
	arrival time.Time
}

type videoFrameMsg struct {
	buf         []byte
	captureTime time.Time
}

// OutputTarget describes one muxer output of a pipeline.
type OutputTarget struct {
	URL    string
	Format string // container, e.g. "flv" or "mp4"
	// Mode selects the streams written to this output: "audio" = audio only,
	// "video" = video only, anything else = both.
	Mode string
}

// muxSink is one output container (RTMP stream, MP4 file, ...) fed with the
// packets of the pipeline's shared encoders. Each sink has its own queue and
// writer goroutine, so a slow output (network) does not stall the others.
type muxSink struct {
	url           string
	wantVideo     bool
	wantAudio     bool
	formatCtx     *astiav.FormatContext
	ioCtx         *astiav.IOContext
	videoStream   *astiav.Stream
	audioStream   *astiav.Stream
	packetCh      chan *astiav.Packet
	done          chan struct{}
	headerWritten bool
	writeErrs     int64 // writer goroutine only
	dropped       atomic.Int64

	// Touched by the video encode goroutine only: after a video packet had to
	// be dropped, the sink skips video until the next keyframe so the decoder
	// on the other end never sees a broken reference chain.
	dropping   bool
	lastIDRReq time.Time
}

// muxQueueLen is the per-sink packet queue (video + audio packets, roughly
// 100 per second), i.e. about 2.5 s of slack for a stalling output.
const muxQueueLen = 256

// OutputPipeline encodes video (H.264) and audio (AAC) once and writes the
// encoded packets to one or more outputs.
type OutputPipeline struct {
	sinks         []*muxSink
	videoCodecCtx *astiav.CodecContext
	audioCodecCtx *astiav.CodecContext
	videoFrame    *astiav.Frame
	srcFrame      *astiav.Frame
	audioFrame    *astiav.Frame
	audioInFrame  *astiav.Frame
	encFrame      *astiav.Frame
	videoPacket   *astiav.Packet
	audioPacket   *astiav.Packet
	swsCtx        *astiav.SoftwareScaleContext
	swrCtx        *astiav.SoftwareResampleContext
	audioFifo     *astiav.AudioFifo
	audioPts      int64
	frameCount    int64

	audioInSamples int
	startTime      time.Time
	fps            int
	lastVideoPts   int64
	hasVideo       bool
	hasAudio       bool
	srcWidth       int
	srcHeight      int
	width          int
	height         int

	videoCh      chan videoFrameMsg
	videoDone    chan struct{}
	bufPool      sync.Pool
	videoDropped atomic.Int64

	audioCh      chan audioMsg
	audioSync    audioSync
	audioPending []byte // resampled PCM not yet encoded
	audioStarted bool
	audioDone    chan struct{}
	audioPool    sync.Pool
	audioDropped atomic.Int64
	closed       atomic.Bool
	closeOnce    sync.Once
	forceIDR     atomic.Bool
}

// NewOutputPipeline creates a pipeline with a single output.
func NewOutputPipeline(url, formatName string, cfg StreamConfig, recordMode string, srcW, srcH int) (*OutputPipeline, error) {
	return NewMultiOutputPipeline([]OutputTarget{{URL: url, Format: formatName, Mode: recordMode}}, cfg, srcW, srcH)
}

// NewMultiOutputPipeline creates a pipeline that encodes every frame once and
// muxes the result into all targets.
func NewMultiOutputPipeline(targets []OutputTarget, cfg StreamConfig, srcW, srcH int) (*OutputPipeline, error) {
	if len(targets) == 0 {
		return nil, errors.New("no output target")
	}
	p := &OutputPipeline{
		srcWidth:  srcW,
		srcHeight: srcH,
		width:     cfg.Width,
		height:    cfg.Height,
	}

	needGlobalHeader := false
	for _, t := range targets {
		s := &muxSink{url: t.URL, wantVideo: t.Mode != "audio", wantAudio: t.Mode != "video"}
		p.sinks = append(p.sinks, s)
		fc, err := astiav.AllocOutputFormatContext(nil, t.Format, t.URL)
		if err != nil {
			p.Close()
			return nil, fmt.Errorf("alloc output format context: %w", err)
		}
		s.formatCtx = fc
		if fc.OutputFormat().Flags().Has(astiav.IOFormatFlagGlobalheader) {
			needGlobalHeader = true
		}
		p.hasVideo = p.hasVideo || s.wantVideo
		p.hasAudio = p.hasAudio || s.wantAudio
	}

	if p.hasVideo {
		if err := p.initVideoEncoder(cfg, needGlobalHeader); err != nil {
			p.Close()
			return nil, fmt.Errorf("init video encoder: %w", err)
		}
	}

	if p.hasAudio {
		if err := p.initAudioEncoder(needGlobalHeader); err != nil {
			p.Close()
			return nil, fmt.Errorf("init audio encoder: %w", err)
		}
	}

	for _, s := range p.sinks {
		if err := s.open(p); err != nil {
			p.Close()
			return nil, err
		}
	}

	p.videoPacket = astiav.AllocPacket()
	p.audioPacket = astiav.AllocPacket()
	p.startTime = time.Now()
	p.fps = cfg.FPS

	for _, s := range p.sinks {
		s.packetCh = make(chan *astiav.Packet, muxQueueLen)
		s.done = make(chan struct{})
		go s.muxLoop()
	}

	if p.hasVideo {
		bufSize := p.srcWidth * p.srcHeight * 4
		p.bufPool = sync.Pool{New: func() any { return make([]byte, bufSize) }}
		p.videoCh = make(chan videoFrameMsg, 8)
		p.videoDone = make(chan struct{})
		go p.videoEncodeLoop()
	}

	if p.hasAudio {
		p.audioPool = sync.Pool{New: func() any { return make([]byte, 0, 1024) }}
		p.audioCh = make(chan audioMsg, 256)
		p.audioDone = make(chan struct{})
		go p.audioEncodeLoop()
	}

	return p, nil
}

// open creates the sink's streams from the shared encoders, opens its output
// and writes the container header.
func (s *muxSink) open(p *OutputPipeline) error {
	if s.wantVideo {
		s.videoStream = s.formatCtx.NewStream(nil)
		if s.videoStream == nil {
			return fmt.Errorf("failed to create video stream")
		}
		if err := p.videoCodecCtx.ToCodecParameters(s.videoStream.CodecParameters()); err != nil {
			return fmt.Errorf("copy video codec params: %w", err)
		}
		s.videoStream.SetTimeBase(p.videoCodecCtx.TimeBase())
	}
	if s.wantAudio {
		s.audioStream = s.formatCtx.NewStream(nil)
		if s.audioStream == nil {
			return fmt.Errorf("failed to create audio stream")
		}
		if err := p.audioCodecCtx.ToCodecParameters(s.audioStream.CodecParameters()); err != nil {
			return fmt.Errorf("copy audio codec params: %w", err)
		}
		s.audioStream.SetTimeBase(p.audioCodecCtx.TimeBase())
	}

	var err error
	s.ioCtx, err = astiav.OpenIOContext(s.url, astiav.NewIOContextFlags(astiav.IOContextFlagWrite), nil, nil)
	if err != nil {
		return fmt.Errorf("open IO context for %s: %w", s.url, err)
	}
	s.formatCtx.SetPb(s.ioCtx)

	headerDict := astiav.NewDictionary()
	defer headerDict.Free()
	if err := s.formatCtx.WriteHeader(headerDict); err != nil {
		return fmt.Errorf("write header for %s: %w", s.url, err)
	}
	s.headerWritten = true
	return nil
}

func (s *muxSink) muxLoop() {
	defer close(s.done)
	for pkt := range s.packetCh {
		if err := s.formatCtx.WriteInterleavedFrame(pkt); err != nil {
			// A dead output fails on every packet; don't flood the console.
			if s.writeErrs++; s.writeErrs%500 == 1 {
				fmt.Printf("mux %s: write packet: %v (%d errors)\n", s.url, err, s.writeErrs)
			}
		}
		pkt.Free()
	}
}

// close drains the queue, finalises the container and releases the sink.
func (s *muxSink) close() {
	if s.packetCh != nil {
		close(s.packetCh)
		<-s.done
	}
	if s.formatCtx != nil && s.headerWritten {
		s.formatCtx.WriteTrailer()
	}
	if s.ioCtx != nil {
		s.ioCtx.Close()
	}
	if s.formatCtx != nil {
		s.formatCtx.Free()
	}
}

// dispatch hands one encoded packet (in codec time base) to every sink that
// carries the stream. With a single sink a full queue blocks, which pushes
// back on the encoder so raw frames get dropped before encoding. With several
// sinks one stalled output must not hold up the others: its packets are
// dropped instead and its video resumes cleanly at the next keyframe.
func (p *OutputPipeline) dispatch(pkt *astiav.Packet, video bool) {
	srcTB := p.audioCodecCtx.TimeBase()
	if video {
		srcTB = p.videoCodecCtx.TimeBase()
	}
	key := video && pkt.Flags().Has(astiav.PacketFlagKey)

	for _, s := range p.sinks {
		st := s.audioStream
		if video {
			st = s.videoStream
		}
		if st == nil {
			continue
		}
		if video && s.dropping {
			if !key {
				// Ask for a keyframe once the output has caught up, at most
				// once per second so a stalled sink can't turn every frame
				// into an IDR for the healthy ones.
				if len(s.packetCh) < cap(s.packetCh)/2 && time.Since(s.lastIDRReq) > time.Second {
					s.lastIDRReq = time.Now()
					p.forceIDR.Store(true)
				}
				continue
			}
			s.dropping = false
		}

		c := pkt.Clone()
		c.SetStreamIndex(st.Index())
		c.RescaleTs(srcTB, st.TimeBase())

		if len(p.sinks) == 1 {
			s.packetCh <- c
			continue
		}
		select {
		case s.packetCh <- c:
		default:
			c.Free()
			if video {
				s.dropping = true
			}
			if n := s.dropped.Add(1); n%100 == 1 {
				fmt.Printf("mux %s: output too slow, dropped %d packets\n", s.url, n)
			}
		}
	}
}
func (p *OutputPipeline) initVideoEncoder(cfg StreamConfig, globalHeader bool) error {

	var codec *astiav.Codec
	encoderName := ""
	for _, name := range []string{"h264_nvenc", "h264_qsv", "h264_amf", "libx264"} {
		c := astiav.FindEncoderByName(name)
		if c != nil {
			codec = c
			encoderName = name
			break
		}
	}
	if codec == nil {
		return fmt.Errorf("no H.264 encoder found")
	}
	fmt.Printf("Using video encoder: %s\n", encoderName)

	p.videoCodecCtx = astiav.AllocCodecContext(codec)
	if p.videoCodecCtx == nil {
		return fmt.Errorf("failed to alloc video codec context")
	}

	p.videoCodecCtx.SetWidth(cfg.Width)
	p.videoCodecCtx.SetHeight(cfg.Height)
	p.videoCodecCtx.SetPixelFormat(astiav.PixelFormatYuv420P)
	p.videoCodecCtx.SetTimeBase(astiav.NewRational(1, cfg.FPS))
	p.videoCodecCtx.SetFramerate(astiav.NewRational(cfg.FPS, 1))
	p.videoCodecCtx.SetBitRate(parseBitrate(cfg.Bitrate))
	p.videoCodecCtx.SetRateControlMaxRate(parseBitrate(cfg.Bitrate))
	p.videoCodecCtx.SetRateControlBufferSize(9000000)
	p.videoCodecCtx.SetGopSize(cfg.FPS * 2)
	p.videoCodecCtx.SetMaxBFrames(0)

	if encoderName == "libx264" {
		p.videoCodecCtx.SetThreadCount(0)
		p.videoCodecCtx.SetThreadType(astiav.ThreadTypeSlice)
	}

	if globalHeader {
		p.videoCodecCtx.SetFlags(p.videoCodecCtx.Flags().Add(astiav.CodecContextFlagGlobalHeader))
	}

	dict := astiav.NewDictionary()
	defer dict.Free()
	switch encoderName {
	case "h264_nvenc":

		dict.Set("preset", "p4", astiav.NewDictionaryFlags())
		dict.Set("tune", "ll", astiav.NewDictionaryFlags())
		dict.Set("rc", "cbr", astiav.NewDictionaryFlags())
		dict.Set("zerolatency", "1", astiav.NewDictionaryFlags())
		dict.Set("delay", "0", astiav.NewDictionaryFlags())
		dict.Set("profile", "main", astiav.NewDictionaryFlags())
		// Make RequestKeyframe produce a real IDR (a forced I picture alone is
		// not a random access point).
		dict.Set("forced-idr", "1", astiav.NewDictionaryFlags())
	case "h264_qsv":
		dict.Set("forced_idr", "1", astiav.NewDictionaryFlags())
		dict.Set("preset", "veryfast", astiav.NewDictionaryFlags())
		dict.Set("look_ahead", "0", astiav.NewDictionaryFlags())
	case "h264_amf":
		dict.Set("usage", "lowlatency", astiav.NewDictionaryFlags())
		dict.Set("rc", "cbr", astiav.NewDictionaryFlags())
	default:
		dict.Set("preset", "veryfast", astiav.NewDictionaryFlags())
		dict.Set("tune", "zerolatency", astiav.NewDictionaryFlags())
		dict.Set("forced-idr", "1", astiav.NewDictionaryFlags())
	}

	if err := p.videoCodecCtx.Open(codec, dict); err != nil {
		return fmt.Errorf("open video codec %s: %w", encoderName, err)
	}

	var err error
	p.swsCtx, err = astiav.CreateSoftwareScaleContext(
		p.srcWidth, p.srcHeight, astiav.PixelFormatBgra,
		cfg.Width, cfg.Height, astiav.PixelFormatYuv420P,
		astiav.NewSoftwareScaleContextFlags(astiav.SoftwareScaleContextFlagFastBilinear),
	)
	if err != nil {
		return fmt.Errorf("create sws context: %w", err)
	}

	p.srcFrame = astiav.AllocFrame()
	p.srcFrame.SetWidth(p.srcWidth)
	p.srcFrame.SetHeight(p.srcHeight)
	p.srcFrame.SetPixelFormat(astiav.PixelFormatBgra)
	if err := p.srcFrame.AllocBuffer(0); err != nil {
		return fmt.Errorf("alloc src frame buffer: %w", err)
	}

	p.videoFrame = astiav.AllocFrame()
	p.videoFrame.SetWidth(cfg.Width)
	p.videoFrame.SetHeight(cfg.Height)
	p.videoFrame.SetPixelFormat(astiav.PixelFormatYuv420P)
	if err := p.videoFrame.AllocBuffer(0); err != nil {
		return fmt.Errorf("alloc video frame buffer: %w", err)
	}

	return nil
}

func (p *OutputPipeline) initAudioEncoder(globalHeader bool) error {
	codec := astiav.FindEncoder(astiav.CodecIDAac)
	if codec == nil {
		return fmt.Errorf("AAC encoder not found")
	}

	p.audioCodecCtx = astiav.AllocCodecContext(codec)
	if p.audioCodecCtx == nil {
		return fmt.Errorf("failed to alloc audio codec context")
	}

	p.audioCodecCtx.SetSampleRate(48000)
	p.audioCodecCtx.SetSampleFormat(astiav.SampleFormatFltp)
	p.audioCodecCtx.SetChannelLayout(astiav.ChannelLayoutStereo)
	p.audioCodecCtx.SetBitRate(128000)
	p.audioCodecCtx.SetTimeBase(astiav.NewRational(1, 48000))

	if globalHeader {
		p.audioCodecCtx.SetFlags(p.audioCodecCtx.Flags().Add(astiav.CodecContextFlagGlobalHeader))
	}

	if err := p.audioCodecCtx.Open(codec, nil); err != nil {
		return fmt.Errorf("open audio codec: %w", err)
	}

	frameSize := p.audioCodecCtx.FrameSize()
	if frameSize <= 0 {
		frameSize = 1024
	}

	p.audioFifo = astiav.AllocAudioFifo(astiav.SampleFormatFltp, 2, frameSize*2)
	if p.audioFifo == nil {
		return fmt.Errorf("failed to alloc audio FIFO")
	}

	p.swrCtx = astiav.AllocSoftwareResampleContext()
	if p.swrCtx == nil {
		return fmt.Errorf("failed to alloc swr context")
	}

	p.audioFrame = astiav.AllocFrame()
	p.audioFrame.SetSampleFormat(astiav.SampleFormatFltp)
	p.audioFrame.SetSampleRate(48000)
	p.audioFrame.SetChannelLayout(astiav.ChannelLayoutStereo)
	p.audioFrame.SetNbSamples(frameSize)
	if err := p.audioFrame.AllocBuffer(0); err != nil {
		return fmt.Errorf("alloc audio frame buffer: %w", err)
	}

	p.encFrame = astiav.AllocFrame()
	p.encFrame.SetSampleFormat(astiav.SampleFormatFltp)
	p.encFrame.SetSampleRate(48000)
	p.encFrame.SetChannelLayout(astiav.ChannelLayoutStereo)

	return nil
}

func (p *OutputPipeline) videoEncodeLoop() {
	defer close(p.videoDone)

	for msg := range p.videoCh {
		pts, ok := videoPts(msg.captureTime.Sub(p.startTime), p.fps, p.lastVideoPts)
		if !ok {
			// Ahead of the clock (see videoPts): leave this frame out.
			p.bufPool.Put(msg.buf)
			continue
		}

		if err := p.srcFrame.Data().SetBytes(msg.buf, 1); err != nil {
			fmt.Printf("video encode: set bytes: %v\n", err)
			p.bufPool.Put(msg.buf)
			continue
		}

		p.bufPool.Put(msg.buf)

		if err := p.swsCtx.ScaleFrame(p.srcFrame, p.videoFrame); err != nil {
			fmt.Printf("video encode: scale: %v\n", err)
			continue
		}

		p.lastVideoPts = pts
		p.videoFrame.SetPts(pts)
		p.frameCount++

		if p.forceIDR.CompareAndSwap(true, false) {
			p.videoFrame.SetPictureType(astiav.PictureTypeI)
		} else {
			p.videoFrame.SetPictureType(astiav.PictureTypeNone)
		}

		if err := p.videoCodecCtx.SendFrame(p.videoFrame); err != nil {
			fmt.Printf("video encode: send frame: %v\n", err)
			continue
		}

		if err := p.receiveVideoPackets(); err != nil {
			fmt.Printf("video encode: receive/write: %v\n", err)
		}
	}
}

func (p *OutputPipeline) RequestKeyframe() {
	p.forceIDR.Store(true)
}

func (p *OutputPipeline) EncodeVideoFrame(bgraData []byte, captureTime time.Time) (err error) {
	if !p.hasVideo || p.closed.Load() {
		return nil
	}

	defer func() {
		if r := recover(); r != nil {
			err = nil
		}
	}()

	if captureTime.IsZero() {
		captureTime = time.Now()
	}

	buf := p.bufPool.Get().([]byte)
	copy(buf, bgraData)

	select {
	case p.videoCh <- videoFrameMsg{buf: buf, captureTime: captureTime}:
	default:
		p.bufPool.Put(buf)
		if n := p.videoDropped.Add(1); n%50 == 1 {
			fmt.Printf("video: dropped %d frames (encoder/output backpressure)\n", n)
		}
	}
	return nil
}

func (p *OutputPipeline) receiveVideoPackets() error {
	for {
		p.videoPacket.Unref()
		err := p.videoCodecCtx.ReceivePacket(p.videoPacket)
		if err != nil {
			if errors.Is(err, astiav.ErrEagain) || errors.Is(err, astiav.ErrEof) {
				return nil
			}
			return fmt.Errorf("receive video packet: %w", err)
		}
		p.dispatch(p.videoPacket, true)
	}
}

func (p *OutputPipeline) EncodeAudio(pcmData []byte) (err error) {
	if !p.hasAudio || p.closed.Load() {
		return nil
	}

	defer func() {
		if r := recover(); r != nil {
			err = nil
		}
	}()

	buf := p.audioPool.Get().([]byte)[:0]
	buf = append(buf, pcmData...)
	msg := audioMsg{buf: buf, arrival: time.Now()}

	for {
		select {
		case p.audioCh <- msg:
			return nil
		default:

			select {
			case old := <-p.audioCh:
				p.audioPool.Put(old.buf)
				if n := p.audioDropped.Add(1); n%100 == 1 {
					fmt.Printf("audio: dropped %d packets (muxer backpressure)\n", n)
				}
			default:
			}
		}
	}
}

func (p *OutputPipeline) audioEncodeLoop() {
	defer close(p.audioDone)
	for msg := range p.audioCh {
		if err := p.encodeAudio(msg.buf, msg.arrival); err != nil {
			fmt.Printf("audio encode: %v\n", err)
		}
		p.audioPool.Put(msg.buf)
	}
}

// audioChunk is the number of frames handed to the encoder path at a time.
const audioChunk = 192

// encodeAudio brings one packet of the device, received at arrival, in step
// with the clock of the video (see audioSync) and encodes the result.
func (p *OutputPipeline) encodeAudio(pcmData []byte, arrival time.Time) error {
	if !p.audioStarted {
		// The audio timeline starts where the video's is at this moment.
		p.audioStarted = true
		p.audioPts = max(arrival.Sub(p.startTime).Nanoseconds()*audioOutRate/1_000_000_000, 0)
	}
	p.audioPending = append(p.audioPending, p.audioSync.feed(pcmData, arrival)...)
	n := 0
	for ; len(p.audioPending)-n >= audioChunk*4; n += audioChunk * 4 {
		if err := p.encodeAudioPCM(p.audioPending[n : n+audioChunk*4]); err != nil {
			p.audioPending = p.audioPending[:0]
			return err
		}
	}
	p.audioPending = append(p.audioPending[:0], p.audioPending[n:]...)
	return nil
}

func (p *OutputPipeline) encodeAudioPCM(pcmData []byte) error {
	nbSamples := len(pcmData) / 4
	if nbSamples <= 0 {
		return nil
	}

	// The device sends fixed-size packets, so the input frame and its buffer
	// are kept and only rebuilt when the sample count changes.
	if p.audioInFrame == nil || p.audioInSamples != nbSamples {
		if p.audioInFrame == nil {
			p.audioInFrame = astiav.AllocFrame()
		} else {
			p.audioInFrame.Unref()
		}
		p.audioInSamples = 0
		p.audioInFrame.SetSampleFormat(astiav.SampleFormatS16)
		p.audioInFrame.SetSampleRate(48000)
		p.audioInFrame.SetChannelLayout(astiav.ChannelLayoutStereo)
		p.audioInFrame.SetNbSamples(nbSamples)
		if err := p.audioInFrame.AllocBuffer(0); err != nil {
			return fmt.Errorf("alloc input audio frame: %w", err)
		}
		p.audioInSamples = nbSamples
	}
	inputFrame := p.audioInFrame
	if err := inputFrame.Data().SetBytes(pcmData, 1); err != nil {
		return fmt.Errorf("set audio input bytes: %w", err)
	}

	p.encFrame.SetNbSamples(0)
	if err := p.swrCtx.ConvertFrame(inputFrame, p.encFrame); err != nil {
		return fmt.Errorf("convert audio S16->FLTP: %w", err)
	}

	if _, err := p.audioFifo.Write(p.encFrame); err != nil {
		return fmt.Errorf("write audio FIFO: %w", err)
	}

	frameSize := p.audioCodecCtx.FrameSize()
	if frameSize <= 0 {
		frameSize = 1024
	}

	for p.audioFifo.Size() >= frameSize {
		p.audioFrame.SetNbSamples(frameSize)
		if _, err := p.audioFifo.Read(p.audioFrame); err != nil {
			return fmt.Errorf("read audio FIFO: %w", err)
		}
		p.audioFrame.SetPts(p.audioPts)
		p.audioPts += int64(frameSize)

		if err := p.audioCodecCtx.SendFrame(p.audioFrame); err != nil {
			return fmt.Errorf("send audio frame: %w", err)
		}

		if err := p.receiveAudioPackets(); err != nil {
			return err
		}
	}

	return nil
}

func (p *OutputPipeline) receiveAudioPackets() error {
	for {
		p.audioPacket.Unref()
		err := p.audioCodecCtx.ReceivePacket(p.audioPacket)
		if err != nil {
			if errors.Is(err, astiav.ErrEagain) || errors.Is(err, astiav.ErrEof) {
				return nil
			}
			return fmt.Errorf("receive audio packet: %w", err)
		}
		p.dispatch(p.audioPacket, false)
	}
}

// Close stops the encoders, flushes them into the outputs, finalises every
// container and frees all resources. It is safe to call more than once and on
// a partially initialised pipeline.
func (p *OutputPipeline) Close() error {
	p.closeOnce.Do(p.close)
	return nil
}

func (p *OutputPipeline) close() {
	p.closed.Store(true)

	if p.videoCh != nil {
		close(p.videoCh)
		<-p.videoDone
	}
	if p.audioCh != nil {
		close(p.audioCh)
		<-p.audioDone
	}

	// Drain the encoders; the sink writers are still running at this point.
	if p.videoCodecCtx != nil && p.videoPacket != nil {
		p.videoCodecCtx.SendFrame(nil)
		p.receiveVideoPackets()
	}
	if p.audioCodecCtx != nil && p.audioPacket != nil {
		p.audioCodecCtx.SendFrame(nil)
		p.receiveAudioPackets()
	}

	for _, s := range p.sinks {
		s.close()
	}

	if p.videoPacket != nil {
		p.videoPacket.Free()
	}
	if p.audioPacket != nil {
		p.audioPacket.Free()
	}
	if p.audioFifo != nil {
		p.audioFifo.Free()
	}
	if p.swrCtx != nil {
		p.swrCtx.Free()
	}
	if p.encFrame != nil {
		p.encFrame.Free()
	}
	if p.audioInFrame != nil {
		p.audioInFrame.Free()
	}
	if p.audioFrame != nil {
		p.audioFrame.Free()
	}
	if p.swsCtx != nil {
		p.swsCtx.Free()
	}
	if p.srcFrame != nil {
		p.srcFrame.Free()
	}
	if p.videoFrame != nil {
		p.videoFrame.Free()
	}
	if p.audioCodecCtx != nil {
		p.audioCodecCtx.Free()
	}
	if p.videoCodecCtx != nil {
		p.videoCodecCtx.Free()
	}
}
func parseBitrate(s string) int64 {
	var val int64
	var suffix string
	fmt.Sscanf(s, "%d%s", &val, &suffix)
	switch suffix {
	case "k", "K":
		return val * 1000
	case "m", "M":
		return val * 1000000
	default:
		return val
	}
}
