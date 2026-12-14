package streams

import (
	"testing"

	"drazil.de/go64u/imaging"
)

func TestFrameLines(t *testing.T) {
	cases := []struct {
		name     string
		lastLine int
		count    int
		lines    int
		complete bool
	}{
		{"PAL", 0x8000 | 268, 68, 272, true},
		{"NTSC", 0x8000 | 236, 60, 240, true},
		{"PAL, one packet lost", 0x8000 | 268, 67, 272, false},
		{"PAL, 8 packets lost is not NTSC", 0x8000 | 268, 60, 272, false},
		{"NTSC, packets lost", 0x8000 | 236, 52, 240, false},
		{"unknown height", 0x8000 | 196, 50, 200, false},
	}
	for _, c := range cases {
		lines, complete := frameLines(c.lastLine, c.count)
		if lines != c.lines || complete != c.complete {
			t.Errorf("%s: got %d lines, complete %v; want %d, %v", c.name, lines, complete, c.lines, c.complete)
		}
	}
}

func TestDecodeFollowsStandard(t *testing.T) {
	img := imaging.NewReusablePalettedImage()
	for _, std := range []imaging.VideoStandard{imaging.PAL, imaging.NTSC, imaging.PAL} {
		data := make([]byte, imaging.WIDTH*std.Lines()/2)
		data[len(data)-1] = 0x21
		if got := imaging.StandardOf(data); got != std {
			t.Fatalf("StandardOf: got %s, want %s", got, std)
		}
		p := img.Decode(data)
		if h := p.Bounds().Dy(); h != std.Lines() {
			t.Fatalf("%s: picture has %d lines, want %d", std, h, std.Lines())
		}
		if a, b := p.Pix[len(p.Pix)-2], p.Pix[len(p.Pix)-1]; a != 1 || b != 2 {
			t.Fatalf("%s: last pixels %d,%d, want 1,2", std, a, b)
		}
	}
}

// A frame of either standard must fit the native buffer of a stream that was
// set up for the other one.
func TestComposeNativeOtherStandard(t *testing.T) {
	for _, setup := range []imaging.VideoStandard{imaging.PAL, imaging.NTSC} {
		d := &StreamRenderer{Standard: setup, nativeBuf: true}
		w, h := d.srcDims(false)
		buf := make([]byte, w*h*4)
		d.zeroBuf = make([]byte, len(buf))
		img := imaging.NewReusablePalettedImage()
		for _, frame := range []imaging.VideoStandard{imaging.PAL, imaging.NTSC} {
			d.composeFrameInto(buf, img.Decode(make([]byte, imaging.WIDTH*frame.Lines()/2)), false)
		}
	}
}
