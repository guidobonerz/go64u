package streams

import (
	"encoding/binary"
	"time"
)

// audioSync keeps the audio of a recording or cast in step with the clock
// the video is stamped with.
//
// The Ultimate 64 does not deliver exactly 48000 samples per second (about
// 47983 on PAL, 47940 on NTSC), and UDP packets get lost. Counting samples as
// 1/48000 s each therefore lets the audio run ahead of the picture: about
// 21 ms per minute on PAL, plus 4 ms for every lost packet.
//
// audioSync resamples the incoming packets by a ratio that follows the
// difference between the audio produced so far and the time that has really
// passed, so the two stay together over hours. The ratio moves by at most
// 1 % (normally 0.04 %), which is inaudible; a gap too large for that (a
// stall, more than 1 % of the packets lost) is filled with silence, a
// surplus dropped, so the audio is never more than 200 ms off.
//
// Input and output are 16-bit little-endian stereo PCM, 4 bytes per frame.
type audioSync struct {
	started bool
	start   time.Time // arrival of the first packet
	in      int64     // frames received
	out     int64     // frames produced (resampled and silence)
	err     float64   // smoothed out - wall clock, in frames

	// Resampler: Catmull-Rom interpolation between hist[1] and hist[2].
	hist   [4][2]float32
	primed int
	pos    float64

	buf []byte
}

const (
	audioOutRate = 48000
	// What the device nominally delivers (PAL); the measured rate takes
	// over as packets arrive.
	audioNominalRate = 47983.0
	audioPriorSecs   = 60.0             // weight of the nominal rate, in seconds of audio
	audioSyncSecs    = 20.0             // time constant with which an error is removed
	audioMaxAdjust   = 0.01             // largest change of speed: 1 %, a sixth of a semitone
	audioResync      = audioOutRate / 5 // 200 ms: error beyond which silence is inserted / packets are dropped
)

// feed takes one packet that arrived at time t and returns the audio to
// encode for it. The result is only valid until the next call.
func (s *audioSync) feed(pcm []byte, t time.Time) []byte {
	if !s.started {
		s.started, s.start = true, t
	}
	elapsed := t.Sub(s.start).Seconds()
	s.buf = s.buf[:0]

	// Where the audio is relative to the clock, before this packet.
	e := float64(s.out) - elapsed*audioOutRate
	switch {
	case e < -audioResync:
		// Far behind: catch up with silence instead of stretching.
		n := int(-e)
		s.buf = append(s.buf, make([]byte, n*4)...)
		s.out += int64(n)
		e, s.err = 0, 0
	case e > audioResync:
		// Far ahead (packets arriving in a burst after a stall): skip.
		return s.buf
	}
	s.err += (e - s.err) * 0.02

	// Input frames per output frame: the measured rate of the device,
	// corrected so that the remaining error decays.
	rate := (audioNominalRate*audioPriorSecs + float64(s.in)) / (audioPriorSecs + elapsed)
	step := rate / audioOutRate * (1 + s.err/audioOutRate/audioSyncSecs)
	step = min(max(step, 1-audioMaxAdjust), 1+audioMaxAdjust)

	for i := 0; i+3 < len(pcm); i += 4 {
		s.hist[0], s.hist[1], s.hist[2] = s.hist[1], s.hist[2], s.hist[3]
		s.hist[3] = [2]float32{
			float32(int16(binary.LittleEndian.Uint16(pcm[i:]))),
			float32(int16(binary.LittleEndian.Uint16(pcm[i+2:]))),
		}
		s.in++
		if s.primed < 3 {
			s.primed++
			continue
		}
		for ; s.pos < 1; s.pos += step {
			x := float32(s.pos)
			var frame [4]byte
			for ch := range 2 {
				p0, p1, p2, p3 := s.hist[0][ch], s.hist[1][ch], s.hist[2][ch], s.hist[3][ch]
				v := p1 + 0.5*x*(p2-p0+x*(2*p0-5*p1+4*p2-p3+x*(3*(p1-p2)+p3-p0)))
				binary.LittleEndian.PutUint16(frame[ch*2:], uint16(int16(min(max(v, -32768), 32767))))
			}
			s.buf = append(s.buf, frame[:]...)
			s.out++
		}
		s.pos--
	}
	return s.buf
}

// videoPts turns the capture time of a frame into its timestamp in ticks of
// 1/fps. The C64 delivers slightly more than fps frames per second (PAL:
// 50.125), so now and then two frames fall into the same tick. A timestamp
// must increase, but always pushing the later frame one tick on would let
// the video run away from the clock for good (2.5 ms per second on PAL).
// The video may therefore be at most one tick ahead; a frame beyond that is
// dropped (ok is false): one frame about every 8 seconds on PAL.
func videoPts(elapsed time.Duration, fps int, last int64) (pts int64, ok bool) {
	pts = elapsed.Nanoseconds() * int64(fps) / 1_000_000_000
	if pts <= last {
		if last-pts >= 1 {
			return last, false
		}
		pts = last + 1
	}
	return pts, true
}
