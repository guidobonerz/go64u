package streams

import (
	"encoding/binary"
	"math"
	"math/rand"
	"testing"
	"time"
)

// simulate feeds audioSync with packets of 192 frames from a device running
// at rate Hz for the given time and returns how far the produced audio is
// from the clock at the end, in milliseconds (positive: audio ahead), and
// the largest distance seen after the first minute.
func simulate(rate float64, d time.Duration, loss float64, jitter time.Duration) (end, worst float64) {
	rng := rand.New(rand.NewSource(1))
	var s audioSync
	start := time.Unix(0, 0)
	pcm := make([]byte, 192*4)
	period := time.Duration(192 / rate * float64(time.Second))
	for i := 0; ; i++ {
		t := time.Duration(i) * period
		if t > d {
			break
		}
		if rng.Float64() < loss {
			continue
		}
		arrival := start.Add(t + time.Duration(rng.Float64()*float64(jitter)))
		s.feed(pcm, arrival)
		end = (float64(s.out) - arrival.Sub(start).Seconds()*audioOutRate) / audioOutRate * 1000
		if t > time.Minute {
			worst = max(worst, math.Abs(end))
		}
	}
	return end, worst
}

func TestAudioSyncFollowsTheClock(t *testing.T) {
	for _, c := range []struct {
		name   string
		rate   float64
		hours  int
		loss   float64
		jitter time.Duration
		limit  float64 // ms
	}{
		{"PAL", 47982.887, 5, 0, 2 * time.Millisecond, 25},
		{"NTSC", 47940.34, 5, 0, 2 * time.Millisecond, 25},
		{"exactly 48000", 48000, 1, 0, 2 * time.Millisecond, 25},
		// Random loss moves the audio about; the slow correction follows.
		{"PAL, 0.5% packets lost", 47982.887, 1, 0.005, 2 * time.Millisecond, 100},
		{"PAL, heavy jitter", 47982.887, 1, 0, 15 * time.Millisecond, 25},
		// More loss than the speed may make up for: bounded by the resync.
		{"PAL, 3% packets lost", 47982.887, 1, 0.03, 2 * time.Millisecond, 210},
	} {
		end, worst := simulate(c.rate, time.Duration(c.hours)*time.Hour, c.loss, c.jitter)
		t.Logf("%-24s after %d h: %+.1f ms, worst %.1f ms", c.name, c.hours, end, worst)
		if worst > c.limit {
			t.Errorf("%s: audio is up to %.1f ms from the clock, limit %.0f", c.name, worst, c.limit)
		}
	}
}

// Without the correction the same PAL stream is seconds off after 5 hours.
func TestUncorrectedDriftIsLarge(t *testing.T) {
	drift := (1 - 47982.887/48000) * 5 * 3600
	if drift < 6 {
		t.Fatalf("expected more than 6 s, got %.2f s", drift)
	}
}

func TestAudioSyncFillsAGapWithSilence(t *testing.T) {
	var s audioSync
	start := time.Unix(0, 0)
	pcm := make([]byte, 192*4)
	at := func(d time.Duration) int { return len(s.feed(pcm, start.Add(d))) / 4 }
	for i := range 250 { // one second of audio
		at(time.Duration(i) * 4 * time.Millisecond)
	}
	// Two seconds without packets: the next one brings the missing time along.
	got := at(3 * time.Second)
	if got < 2*audioOutRate-2000 || got > 2*audioOutRate+2000 {
		t.Errorf("got %d frames after a 2 s gap, want about %d", got, 2*audioOutRate)
	}
}

// A sine keeps its shape: resampling by a fraction of a percent must not add
// audible distortion.
func TestAudioSyncKeepsTheSignal(t *testing.T) {
	var s audioSync
	start := time.Unix(0, 0)
	const freq, rate = 1000.0, 47982.887
	var out []int16
	n := 0
	for i := range 2500 { // ten seconds
		pcm := make([]byte, 192*4)
		for j := range 192 {
			v := uint16(int16(20000 * math.Sin(2*math.Pi*freq*float64(n)/rate)))
			binary.LittleEndian.PutUint16(pcm[j*4:], v)
			binary.LittleEndian.PutUint16(pcm[j*4+2:], v)
			n++
		}
		res := s.feed(pcm, start.Add(time.Duration(float64(i)*192/rate*float64(time.Second))))
		for k := 0; k+3 < len(res); k += 4 {
			out = append(out, int16(binary.LittleEndian.Uint16(res[k:])))
		}
	}
	// No step between neighbouring samples may be larger than a 1 kHz sine
	// of this amplitude allows (plus a margin): that would be a click.
	limit := 20000 * 2 * math.Pi * freq / audioOutRate * 1.2
	for i := 1; i < len(out); i++ {
		if d := math.Abs(float64(out[i]) - float64(out[i-1])); d > limit {
			t.Fatalf("click at sample %d: step %.0f, limit %.0f", i, d, limit)
		}
	}
}

func TestVideoPts(t *testing.T) {
	// PAL: 50.125 frames per second into ticks of 1/50 s, for an hour.
	const fps = 50
	period := 19950125 * time.Nanosecond // 1 / 50.125 s
	var last int64
	dropped, frames := 0, 0
	for e := time.Duration(0); e < time.Hour; e += period {
		frames++
		pts, ok := videoPts(e, fps, last)
		if !ok {
			dropped++
			continue
		}
		if pts <= last && frames > 1 {
			t.Fatalf("timestamp %d does not increase (last %d)", pts, last)
		}
		last = pts
		if lead := float64(pts)/fps - e.Seconds(); lead > 0.041 || lead < -0.021 {
			t.Fatalf("video is %.0f ms from the clock at %v", lead*1000, e)
		}
	}
	// 0.125 surplus frames per second.
	if want := 3600 / 8; dropped < want-5 || dropped > want+5 {
		t.Errorf("dropped %d of %d frames, want about %d", dropped, frames, want)
	}
}
