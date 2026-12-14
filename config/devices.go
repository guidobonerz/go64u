package config

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Every device listens on its own block of UDP ports so that two devices can
// never try to bind the same port. Blocks are handed out as 11000, 21000, ...
// 61000, then 11010, 21010, ... Within a block: +0 video, +1 audio, +2 debug.
const (
	portBlockFirst = 11000
	portBlockLast  = 61000
	portBlockStep  = 10000
	portBlockSize  = 10
)

// configPath is the file the configuration was read from; discovered devices
// are appended to it.
var configPath string

// devicesMu serialises changes of the device list.
var devicesMu sync.Mutex

// freePortBlock returns the first port block none of whose ports is in used.
func freePortBlock(used map[int]bool) int {
	for off := 0; off < 1000; off += portBlockSize {
		for base := portBlockFirst + off; base <= portBlockLast+off; base += portBlockStep {
			free := true
			for p := base; p < base+portBlockSize; p++ {
				if used[p] {
					free = false
					break
				}
			}
			if free {
				return base
			}
		}
	}
	return 0
}

func sortedDeviceNames(devices map[string]*Device) []string {
	names := make([]string, 0, len(devices))
	for name, d := range devices {
		if d != nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// assignStreamPorts gives every device three stream ports that no other
// device uses. Ports that are set and unique are kept; missing ones and ports
// already taken by a device earlier in name order are replaced from a free
// block. It returns the names of the devices whose ports were changed.
func assignStreamPorts(devices map[string]*Device) []string {
	names := sortedDeviceNames(devices)
	used := map[int]bool{}
	missing := map[string][3]bool{}

	for _, name := range names {
		d := devices[name]
		var m [3]bool
		for i, p := range []*int{&d.VideoPort, &d.AudioPort, &d.DebugPort} {
			if *p <= 0 || *p > 65535 || used[*p] {
				m[i] = true
				continue
			}
			used[*p] = true
		}
		if m != [3]bool{} {
			missing[name] = m
		}
	}

	var changed []string
	for _, name := range names {
		m, ok := missing[name]
		if !ok {
			continue
		}
		base := freePortBlock(used)
		if base == 0 {
			continue
		}
		d := devices[name]
		for i, p := range []*int{&d.VideoPort, &d.AudioPort, &d.DebugPort} {
			if m[i] {
				*p = base + i
			}
		}
		for p := base; p < base+portBlockSize; p++ {
			used[p] = true
		}
		changed = append(changed, name)
	}
	return changed
}

// EnsureStreamPorts makes the stream ports of all configured devices unique
// (in memory; the config file is left alone) and returns the changed devices.
func EnsureStreamPorts() []string {
	devicesMu.Lock()
	defer devicesMu.Unlock()
	return assignStreamPorts(config.Devices)
}

var deviceNameChars = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// AddDevice adds a device to the device list under a unique name derived from
// name, gives it its own stream port block and appends it to the config file.
// The device is added even if writing the file fails; the error then says why
// it will be gone after a restart.
func AddDevice(name string, d *Device) (string, error) {
	devicesMu.Lock()
	defer devicesMu.Unlock()

	name = strings.Trim(deviceNameChars.ReplaceAllString(name, "_"), "_")
	if name == "" {
		name = "U64"
	}
	unique := name
	for i := 2; config.Devices[unique] != nil; i++ {
		unique = name + "_" + strconv.Itoa(i)
	}

	// The map is replaced instead of changed: other goroutines read it without
	// a lock.
	devices := make(map[string]*Device, len(config.Devices)+1)
	for k, v := range config.Devices {
		devices[k] = v
	}
	devices[unique] = d
	assignStreamPorts(devices)
	config.Devices = devices
	if config.SelectedDevice == "" {
		config.SelectedDevice = unique
	}

	if configPath == "" {
		return unique, errors.New("no config file to save the device to")
	}
	if err := appendDeviceToFile(configPath, unique, d); err != nil {
		return unique, fmt.Errorf("save device to %s: %w", configPath, err)
	}
	return unique, nil
}

// UpdateDevice changes the address and/or the unique id of a configured
// device, in memory and in the config file. Empty values are left as they are.
func UpdateDevice(name, ip, uniqueID string) error {
	devicesMu.Lock()
	defer devicesMu.Unlock()

	var fields []deviceField
	if ip != "" {
		fields = append(fields, deviceField{"IpAddress", ip})
	}
	if uniqueID != "" {
		fields = append(fields, deviceField{"UniqueId", uniqueID})
	}
	return setDeviceFields(name, fields)
}

// SetDeviceDescription changes the description (the name shown in the GUI) of
// a configured device, in memory and in the config file.
func SetDeviceDescription(name, description string) error {
	devicesMu.Lock()
	defer devicesMu.Unlock()
	return setDeviceFields(name, []deviceField{{"Description", description}})
}

// setDeviceFields sets the fields that differ from the device's current
// values, in memory and in the config file. The caller holds devicesMu.
func setDeviceFields(name string, fields []deviceField) error {
	d := config.Devices[name]
	if d == nil {
		return fmt.Errorf("device %s is not configured", name)
	}
	changed := fields[:0:0]
	for _, f := range fields {
		if *f.target(d) != f.value {
			*f.target(d) = f.value
			changed = append(changed, f)
		}
	}
	fields = changed
	if len(fields) == 0 {
		return nil
	}
	if configPath == "" {
		return errors.New("no config file to save the device to")
	}
	if err := updateDeviceInFile(configPath, name, fields); err != nil {
		return fmt.Errorf("save device to %s: %w", configPath, err)
	}
	return nil
}

// Discovered is a device found on the network, to be matched against the
// configured devices by RegisterDiscovered.
type Discovered struct {
	IP          string
	UniqueID    string // "" if the device does not report one
	Name        string // proposed config key for a new device
	Description string // description for a new device
}

// How RegisterDiscovered dealt with a device.
const (
	DeviceKnown = "known" // already configured
	DeviceMoved = "moved" // configured under another address, address updated
	DeviceNew   = "new"   // added to the device list
)

// Registration is the outcome of RegisterDiscovered for one device.
type Registration struct {
	Name   string // config key of the device
	Status string // DeviceKnown, DeviceMoved or DeviceNew
	Err    error  // set if the change could not be written to the config file
}

// RegisterDiscovered matches the found devices against the configured ones
// and returns one Registration per found device, in the same order.
//
// A device is recognised by its unique id first: if a configured device has
// the id but another address (DHCP gave it a new one), its address is
// updated. Otherwise it is recognised by its address, and a configured device
// without id gets the id noted. Everything else is added as a new device.
func RegisterDiscovered(found []Discovered) []Registration {
	byID := map[string]string{}
	byIP := map[string]string{}
	for name, d := range config.Devices {
		if d == nil {
			continue
		}
		if d.UniqueId != "" {
			byID[strings.ToLower(d.UniqueId)] = name
		}
		for _, ip := range resolveDeviceAddress(d.IpAddress) {
			byIP[ip] = name
		}
	}

	res := make([]Registration, len(found))

	// First the devices known by id, so that an address a moved device has
	// left is free for whoever uses it now.
	for i, f := range found {
		name, ok := byID[strings.ToLower(f.UniqueID)]
		if f.UniqueID == "" || !ok {
			continue
		}
		res[i] = Registration{Name: name, Status: DeviceKnown}
		if byIP[f.IP] == name {
			continue
		}
		for ip, n := range byIP {
			if n == name {
				delete(byIP, ip)
			}
		}
		byIP[f.IP] = name
		res[i].Status = DeviceMoved
		res[i].Err = UpdateDevice(name, f.IP, "")
	}

	for i, f := range found {
		if res[i].Name != "" {
			continue
		}
		if name, ok := byIP[f.IP]; ok {
			d := config.Devices[name]
			sameDevice := d.UniqueId == "" || f.UniqueID == "" || strings.EqualFold(d.UniqueId, f.UniqueID)
			if sameDevice {
				res[i] = Registration{Name: name, Status: DeviceKnown}
				if d.UniqueId == "" && f.UniqueID != "" {
					res[i].Err = UpdateDevice(name, "", f.UniqueID)
					byID[strings.ToLower(f.UniqueID)] = name
				}
				continue
			}
			// Another device has taken the address of a configured one that
			// is currently somewhere else or off: add it as a new device.
		}
		name, err := AddDevice(f.Name, &Device{Description: f.Description, IpAddress: f.IP, UniqueId: f.UniqueID})
		res[i] = Registration{Name: name, Status: DeviceNew, Err: err}
		byIP[f.IP] = name
		if f.UniqueID != "" {
			byID[strings.ToLower(f.UniqueID)] = name
		}
	}
	return res
}

// resolveDeviceAddress returns the IP addresses of a configured device
// address, which is an IP or a host name.
func resolveDeviceAddress(addr string) []string {
	if addr == "" {
		return nil
	}
	if ip := net.ParseIP(addr); ip != nil {
		return []string{ip.String()}
	}
	addrs, _ := net.LookupHost(addr)
	return addrs
}

// writeConfigFile replaces the config file with out and keeps the previous
// content next to it as <file>.bak.
func writeConfigFile(path string, old, out []byte) error {
	if err := os.WriteFile(path+".bak", old, 0o600); err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(path), filepath.Base(path)+".tmp")
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// appendDeviceToFile adds the device to the Devices section of the config
// file.
func appendDeviceToFile(path, name string, d *Device) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var before Config
	if err := yaml.Unmarshal(data, &before); err != nil {
		return err
	}

	// Prefer inserting the text block, which leaves the rest of the file
	// exactly as the user wrote it; rebuild the file from its YAML tree only
	// if that does not give the expected result.
	out, ok := insertDeviceText(data, name, d)
	if !ok || !deviceAdded(out, name, d, len(before.Devices)) {
		out, err = insertDeviceNode(data, name, d)
		if err != nil {
			return err
		}
		if !deviceAdded(out, name, d, len(before.Devices)) {
			return errors.New("could not add the device to the Devices section")
		}
	}
	return writeConfigFile(path, data, out)
}

// deviceAdded reports whether data is a config with the device added to the
// oldCount devices that were there before.
func deviceAdded(data []byte, name string, d *Device, oldCount int) bool {
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return false
	}
	got := c.Devices[name]
	return got != nil && len(c.Devices) == oldCount+1 &&
		got.IpAddress == d.IpAddress && got.Description == d.Description && got.UniqueId == d.UniqueId &&
		got.VideoPort == d.VideoPort && got.AudioPort == d.AudioPort && got.DebugPort == d.DebugPort
}

