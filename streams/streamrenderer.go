package streams

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"drazil.de/go64u/config"
	"drazil.de/go64u/imaging"
)

const outputW = 1280
const outputH = 720

// Video source for a cast. Empty/"ultimate" streams the C64 video; "screen" and
// "window" capture the desktop or a specific window via FFmpeg's gdigrab.
const (
	SourceUltimate = "ultimate"
	SourceScreen   = "screen"
	SourceWindow   = "window"
)

// RecordSplit is the record mode that writes video and audio to two files.
const RecordSplit = "split"

type StreamRenderer struct {
	Fps         int
	ScaleFactor int
	Url         string
	LogLevel    string
	RecordPath  string
	// RecordMode: "audio", "video", "split" (video and audio in separate
	// files next to RecordPath), anything else = both in one file.
	RecordMode string
	NoOverlay   string
	// Source selects what to stream: "" / "ultimate" (default) = C64 video,
	// "screen" = whole desktop, "window" = the window named by WindowTitle.
	Source      string
	WindowTitle string
	// Standard is the video system of the C64 (see DetectVideoStandard). It
	// sets the frame rate of the encoder (50 or 60) and the height of the
	// source picture, and has to be known before Init.
	Standard          imaging.VideoStandard
	standardWarned    bool
	screenCancel      context.CancelFunc
	screenDone        chan struct{}
	cancel            context.CancelFunc
	pipeline          *OutputPipeline
	recordPipeline    *OutputPipeline
	ctx               context.Context
	config            StreamConfig
	frameCount        int
	overlayImg        image.Image
	bgraBuf           []byte
	recordBuf         []byte
	nativeBuf         bool
	sigChan           chan os.Signal
	dualPipeline      bool
	streamWithOverlay bool
	recordWithOverlay bool
	overlayEnabled    atomic.Bool
	forceKeyframe     atomic.Bool
	crtEnabled        atomic.Bool
	crtFactors        []uint16
	crtFactorsDstH    int
	crtFactorsSrcH    int
	zeroBuf           []byte
	paletteLUT        [16]bgraColor
	paletteLUT32      [16]uint32 // same colours, packed little-endian B,G,R,A
	paletteLUTReady   bool
	overlay           *overlayLayer // overlayImg prepared for fast blitting
	scaleX            []int32       // dst column -> src column for the current scale
	scaleXSrcW        int
	reusableImg       *imaging.ReusablePalettedImage
}

type bgraColor struct{ b, g, r, a byte }

type StreamConfig struct {
	Width     int
	Height    int
	FPS       int
	Bitrate   string
	StreamKey string
}

