package streams

import (
	"fmt"
	"net"
	"sync"
	"time"

	"drazil.de/go64u/config"
	"drazil.de/go64u/imaging"
	"drazil.de/go64u/util"
)

var framePool = sync.Pool{
	New: func() any {
		return make([]byte, imaging.SIZE/2)
	},
}

// The video stream sends 4 lines in every packet: 68 packets for a PAL frame
// (272 lines), 60 for an NTSC frame (240 lines).
const videoLinesPerPacket = 4

// frameLines returns the number of lines of the frame that ends with a packet
// starting at line lastLine, and whether all count packets of a PAL or NTSC
// frame have arrived. Checking the line number as well keeps a PAL frame that
// lost 8 packets from passing as an NTSC frame.
func frameLines(lastLine int, count int) (lines int, complete bool) {
	lines = int(lastLine&0x7fff) + videoLinesPerPacket
	_, known := imaging.StandardOfLines(lines)
	return lines, known && count*videoLinesPerPacket == lines
}

// DetectVideoStandard waits for the end of a frame on the running video
// stream of the device and tells from its line count whether the machine is
// PAL or NTSC. Call it after VideoStart and before the stream is read.
func DetectVideoStandard(device *config.Device) (imaging.VideoStandard, error) {
	socket := device.VideoUdpConnection
	if socket == nil {
		return imaging.PAL, fmt.Errorf("video stream not started")
	}
	socket.SetReadDeadline(time.Now().Add(2 * time.Second))
	defer socket.SetReadDeadline(time.Time{})

	buf := make([]byte, 780)
	for {
		n, _, err := socket.ReadFromUDP(buf)
		if err != nil {
			return imaging.PAL, err
		}
		if n < 12 {
			continue
		}
		line := util.GetWordFromArray(4, buf)
		if line&0x8000 == 0 {
			continue
		}
		lines := int(line&0x7fff) + videoLinesPerPacket
		if std, ok := imaging.StandardOfLines(lines); ok {
			return std, nil
		}
		return imaging.PAL, fmt.Errorf("unexpected frame height: %d lines", lines)
	}
}

type VideoReader struct {
	Device *config.Device
	Renderer
}

func (vr *VideoReader) Read() {
	socket := vr.Device.VideoUdpConnection

	dataBuffer := make([]byte, 780)
	count := 0
	offset := 0
	capture := false
	imageData := make([]byte, imaging.SIZE/2)

	frameChan := make(chan []byte, 8)

	go func() {
		defer close(frameChan)

		frameNum := 0

		for socket != nil {
			_, _, err := socket.ReadFromUDP(dataBuffer)

			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					fmt.Println("Read timeout occurred. Maybe video stream not started")
					return
				}
				fmt.Printf("UDP read error: %v\n", err)
				return
			}

			linenumber := util.GetWordFromArray(4, dataBuffer)

			if capture {
				if offset+len(dataBuffer[12:]) > len(imageData) {
					fmt.Printf("[UDP] Buffer overflow: offset=%d, adding=%d, capacity=%d\n",
						offset, len(dataBuffer[12:]), len(imageData))
					count = 0
					offset = 0
					capture = false
					continue
				}

				n := copy(imageData[offset:], dataBuffer[12:])
				offset += n
				count++
			}

			if linenumber&0x8000 == 0x8000 {
				if _, complete := frameLines(linenumber, count); capture && complete {
					frameCopy := framePool.Get().([]byte)
					copy(frameCopy[:offset], imageData[:offset])
					frameCopy = frameCopy[:offset]

					frameNum++

					select {
					case frameChan <- frameCopy:
					default:
					}
				}

				capture = true
				count = 0
				offset = 0
			}
		}

	}()

	runMode := vr.Renderer.GetRunMode()

	if runMode == OneShot {

		frame, ok := <-frameChan
		if !ok {

			return
		}
		if !vr.Renderer.Render(frame) {
			fmt.Println("OneShot: Render failed")
		} else {
			fmt.Println("OneShot: Render successful")
		}
		return
	}

	for {
		frame, ok := <-frameChan
		if !ok {
			fmt.Println("Frame channel closed, stopping")
			return
		}

	drainLoop:
		for {
			select {
			case newer, newerOk := <-frameChan:
				if !newerOk {
					break drainLoop
				}
				framePool.Put(frame[:cap(frame)])
				frame = newer
			default:
				break drainLoop
			}
		}

		rendered := vr.Renderer.Render(frame)
		framePool.Put(frame[:cap(frame)])
		if !rendered {
			fmt.Println("Render failed, stopping stream")
			return
		}
	}
}