// deviceField is one string setting of a device in the config file.
type deviceField struct{ key, value string }

// target returns the field of d this setting is stored in.
func (f deviceField) target(d *Device) *string {
	switch f.key {
	case "IpAddress":
		return &d.IpAddress
	case "UniqueId":
		return &d.UniqueId
	case "Description":
		return &d.Description
	}
	panic("unknown device field " + f.key)
}

// yamlValue returns the value as it is written to the file: addresses plain,
// everything else quoted so that an id like 1E5 stays a string.
func (f deviceField) yamlValue() string {
	if f.key == "IpAddress" && net.ParseIP(f.value) != nil {
		return f.value
	}
	return strconv.Quote(f.value)
}

// updateDeviceInFile sets fields of a device that is already in the config
// file.
func updateDeviceInFile(path, name string, fields []deviceField) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var want Config
	if err := yaml.Unmarshal(data, &want); err != nil {
		return err
	}
	if want.Devices[name] == nil {
		return fmt.Errorf("device %s is not in the file", name)
	}
	for _, f := range fields {
		*f.target(want.Devices[name]) = f.value
	}
	// The result must be the old config with nothing but these fields changed.
	asWanted := func(out []byte) bool {
		var got Config
		return yaml.Unmarshal(out, &got) == nil && reflect.DeepEqual(&got, &want)
	}

	out, ok := setDeviceFieldsText(data, name, fields)
	if !ok || !asWanted(out) {
		out, err = setDeviceFieldsNode(data, name, fields)
		if err != nil {
			return err
		}
		if !asWanted(out) {
			return fmt.Errorf("could not update device %s", name)
		}
	}
	return writeConfigFile(path, data, out)
}