func (d *StreamRenderer) Init() error {
	d.config = StreamConfig{
		Width:   outputW,
		Height:  outputH,
		FPS:     d.Standard.FPS(),
		Bitrate: "4500k",
	}

	ctx, cancel := context.WithCancel(context.Background())
	d.ctx = ctx
	d.cancel = cancel

	d.sigChan = make(chan os.Signal, 1)
	signal.Notify(d.sigChan, os.Interrupt, syscall.SIGTERM)
	go func() {
		<-d.sigChan
		fmt.Println("\nReceived interrupt, stopping stream gracefully...")
		d.Shutdown()
	}()

	if d.Url == "" && d.RecordPath == "" {
		return fmt.Errorf("no streaming target or recording path specified")
	}

	overlay := config.GetConfig().Overlay
	if overlay.ImagePath != "" {
		f, err := os.Open(overlay.ImagePath)
		if err != nil {
			return fmt.Errorf("failed to open overlay image: %w", err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			return fmt.Errorf("failed to decode overlay PNG: %w", err)
		}
		d.overlayImg = img
		fmt.Printf("Overlay loaded: %s (%dx%d)\n", overlay.ImagePath,
			img.Bounds().Dx(), img.Bounds().Dy())
	}

	d.reusableImg = imaging.NewReusablePalettedImage()

	hasStream := d.Url != ""
	hasRecord := d.RecordPath != ""

	noOverlayStream := d.NoOverlay == "stream" || d.NoOverlay == "both"
	noOverlayRecord := d.NoOverlay == "record" || d.NoOverlay == "both"

	if noOverlayStream && noOverlayRecord {
		d.overlayImg = nil
	}

	d.streamWithOverlay = d.overlayImg != nil && !noOverlayStream && hasStream
	d.recordWithOverlay = d.overlayImg != nil && !noOverlayRecord && hasRecord
	d.overlayEnabled.Store(d.streamWithOverlay || d.recordWithOverlay)

	if d.screenMode() {
		// Screen/window source: the capture goroutine produces full 1280x720
		// frames directly, so the C64 overlay/CRT/native compositing path is
		// bypassed entirely.
		d.streamWithOverlay = false
		d.recordWithOverlay = false
		d.overlayEnabled.Store(false)
	}

	d.dualPipeline = hasStream && hasRecord && d.streamWithOverlay != d.recordWithOverlay

	anyOverlay := d.streamWithOverlay || d.recordWithOverlay

	if anyOverlay || d.screenMode() {
		bufSize := outputW * outputH * 4
		d.bgraBuf = make([]byte, bufSize)
		d.zeroBuf = make([]byte, bufSize)
		d.nativeBuf = false
	} else {

		d.nativeBuf = true
	}

	if d.dualPipeline {
		d.recordBuf = make([]byte, outputW*outputH*4)
		if err := d.initDualPipeline(); err != nil {
			return err
		}
	} else {
		if err := d.initSinglePipeline(hasStream, hasRecord); err != nil {
			return err
		}
	}

	if d.screenMode() {
		if err := d.startScreenCapture(); err != nil {
			return fmt.Errorf("failed to start screen capture: %w", err)
		}
	}

	fmt.Println("Stream initialization complete")
	fmt.Println("Ready to receive frames...")
	return nil
}

func (d *StreamRenderer) screenMode() bool {
	return d.Source == SourceScreen || d.Source == SourceWindow
}

func (d *StreamRenderer) srcDims(withOverlay bool) (int, int) {
	if d.screenMode() || withOverlay {
		return outputW, outputH
	}

	// The C64 picture centered in a 16:9 buffer. An NTSC frame has fewer
	// lines; scaled to the output it fills the same area as a PAL frame.
	return 484, d.Standard.Lines()
}

// SplitRecordPaths returns the video and audio file written for recordPath in
// split mode: <name>_video.mp4 and <name>_audio.m4a.
func SplitRecordPaths(recordPath string) (video, audio string) {
	base := strings.TrimSuffix(recordPath, filepath.Ext(recordPath))
	return base + "_video.mp4", base + "_audio.m4a"
}

// recordTargets returns the recording outputs: one file, or in split mode a
// video-only and an audio-only file fed by the same encoders, so both share
// one timeline and line up again when placed at the same start.
func (d *StreamRenderer) recordTargets() []OutputTarget {
	if d.RecordMode != RecordSplit {
		return []OutputTarget{{URL: d.RecordPath, Format: "mp4", Mode: d.RecordMode}}
	}
	video, audio := SplitRecordPaths(d.RecordPath)
	return []OutputTarget{
		{URL: video, Format: "mp4", Mode: "video"},
		{URL: audio, Format: "mp4", Mode: "audio"},
	}
}

// recordLabel names the recording file(s) for log output.
func (d *StreamRenderer) recordLabel() string {
	if d.RecordMode != RecordSplit {
		return d.RecordPath
	}
	video, audio := SplitRecordPaths(d.RecordPath)
	return video + " + " + audio
}

func (d *StreamRenderer) initSinglePipeline(hasStream, hasRecord bool) error {
	var err error
	anyOverlay := d.streamWithOverlay || d.recordWithOverlay
	srcW, srcH := d.srcDims(anyOverlay)

	if hasStream && hasRecord {
		fmt.Printf("Streaming to: %s\n", d.Url)
		fmt.Printf("Recording to: %s (mode: %s)\n", d.recordLabel(), d.RecordMode)

		// Stream and recording show the same picture: encode once and mux the
		// packets into both containers instead of running two encoders.
		targets := append([]OutputTarget{{URL: d.Url, Format: "flv"}}, d.recordTargets()...)
		d.pipeline, err = NewMultiOutputPipeline(targets, d.config, srcW, srcH)
		if err != nil {
			return fmt.Errorf("failed to create stream/record pipeline: %w", err)
		}
		fmt.Println("Shared stream + record pipeline initialized")
	} else if hasRecord {
		fmt.Printf("Recording to: %s (mode: %s)\n", d.recordLabel(), d.RecordMode)

		d.pipeline, err = NewMultiOutputPipeline(d.recordTargets(), d.config, srcW, srcH)
		if err != nil {
			return fmt.Errorf("failed to create record pipeline: %w", err)
		}
		fmt.Println("Record pipeline initialized")
	} else {
		fmt.Printf("Streaming to: %s\n", d.Url)

		d.pipeline, err = NewOutputPipeline(d.Url, "flv", d.config, "", srcW, srcH)
		if err != nil {
			return fmt.Errorf("failed to create stream pipeline: %w", err)
		}
		fmt.Println("Stream pipeline initialized")
	}

	return nil
}

func (d *StreamRenderer) initDualPipeline() error {
	overlayLabel := func(with bool) string {
		if with {
			return "with overlay"
		}
		return "without overlay"
	}
	fmt.Printf("Streaming to: %s (%s)\n", d.Url, overlayLabel(d.streamWithOverlay))
	fmt.Printf("Recording to: %s (mode: %s, %s)\n", d.recordLabel(), d.RecordMode, overlayLabel(d.recordWithOverlay))

	var err error

	d.pipeline, err = NewOutputPipeline(d.Url, "flv", d.config, "", outputW, outputH)
	if err != nil {
		return fmt.Errorf("failed to create stream pipeline: %w", err)
	}
	fmt.Println("Stream pipeline initialized")

	d.recordPipeline, err = NewMultiOutputPipeline(d.recordTargets(), d.config, outputW, outputH)
	if err != nil {
		d.pipeline.Close()
		return fmt.Errorf("failed to create record pipeline: %w", err)
	}
	fmt.Println("Record pipeline initialized")

	return nil
}

func (d *StreamRenderer) Render(data []byte) bool {
	return d.RenderAt(data, time.Now())
}

func (d *StreamRenderer) RenderAt(data []byte, captureTime time.Time) bool {
	select {
	case <-d.ctx.Done():
		fmt.Println("Context cancelled, stopping render")
		return false
	default:
		if d.screenMode() {
			// Video is produced by the screen-capture goroutine; ignore the
			// incoming C64 frames. Audio still flows via WriteAudio.
			return true
		}
		d.frameCount++

		if d.frameCount%90 == 1 {
			fmt.Printf("[Frame %d] Received %d bytes of data\n", d.frameCount, len(data))
		}

		img := d.reusableImg.Decode(data)

		if std := imaging.StandardOf(data); std != d.Standard && !d.standardWarned {
			d.standardWarned = true
			fmt.Printf("Video standard is %s, but the stream was set up for %s: the picture is scaled, the frame rate stays at %d fps\n",
				std, d.Standard, d.config.FPS)
		}

		if d.frameCount == 1 {
			bounds := img.Bounds()
			fmt.Printf("[Frame %d] Image size: %dx%d\n", d.frameCount, bounds.Dx(), bounds.Dy())

			if d.nativeBuf && d.bgraBuf == nil {
				srcW, srcH := d.srcDims(false)
				bufSize := srcW * srcH * 4
				d.bgraBuf = make([]byte, bufSize)
				d.zeroBuf = make([]byte, bufSize)
				fmt.Printf("[Native mode] Buffer: %dx%d (%d bytes) -- swscale handles upscaling\n",
					srcW, srcH, bufSize)
			}
		}

		useOverlay := d.overlayEnabled.Load()

		if d.forceKeyframe.CompareAndSwap(true, false) {
			if d.pipeline != nil {
				d.pipeline.RequestKeyframe()
			}
			if d.recordPipeline != nil {
				d.recordPipeline.RequestKeyframe()
			}
		}

		if d.dualPipeline {
			d.composeFrameInto(d.recordBuf, img, useOverlay && d.recordWithOverlay)
			if err := d.recordPipeline.EncodeVideoFrame(d.recordBuf, captureTime); err != nil {
				fmt.Printf("Record encode error: %v\n", err)
			}

			d.composeFrameInto(d.bgraBuf, img, useOverlay && d.streamWithOverlay)
			if err := d.pipeline.EncodeVideoFrame(d.bgraBuf, captureTime); err != nil {
				fmt.Printf("Stream encode error: %v\n", err)
			}
		} else {
			d.composeFrameInto(d.bgraBuf, img, useOverlay && (d.streamWithOverlay || d.recordWithOverlay))
			if err := d.pipeline.EncodeVideoFrame(d.bgraBuf, captureTime); err != nil {
				fmt.Printf("Encode error: %v\n", err)
			}
			if d.recordPipeline != nil {
				if err := d.recordPipeline.EncodeVideoFrame(d.bgraBuf, captureTime); err != nil {
					fmt.Printf("Record encode error: %v\n", err)
				}
			}
		}

		if d.frameCount%d.config.FPS == 0 {
			fmt.Printf("=== Streamed %d seconds (%d frames) ===\n",
				d.frameCount/d.config.FPS, d.frameCount)
		}

		return true
	}
}

func (d *StreamRenderer) composeFrameInto(buf []byte, gameImg image.Image, withOverlay bool) {
	bounds := gameImg.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	if pal, ok := gameImg.(*image.Paletted); ok && !d.paletteLUTReady {
		for i, c := range pal.Palette {
			if i >= 16 {
				break
			}
			r, g, b, a := c.RGBA()
			d.paletteLUT[i] = bgraColor{byte(b >> 8), byte(g >> 8), byte(r >> 8), byte(a >> 8)}
			d.paletteLUT32[i] = uint32(b>>8) | uint32(g>>8)<<8 | uint32(r>>8)<<16 | uint32(a>>8)<<24
		}
		d.paletteLUTReady = true
	}

	if d.nativeBuf && !withOverlay {
		d.composeNative(buf, gameImg)
		return
	}

	copy(buf, d.zeroBuf)

	var dstX, dstY, dstW, dstH int

	if withOverlay && d.overlayImg != nil {
		overlay := config.GetConfig().Overlay
		dstX = overlay.X
		dstY = overlay.Y
		dstW = overlay.WIDTH
		dstH = overlay.HEIGHT
	} else {

		// Same area for PAL and NTSC: the width follows the PAL frame.
		dstH = outputH
		dstW = srcW * outputH / imaging.HEIGHT
		dstX = (outputW - dstW) / 2
		dstY = 0
	}

	if dstX+dstW > outputW {
		dstW = outputW - dstX
	}
	if dstY+dstH > outputH {
		dstH = outputH - dstY
	}

	if pal, ok := gameImg.(*image.Paletted); ok && dstW > 0 && dstH > 0 {
		// Nearest-neighbour upscale. The column mapping is the same for every
		// row, so it is computed once (no per-pixel division), and when several
		// output rows map to the same source row only the first is rendered;
		// the rest are plain row copies.
		if len(d.scaleX) != dstW || d.scaleXSrcW != srcW {
			d.scaleX = make([]int32, dstW)
			for x := range dstW {
				d.scaleX[x] = int32(x * srcW / dstW)
			}
			d.scaleXSrcW = srcW
		}
		xmap := d.scaleX
		lut := &d.paletteLUT32
		stride := pal.Stride
		pix := pal.Pix
		minX := bounds.Min.X
		minY := bounds.Min.Y
		rowBytes := dstW * 4
		prevSrcY := -1

		for y := range dstH {
			srcY := y * srcH / dstH
			start := ((dstY+y)*outputW + dstX) * 4
			row := buf[start : start+rowBytes]
			if srcY == prevSrcY {
				prev := start - outputW*4
				copy(row, buf[prev:prev+rowBytes])
				continue
			}
			prevSrcY = srcY
			src := pix[(minY+srcY)*stride+minX:]
			for x, sx := range xmap {
				binary.LittleEndian.PutUint32(row[x*4:], lut[src[sx]&0x0F])
			}
		}
	} else {
		for y := range dstH {
			srcY := y * srcH / dstH
			rowOff := (dstY + y) * outputW * 4
			for x := range dstW {
				srcX := x * srcW / dstW
				r, g, b, a := gameImg.At(bounds.Min.X+srcX, bounds.Min.Y+srcY).RGBA()
				off := rowOff + (dstX+x)*4
				buf[off+0] = byte(b >> 8)
				buf[off+1] = byte(g >> 8)
				buf[off+2] = byte(r >> 8)
				buf[off+3] = byte(a >> 8)
			}
		}
	}

	if d.crtEnabled.Load() {
		d.applyScanlinesRect(buf, d.bufWidth(), dstX, dstY, dstW, dstH, srcH)
	}

	if withOverlay && d.overlayImg != nil {
		// Active cameras go under the overlay PNG so the overlay can frame them
		// (the PNG is expected to have a transparent window at each camera rect).
		blitActiveCameras(buf, outputW, outputH)
		if d.overlay == nil {
			d.overlay = newOverlayLayer(d.overlayImg, outputW, outputH)
		}
		d.overlay.blit(buf, outputW)
	}
}

func (d *StreamRenderer) composeNative(buf []byte, gameImg image.Image) {

	copy(buf, d.zeroBuf)

	bounds := gameImg.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()

	// The buffer has the height of the standard the stream was set up for. A
	// frame of the other standard is centered, and cropped if it is higher.
	bufW, bufH := d.srcDims(false)
	dstX := (bufW - srcW) / 2
	dstY, skipY := 0, 0
	if srcH <= bufH {
		dstY = (bufH - srcH) / 2
	} else {
		skipY = (srcH - bufH) / 2
		srcH = bufH
	}

	if pal, ok := gameImg.(*image.Paletted); ok {
		lut := &d.paletteLUT
		stride := pal.Stride
		pix := pal.Pix
		minX := bounds.Min.X
		minY := bounds.Min.Y

		for y := range srcH {
			srcRow := (minY+skipY+y)*stride + minX
			rowOff := (dstY + y) * bufW * 4
			for x := range srcW {
				c := lut[pix[srcRow+x]]
				off := rowOff + (dstX+x)*4
				buf[off+0] = c.b
				buf[off+1] = c.g
				buf[off+2] = c.r
				buf[off+3] = c.a
			}
		}
	} else {
		for y := range srcH {
			rowOff := (dstY + y) * bufW * 4
			for x := range srcW {
				r, g, b, a := gameImg.At(bounds.Min.X+x, bounds.Min.Y+skipY+y).RGBA()
				off := rowOff + (dstX+x)*4
				buf[off+0] = byte(b >> 8)
				buf[off+1] = byte(g >> 8)
				buf[off+2] = byte(r >> 8)
				buf[off+3] = byte(a >> 8)
			}
		}
	}
}

// overlayLayer is the overlay image prepared once for per-frame blitting:
// straight-alpha BGRA pixels plus, per row, the runs of non-transparent pixels.
// Fully transparent runs are skipped and fully opaque runs are copied with a
// single memmove; only semi-transparent pixels are blended individually.
type overlayLayer struct {
	pix  []byte // w*h*4, B,G,R,A (alpha not premultiplied)
	w, h int
	rows [][]overlaySpan
}

type overlaySpan struct {
	x0, x1 int32 // [x0,x1)
	opaque bool
}

// newOverlayLayer converts img (any image type) clipped to maxW x maxH. The
// slow generic pixel access happens here once instead of on every frame.
func newOverlayLayer(img image.Image, maxW, maxH int) *overlayLayer {
	bounds := img.Bounds()
	w := min(bounds.Dx(), maxW)
	h := min(bounds.Dy(), maxH)
	o := &overlayLayer{pix: make([]byte, w*h*4), w: w, h: h, rows: make([][]overlaySpan, h)}

	nrgba, isNRGBA := img.(*image.NRGBA)
	for y := range h {
		row := o.pix[y*w*4 : (y+1)*w*4]
		if isNRGBA {
			src := nrgba.Pix[nrgba.PixOffset(bounds.Min.X, bounds.Min.Y+y):]
			for x := range w {
				row[x*4+0] = src[x*4+2]
				row[x*4+1] = src[x*4+1]
				row[x*4+2] = src[x*4+0]
				row[x*4+3] = src[x*4+3]
			}
		} else {
			for x := range w {
				c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				row[x*4+0] = c.B
				row[x*4+1] = c.G
				row[x*4+2] = c.R
				row[x*4+3] = c.A
			}
		}

		// kind: 0 transparent, 1 semi-transparent, 2 opaque
		kind := func(x int) byte {
			switch row[x*4+3] {
			case 0:
				return 0
			case 255:
				return 2
			}
			return 1
		}
		for x := 0; x < w; {
			k := kind(x)
			x0 := x
			for x < w && kind(x) == k {
				x++
			}
			if k != 0 {
				o.rows[y] = append(o.rows[y], overlaySpan{int32(x0), int32(x), k == 2})
			}
		}
	}
	return o
}

// blit alpha-composites the layer onto a packed BGRA buffer of stride pixels
// per row, top-left aligned.
func (o *overlayLayer) blit(buf []byte, stride int) {
	for y, spans := range o.rows {
		srcRow := o.pix[y*o.w*4 : (y+1)*o.w*4]
		dstRow := buf[y*stride*4:]
		for _, s := range spans {
			src := srcRow[s.x0*4 : s.x1*4]
			dst := dstRow[s.x0*4 : s.x1*4]
			if s.opaque {
				copy(dst, src)
				continue
			}
			for i := 0; i+3 < len(src); i += 4 {
				a := uint16(src[i+3])
				invA := 255 - a
				dst[i+0] = byte((a*uint16(src[i+0]) + invA*uint16(dst[i+0])) / 255)
				dst[i+1] = byte((a*uint16(src[i+1]) + invA*uint16(dst[i+1])) / 255)
				dst[i+2] = byte((a*uint16(src[i+2]) + invA*uint16(dst[i+2])) / 255)
				dst[i+3] = 255
			}
		}
	}
}
func (d *StreamRenderer) WriteAudio(data []byte) {
	if d.pipeline != nil {
		if err := d.pipeline.EncodeAudio(data); err != nil {
			fmt.Printf("Audio encode error: %v\n", err)
		}
	}
	if d.recordPipeline != nil {
		if err := d.recordPipeline.EncodeAudio(data); err != nil {
			fmt.Printf("Record audio encode error: %v\n", err)
		}
	}
}

func (d *StreamRenderer) GetContext() context.Context {
	return d.ctx
}

func (d *StreamRenderer) Shutdown() {
	fmt.Println("\n=== Shutting down stream ===")

	if d.sigChan != nil {
		signal.Stop(d.sigChan)
	}

	d.stopScreenCapture()

	if d.cancel != nil {
		d.cancel()
	}
	if d.pipeline != nil {
		fmt.Println("Closing stream pipeline...")
		d.pipeline.Close()
		d.pipeline = nil
	}
	if d.recordPipeline != nil {
		fmt.Println("Closing record pipeline...")
		d.recordPipeline.Close()
		d.recordPipeline = nil
	}
	fmt.Println("Shutdown complete")
}

func (d *StreamRenderer) SetCrt(enabled bool) {
	d.crtEnabled.Store(enabled)
	d.forceKeyframe.Store(true)
}

func (d *StreamRenderer) bufWidth() int {
	if d.nativeBuf {
		w, _ := d.srcDims(false)
		return w
	}
	return outputW
}

func (d *StreamRenderer) applyScanlinesRect(buf []byte, bufW, dstX, dstY, dstW, dstH, srcHeight int) {
	if dstW <= 0 || dstH <= 0 || srcHeight <= 0 {
		return
	}
	pixelH := float32(dstH) / float32(srcHeight)
	if pixelH < 1.5 {
		return
	}

	if d.crtFactors == nil || d.crtFactorsDstH != dstH || d.crtFactorsSrcH != srcHeight {
		const minBright = 0.45
		d.crtFactors = make([]uint16, dstH)
		for sy := range dstH {
			fracY := float32(sy)/pixelH - float32(int(float32(sy)/pixelH))
			bell := float32(math.Sin(float64(fracY) * math.Pi))
			f := minBright + (1.0-minBright)*bell
			d.crtFactors[sy] = uint16(f * 255)
		}
		d.crtFactorsDstH = dstH
		d.crtFactorsSrcH = srcHeight
	}

	factors := d.crtFactors
	for sy := range dstH {
		f := factors[sy]
		if f >= 255 {
			continue
		}
		y := dstY + sy
		rowOff := y * bufW * 4
		start := rowOff + dstX*4
		end := start + dstW*4
		for i := start; i < end; i += 4 {
			buf[i] = byte(uint16(buf[i]) * f / 255)
			buf[i+1] = byte(uint16(buf[i+1]) * f / 255)
			buf[i+2] = byte(uint16(buf[i+2]) * f / 255)
		}
	}
}

func (d *StreamRenderer) SetOverlay(enabled bool) {
	d.overlayEnabled.Store(enabled && d.overlayImg != nil)
	d.forceKeyframe.Store(true)
}

func (d *StreamRenderer) GetFPS() int {
	return d.config.FPS
}

func (d *StreamRenderer) GetRunMode() RunMode {
	return Loop
}
