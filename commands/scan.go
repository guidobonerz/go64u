package commands

import (
	"fmt"
	"strings"

	"drazil.de/go64u/config"
	"drazil.de/go64u/network"
	"drazil.de/go64u/util"

	"github.com/spf13/cobra"
)

func ScanCommand() *cobra.Command {
	return &cobra.Command{
		Use:     "scan",
		Short:   "Scan the local network for Ultimate devices",
		Long:    "Scans the local network for Ultimate devices and adds the ones not yet configured to the device list, each with its own stream port range. Devices are recognised by their unique id, so one that got a new IP address is updated instead of added again",
		GroupID: "platform",
		Args:    cobra.ExactArgs(0),
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println("Scanning the local network for Ultimate devices...")
			results := ScanAndRegister()
			if len(results) == 0 {
				fmt.Println("No Ultimate device found.")
				return
			}
			for _, r := range results {
				label := strings.TrimSpace(r.Product + " " + r.Hostname)
				switch r.Status {
				case config.DeviceNew:
					d := config.GetConfig().Devices[r.Name]
					fmt.Printf("%s[NEW]%s   %-15s %s -> %s (ports %d/%d/%d)\n", util.Green, util.Reset,
						r.IP, label, r.Name, d.VideoPort, d.AudioPort, d.DebugPort)
				case config.DeviceMoved:
					fmt.Printf("%s[MOVED]%s %-15s %s -> %s (address updated)\n", util.Green, util.Reset, r.IP, label, r.Name)
				default:
					fmt.Printf("[KNOWN] %-15s %s -> %s\n", r.IP, label, r.Name)
				}
			}
		},
	}
}

// ScanResult is a device found by ScanAndRegister with its config key and
// what was done with it (config.DeviceKnown, DeviceMoved or DeviceNew).
type ScanResult struct {
	network.FoundDevice
	Name   string
	Status string
}

// ScanAndRegister scans the local network for Ultimate devices and brings the
// device list and the config file up to date: unknown devices are added, and
// a device known by its unique id that has a new address gets it updated.
func ScanAndRegister() []ScanResult {
	found := network.ScanLocalNetwork()
	discovered := make([]config.Discovered, len(found))
	for i, f := range found {
		name := f.Hostname
		if name == "" {
			name = "U64_" + strings.ReplaceAll(f.IP, ".", "_")
		}
		description := f.Hostname
		if description == "" {
			description = strings.TrimSpace(f.Product + " " + f.IP)
		}
		discovered[i] = config.Discovered{IP: f.IP, UniqueID: f.UniqueID, Name: name, Description: description}
	}

	results := make([]ScanResult, len(found))
	for i, reg := range config.RegisterDiscovered(discovered) {
		if reg.Err != nil {
			fmt.Printf("Device %s (%s) is not saved: %v\n", reg.Name, found[i].IP, reg.Err)
		}
		results[i] = ScanResult{FoundDevice: found[i], Name: reg.Name, Status: reg.Status}
	}
	return results
}