var devicesKeyLine = regexp.MustCompile(`^Devices:\s*(#.*)?$`)

// configLines is a config file split into lines for editing as text.
type configLines struct {
	lines []string
	eol   string // "\r" if the file has CRLF line ends
}

func splitConfig(data []byte) *configLines {
	c := &configLines{lines: strings.Split(string(data), "\n")}
	if bytes.Contains(data, []byte("\r\n")) {
		c.eol = "\r"
	}
	return c
}

func (c *configLines) bytes() []byte { return []byte(strings.Join(c.lines, "\n")) }

// insert puts the new lines before line at.
func (c *configLines) insert(at int, block ...string) {
	if !strings.HasSuffix(c.lines[at-1], c.eol) {
		c.lines[at-1] += c.eol
	}
	for i := range block {
		block[i] += c.eol
	}
	if at == len(c.lines) {
		// End of a file without final newline: add one.
		block = append(block, "")
	}
	res := make([]string, 0, len(c.lines)+len(block))
	res = append(res, c.lines[:at]...)
	res = append(res, block...)
	c.lines = append(res, c.lines[at:]...)
}

func isContent(line string) bool {
	t := strings.TrimSpace(line)
	return t != "" && !strings.HasPrefix(t, "#")
}

func indentOf(line string) string {
	return line[:len(line)-len(strings.TrimLeft(line, " "))]
}

