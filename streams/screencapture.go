package streams

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/asticode/go-astiav"
)

// startScreenCapture launches a goroutine that grabs the desktop (Source ==
// SourceScreen) or a window (Source == SourceWindow, named by WindowTitle) via
// FFmpeg's gdigrab, scales each frame to the 1280x720 output and pushes it into
// the encoder. It runs on its own clock (gdigrab paces ReadFrame), independent
// of the C64 frame feed.
func (d *StreamRenderer) startScreenCapture() error {
	ctx, cancel := context.WithCancel(d.ctx)
	d.screenCancel = cancel
	d.screenDone = make(chan struct{})
	go d.runScreenCapture(ctx)
	return nil
}

func (d *StreamRenderer) stopScreenCapture() {
	if d.screenCancel == nil {
		return
	}
	d.screenCancel()
	d.screenCancel = nil
	if d.screenDone != nil {
		<-d.screenDone
		d.screenDone = nil
	}
}

// screenGrabURL returns the gdigrab input filename for the configured source.
func (d *StreamRenderer) screenGrabURL() string {
	if d.Source == SourceWindow && d.WindowTitle != "" {
		return "title=" + d.WindowTitle
	}
	return "desktop"
}

func (d *StreamRenderer) runScreenCapture(ctx context.Context) {
	defer close(d.screenDone)

	// gdigrab uses GDI/DC handles; keep the capture on a single OS thread for the
	// whole session to avoid cross-thread handle issues.
	runtime.LockOSThread()

	astiav.RegisterAllDevices()

	if runtime.GOOS != "windows" {
		fmt.Printf("screen capture: only supported on Windows (gdigrab)\n")
		return
	}

	ifmt := astiav.FindInputFormat("gdigrab")
	if ifmt == nil {
		fmt.Printf("screen capture: gdigrab input format not available\n")
		return
	}

	fctx := astiav.AllocFormatContext()
	if fctx == nil {
		return
	}
	defer fctx.Free()

	fps := d.config.FPS
	if fps <= 0 {
		fps = 30
	}

	opts := astiav.NewDictionary()
	defer opts.Free()
	opts.Set("framerate", fmt.Sprintf("%d", fps), astiav.NewDictionaryFlags())
	opts.Set("draw_mouse", "1", astiav.NewDictionaryFlags())

	url := d.screenGrabURL()
	if err := fctx.OpenInput(url, ifmt, opts); err != nil {
		fmt.Printf("screen capture: open %q: %v\n", url, err)
		return
	}
	defer fctx.CloseInput()

	if err := fctx.FindStreamInfo(nil); err != nil {
		fmt.Printf("screen capture: find stream info: %v\n", err)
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
		fmt.Printf("screen capture: no video stream found\n")
		return
	}

	dec := astiav.FindDecoder(vstream.CodecParameters().CodecID())
	if dec == nil {
		fmt.Printf("screen capture: no decoder for stream\n")
		return
	}
	decCtx := astiav.AllocCodecContext(dec)
	if decCtx == nil {
		return
	}
	defer decCtx.Free()
	if err := decCtx.FromCodecParameters(vstream.CodecParameters()); err != nil {
		fmt.Printf("screen capture: codec params: %v\n", err)
		return
	}
	if err := decCtx.Open(dec, nil); err != nil {
		fmt.Printf("screen capture: open decoder: %v\n", err)
		return
	}

	pkt := astiav.AllocPacket()
	defer pkt.Free()
	frame := astiav.AllocFrame()
	defer frame.Free()

	// Scaler/destination frame are built lazily from the first decoded frame so
	// the source size (whole desktop or window) is known.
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

	fmt.Printf("screen capture: capturing %q -> %dx%d @%dfps\n", url, outputW, outputH, fps)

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
			readErrs++
			if readErrs <= 150 {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			fmt.Printf("screen capture: read frame: %v (gave up after %d retries)\n", err, readErrs)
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
				break
			}

			if sws == nil {
				s, serr := astiav.CreateSoftwareScaleContext(
					frame.Width(), frame.Height(), frame.PixelFormat(),
					outputW, outputH, astiav.PixelFormatBgra,
					// Strong downscale from desktop resolution: SWS_AREA is the
					// sharpest, alias-free choice (see camera capture).
					astiav.NewSoftwareScaleContextFlags(astiav.SoftwareScaleContextFlagArea),
				)
				if serr != nil {
					fmt.Printf("screen capture: sws context: %v\n", serr)
					return
				}
				sws = s
				dstFrame = astiav.AllocFrame()
				dstFrame.SetWidth(outputW)
				dstFrame.SetHeight(outputH)
				dstFrame.SetPixelFormat(astiav.PixelFormatBgra)
				if err := dstFrame.AllocBuffer(1); err != nil {
					fmt.Printf("screen capture: alloc dst frame: %v\n", err)
					return
				}
				fmt.Printf("screen capture: first frame %dx%d fmt=%s\n",
					frame.Width(), frame.Height(), frame.PixelFormat())
			}

			if err := sws.ScaleFrame(frame, dstFrame); err != nil {
				fmt.Printf("screen capture: scale: %v\n", err)
				continue
			}
			b, err := dstFrame.Data().Bytes(1)
			if err != nil {
				continue
			}

			// Reuse the renderer's frame buffer: copy the scaled desktop in, then
			// composite any active cameras on top, and hand it to the encoder.
			copy(d.bgraBuf, b)
			blitActiveCameras(d.bgraBuf, outputW, outputH)

			now := time.Now()
			if d.pipeline != nil {
				if err := d.pipeline.EncodeVideoFrame(d.bgraBuf, now); err != nil {
					fmt.Printf("screen capture: encode: %v\n", err)
				}
			}
		}
	}
}
