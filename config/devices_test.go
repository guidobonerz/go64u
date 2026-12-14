package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestAssignStreamPorts(t *testing.T) {
	devices := map[string]*Device{
		"A": {VideoPort: 21000, AudioPort: 21001, DebugPort: 21002},
		"B": {VideoPort: 11000, AudioPort: 11001, DebugPort: 11002},
		"C": {},                                                     // no ports at all
		"D": {VideoPort: 21000, AudioPort: 21001, DebugPort: 21002}, // same as A
		"E": {VideoPort: 40000, AudioPort: 40001},                   // debug port missing
	}
	changed := assignStreamPorts(devices)
	if got := strings.Join(changed, ","); got != "C,D,E" {
		t.Fatalf("changed = %s, want C,D,E", got)
	}
	if d := devices["A"]; d.VideoPort != 21000 || d.AudioPort != 21001 || d.DebugPort != 21002 {
		t.Errorf("A was changed: %+v", d)
	}
	if d := devices["E"]; d.VideoPort != 40000 || d.AudioPort != 40001 || d.DebugPort == 0 {
		t.Errorf("E: set ports not kept or debug port not filled: %+v", d)
	}
	seen := map[int]string{}
	for name, d := range devices {
		for _, p := range []int{d.VideoPort, d.AudioPort, d.DebugPort} {
			if p <= 0 {
				t.Errorf("%s has an unset port", name)
			}
			if other, dup := seen[p]; dup {
				t.Errorf("port %d used by %s and %s", p, other, name)
			}
			seen[p] = name
		}
	}
	if len(assignStreamPorts(devices)) != 0 {
		t.Error("second run changed ports again")
	}
}

const sampleConfig = `LogLevel: error
Devices:
  U64I:
    Description: "U64EI - SX Style" # first
    IsDefault: true
    IpAddress: 10.0.0.1
    VideoPort: 21000
    AudioPort: 21001
    DebugPort: 21002

# targets
StreamingTargets:
  twitch: rtmp://live.twitch.tv/app/key
RecordingFolder: c:\\Users\\me\\Videos\\
`

func TestAppendDeviceToFile(t *testing.T) {
	newDev := &Device{Description: `My "U64"`, IpAddress: "10.0.0.7", VideoPort: 11000, AudioPort: 11001, DebugPort: 11002}

	cases := map[string]string{
		"block":         sampleConfig,
		"crlf":          strings.ReplaceAll(sampleConfig, "\n", "\r\n"),
		"devices last":  "LogLevel: error\nDevices:\n    A:\n        IpAddress: 10.0.0.1",
		"empty section": "Devices:\nLogLevel: error\n",
		"no section":    "LogLevel: error\n",
		"flow style":    "Devices: {A: {IpAddress: 10.0.0.1}}\nLogLevel: error\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".go64u.yaml")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			var before Config
			if err := yaml.Unmarshal([]byte(content), &before); err != nil {
				t.Fatal(err)
			}
			if err := appendDeviceToFile(path, "NEW", newDev); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			var after Config
			if err := yaml.Unmarshal(data, &after); err != nil {
				t.Fatalf("result does not parse: %v\n%s", err, data)
			}
			if !deviceAdded(data, "NEW", newDev, len(before.Devices)) {
				t.Fatalf("device not added:\n%s", data)
			}
			if after.LogLevel != "error" {
				t.Errorf("LogLevel lost:\n%s", data)
			}
			for k, v := range before.Devices {
				if got := after.Devices[k]; got == nil || got.IpAddress != v.IpAddress {
					t.Errorf("device %s changed:\n%s", k, data)
				}
			}
			if bak, _ := os.ReadFile(path + ".bak"); string(bak) != content {
				t.Error("backup does not hold the previous content")
			}
		})
	}

	// The text insert must leave every existing line untouched.
	out, ok := insertDeviceText([]byte(sampleConfig), "NEW", newDev)
	if !ok {
		t.Fatal("text insert refused the sample config")
	}
	rest := string(out)
	for _, l := range strings.Split(sampleConfig, "\n") {
		i := strings.Index(rest, l)
		if i < 0 {
			t.Fatalf("line %q lost or reordered:\n%s", l, out)
		}
		rest = rest[i+len(l):]
	}
}

func TestUpdateDeviceInFile(t *testing.T) {
	fields := []deviceField{{"IpAddress", "10.0.0.99"}, {"UniqueId", "1E5"}}
	cases := map[string]string{
		"block":          sampleConfig,
		"crlf":           strings.ReplaceAll(sampleConfig, "\n", "\r\n"),
		"inline comment": "Devices:\n  A:\n    IpAddress: 10.0.0.2\n  U64I:\n    IpAddress: 10.0.0.1 # dhcp\n    UniqueId: old\n  Z:\n    IpAddress: 10.0.0.3\n",
		"last in file":   "LogLevel: error\nDevices:\n    U64I:\n        IpAddress: \"10.0.0.1\"",
		"flow style":     "Devices: {U64I: {IpAddress: 10.0.0.1}}\nLogLevel: error\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".go64u.yaml")
			os.WriteFile(path, []byte(content), 0o600)
			var before Config
			yaml.Unmarshal([]byte(content), &before)

			if err := updateDeviceInFile(path, "U64I", fields); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			var after Config
			if err := yaml.Unmarshal(data, &after); err != nil {
				t.Fatalf("result does not parse: %v\n%s", err, data)
			}
			if d := after.Devices["U64I"]; d.IpAddress != "10.0.0.99" || d.UniqueId != "1E5" {
				t.Errorf("fields not set: %+v\n%s", d, data)
			}
			if len(after.Devices) != len(before.Devices) {
				t.Errorf("device count changed:\n%s", data)
			}
			if name == "inline comment" && !strings.Contains(string(data), "IpAddress: 10.0.0.99 # dhcp") {
				t.Errorf("inline comment lost:\n%s", data)
			}
		})
	}
	path := filepath.Join(t.TempDir(), ".go64u.yaml")
	os.WriteFile(path, []byte(sampleConfig), 0o600)
	if err := updateDeviceInFile(path, "NOPE", fields); err == nil {
		t.Error("update of an unknown device did not fail")
	}
}

