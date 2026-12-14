package config

import (
	"fmt"
	"log"
	"net"
	"os"

	"github.com/jlaffaye/ftp"
	"gopkg.in/yaml.v3"
)

var config Config

type Overlay struct {
	ImagePath string `yaml:"ImagePath"`
	X         int    `yaml:"X"`
	Y         int    `yaml:"Y"`
	WIDTH     int    `yaml:"WIDTH"`
	HEIGHT    int    `yaml:"HEIGHT"`
}
type Camera struct {
	X        int    `yaml:"X"`
	Y        int    `yaml:"Y"`
	WIDTH    int    `yaml:"WIDTH"`
	HEIGHT   int    `yaml:"HEIGHT"`
	DeviceID string `yaml:"DeviceID"`
	// Optional native capture parameters passed to the input device. Leave at
	// zero/empty to let the device pick its default. Set these to a combination
	// the camera actually supports if the default fails to deliver frames.
	CaptureWidth  int    `yaml:"CaptureWidth"`
	CaptureHeight int    `yaml:"CaptureHeight"`
	Framerate     int    `yaml:"Framerate"`
	InputFormat   string `yaml:"InputFormat"` // dshow vcodec, e.g. "mjpeg"
}

type Config struct {
	VirtualKeyboardActive bool               `yaml:"VirtualKeyboardActive"`
	Password              string             `yaml:"Password"`
	Devices               map[string]*Device `yaml:"Devices"`
	ScreenshotFolder      string             `yaml:"ScreenshotFolder"`
	DumpFolder            string             `yaml:"DumpFolder"`
	RecordingFolder       string             `yaml:"RecordingFolder"`
	// RecordSplit makes GUI recordings write video and audio to separate files.
	RecordSplit bool `yaml:"RecordSplit"`
	// DisableAutoScan stops the GUI from scanning the local network for
	// Ultimate devices at startup.
	DisableAutoScan bool `yaml:"DisableAutoScan"`
	DownloadFolder        string             `yaml:"DownloadFolder"`
	SelectedDevice        string             `yaml:"-"`
	StreamingTargets      map[string]string  `yaml:"StreamingTargets"`
	LogLevel              string             `yaml:"LogLevel"`
	ResourceUrl           string             `yaml:"ResourceUrl"`
	DatabaseClient        string             `yaml:"DatabaseClient"`
	Cameras               map[string]*Camera `yaml:"Cameras"`
	Overlay               Overlay            `yaml:"Overlay"`
}

type Device struct {
	Description        string          `yaml:"Description"`
	IsDefault          bool            `yaml:"IsDefault"`
	HiresMode          bool            `yaml:"HiresMode"`
	SoundAnalyzer      string          `yaml:"SoundAnalyzer"`
	CrtMode            string          `yaml:"CrtMode"` // off, lite, crt or tv (true = crt)
	IfOnlineAutostart  bool            `yaml:"IfOnlineAutostart"`
	IpAddress          string          `yaml:"IpAddress"`
	// UniqueId is the id the device reports (/v1/info). The network scan
	// notes it and uses it to recognise the device under a new IP address.
	UniqueId           string          `yaml:"UniqueId"`
	AudioPort          int             `yaml:"AudioPort"`
	VideoPort          int             `yaml:"VideoPort"`
	DebugPort          int             `yaml:"DebugPort"`
	FtpConnection      *ftp.ServerConn `yaml:"-"`
	AudioUdpConnection *net.UDPConn    `yaml:"-"`
	VideoUdpConnection *net.UDPConn    `yaml:"-"`
	AudioChannel       chan struct{}   `yaml:"-"`
}

func GetSelectedDevice() Device {
	return *config.Devices[config.SelectedDevice]
}

func ReadConfig() {
	configFileName := ".go64u.yaml"
	configPath = fmt.Sprintf(".\\%s", configFileName)
	data, err := os.ReadFile(configPath)
	if err != nil {
		//log.Println("No config file found in application folder.")
	}
	if data == nil {
		configFile := fmt.Sprintf("%s%s", os.Getenv("GO64U_CONFIG_PATH"), configFileName)
		if configFile != "" {
			configPath = configFile
			data, err = os.ReadFile(configFile)
			if err != nil {
				//log.Println("No config file found in application folder.")
			}
		} else {
			log.Fatal("Environment variable GO64U_CONFIG_PATH not set.")
		}
	}
	if data != nil {
		err = yaml.Unmarshal(data, &config)
		for k, c := range config.Devices {
			if c.IsDefault {
				config.SelectedDevice = k
				break
			}
		}
		if err != nil {
			log.Fatalf("Error parsing config file: %v", err)
		}
		// Devices without ports, or with ports another device already uses,
		// get their own port block so two streams never bind the same port.
		for _, name := range EnsureStreamPorts() {
			d := config.Devices[name]
			fmt.Printf("Device %s: stream ports set to %d/%d/%d (video/audio/debug)\n", name, d.VideoPort, d.AudioPort, d.DebugPort)
		}
	} else {
		log.Fatal("Unable to start application. Config not found.")
	}

}

func GetConfig() *Config {
	return &config
}
