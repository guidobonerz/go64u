package commands

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"drazil.de/go64u/config"
	"drazil.de/go64u/imaging"
	"drazil.de/go64u/streams"
	"drazil.de/go64u/util"

	"github.com/ebitengine/oto/v3"
	"github.com/spf13/cobra"
)

var lastStreamId = -1
var lastAudioDevice *config.Device

type Device struct {
	Name  string
	Index int
}

var stopChan chan struct{}
var otoCtx *oto.Context
var audioInitialized = false

func VideoStreamCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "video [command]",
		Short:   "Starts/Stops the video stream",
		Long:    "Starts/Stops the video stream",
		GroupID: "stream",
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			stream("video", args[0])
		},
	}
}

func AudioStreamCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "audio [command]",
		Short:   "Starts/Stops the audio stream",
		Long:    "Starts/Stops the audio stream",
		GroupID: "stream",
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			stream("audio", args[0])
		},
	}
}

func AudioStreamControllerCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "asc",
		Short:   "controller for audio streams",
		Long:    "controller for audio streams",
		GroupID: "stream",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			AudioController()
		},
	}
}

func StreamCommand() *cobra.Command {
	var cmd = &cobra.Command{
		Use:     "stream",
		Short:   "stream to your favourite streaming platform e.g twitch/youtube",
		Long:    "stream to your favourite streaming platform e.g twitch/youtube",
		GroupID: "stream",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			target, _ := cmd.Flags().GetString("target")
			record, _ := cmd.Flags().GetString("record")
			noOverlay, _ := cmd.Flags().GetString("no-overlay")
			StreamController(target, record, noOverlay)
		},
	}
	cmd.Flags().String("target", "", "streaming platform (e.g. twitch, youtube)")
	cmd.Flags().String("record", "", "record locally: audio, video, both, or split (video and audio in separate files)")
	cmd.Flags().String("no-overlay", "", "disable overlay for: stream, record, or both")
	return cmd
}

func DebugStreamCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "debug [command]",
		Short:   "Starts/Stops the debug stream",
		Long:    "Starts/Stops the debug stream, audio and video streams will be then stopped",
		GroupID: "stream",
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			stream("debug", args[0])
		},
	}
}

func ScreenshotCommand() *cobra.Command {
	var cmd = &cobra.Command{
		Use:     "screenshot",
		Short:   "Takes a screenshot of the current screen",
		Long:    "Takes a screenshot of the current screen",
		GroupID: "vic",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			scaleFactor, _ := cmd.Flags().GetInt("scale")
			deviceName := config.GetConfig().SelectedDevice
			device := config.GetConfig().Devices[deviceName]
			stream("video", "start")
			renderer := &streams.ImageRenderer{
				ScaleFactor: scaleFactor,
				ImageFormat: imaging.JPG,
				Quality:     90,
			}
			videoReader := &streams.VideoReader{
				Device:   device,
				Renderer: renderer,
			}
			videoReader.Read()
			stream("video", "stop")
			fmt.Printf("screenshot taken from device\n: %s", deviceName)
		},
	}
	cmd.Flags().Int("scale", 100, "scale factor in percent(%)")
	return cmd
}

func StreamController(streamPlatformName string, record string, noOverlay string) {
	if streamPlatformName == "" && record == "" {
		fmt.Println("Error: specify --target, --record, or both")
		return
	}

	device := config.GetConfig().Devices[config.GetConfig().SelectedDevice]

	stream("video", "start")
	stream("audio", "start")

	var url string
	if streamPlatformName != "" {
		url = config.GetConfig().StreamingTargets[strings.ToLower(streamPlatformName)]
	}

	var recordPath string
	if record != "" {
		recordPath = fmt.Sprintf("%sstream_%s.mp4",
			config.GetConfig().RecordingFolder,
			time.Now().Format("2006-01-02_15-04-05"))
	}

	standard, err := streams.DetectVideoStandard(device)
	if err != nil {
		fmt.Printf("Could not detect the video standard (%v), assuming PAL\n", err)
	} else {
		fmt.Printf("Video standard: %s (%dx%d, %d fps)\n", standard, imaging.WIDTH, standard.Lines(), standard.FPS())
	}

	renderer := &streams.StreamRenderer{
		ScaleFactor: 100,
		Fps:         standard.FPS(),
		Url:         url,
		LogLevel:    config.GetConfig().LogLevel,
		RecordPath:  recordPath,
		RecordMode:  record,
		NoOverlay:   noOverlay,
		Standard:    standard,
	}
	videoReader := &streams.VideoReader{
		Device:   device,
		Renderer: renderer,
	}

	if err := videoReader.Init(); err != nil {
		fmt.Printf("Init failed: %v\n", err)
		stream("video", "stop")
		stream("audio", "stop")
		return
	}

	audioReader := &streams.AudioReader{
		Device:       device,
		StopChan:     renderer.GetContext().Done(),
		WriteAudioFn: renderer.WriteAudio,
	}
	go audioReader.Read()

	videoReader.Read()

	stream("video", "stop")
	stream("audio", "stop")
}