// block returns the end (exclusive) of the block-style mapping whose key is
// in line start, and the indentation of its entries ("" if it has none). The
// block ends before the next content line indented no deeper than the key.
func (c *configLines) block(start, limit int) (end int, indent string) {
	keyIndent := len(indentOf(c.lines[start]))
	end = limit
	for j := start + 1; j < limit; j++ {
		l := c.lines[j]
		if !isContent(l) {
			continue
		}
		ind := indentOf(l)
		if len(ind) <= keyIndent {
			end = j
			break
		}
		if indent == "" {
			indent = ind
		}
	}
	return end, indent
}

// lastContent returns the line after the last content line of a block, which
// is where a new entry goes: before trailing blank lines and comments.
func (c *configLines) lastContent(start, end int) int {
	at := end
	for at-1 > start && !isContent(c.lines[at-1]) {
		at--
	}
	return at
}

// devicesSection finds the block-style Devices section.
func (c *configLines) devicesSection() (start, end int, indent string, ok bool) {
	for i, l := range c.lines {
		if devicesKeyLine.MatchString(strings.TrimRight(l, " \t\r")) {
			end, indent = c.block(i, len(c.lines))
			return i, end, indent, true
		}
	}
	return 0, 0, "", false
}

// insertDeviceText appends the device as text to the end of a block-style
// Devices section. ok is false if the file has no such section.
func insertDeviceText(data []byte, name string, d *Device) (out []byte, ok bool) {
	c := splitConfig(data)
	start, end, indent, ok := c.devicesSection()
	if !ok {
		return nil, false
	}
	if indent == "" {
		indent = "  "
	}
	block := []string{
		indent + name + ":",
		indent + "  Description: " + strconv.Quote(d.Description),
		indent + "  IpAddress: " + d.IpAddress,
	}
	if d.UniqueId != "" {
		block = append(block, indent+"  UniqueId: "+strconv.Quote(d.UniqueId))
	}
	block = append(block,
		indent+"  VideoPort: "+strconv.Itoa(d.VideoPort),
		indent+"  AudioPort: "+strconv.Itoa(d.AudioPort),
		indent+"  DebugPort: "+strconv.Itoa(d.DebugPort),
	)
	c.insert(c.lastContent(start, end), block...)
	return c.bytes(), true
}

var deviceKeyLine = regexp.MustCompile(`^ *("[^"]+"|'[^']+'|[^\s:#"']+):\s*(#.*)?$`)

