package imaging

import (
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"strconv"
	"time"

	"drazil.de/go64u/config"
	"drazil.de/go64u/util"
	"github.com/fogleman/gg"
	"github.com/mattn/go-sixel"
	"github.com/nfnt/resize"
)

const WIDTH = 384
const HEIGHT = 272 // PAL; the largest picture the device sends
const HEIGHT_NTSC = 240
const SIZE = WIDTH * HEIGHT

// VideoStandard is the video system of the machine a frame comes from. The
// stream does not name it, but a frame has 272 lines on PAL and 240 on NTSC.
type VideoStandard int

const (
	PAL VideoStandard = iota
	NTSC
)

func (s VideoStandard) String() string {
	if s == NTSC {
		return "NTSC"
	}
	return "PAL"
}

// Lines is the number of picture lines of a frame.
func (s VideoStandard) Lines() int {
	if s == NTSC {
		return HEIGHT_NTSC
	}
	return HEIGHT
}

// FPS is the nominal frame rate (the device delivers 50.125 and 59.826).
func (s VideoStandard) FPS() int {
	if s == NTSC {
		return 60
	}
	return 50
}

// StandardOfLines returns the standard of a frame with the given number of
// lines; ok is false when it is neither a PAL nor an NTSC frame.
func StandardOfLines(lines int) (s VideoStandard, ok bool) {
	switch lines {
	case HEIGHT:
		return PAL, true
	case HEIGHT_NTSC:
		return NTSC, true
	}
	return PAL, false
}

// StandardOf returns the standard of a raw frame (4 bits per pixel) as it
// comes from the video stream.
func StandardOf(data []byte) VideoStandard {
	if len(data) == WIDTH*HEIGHT_NTSC/2 {
		return NTSC
	}
	return PAL
}

type ImageFormat int

const (
	PNG ImageFormat = iota
	JPG
	SIXEL
)

var ScaleFactor = 100

func WriteImage(data []byte, scaleFactor int, format ImageFormat) bool {
	image := GetImageFromBytes(data, scaleFactor)
	millisStr := strconv.FormatInt(time.Now().UnixMilli(), 10)
	switch format {
	case PNG:
		{
			file, err := os.Create(fmt.Sprintf("%sultimate_screenshot_%s.png", config.GetConfig().ScreenshotFolder, millisStr))
			if err != nil {
				panic(err)
			}
			defer file.Close()

			png.Encode(file, image)
			fmt.Printf("Screenshot successfully written to %s%s%s\n", util.Green, config.GetConfig().ScreenshotFolder, util.Reset)
		}
	case JPG:
		{
			file, err := os.Create(fmt.Sprintf("%sultimate_screenshot_%s.jpg", config.GetConfig().ScreenshotFolder, millisStr))
			if err != nil {
				panic(err)
			}
			defer file.Close()
			options := &jpeg.Options{
				Quality: 90,
			}
			jpeg.Encode(file, image, options)
			fmt.Printf("Screenshot successfully written to %s%s%s\n", util.Green, config.GetConfig().ScreenshotFolder, util.Reset)
		}
	case SIXEL:
		{
			dc := gg.NewContextForImage(image)
			sixel.NewEncoder(os.Stdout).Encode(dc.Image())
		}
	}

	return true
}

func GetImageFromBytes(data []byte, scaleFactor int) image.Image {
	img := image.NewPaletted(image.Rect(0, 0, WIDTH, StandardOf(data).Lines()), util.GetPalette())
	decodeInto(img, data)

	if scaleFactor != 100 {
		scaledWidth := float32(WIDTH) / float32(100) * float32(scaleFactor)
		return resize.Resize(uint(scaledWidth), 0, img, resize.Bicubic)
	}
	return img
}

type ReusablePalettedImage struct {
	img  *image.Paletted
	ntsc *image.Paletted // the first 240 lines of img
}

func NewReusablePalettedImage() *ReusablePalettedImage {
	return &ReusablePalettedImage{
		img: image.NewPaletted(image.Rect(0, 0, WIDTH, HEIGHT), util.GetPalette()),
	}
}

// Decode returns the picture of a raw frame. Its height follows the frame:
// 272 lines on PAL, 240 on NTSC. The image is reused by the next call.
func (r *ReusablePalettedImage) Decode(data []byte) *image.Paletted {
	img := r.img
	if StandardOf(data) == NTSC {
		if r.ntsc == nil {
			r.ntsc = &image.Paletted{
				Pix:     r.img.Pix[:WIDTH*HEIGHT_NTSC],
				Stride:  r.img.Stride,
				Rect:    image.Rect(0, 0, WIDTH, HEIGHT_NTSC),
				Palette: r.img.Palette,
			}
		}
		img = r.ntsc
	}
	decodeInto(img, data)
	return img
}

func decodeInto(img *image.Paletted, data []byte) {
	pix := img.Pix
	n := min(len(data), len(pix)/2)
	for i, b := range data[:n] {
		pix[2*i] = b & 0x0F
		pix[2*i+1] = b >> 4
	}
}