func AudioController() {
	if !audioInitialized {
		op := &oto.NewContextOptions{
			SampleRate:   48000,
			ChannelCount: 2,
			Format:       oto.FormatSignedInt16LE,
		}

		var readyChan chan struct{}
		var err error
		otoCtx, readyChan, err = oto.NewContext(op)
		if err != nil {
			panic(err)
		}
		audioInitialized = true
		<-readyChan
	}
	devices := []Device{}

	i := 1
	fmt.Println("select stream number to play")
	for deviceName := range config.GetConfig().Devices {
		device := config.GetConfig().Devices[deviceName]
		fmt.Printf("[%d] - %s <%s:%d>\n", i, device.Description, device.IpAddress, device.AudioPort)
		devices = append(devices, Device{Name: deviceName, Index: i})
		i++
	}
	fmt.Println("[S] - stop playing")
	fmt.Println("[Q] - quit player")
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print(": ")
	for {
		if !scanner.Scan() {
			break
		}
		command := scanner.Text()
		if command == "s" {
			fmt.Print("\033[1A\033[0G\033[2K")
			fmt.Println("stopped playing")
			StopStreamChannel()
			if lastAudioDevice != nil {
				streams.AudioStop(lastAudioDevice)
				lastAudioDevice = nil
			}
			lastStreamId = -1
			fmt.Print(": ")
			continue
		}
		if command == "q" {
			fmt.Print("\033[1A\033[0G\033[2K")
			fmt.Println("exit audio player")
			StopStreamChannel()
			if lastAudioDevice != nil {
				streams.AudioStop(lastAudioDevice)
				lastAudioDevice = nil
			}
			lastStreamId = -1
			break
		}
		fmt.Print("\033[1A\033[0G\033[2K: ")
		if util.IsNumber(command) {
			i, _ := strconv.Atoi(command)
			if i > 0 && i <= len(devices) {
				device := config.GetConfig().Devices[devices[i-1].Name]
				if lastStreamId != i-1 || len(devices) == 1 {
					StopStreamChannel()
					if lastAudioDevice != nil {
						streams.AudioStop(lastAudioDevice)
					}
					lastStreamId = i - 1
					stopChan = make(chan struct{})
					streams.AudioStart(device)
					lastAudioDevice = device
					audioReader := streams.AudioReader{
						Device:       device,
						AudioContext: otoCtx,
						StopChan:     device.AudioChannel,
						Renderer:     nil,
					}
					go audioReader.Read()
				}
			}
		}
	}
}

func StopStreamChannel() {
	if stopChan != nil {
		close(stopChan)
		stopChan = nil
	}
}

func stream(name string, command string) {
	deviceName := config.GetConfig().SelectedDevice
	device := config.GetConfig().Devices[deviceName]
	switch command {
	case "start":
		{
			switch name {
			case "video":
				streams.VideoStart(device)
			case "audio":
				streams.AudioStart(device)
			case "debug":
				streams.DebugStart(device)
			}
		}
	case "stop":
		{
			switch name {
			case "video":
				streams.VideoStop(device)
			case "audio":
				streams.AudioStop(device)
			case "debug":
				streams.DebugStop(device)
			}
		}
	}
	//var url = fmt.Sprintf("streams/%s:%s?ip=%s:%d", name, command, getOutboundIP().String(), port)
	//network.Execute(url, http.MethodPut, nil)
}