// setDeviceFieldsText changes or adds fields in the block of a device, as
// text. ok is false if the block was not found.
func setDeviceFieldsText(data []byte, name string, fields []deviceField) (out []byte, ok bool) {
	c := splitConfig(data)
	start, end, indent, ok := c.devicesSection()
	if !ok || indent == "" {
		return nil, false
	}
	key := -1
	for j := start + 1; j < end; j++ {
		l := strings.TrimRight(c.lines[j], " \t\r")
		if indentOf(l) != indent {
			continue
		}
		if m := deviceKeyLine.FindStringSubmatch(l); m != nil && strings.Trim(m[1], `"'`) == name {
			key = j
			break
		}
	}
	if key < 0 {
		return nil, false
	}
	blockEnd, fieldIndent := c.block(key, end)
	if fieldIndent == "" {
		fieldIndent = indent + "  "
	}

	for _, f := range fields {
		// key, value (quoted or plain), optional trailing comment
		re := regexp.MustCompile(`^(` + fieldIndent + f.key + `:)[ \t]*("[^"]*"|'[^']*'|[^#\s][^#]*?)?([ \t]+#.*)?$`)
		replaced := false
		for j := key + 1; j < blockEnd; j++ {
			if m := re.FindStringSubmatch(strings.TrimRight(c.lines[j], " \t\r")); m != nil {
				c.lines[j] = m[1] + " " + f.yamlValue() + m[3] + c.eol
				replaced = true
				break
			}
		}
		if !replaced {
			c.insert(c.lastContent(key, blockEnd), fieldIndent+f.key+": "+f.yamlValue())
			blockEnd++
		}
	}
	return c.bytes(), true
}

// devicesNode parses the file and returns its YAML tree and the Devices
// mapping in it, which is created if the file has none.
func devicesNode(data []byte) (doc *yaml.Node, devs *yaml.Node, err error) {
	doc = &yaml.Node{}
	if err := yaml.Unmarshal(data, doc); err != nil {
		return nil, nil, err
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, errors.New("config file is not a YAML mapping")
	}
	root := doc.Content[0]
	devs = mappingValue(root, "Devices")
	if devs == nil {
		devs = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "Devices"}, devs)
	} else if devs.Kind != yaml.MappingNode {
		// "Devices:" without entries.
		*devs = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	return doc, devs, nil
}

func mappingValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

func encodeConfig(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	enc.Close()
	return buf.Bytes(), nil
}

// insertDeviceNode adds the device through the YAML tree of the file. Comments
// survive, the layout (indentation, blank lines) may not.
func insertDeviceNode(data []byte, name string, d *Device) ([]byte, error) {
	doc, devs, err := devicesNode(data)
	if err != nil {
		return nil, err
	}
	var val yaml.Node
	if err := val.Encode(struct {
		Description string `yaml:"Description"`
		IpAddress   string `yaml:"IpAddress"`
		UniqueId    string `yaml:"UniqueId,omitempty"`
		VideoPort   int    `yaml:"VideoPort"`
		AudioPort   int    `yaml:"AudioPort"`
		DebugPort   int    `yaml:"DebugPort"`
	}{d.Description, d.IpAddress, d.UniqueId, d.VideoPort, d.AudioPort, d.DebugPort}); err != nil {
		return nil, err
	}
	devs.Content = append(devs.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}, &val)
	return encodeConfig(doc)
}

// setDeviceFieldsNode changes or adds fields of a device through the YAML
// tree of the file.
func setDeviceFieldsNode(data []byte, name string, fields []deviceField) ([]byte, error) {
	doc, devs, err := devicesNode(data)
	if err != nil {
		return nil, err
	}
	dev := mappingValue(devs, name)
	if dev == nil || dev.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("device %s not found", name)
	}
	for _, f := range fields {
		val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.value, Style: yaml.DoubleQuotedStyle}
		if old := mappingValue(dev, f.key); old != nil {
			val.LineComment = old.LineComment
			*old = *val
			continue
		}
		dev.Content = append(dev.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: f.key}, val)
	}
	return encodeConfig(doc)
}
