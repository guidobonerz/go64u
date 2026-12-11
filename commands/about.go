package commands

import (
	"fmt"
	"log"
	"net/http"
	"sort"

	"drazil.de/go64u/config"
	"drazil.de/go64u/network"
	"drazil.de/go64u/streams"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

type DeviceInfo struct {
	Product         string `yaml:"product"`
	FirmwareVersion string `yaml:"firmware_version"`
	FPGAVersion     string `yaml:"fpga_version"`
	CoreVersion     string `yaml:"core_version"`
	Hostname        string `yaml:"hostname"`
	UniqueID        string `yaml:"unique_id"`
}

type VersionInfo struct {
	Version string
	Errors  []string
}

var deviceInfo DeviceInfo
var versionInfo VersionInfo

func DeviceInfoCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "info",
		Short:   "Show Device Info",
		Long:    "Show Device Info",
		GroupID: "platform",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			version := network.SendHttpRequest(&network.HttpConfig{
				URL:         network.GetUrl("version"),
				Method:      http.MethodGet,
				SetClientId: true,
			})
			var err error
			err = yaml.Unmarshal(version, &versionInfo)
			if err != nil {
				log.Fatalf("Error parsing version: %v", err)
			}
			info := network.SendHttpRequest(&network.HttpConfig{
				URL:    network.GetUrl("info"),
				Method: http.MethodGet,
			})
			err = yaml.Unmarshal(info, &deviceInfo)
			if err != nil {
				log.Fatalf("Error parsing config file: %v", err)
			}
			fmt.Print("\n** Device Information **\n\n")
			fmt.Printf("Device Config Key: %s\n", config.GetConfig().SelectedDevice)
			fmt.Printf("Product          : %s\n", deviceInfo.Product)
			fmt.Printf("Firmware Version : %s\n", deviceInfo.FirmwareVersion)
			fmt.Printf("FPGA Version     : %s\n", deviceInfo.FPGAVersion)
			fmt.Printf("Core Version     : %s\n", deviceInfo.CoreVersion)
			fmt.Printf("REST API Version : %s\n", versionInfo.Version)
			fmt.Printf("Hostname         : %s\n", deviceInfo.Hostname)
			fmt.Printf("Unique ID        : %s\n", deviceInfo.UniqueID)
		},
	}
}
func CameraInfoCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "caminfo",
		Short:   "Show Camera Info",
		Long:    "Show Camera Info",
		GroupID: "external",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			cameras := config.GetConfig().Cameras
			fmt.Print("\n** Camera Information **\n\n")
			if len(cameras) == 0 {
				fmt.Println("No cameras configured.")
				return
			}

			names := make([]string, 0, len(cameras))
			for name := range cameras {
				names = append(names, name)
			}
			sort.Strings(names)

			for _, name := range names {
				cam := cameras[name]
				fmt.Printf("Camera           : %s\n", name)
				fmt.Printf("Device ID        : %s\n", cam.DeviceID)

				// Read the actual parameters straight from the device.
				probe, err := streams.ProbeCamera(name)
				if err != nil {
					fmt.Printf("Status           : unavailable (%v)\n\n", err)
					continue
				}
				fmt.Printf("Resolution       : %dx%d (%s)\n", probe.Width, probe.Height, aspectRatio(probe.Width, probe.Height))
				if probe.Framerate > 0 {
					fmt.Printf("Framerate        : %.2f fps\n", probe.Framerate)
				} else {
					fmt.Printf("Framerate        : unknown\n")
				}
				fmt.Printf("Codec            : %s\n", probe.Codec)
				fmt.Printf("Pixel Format     : %s\n", probe.PixelFmt)
				fmt.Printf("Overlay Position : %d,%d\n\n", cam.X, cam.Y)
			}
		},
	}
}

// aspectRatio returns a reduced "w:h" ratio string for the given dimensions.
func aspectRatio(w, h int) string {
	if w <= 0 || h <= 0 {
		return "n/a"
	}
	g := gcd(w, h)
	return fmt.Sprintf("%d:%d", w/g, h/g)
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