func TestRegisterDiscovered(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".go64u.yaml")
	os.WriteFile(path, []byte(`Devices:
  A:
    IpAddress: 10.0.0.1
    UniqueId: "AAA"
    VideoPort: 11000
    AudioPort: 11001
    DebugPort: 11002
  B:
    IpAddress: 10.0.0.2
    VideoPort: 21000
    AudioPort: 21001
    DebugPort: 21002
  C:
    IpAddress: 10.0.0.3
    UniqueId: "CCC"
    VideoPort: 31000
    AudioPort: 31001
    DebugPort: 31002
`), 0o600)
	oldConfig, oldPath := config, configPath
	defer func() { config, configPath = oldConfig, oldPath }()
	config, configPath = Config{}, path
	data, _ := os.ReadFile(path)
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}

	res := RegisterDiscovered([]Discovered{
		{IP: "10.0.0.1", UniqueID: "XXX", Name: "newcomer", Description: "took the address A had"},
		{IP: "10.0.0.9", UniqueID: "aaa"},                      // A under a new address
		{IP: "10.0.0.2", UniqueID: "BBB"},                      // B, id not noted yet
		{IP: "10.0.0.3", UniqueID: "CCC"},                      // C unchanged
		{IP: "10.0.0.4", Name: "old fw", Description: "no id"}, // new, firmware without id
	})
	want := []Registration{
		{Name: "newcomer", Status: DeviceNew},
		{Name: "A", Status: DeviceMoved},
		{Name: "B", Status: DeviceKnown},
		{Name: "C", Status: DeviceKnown},
		{Name: "old_fw", Status: DeviceNew},
	}
	for i := range want {
		if res[i] != want[i] {
			t.Errorf("result %d = %+v, want %+v", i, res[i], want[i])
		}
	}

	// Memory and file must agree.
	var file Config
	data, _ = os.ReadFile(path)
	if err := yaml.Unmarshal(data, &file); err != nil {
		t.Fatalf("file does not parse: %v\n%s", err, data)
	}
	for _, devices := range []map[string]*Device{config.Devices, file.Devices} {
		if len(devices) != 5 {
			t.Fatalf("%d devices, want 5\n%s", len(devices), data)
		}
		if d := devices["A"]; d.IpAddress != "10.0.0.9" || d.UniqueId != "AAA" || d.VideoPort != 11000 {
			t.Errorf("A = %+v", d)
		}
		if d := devices["B"]; d.IpAddress != "10.0.0.2" || d.UniqueId != "BBB" {
			t.Errorf("B = %+v", d)
		}
		if d := devices["newcomer"]; d.IpAddress != "10.0.0.1" || d.UniqueId != "XXX" || d.VideoPort != 41000 {
			t.Errorf("newcomer = %+v", d)
		}
		if d := devices["old_fw"]; d.IpAddress != "10.0.0.4" || d.UniqueId != "" || d.VideoPort != 51000 {
			t.Errorf("old_fw = %+v", d)
		}
	}

	// A second scan with the same devices changes nothing.
	for i, r := range RegisterDiscovered([]Discovered{
		{IP: "10.0.0.1", UniqueID: "XXX"}, {IP: "10.0.0.9", UniqueID: "AAA"}, {IP: "10.0.0.4"},
	}) {
		if r.Status != DeviceKnown || r.Err != nil {
			t.Errorf("rescan result %d = %+v", i, r)
		}
	}
	if again, _ := os.ReadFile(path); string(again) != string(data) {
		t.Error("rescan rewrote the file")
	}
}

func TestUpdateDescriptionInFile(t *testing.T) {
	const want = `Büro "U64" #1`
	for name, content := range map[string]string{
		"existing":       sampleConfig,
		"escaped quotes": "Devices:\n  U64I:\n    Description: \"old \\\"name\\\"\"\n    IpAddress: 10.0.0.1\n",
		"no description": "Devices:\n  U64I:\n    IpAddress: 10.0.0.1\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), ".go64u.yaml")
			os.WriteFile(path, []byte(content), 0o600)
			if err := updateDeviceInFile(path, "U64I", []deviceField{{"Description", want}}); err != nil {
				t.Fatal(err)
			}
			data, _ := os.ReadFile(path)
			var after Config
			if err := yaml.Unmarshal(data, &after); err != nil {
				t.Fatalf("result does not parse: %v\n%s", err, data)
			}
			if got := after.Devices["U64I"].Description; got != want {
				t.Errorf("Description = %q, want %q\n%s", got, want, data)
			}
			if name == "existing" && !strings.Contains(string(data), "# first") {
				t.Errorf("inline comment lost:\n%s", data)
			}
		})
	}
}
