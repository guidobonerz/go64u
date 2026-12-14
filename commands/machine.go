package commands

import (
	"fmt"
	"log"
	"net/http"
	"strconv"

	"drazil.de/go64u/config"
	"drazil.de/go64u/network"
	"drazil.de/go64u/util"

	"github.com/spf13/cobra"
)

var peekLength uint16
var output string
var outputtype string

func ActiveDeviceCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "device [device_key]",
		Short:   "Sets the active device or show current device if key is empty",
		Long:    "Sets the active device or show current device if key is empty",
		GroupID: "machine",
		Args:    cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) == 1 {
				config.GetConfig().SelectedDevice = args[0]
			}
			deviceName := config.GetConfig().SelectedDevice
			device := config.GetConfig().Devices[deviceName]
			showDevice(deviceName, *device)
		},
	}
}

func ShowDevicesCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "devices",
		Short:   "show device configurations",
		Long:    "show device configurations",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			showDevices()
		},
	}
}

func showDevice(deviceName string, device config.Device) {
	fmt.Printf("Device Name: %s\n", deviceName)
	fmt.Printf("Description: %s\n", device.Description)
	fmt.Printf("IP Address : %s\n", device.IpAddress)
	fmt.Printf("Video Port : %d\n", device.VideoPort)
	fmt.Printf("Audio Port : %d\n", device.AudioPort)
	fmt.Printf("Debug Port : %d\n", device.DebugPort)
	fmt.Printf("Is Default : %v\n", device.IsDefault)
}

func showDevices() {
	for deviceName, device := range config.GetConfig().Devices {
		showDevice(deviceName, *device)
		fmt.Println("----------------------------")
	}
}

func ResetCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "reset",
		Short:   "Resets the U64",
		Long:    "This command sends a reset to the machine. The current configuration is not changed.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			Reset()
		},
	}
}

func Reset() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:reset"),
		Method: http.MethodPut,
	})
}

func RebootCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "reboot",
		Short:   "Reboots the U64",
		Long:    "This command restarts the machine.\nIt re-initializes the cartridge configuration and sends a reset to the machine.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			Reboot()
		},
	}
}

func Reboot() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:reboot"),
		Method: http.MethodPut,
	})
}

func PauseCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "pause",
		Short:   "Pauses the U64",
		Long:    "When issuing this command, the machine is paused by pulling the DMA line low at a safe moment.\nThis stops the CPU. Note that this does not stop any timers.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			Pause()
		},
	}
}
func Pause() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:pause"),
		Method: http.MethodPut,
	})
}

func ResumeCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "resume",
		Short:   "Resume the U64 after pause",
		Long:    "With this command, the machine is resumed from the paused state.\nThe DMA line is released and the CPU will continue where it left off.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {

		},
	}
}

func Resume() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:resume"),
		Method: http.MethodPut,
	})
}

func PowerOffCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "poweroff",
		Short:   "Shuts down the U64",
		Long:    "This U64-only command causes the machine to power off.\nNote that it is likely that you won't receive a valid response.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			PowerOff()
		},
	}
}

func PowerOff() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:poweroff"),
		Method: http.MethodPut,
	})
}

func ToggleMenuCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "togglemenu",
		Short:   "Toggles the on-screen menu",
		Long:    "This command does the same thing as pressing the Menu button on an 1541 Ultimate cartridge,\nnor briefly pressing the Multi Button on the Ultimate 64. The system will either enter or exit the Ultimate menu system depending on it's current state.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			ToggleMenu()
		},
	}
}

// ToggleMenu enters or leaves the Ultimate menu of the selected device.
func ToggleMenu() {
	network.SendHttpRequest(&network.HttpConfig{
		URL:    network.GetUrl("machine:menu_button"),
		Method: http.MethodPut,
	})
}

func WriteMemoryCommand() *cobra.Command {
	var cmd = &cobra.Command{
		Use:     "writemem [address] [value]",
		Short:   "Sets one byte in memory",
		Long:    "POKE writes a byte value (00-ff) in a memory address (0-ffff).",
		GroupID: "machine",
		Args:    cobra.ExactArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			if len(args[1]) > 2 {
				panic("only one byte allowed")
			}
			network.SendHttpRequest(&network.HttpConfig{
				URL:     network.GetUrl(fmt.Sprintf("machine:writemem?address=%s", util.GetWordAsString(args[0]))),
				Method:  http.MethodPut,
				Payload: []byte{byte(util.GetByte(args[1]))},
			})
		},
	}
	//cmd.Flags().Uint16VarP(&peekLength, "length", "l", 1, "set the length of data to peek, defaults to 1")
	return cmd
}

func ReadMemoryCommand() *cobra.Command {
	var cmd = &cobra.Command{
		Use:     "readmem [address] [length] --type [file, data,] --output",
		Short:   "Reads serveral bytes fro memory by a given length",
		Long:    "Reads serveral bytes fro memory by a given length",
		GroupID: "machine",
		Args:    cobra.ExactArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			//var response []byte = network.Execute(fmt.Sprintf("machine:readmem?address=%s&length=1", helper.GetWordAsString(args[0])), http.MethodGet, nil)
			b := ReadFromMemory(int(util.GetWord(args[0])), peekLength)

			log.Printf("peeked result:0x%02X", b)
		},
	}
	cmd.Flags().Uint16VarP(&peekLength, "length", "l", 1, "set the length of data to peek, defaults to 1")
	cmd.Flags().StringVarP(&output, "output", "o", "output.bin", "set the output file name")
	cmd.Flags().StringVarP(&outputtype, "type", "t", "file", "set the output type [file, bin]")
	return cmd
}

func DumpPageCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "page [number] [file]",
		Short:   "dump a page to file",
		Long:    "dump a page to file",
		GroupID: "machine",
		Args:    cobra.MaximumNArgs(2),
		Run: func(cmd *cobra.Command, args []string) {
			//var response []byte = network.Execute(fmt.Sprintf("machine:readmem?address=%s&length=1", helper.GetWordAsString(args[0])), http.MethodGet, nil)
			log.Println("Not yet implemented!!")
		},
	}
}

func MessageCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "message [message] [x] [y]",
		Short:   "Writes a message on screen",
		Long:    "Writes a message on screen at given position.",
		GroupID: "machine",
		Args:    cobra.ExactArgs(3),
		Run: func(cmd *cobra.Command, args []string) {
			y, _ := strconv.Atoi(args[2])
			x, _ := strconv.Atoi(args[1])
			location := 0x400 + y*40 + x
			message := []byte(args[0])
			buffer := make([]byte, len(message))
			for i, v := range message {
				buffer[i] = util.ASCIIToScreenCodeLowercase[v]
			}
			network.SendHttpRequest(&network.HttpConfig{
				URL:     network.GetUrl(fmt.Sprintf("machine:writemem?address=%04x", location)),
				Method:  http.MethodPut,
				Payload: buffer,
			})
		},
	}
}

func ReadFromMemory(address int, length uint16) byte {
	queryConfig := &network.HttpConfig{
		URL:    network.GetUrl(fmt.Sprintf("machine:readmem?address=%04x&length=%d", address, length)),
		Method: http.MethodGet,
	}
	return network.SendHttpRequest(queryConfig)[0]

}
