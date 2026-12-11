package streams

import (
	"context"
	"errors"
	"fmt"
	"image"
	"runtime"
	"sort"
	"sync"
	"time"

	"drazil.de/go64u/config"
	"github.com/asticode/go-astiav"
)

// cameraSource captures one USB webcam via FFmpeg's input devices (dshow on
// Windows, v4l2 on Linux), decodes it and keeps the latest frame scaled to the
// configured size as a packed BGRA buffer. Multiple cameras are managed by a
// name-keyed registry; each is activated/deactivated independently.
type cameraSource struct {
	name string
	cfg  config.Camera

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	running bool

	frameMu sync.RWMutex
	latest  []byte // packed BGRA, w*h*4
	w, h    int
	ready   bool
	lastCb  time.Time // capture-goroutine-only: throttles the frame callback
}

var (
	camerasMu sync.Mutex
	cameras   = map[string]*cameraSource{}

	// cameraFrameCb, if set, is invoked (throttled) whenever any camera produces
	// a new frame — used by the GUI to redraw live thumbnails. Set it once
	// before activating cameras.
	cameraFrameCb func()
)

// SetCameraFrameCallback registers a redraw callback for new camera frames.
func SetCameraFrameCallback(f func()) { cameraFrameCb = f }

// CameraNames returns the configured camera keys, sorted.
func CameraNames() []string {
	cfg := config.GetConfig().Cameras
	names := make([]string, 0, len(cfg))
	for k := range cfg {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func cameraFor(name string) *cameraSource {
	camerasMu.Lock()
	defer camerasMu.Unlock()
	cs := cameras[name]
	if cs == nil {
		cfg := config.GetConfig().Cameras[name]
		if cfg == nil {
			return nil
		}
		cs = &cameraSource{name: name, cfg: *cfg}
		cameras[name] = cs
	}
	return cs
}

// CameraActive reports whether the named camera is currently capturing.
func CameraActive(name string) bool {
	camerasMu.Lock()
	cs := cameras[name]
	camerasMu.Unlock()
	if cs == nil {
		return false
	}
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.running
}

// SetCameraActive starts or stops capture for the named camera.
func SetCameraActive(name string, on bool) {
	cs := cameraFor(name)
	if cs == nil {
		return
	}
	if on {
		cs.start()
	} else {
		cs.stop()
	}
}

func (c *cameraSource) start() {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	c.done = make(chan struct{})
	c.running = true
	c.mu.Unlock()
	go c.run(ctx)
}

func (c *cameraSource) stop() {
	c.mu.Lock()
	if !c.running {
		c.mu.Unlock()
		return
	}
	cancel := c.cancel
	done := c.done
	c.cancel = nil
	c.done = nil
	c.running = false
	c.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
	c.frameMu.Lock()
	c.ready = false
	c.latest = nil
	c.frameMu.Unlock()
}

func (c *cameraSource) store(bgra []byte, w, h int) {
	c.frameMu.Lock()
	if cap(c.latest) < len(bgra) {
		c.latest = make([]byte, len(bgra))
	}
	c.latest = c.latest[:len(bgra)]
	copy(c.latest, bgra)
	c.w, c.h = w, h
	c.ready = true
	c.frameMu.Unlock()

	// Nudge the GUI to redraw thumbnails, throttled to ~30 Hz.
	if cameraFrameCb != nil && time.Since(c.lastCb) >= 33*time.Millisecond {
		c.lastCb = time.Now()
		cameraFrameCb()
	}
}

// blitInto copies this camera's latest frame into a packed BGRA destination of
// dstStride pixels per row and dstH rows, with its top-left at (x,y). Rows and
// columns outside the destination are clipped. No-op if no frame is available.
func (c *cameraSource) blitInto(dst []byte, x, y, dstStride, dstH int) {
	c.frameMu.RLock()
	defer c.frameMu.RUnlock()
	if !c.ready || c.latest == nil {
		return
	}
	w, h := c.w, c.h
	for row := 0; row < h; row++ {
		dy := y + row
		if dy < 0 || dy >= dstH {
			continue
		}
		cols := w
		if x+cols > dstStride {
			cols = dstStride - x
		}
		if x < 0 || cols <= 0 {
			continue
		}
		srcOff := row * w * 4
		dstOff := (dy*dstStride + x) * 4
		copy(dst[dstOff:dstOff+cols*4], c.latest[srcOff:srcOff+cols*4])
	}
}

// blitActiveCameras composites every active camera into the BGRA destination at
// its configured rect.
func blitActiveCameras(dst []byte, dstStride, dstH int) {
	camerasMu.Lock()
	list := make([]*cameraSource, 0, len(cameras))
	for _, cs := range cameras {
		list = append(list, cs)
	}
	camerasMu.Unlock()
	for _, cs := range list {
		cs.blitInto(dst, cs.cfg.X, cs.cfg.Y, dstStride, dstH)
	}
}

// CameraImage copies the named camera's latest frame into dst as RGBA,
// reallocating dst when its size doesn't match. Returns (dst, true) on success,
// or (dst, false) when no frame is available.
func CameraImage(name string, dst *image.RGBA) (*image.RGBA, bool) {
	camerasMu.Lock()
	cs := cameras[name]
	camerasMu.Unlock()
	if cs == nil {
		return dst, false
	}
	cs.frameMu.RLock()
	defer cs.frameMu.RUnlock()
	if !cs.ready || cs.latest == nil {
		return dst, false
	}
	w, h := cs.w, cs.h
	if dst == nil || dst.Bounds().Dx() != w || dst.Bounds().Dy() != h {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	src := cs.latest
	dp := dst.Pix
	n := w * h * 4
	if n > len(src) {
		n = len(src)
	}
	if n > len(dp) {
		n = len(dp)
	}
	for i := 0; i+3 < n; i += 4 {
		dp[i] = src[i+2] // R <- B-G-R-A
		dp[i+1] = src[i+1]
		dp[i+2] = src[i]
		dp[i+3] = 255 // force opaque: swscale may leave BGRA alpha at 0
	}
	return dst, true
}

func cameraURL(formatName, name string) string {
	if formatName == "dshow" {
		return "video=" + name
	}
	return name // v4l2 expects a device path like /dev/video0
}

// CameraProbe holds the actual video parameters read directly from a camera
// device (not from its config).
type CameraProbe struct {
	DeviceID  string
	Width     int
	Height    int
	Framerate float64 // fps, 0 when the device doesn't report it
	PixelFmt  string
	Codec     string
}

// ProbeCamera opens the named camera device, reads the real stream parameters it
// reports and closes it again. It does not start continuous capture. Fails if the
// device can't be opened (e.g. busy because the camera is already active) or has
// no video stream.
func ProbeCamera(name string) (CameraProbe, error) {
	cfg := config.GetConfig().Cameras[name]
	if cfg == nil {
		return CameraProbe{}, fmt.Errorf("camera %q not configured", name)
	}
	type result struct {
		p   CameraProbe
		err error
	}
	ch := make(chan result, 1)
	// dshow/COM is thread-affine: open and probe must share one OS thread. Run on
	// a dedicated goroutine pinned to its thread; not unlocking lets the thread
	// (and its COM apartment) tear down cleanly when the goroutine exits.
	go func() {
		runtime.LockOSThread()
		p, err := probeCameraLocked(*cfg)
		ch <- result{p, err}
	}()
	r := <-ch
	return r.p, r.err
}

func probeCameraLocked(cam config.Camera) (CameraProbe, error) {
	astiav.RegisterAllDevices()

	formatName := "dshow"
	if runtime.GOOS == "linux" {
		formatName = "v4l2"
	}
	ifmt := astiav.FindInputFormat(formatName)
	if ifmt == nil {
		return CameraProbe{}, fmt.Errorf("input format %q not available", formatName)
	}
	url := cameraURL(formatName, cam.DeviceID)

	fctx := astiav.AllocFormatContext()
	if fctx == nil {
		return CameraProbe{}, errors.New("alloc format context failed")
	}
	defer fctx.Free()

	// Open with the same capture options the stream uses (video_size / framerate /
	// vcodec from config), so the reported parameters match the mode that actually
	// gets streamed rather than the device's bare default mode.
	opts := astiav.NewDictionary()
	defer opts.Free()
	opts.Set("rtbufsize", "100M", astiav.NewDictionaryFlags())
	if cam.CaptureWidth > 0 && cam.CaptureHeight > 0 {
		opts.Set("video_size", fmt.Sprintf("%dx%d", cam.CaptureWidth, cam.CaptureHeight), astiav.NewDictionaryFlags())
	}
	if cam.Framerate > 0 {
		opts.Set("framerate", fmt.Sprintf("%d", cam.Framerate), astiav.NewDictionaryFlags())
	}
	if cam.InputFormat != "" {
		opts.Set("vcodec", cam.InputFormat, astiav.NewDictionaryFlags())
	}
	if err := fctx.OpenInput(url, ifmt, opts); err != nil {
		return CameraProbe{}, fmt.Errorf("open %q: %w", url, err)
	}
	defer fctx.CloseInput()

	if err := fctx.FindStreamInfo(nil); err != nil {
		return CameraProbe{}, fmt.Errorf("find stream info: %w", err)
	}

	var vs *astiav.Stream
	for _, s := range fctx.Streams() {
		if s.CodecParameters().MediaType() == astiav.MediaTypeVideo {
			vs = s
			break
		}
	}
	if vs == nil {
		return CameraProbe{}, errors.New("no video stream found")
	}

	cp := vs.CodecParameters()
	p := CameraProbe{
		DeviceID: cam.DeviceID,
		Width:    cp.Width(),
		Height:   cp.Height(),
		PixelFmt: cp.PixelFormat().Name(),
		Codec:    cp.CodecID().Name(),
	}
	if fr := vs.AvgFrameRate(); fr.Den() != 0 {
		p.Framerate = fr.Float64()
	}
	return p, nil
}

func (c *cameraSource) run(ctx context.Context) {
	defer close(c.done)
	cam := c.cfg

	// DirectShow/COM is thread-affine: every call (open, find_stream_info, read)
	// must happen on the same OS thread with its COM apartment. Goroutines
	// migrate threads, which makes ReadFrame fail with EIO after a successful
	// open. Pin this goroutine to one OS thread for the whole capture. Not
	// unlocking means the thread terminates when the goroutine exits, which also
	// tears down its COM state cleanly.
	runtime.LockOSThread()

	astiav.RegisterAllDevices()

	formatName := "dshow"
	if runtime.GOOS == "linux" {
		formatName = "v4l2"
	}
	ifmt := astiav.FindInputFormat(formatName)
	if ifmt == nil {
		fmt.Printf("camera %q: input format %q not available\n", c.name, formatName)
		return
	}

	fctx := astiav.AllocFormatContext()
	if fctx == nil {
		return
	}
	defer fctx.Free()

	opts := astiav.NewDictionary()
	defer opts.Free()
	opts.Set("rtbufsize", "100M", astiav.NewDictionaryFlags())
	// Only pin a capture mode when configured. dshow rejects any size/rate the
	// camera doesn't natively support with an I/O error, so these must match a
	// mode reported by: ffmpeg -list_options true -f dshow -i video="<name>".
	if cam.CaptureWidth > 0 && cam.CaptureHeight > 0 {
		opts.Set("video_size", fmt.Sprintf("%dx%d", cam.CaptureWidth, cam.CaptureHeight), astiav.NewDictionaryFlags())
	}
	if cam.Framerate > 0 {
		opts.Set("framerate", fmt.Sprintf("%d", cam.Framerate), astiav.NewDictionaryFlags())
	}
	if cam.InputFormat != "" {
		opts.Set("vcodec", cam.InputFormat, astiav.NewDictionaryFlags())
	}

	url := cameraURL(formatName, cam.DeviceID)
	if err := fctx.OpenInput(url, ifmt, opts); err != nil {
		fmt.Printf("camera %q: open %q: %v\n", c.name, url, err)
		return
	}
	defer fctx.CloseInput()

	if err := fctx.FindStreamInfo(nil); err != nil {
		fmt.Printf("camera %q: find stream info: %v\n", c.name, err)
		return
	}

	var vstream *astiav.Stream
	for _, s := range fctx.Streams() {
		if s.CodecParameters().MediaType() == astiav.MediaTypeVideo {
			vstream = s
			break
		}
	}
	if vstream == nil {
		fmt.Printf("camera %q: no video stream found\n", c.name)
		return
	}

	dec := astiav.FindDecoder(vstream.CodecParameters().CodecID())
	if dec == nil {
		fmt.Printf("camera %q: no decoder for stream\n", c.name)
		return
	}
	decCtx := astiav.AllocCodecContext(dec)
	if decCtx == nil {
		return
	}
	defer decCtx.Free()
	if err := decCtx.FromCodecParameters(vstream.CodecParameters()); err != nil {
		fmt.Printf("camera %q: codec params: %v\n", c.name, err)
		return
	}
	if err := decCtx.Open(dec, nil); err != nil {
		fmt.Printf("camera %q: open decoder: %v\n", c.name, err)
		return
	}

	pkt := astiav.AllocPacket()
	defer pkt.Free()
	frame := astiav.AllocFrame()
	defer frame.Free()

	// The scaler and destination frame are built lazily from the first decoded
	// frame: many webcam decoders (e.g. MJPEG) only report the real pixel format
	// after the first frame.
	var sws *astiav.SoftwareScaleContext
	var dstFrame *astiav.Frame
	defer func() {
		if sws != nil {
			sws.Free()
		}
		if dstFrame != nil {
			dstFrame.Free()
		}
	}()

	fmt.Printf("camera %q: capturing %q -> %dx%d BGRA (input=%q capture=%dx%d@%d)\n",
		c.name, cam.DeviceID, cam.WIDTH, cam.HEIGHT,
		cam.InputFormat, cam.CaptureWidth, cam.CaptureHeight, cam.Framerate)

	frames := 0
	readErrs := 0
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		pkt.Unref()
		if err := fctx.ReadFrame(pkt); err != nil {
			if errors.Is(err, astiav.ErrEagain) {
				continue
			}
			// dshow can emit transient I/O errors while the device warms up;
			// retry briefly before giving up rather than killing the capture.
			readErrs++
			if readErrs <= 150 {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			fmt.Printf("camera %q: read frame: %v (gave up after %d retries)\n", c.name, err, readErrs)
			return
		}
		readErrs = 0
		if pkt.StreamIndex() != vstream.Index() {
			continue
		}
		if err := decCtx.SendPacket(pkt); err != nil {
			continue
		}
		for {
			if err := decCtx.ReceiveFrame(frame); err != nil {
				break // EAGAIN/EOF: need another packet
			}

			if sws == nil {
				// The camera is downscaled heavily (e.g. 1280x720 -> 280x160).
				// Bilinear only samples a 2x2 window and looks soft/aliased at
				// that ratio; SWS_AREA averages all covered source pixels, which
				// is the sharpest, alias-free choice for strong downscaling.
				s, serr := astiav.CreateSoftwareScaleContext(
					frame.Width(), frame.Height(), frame.PixelFormat(),
					cam.WIDTH, cam.HEIGHT, astiav.PixelFormatBgra,
					astiav.NewSoftwareScaleContextFlags(astiav.SoftwareScaleContextFlagArea),
				)
				if serr != nil {
					fmt.Printf("camera %q: sws context: %v\n", c.name, serr)
					return
				}
				sws = s
				dstFrame = astiav.AllocFrame()
				dstFrame.SetWidth(cam.WIDTH)
				dstFrame.SetHeight(cam.HEIGHT)
				dstFrame.SetPixelFormat(astiav.PixelFormatBgra)
				if err := dstFrame.AllocBuffer(1); err != nil {
					fmt.Printf("camera %q: alloc dst frame: %v\n", c.name, err)
					return
				}
				fmt.Printf("camera %q: first frame %dx%d fmt=%s\n",
					c.name, frame.Width(), frame.Height(), frame.PixelFormat())
			}

			if err := sws.ScaleFrame(frame, dstFrame); err != nil {
				fmt.Printf("camera %q: scale: %v\n", c.name, err)
				continue
			}
			b, err := dstFrame.Data().Bytes(1)
			if err != nil {
				continue
			}
			c.store(b, cam.WIDTH, cam.HEIGHT)
			if frames == 0 {
				fmt.Printf("camera %q: first frame stored\n", c.name)
			}
			frames++
		}
	}
}
