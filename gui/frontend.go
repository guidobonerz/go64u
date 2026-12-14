package gui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"drazil.de/go64u/commands"
	"drazil.de/go64u/config"
	"drazil.de/go64u/fonts"
	"drazil.de/go64u/imaging"
	"drazil.de/go64u/network"
	"drazil.de/go64u/streams"
	"drazil.de/go64u/util"

	"github.com/ebitengine/oto/v3"
	drazui "github.com/guidobonerz/drazui_go"
	"github.com/guidobonerz/drazui_go/window"
	xfont "golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

type guiApp struct {
	window      *window.Window
	c64Font     *drazui.Font // virtual keyboard only
	otoCtx      *oto.Context
	devices     []deviceUI
	mu          sync.RWMutex
	selectedIdx int
	hint        string
	now         time.Time // start of the current frame
	dropHits    []dropHit // monitor panels of the current frame

	keyboard        *VirtualKeyboard
	keyboardVisible bool
	expanded        bool // when true, show only the selected device's monitor full-size
	sidebarFolded   bool // when true, the device-card sidebar collapses to a narrow strip
	lastWindowW     float32
	lastWindowH     float32

	cameraMenuOpen bool
	cameraRGBA     map[string]*image.RGBA   // per-camera thumbnail buffers (UI thread only)
	cameraTex      map[string]*drazui.Image // per-camera thumbnail textures

	monStats monitorStats

	// Renaming a device on its card (UI thread only).
	renaming      bool
	renameIdx     int              // device being renamed
	renameEdit    *drazui.TextEdit // editor of its name
	lastCardClick time.Time // for the double click that starts renaming
	lastCardIdx   int

	scanning     atomic.Bool // a network scan is running
	foundDevices []string    // devices added by a scan, not yet in devices (guarded by mu)
}

// monitorPanelsLocked returns the device indices shown in the monitor grid.
// Normally every configured device gets a panel; in expansion mode only the
// selected device is shown, full-size. Caller holds a.mu.
func (a *guiApp) monitorPanelsLocked() []int {
	if a.expanded && a.selectedIdx >= 0 && a.selectedIdx < len(a.devices) {
		return []int{a.selectedIdx}
	}
	idx := make([]int, len(a.devices))
	for i := range a.devices {
		idx[i] = i
	}
	return idx
}

func (a *guiApp) monitorPanelCount() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return len(a.monitorPanelsLocked())
}

// monitorGrid lays panels out in up to 2 columns (a 2×n grid).
func monitorGrid(count int) (cols, rows int) {
	if count <= 0 {
		return 0, 0
	}
	cols = 1
	if count >= 2 {
		cols = 2
	}
	rows = (count + cols - 1) / cols
	return
}

// deviceTestCard returns the device's cached test pattern, building it (with a
// central device-name box) on first use.
func (a *guiApp) deviceTestCard(dev *deviceUI) *drazui.Image {
	if dev.testCard == nil {
		dev.testCard = &drazui.Image{Nearest: true}
		dev.testCard.SetRGBA(makeTestCard(dev.description))
	}
	return dev.testCard
}

func makeTestCard(name string) *image.RGBA {
	const w, h = imaging.WIDTH, imaging.HEIGHT
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bars := []color.RGBA{
		{200, 200, 200, 255},
		{200, 200, 0, 255},
		{0, 200, 200, 255},
		{0, 200, 0, 255},
		{200, 0, 200, 255},
		{200, 0, 0, 255},
		{0, 0, 200, 255},
	}
	n := len(bars)
	for x := 0; x < w; x++ {
		c := bars[x*n/w]
		for y := 0; y < h; y++ {
			img.SetRGBA(x, y, c)
		}
	}
	drawNameBox(img, name)
	return img
}

// drawNameBox draws the device name in white text on a black box centered in
// the image.
func drawNameBox(img *image.RGBA, name string) {
	if name == "" {
		return
	}
	face := basicfont.Face7x13
	tw := xfont.MeasureString(face, name).Ceil()
	th := face.Metrics().Height.Ceil()
	if tw <= 0 || th <= 0 {
		return
	}

	// Render the text once at 1x into a temporary mask.
	tmp := image.NewRGBA(image.Rect(0, 0, tw, th))
	d := &xfont.Drawer{
		Dst:  tmp,
		Src:  image.NewUniform(color.RGBA{255, 255, 255, 255}),
		Face: face,
		Dot:  fixed.P(0, face.Metrics().Ascent.Ceil()),
	}
	d.DrawString(name)

	const scale, pad = 2, 6
	dw, dh := tw*scale, th*scale
	W, H := img.Bounds().Dx(), img.Bounds().Dy()
	dx0 := (W - dw) / 2
	dy0 := (H - dh) / 2

	// Black box behind the text.
	black := color.RGBA{0, 0, 0, 255}
	for y := dy0 - pad; y < dy0+dh+pad; y++ {
		for x := dx0 - pad; x < dx0+dw+pad; x++ {
			if x >= 0 && x < W && y >= 0 && y < H {
				img.SetRGBA(x, y, black)
			}
		}
	}

	// White text, scaled up (nearest-neighbour).
	white := color.RGBA{255, 255, 255, 255}
	for y := 0; y < th; y++ {
		for x := 0; x < tw; x++ {
			if _, _, _, a := tmp.At(x, y).RGBA(); a == 0 {
				continue
			}
			for sy := 0; sy < scale; sy++ {
				for sx := 0; sx < scale; sx++ {
					px, py := dx0+x*scale+sx, dy0+y*scale+sy
					if px >= 0 && px < W && py >= 0 && py < H {
						img.SetRGBA(px, py, white)
					}
				}
			}
		}
	}
}

type monitorStats struct {
	lastReport time.Time

	// UI build time, reported once per second.
	frameReport time.Time
	frames      int
	frameSum    time.Duration
	frameMax    time.Duration
	lastEvent  time.Time
	events     int
	maxGap     time.Duration
	consumed   int
	starved    int
	trimmed    int
	arrived    atomic.Int64
}

func debugLogEnabled() bool {
	return strings.EqualFold(config.GetConfig().LogLevel, "debug")
}

type dropHit struct {
	rect   drazui.Rect
	devIdx int
}

type rawFrameMsg struct {
	data        []byte
	captureTime time.Time
}

type deviceUI struct {
	name         string
	description  string
	device       *config.Device
	active       bool
	waveform     []byte
	sidSockets   int       // number of enabled SID sockets (2 => stereo, else mono)
	specPeaksL   []float32 // falling peak-hold per bar, left channel (UI thread only)
	specPeaksR   []float32 // falling peak-hold per bar, right channel (UI thread only)
	frameQueue   []monitorFrame
	shownFrame   monitorFrame
	nextFrameDue time.Time
	videoActive  bool
	audioPlaying bool
	audioStopCh  chan struct{}
	audioMonitor bool
	videoMonitor bool
	recording    bool
	casting      bool
	overlayOn    bool
	crtOn        bool // crtMode == crtClassic: the video renderer builds CRT layers
	crtMode      int  // crtOff, crtLite, crtClassic or crtTV
	recRenderer  *streams.StreamRenderer
	castRenderer *streams.StreamRenderer
	rawFrameCh   chan rawFrameMsg
	// Video system of the frames on the monitor, detected from the stream
	// (guarded by guiApp.mu). A recording or cast is set up for it.
	videoStandard imaging.VideoStandard

	// Cast video source selector: "" / "ultimate" = C64 video, "screen" =
	// desktop, "window" = the window named by castWindowTitle.
	castSource      string
	castWindowTitle string
	sourceMenuOpen  bool
	sourceWindows   []string // window titles captured when the menu opened
	spectrumMode    bool     // runtime wave/spectrum toggle (seeded from SoundAnalyzer)
	paused          bool

	// Textures of the monitor panel (UI thread only): the shown video frame,
	// its additive CRT layer and the test pattern with the name box.
	tex      *drazui.Image
	texAdd   *drazui.Image
	testCard *drazui.Image

	online      bool
	lastChecked time.Time
}

// handleDrop runs a dropped program, or mounts a dropped disk image and
// starts its first program; with mountOnly the image is just mounted.
func (a *guiApp) handleDrop(devIdx int, name string, mountOnly bool) {
	data, err := os.ReadFile(name)
	if err != nil {
		return
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))

	if isDiskImage(ext) {
		device := a.dropTargetDevice(devIdx)
		if device == nil {
			return
		}
		if mountOnly {
			commands.MountDiskImage([]string{"A", name})
			return
		}
		a.mountAndAutoload(device, name)
		return
	}

	if devIdx < 0 {
		commands.Run(data)
		return
	}
	device := a.devices[devIdx].device
	network.SendHttpRequest(&network.HttpConfig{
		URL:     fmt.Sprintf("http://%s/v1/runners:run_prg", device.IpAddress),
		Method:  http.MethodPost,
		Payload: data,
	})
}

func isDiskImage(ext string) bool {
	switch ext {
	case "d64", "g64", "d71", "g71", "d81":
		return true
	}
	return false
}

// dropTargetDevice resolves the device a drop should act on: the panel that was
// hit, or the currently selected device when the drop landed outside any panel.
func (a *guiApp) dropTargetDevice(devIdx int) *config.Device {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if devIdx < 0 {
		devIdx = a.selectedIdx
	}
	if devIdx < 0 || devIdx >= len(a.devices) {
		return nil
	}
	return a.devices[devIdx].device
}

func (a *guiApp) mountAndAutoload(device *config.Device, filename string) {
	commands.UnmountDiskImage("A")
	time.Sleep(750 * time.Millisecond)
	commands.Reset()
	time.Sleep(1200 * time.Millisecond)
	commands.MountDiskImage([]string{"A", filename})

	time.Sleep(750 * time.Millisecond)
	codes := append([]byte(`LOAD"*",8,1`), 13)
	codes = append(codes, []byte("RUN")...)
	codes = append(codes, 13)
	sendKeystrokes(device.IpAddress, codes)
}

func newApp() *guiApp {
	op := &oto.NewContextOptions{
		SampleRate:   48000,
		ChannelCount: 2,
		Format:       oto.FormatSignedInt16LE,
	}
	otoCtx, readyChan, err := oto.NewContext(op)
	if err != nil {
		panic(err)
	}
	<-readyChan

	// The app UI uses the built-in Go font. The C64 font is reserved for the
	// virtual keyboard.
	c64Font, err := drazui.NewFont(fonts.C64ProMonoSTYLE)
	if err != nil {
		panic(err)
	}

	devices := BuildDeviceList()
	for i := range devices {
		devices[i].initDefaults()
	}

	kb, err := NewVirtualKeyboard(nil)
	if err != nil {
		panic(err)
	}

	// The virtual keyboard is hidden by default; set VirtualKeyboardActive: true
	// in the config to start with it shown.
	kbVisible := config.GetConfig().VirtualKeyboardActive
	// A single device starts expanded (one monitor panel); multiple devices start
	// in the grid. Either way the initial panel count equals the device count.
	maxW, maxH := computeTargetSize(kb, len(devices), len(devices), kbVisible, false)

	w, err := window.New(window.Options{
		Title:  "go64u - monitor",
		Width:  maxW,
		Height: maxH,
	})
	if err != nil {
		panic(err)
	}
	th := &w.Ui.Theme
	th.FontSize = 15
	th.Bg = colorBackground
	th.Panel = colorCardBg
	th.Hover = colorButtonBg
	th.Border = colorSeparator
	th.Text = colorText
	th.TextDim = colorToggleOff
	th.Accent = colorActive

	selectedIdx := 0
	selectedName := config.GetConfig().SelectedDevice
	for i := range devices {
		if devices[i].name == selectedName {
			selectedIdx = i
			break
		}
	}

	a := &guiApp{
		window:          w,
		c64Font:         c64Font,
		otoCtx:          otoCtx,
		devices:         devices,
		selectedIdx:     selectedIdx,
		keyboard:        kb,
		keyboardVisible: kbVisible,
		lastWindowW:     maxW,
		lastWindowH:     maxH,
		// A single configured device has no cards to switch between, so start in
		// expand mode and show its monitor full-size.
		expanded: len(devices) == 1,
	}
	// Wire the keyboard after the app exists so it can route to the selected device.
	kb.AddListener(KeyboardListener(kb, a))
	return a
}

// selectedDeviceIP returns the IP address of the currently selected device,
// or "" if none is selected. The virtual/physical keyboard targets this device.
func (a *guiApp) selectedDeviceIP() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.selectedIdx >= 0 && a.selectedIdx < len(a.devices) {
		return a.devices[a.selectedIdx].device.IpAddress
	}
	return ""
}

// indexOf returns the index of dev within a.devices, or -1 if not found.
func (a *guiApp) indexOf(dev *deviceUI) int {
	for i := range a.devices {
		if &a.devices[i] == dev {
			return i
		}
	}
	return -1
}

// isSelected reports whether dev is the currently selected device.
func (a *guiApp) isSelected(idx int) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.selectedIdx == idx
}

// maxDeviceNameLen limits a name typed on a device card.
const maxDeviceNameLen = 40

// startRename begins editing the name of a device on its card.
func (a *guiApp) startRename(idx int) {
	a.renaming = true
	a.renameIdx = idx
	a.renameEdit = drazui.NewTextEdit(a.devices[idx].description)
	a.renameEdit.MaxLen = maxDeviceNameLen
}

// finishRename ends editing. With save the new name becomes the device's
// description, on screen and in the config file.
func (a *guiApp) finishRename(save bool) {
	if !a.renaming {
		return
	}
	a.renaming = false
	if !save || a.renameIdx >= len(a.devices) {
		return
	}
	dev := &a.devices[a.renameIdx]
	text := strings.TrimSpace(a.renameEdit.String())
	if text == "" || text == dev.description {
		return
	}
	dev.description = text
	if dev.testCard != nil {
		dev.testCard.SetRGBA(makeTestCard(text))
	}
	name := dev.name
	go func() {
		if err := config.SetDeviceDescription(name, text); err != nil {
			fmt.Printf("Device %s renamed to %q, but not saved: %v\n", name, text, err)
			return
		}
		fmt.Printf("Device %s renamed to %q\n", name, text)
	}()
}

// initDefaults sets the startup state of a device from its configuration.
func (dev *deviceUI) initDefaults() {
	dev.audioMonitor = true
	dev.videoMonitor = true
	dev.overlayOn = config.GetConfig().Overlay.ImagePath != ""
	dev.setCrtMode(parseCrtMode(dev.device.CrtMode))
	dev.spectrumMode = dev.device.SoundAnalyzer == "spectrum"
}

// startScan searches the local network for Ultimate devices in the
// background. New ones are added to the config; the UI thread picks them up
// in adoptFoundDevices.
func (a *guiApp) startScan() {
	if !a.scanning.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer func() {
			a.scanning.Store(false)
			a.window.Invalidate()
		}()
		var added []string
		results := commands.ScanAndRegister()
		for _, r := range results {
			switch r.Status {
			case config.DeviceNew:
				added = append(added, r.Name)
			case config.DeviceMoved:
				fmt.Printf("Network scan: %s is now at %s\n", r.Name, r.IP)
			}
		}
		fmt.Printf("Network scan: %d Ultimate device(s) found, %d new\n", len(results), len(added))
		if len(added) > 0 {
			a.mu.Lock()
			a.foundDevices = append(a.foundDevices, added...)
			a.mu.Unlock()
		}
	}()
}

// adoptFoundDevices appends the devices a scan has added to the device list.
// It runs on the UI thread; the list only grows within its reserved capacity,
// so pointers to existing entries stay valid.
func (a *guiApp) adoptFoundDevices() {
	a.mu.Lock()
	names := a.foundDevices
	a.foundDevices = nil
	before := len(a.devices)
	var adopted []*deviceUI
	for _, name := range names {
		d := config.GetConfig().Devices[name]
		if d == nil {
			continue
		}
		if len(a.devices) == cap(a.devices) {
			fmt.Printf("Device list is full, %s is not shown\n", name)
			continue
		}
		a.devices = append(a.devices, deviceUI{
			name:        name,
			description: d.Description,
			device:      d,
			// The scan has just talked to it.
			online:      true,
			lastChecked: a.now,
		})
		dev := &a.devices[len(a.devices)-1]
		dev.initDefaults()
		adopted = append(adopted, dev)
	}
	if before <= 1 && len(a.devices) > 1 {
		// More than one device now: show the grid like a multi-device start.
		a.expanded = false
	}
	a.mu.Unlock()
	for _, dev := range adopted {
		go a.refreshSidConfig(dev)
	}
}

func (a *guiApp) onlineCheckLoop() {
	a.checkAllDevices()
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		a.checkAllDevices()
	}
}

func (a *guiApp) checkAllDevices() {
	var wg sync.WaitGroup
	var anyChanged bool
	var toStart []int
	var mu sync.Mutex
	// A scan can append devices while this runs.
	a.mu.RLock()
	count := len(a.devices)
	a.mu.RUnlock()
	for i := range count {
		idx := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			dev := &a.devices[idx]
			online := network.IsDeviceOnline(dev.device, 2*time.Second)
			a.mu.Lock()
			wasOnline := dev.online
			changed := dev.online != online || dev.lastChecked.IsZero()
			dev.online = online
			dev.lastChecked = time.Now()
			active := dev.active
			a.mu.Unlock()
			if changed {
				mu.Lock()
				anyChanged = true
				// Auto-start streaming when a device transitions to online.
				if online && !wasOnline && !active && dev.device.IfOnlineAutostart {
					toStart = append(toStart, idx)
				}
				mu.Unlock()
			}
			// Refresh the SID socket configuration whenever a device comes
			// online; it determines whether the analyzer shows one or two panes.
			if online && !wasOnline {
				go a.refreshSidConfig(dev)
			}
		}()
	}
	wg.Wait()
	for _, idx := range toStart {
		a.autoStart(&a.devices[idx])
	}
	if anyChanged && a.window != nil {
		a.window.Invalidate()
	}
}

// autoStart begins audio+video streaming for a device that just came online,
// mirroring a click on its play button. No-op if already active.
func (a *guiApp) autoStart(dev *deviceUI) {
	if dev.active {
		return
	}
	dev.active = true
	a.startAudio(dev)
	fmt.Printf("Auto-started streams for %s (online)\n", dev.name)
}

// refreshSidConfig queries the device's SID Sockets Configuration and records
// how many sockets are enabled, so the audio analyzer can show two panes for a
// stereo (dual-SID) setup or one for a single SID. Runs off the UI thread.
func (a *guiApp) refreshSidConfig(dev *deviceUI) {
	data := commands.SIDSocketsConfigurationForDevice(dev.device.IpAddress)
	if data == nil {
		return
	}
	n := commands.EnabledSIDSocketCount(data)
	a.mu.Lock()
	changed := dev.sidSockets != n
	dev.sidSockets = n
	a.mu.Unlock()
	if changed && a.window != nil {
		a.window.Invalidate()
	}
}

// sourceItem is one row in the cast-source picker.
type sourceItem struct {
	label  string
	source string // streams.SourceUltimate / SourceScreen / SourceWindow
	window string // window title for SourceWindow rows
}

func buildSourceItems(windows []string) []sourceItem {
	items := []sourceItem{
		{label: "Ultimate", source: streams.SourceUltimate},
		{label: "Screen", source: streams.SourceScreen},
	}
	for _, w := range windows {
		items = append(items, sourceItem{label: middleEllipsis(w, 44), source: streams.SourceWindow, window: w})
	}
	return items
}

// middleEllipsis shortens s to at most max runes, keeping both ends. Window
// titles often carry the document up front and the app name at the end (e.g.
// "… - Visual Studio Code"), so a middle cut keeps both recognizable.
func middleEllipsis(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max < 5 {
		return string(r[:max])
	}
	head := (max - 1) / 2
	tail := max - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func (dev *deviceUI) sourceMatches(it sourceItem) bool {
	cur := dev.castSource
	if cur == "" {
		cur = streams.SourceUltimate
	}
	if it.source != cur {
		return false
	}
	if it.source == streams.SourceWindow {
		return dev.castWindowTitle == it.window
	}
	return true
}

// Spectrum analyzer tuning.
const (
	specFFTSize   = 128   // power-of-two FFT window (samples per channel)
	specBars      = 24    // number of vertical bars per channel pane
	specPeakDecay = 0.03  // fraction of full height the yellow peak falls per frame
	specGain      = 1.4   // post-normalisation gain before clamping to [0,1]
	specDbFloor   = -42.0 // dB mapped to the bottom of the bar; quieter => 0
)

// computeSpectrum extracts one channel from the raw audio buffer (16-bit
// samples interleaved at a 4-byte stride from startOffset), windows it, runs an
// FFT and groups the magnitudes into specBars normalised [0,1] bar levels.
func computeSpectrum(data []byte, startOffset int) []float32 {
	if len(data) < startOffset+4 {
		return nil
	}
	re := make([]float64, specFFTSize)
	im := make([]float64, specFFTSize)

	n := 0
	for i := startOffset; i+1 < len(data) && n < specFFTSize; i += 4 {
		re[n] = float64(util.GetSingedWord(i, data)) / 32768.0
		n++
	}
	if n < 8 {
		return nil
	}
	// Hann window over the populated samples; the remainder stays zero-padded.
	for j := range n {
		wnd := 0.5 - 0.5*math.Cos(2*math.Pi*float64(j)/float64(n-1))
		re[j] *= wnd
	}

	fft(re, im)

	half := specFFTSize / 2
	out := make([]float32, specBars)
	// Log-spaced band edges from bin 1 (skip DC) to the Nyquist bin, so the low
	// frequencies where most SID energy sits get more bars than the highs.
	minBin, maxBin := 1.0, float64(half-1)
	ratio := maxBin / minBin
	edge := func(b int) int {
		return int(minBin * math.Pow(ratio, float64(b)/float64(specBars)))
	}
	for b := range specBars {
		lo := edge(b)
		hi := edge(b + 1)
		if hi <= lo {
			hi = lo + 1
		}
		m := 0.0
		for k := lo; k < hi && k < half; k++ {
			if mag := math.Hypot(re[k], im[k]); mag > m {
				m = mag
			}
		}
		lvl := math.Sqrt(m/float64(specFFTSize/4)) * specGain
		if lvl > 1 {
			lvl = 1
		}
		out[b] = float32(lvl)
	}
	return out
}

// fft runs an in-place iterative radix-2 Cooley-Tukey FFT. re and im must have
// the same power-of-two length; im is the (initially zero) imaginary part.
func fft(re, im []float64) {
	n := len(re)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for length := 2; length <= n; length <<= 1 {
		ang := -2 * math.Pi / float64(length)
		wRe, wIm := math.Cos(ang), math.Sin(ang)
		for i := 0; i < n; i += length {
			curRe, curIm := 1.0, 0.0
			for k := 0; k < length/2; k++ {
				a1 := i + k
				b1 := a1 + length/2
				tRe := re[b1]*curRe - im[b1]*curIm
				tIm := re[b1]*curIm + im[b1]*curRe
				re[b1] = re[a1] - tRe
				im[b1] = im[a1] - tIm
				re[a1] += tRe
				im[a1] += tIm
				curRe, curIm = curRe*wRe-curIm*wIm, curRe*wIm+curIm*wRe
			}
		}
	}
}

// videoMonitorScale is the number of scanline rows per C64 pixel row in CRT
// mode. The GPU composition below relies on it being 3: one dark row followed
// by two equally bright rows.
const videoMonitorScale = 3

type monitorFrame struct {
	img *image.RGBA

	// CRT mode: img is the base layer and add the additive layer.
	crt bool
	add *image.RGBA
}

const monitorBufs = 5

type guiVideoRenderer struct {
	app         *guiApp
	dev         *deviceUI
	reusableImg *imaging.ReusablePalettedImage
	lut         [16]color.NRGBA

	nativeFrames [monitorBufs]*image.RGBA
	backIdx      int

	// Video system of the last frame; the buffers below follow its height.
	standard     imaging.VideoStandard
	haveStandard bool

	// CRT layers handed to the GPU (see renderCRT) and their scratch state.
	crtBase       [monitorBufs]*image.RGBA
	crtAdd        [monitorBufs]*image.RGBA
	crtBright     *image.RGBA // bright-scanline colours of the current field
	crtPrevBright *image.RGBA // HiresMode: first field of the pair
	crtPrevDark   *image.RGBA
	crtHavePrev   bool

	// HiresMode (interlace) merge state: the C64 sends the two interlaced
	// fields as consecutive frames. prevField holds the first field of a pair;
	// when the second arrives the two are averaged per-pixel into
	// mergedFrames[backIdx] for display.
	prevField    *image.RGBA
	havePrev     bool
	mergedFrames [monitorBufs]*image.RGBA

	// CRT bloom scratch buffers (native-resolution RGB), lazily allocated.
	glowSrc []byte // thresholded bright pixels
	glowTmp []byte // separable-blur intermediate
	glowBuf []byte // blurred glow added during compose
}

func newGuiVideoRenderer(a *guiApp, dev *deviceUI) *guiVideoRenderer {
	r := &guiVideoRenderer{
		app:         a,
		dev:         dev,
		reusableImg: imaging.NewReusablePalettedImage(),
	}
	for i, c := range util.GetPalette() {
		if i >= 16 {
			break
		}
		cr, cg, cb, ca := c.RGBA()
		r.lut[i] = color.NRGBA{R: uint8(cr >> 8), G: uint8(cg >> 8), B: uint8(cb >> 8), A: uint8(ca >> 8)}
	}
	return r
}

func (r *guiVideoRenderer) Init() error                 { return nil }
func (r *guiVideoRenderer) GetRunMode() streams.RunMode { return streams.Loop }
func (r *guiVideoRenderer) GetFPS() int                 { return 50 }
func (r *guiVideoRenderer) GetContext() context.Context { return context.Background() }

func (r *guiVideoRenderer) Render(data []byte) bool {
	if !r.dev.videoActive {
		return false
	}

	palImg := r.reusableImg.Decode(data)

	if std := imaging.StandardOf(data); !r.haveStandard || std != r.standard {
		r.haveStandard, r.standard = true, std
		r.havePrev, r.crtHavePrev = false, false // never merge fields of different height
		r.app.mu.Lock()
		r.dev.videoStandard = std
		r.app.mu.Unlock()
		fmt.Printf("%s: video standard %s (%dx%d, %d fps)\n", r.dev.name, std, imaging.WIDTH, std.Lines(), std.FPS())
	}

	// CRT is strictly per-device: each device's frames are rendered with that
	// device's own toggle, independent of how many devices are streaming.
	crtOn := r.dev.crtOn

	r.backIdx = (r.backIdx + 1) % monitorBufs

	// In HiresMode the stream is interlaced: hold the first field of each pair
	// and only emit once it has been merged (per-pixel averaged) with the
	// second field.
	hires := r.dev.device.HiresMode
	var mf monitorFrame
	emit := true
	if crtOn {
		r.havePrev = false // don't pair a stale non-CRT field after a toggle
		bright, dark := r.renderCRT(palImg)
		if hires {
			emit = r.mergeHiresCRT(bright, dark)
		}
		if emit {
			base := r.crtBase[r.backIdx]
			if base == nil || base.Bounds() != bright.Bounds() {
				base = image.NewRGBA(bright.Bounds())
				r.crtBase[r.backIdx] = base
			}
			crtBaseLayer(bright, dark, base)
			mf = monitorFrame{img: base, crt: true, add: dark}
		}
	} else {
		r.crtHavePrev = false
		outFrame := r.renderNative(palImg)
		if hires {
			outFrame, emit = r.mergeHires(outFrame)
		}
		mf = monitorFrame{img: outFrame}
	}

	if emit {

		r.app.monStats.arrived.Add(1)
		r.app.mu.Lock()
		q := append(r.dev.frameQueue, mf)
		if len(q) > 3 {
			q = q[len(q)-3:]
		}
		r.dev.frameQueue = q
		r.app.mu.Unlock()
		r.app.window.Invalidate()
	}
	if r.dev.rawFrameCh != nil {
		rawCopy := make([]byte, len(data))
		copy(rawCopy, data)
		select {
		case r.dev.rawFrameCh <- rawFrameMsg{data: rawCopy, captureTime: time.Now()}:
		default:
		}
	}

	return true
}

func (r *guiVideoRenderer) renderNative(palImg *image.Paletted) *image.RGBA {
	h := palImg.Bounds().Dy()
	frame := r.nativeFrames[r.backIdx]
	if frame == nil || frame.Bounds().Dy() != h {
		frame = image.NewRGBA(image.Rect(0, 0, imaging.WIDTH, h))
		r.nativeFrames[r.backIdx] = frame
	}
	srcPix := palImg.Pix
	srcStride := palImg.Stride
	dstPix := frame.Pix
	dstStride := frame.Stride
	for y := range h {
		srcRow := y * srcStride
		dstRow := y * dstStride
		for x := range imaging.WIDTH {
			c := r.lut[srcPix[srcRow+x]&0x0F]
			off := dstRow + x*4
			dstPix[off] = c.R
			dstPix[off+1] = c.G
			dstPix[off+2] = c.B
			dstPix[off+3] = c.A
		}
	}
	return frame
}

// CRT bloom tuning.
const (
	glowThresh    = 40 // luminance above which a pixel contributes to the glow
	glowRadius    = 1  // native-resolution box-blur radius
	glowIntensity = 90 // additive glow strength, out of 256
)

// CRT mode is composited by the GPU from two native-resolution layers instead
// of a 3x upscaled frame built on the CPU. Every C64 pixel row is shown as one
// dark scanline followed by two bright ones; with D and B being the colours of
// a pixel on the dark and bright rows, the monitor panel draws
//
//  1. the base layer   B - D   (opaque, nearest filter)
//  2. the static strip          (opaque black on the dark rows only)
//  3. the additive layer  D     (drawn with additive blending)
//
// which leaves D on the dark rows and (B-D)+D = B on the bright ones.
var crtStrips = map[int]*drazui.Image{} // by picture lines (UI thread only)

// crtStrip returns the strip for a picture of the given number of lines (272
// on PAL, 240 on NTSC).
func crtStrip(lines int) *drazui.Image {
	if strip := crtStrips[lines]; strip != nil {
		return strip
	}
	// One texel per scanline, stretched over the panel: opaque black on
	// the dark row of each C64 pixel row, transparent on the bright rows.
	h := lines * videoMonitorScale
	pix := make([]byte, h*4)
	for y := 0; y < h; y += videoMonitorScale {
		pix[y*4+3] = 255
	}
	strip := &drazui.Image{Nearest: true}
	strip.Set(pix, 1, h)
	crtStrips[lines] = strip
	return strip
}

// crtRowFactors returns the scanline brightness (out of 255) of the dark and
// the bright rows.
func crtRowFactors() (dark, bright uint16) {
	const minBright = 0.45
	f := func(row int) uint16 {
		bell := float32(math.Sin(float64(float32(row)/float32(videoMonitorScale)) * math.Pi))
		return uint16((minBright + (1.0-minBright)*bell) * 255)
	}
	return f(0), f(1)
}

// renderCRT computes the colours of palImg on the bright and the dark
// scanlines (scanline attenuation plus phosphor glow), both at native
// resolution. bright is a scratch image that is overwritten by the next call;
// dark is a ring buffer with alpha 0, ready to be used as the additive layer.
func (r *guiVideoRenderer) renderCRT(palImg *image.Paletted) (bright, dark *image.RGBA) {
	const w = imaging.WIDTH
	h := palImg.Bounds().Dy() // 272 on PAL, 240 on NTSC

	if r.crtBright == nil || r.crtBright.Bounds().Dy() != h {
		r.crtBright = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	bright = r.crtBright
	dark = r.crtAdd[r.backIdx]
	if dark == nil || dark.Bounds().Dy() != h {
		dark = image.NewRGBA(image.Rect(0, 0, w, h))
		r.crtAdd[r.backIdx] = dark
	}

	srcPix := palImg.Pix
	srcStride := palImg.Stride

	// Build a thresholded "bright pixels" buffer at native resolution and blur
	// it; bright areas (text/graphics) then bleed a soft halo into the dark
	// scanline gaps, the classic CRT phosphor glow.
	if len(r.glowSrc) != w*h*3 {
		r.glowSrc = make([]byte, w*h*3)
		r.glowTmp = make([]byte, w*h*3)
		r.glowBuf = make([]byte, w*h*3)
	}
	// Glow contribution and scanline-attenuated colour depend only on the
	// palette index (16 values), so both are tabulated per frame instead of
	// being recomputed for every pixel.
	const span = 255 - glowThresh
	fDark, fBright := crtRowFactors()
	var glowLUT [16][3]byte
	var attDark, attBright [16][3]uint16
	for i, c := range r.lut {
		lum := (int(c.R)*54 + int(c.G)*183 + int(c.B)*19) >> 8
		if lum > glowThresh {
			wgt := lum - glowThresh // 0..span
			glowLUT[i] = [3]byte{byte(int(c.R) * wgt / span), byte(int(c.G) * wgt / span), byte(int(c.B) * wgt / span)}
		}
		attDark[i] = [3]uint16{uint16(c.R) * fDark / 255, uint16(c.G) * fDark / 255, uint16(c.B) * fDark / 255}
		attBright[i] = [3]uint16{uint16(c.R) * fBright / 255, uint16(c.G) * fBright / 255, uint16(c.B) * fBright / 255}
	}
	for y := range h {
		srcRow := y * srcStride
		for x := range w {
			g := &glowLUT[srcPix[srcRow+x]&0x0F]
			o := (y*w + x) * 3
			r.glowSrc[o], r.glowSrc[o+1], r.glowSrc[o+2] = g[0], g[1], g[2]
		}
	}
	boxBlurRGB(r.glowSrc, r.glowTmp, r.glowBuf, w, h, glowRadius)

	for y := range h {
		src := srcPix[y*srcStride : y*srcStride+w]
		glow := r.glowBuf[y*w*3 : (y+1)*w*3]
		bRow := bright.Pix[y*bright.Stride : y*bright.Stride+w*4]
		dRow := dark.Pix[y*dark.Stride : y*dark.Stride+w*4]
		for x, p := range src {
			idx := p & 0x0F
			ab, ad := &attBright[idx], &attDark[idx]
			g := glow[x*3 : x*3+3 : x*3+3]
			bp := bRow[x*4 : x*4+4 : x*4+4]
			dp := dRow[x*4 : x*4+4 : x*4+4]
			for ch := range 3 {
				add := int(g[ch]) * glowIntensity >> 8
				bp[ch] = clamp8(int(ab[ch]) + add)
				dp[ch] = clamp8(int(ad[ch]) + add)
			}
			bp[3] = 255
			dp[3] = 0 // alpha 0 + colour = additive under premultiplied blending
		}
	}
	return bright, dark
}

// crtBaseLayer writes the base layer (bright minus dark) for the given
// bright/dark scanline colours into dst.
func crtBaseLayer(bright, dark, dst *image.RGBA) {
	bp, dp, out := bright.Pix, dark.Pix, dst.Pix
	for i := 0; i+3 < len(out) && i+3 < len(bp) && i+3 < len(dp); i += 4 {
		for ch := range 3 {
			if b, d := bp[i+ch], dp[i+ch]; b > d {
				out[i+ch] = b - d
			} else {
				out[i+ch] = 0
			}
		}
		out[i+3] = 255
	}
}

// mergeHiresCRT is the HiresMode (interlace) merge for CRT mode: the first
// field of a pair is stored (returns false); the second is averaged with it in
// place (returns true), which equals averaging the two composited pictures.
func (r *guiVideoRenderer) mergeHiresCRT(bright, dark *image.RGBA) bool {
	if r.crtPrevBright == nil || r.crtPrevBright.Bounds() != bright.Bounds() {
		r.crtHavePrev = false
		r.crtPrevBright = image.NewRGBA(bright.Bounds())
		r.crtPrevDark = image.NewRGBA(dark.Bounds())
	}
	if !r.crtHavePrev {
		copy(r.crtPrevBright.Pix, bright.Pix)
		copy(r.crtPrevDark.Pix, dark.Pix)
		r.crtHavePrev = true
		return false
	}
	averageRGBA(r.crtPrevBright, bright, bright)
	averageRGBA(r.crtPrevDark, dark, dark)
	r.crtHavePrev = false
	return true
}

// crtComposite rebuilds the full CRT picture (3x size, scanlines and glow
// baked in) from the two GPU layers, for screenshots.
func crtComposite(base, add *image.RGBA) *image.RGBA {
	const scale = videoMonitorScale
	b := base.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w*scale, h*scale))
	for y := range h {
		for x := range w {
			bo := base.PixOffset(b.Min.X+x, b.Min.Y+y)
			ao := add.PixOffset(b.Min.X+x, b.Min.Y+y)
			var dark, bright [4]byte
			for ch := range 3 {
				dark[ch] = add.Pix[ao+ch]
				bright[ch] = clamp8(int(base.Pix[bo+ch]) + int(add.Pix[ao+ch]))
			}
			dark[3], bright[3] = 255, 255
			for sy := range scale {
				px := &bright
				if sy == 0 {
					px = &dark
				}
				row := out.Pix[(y*scale+sy)*out.Stride+x*scale*4:]
				for sx := range scale {
					copy(row[sx*4:sx*4+4], px[:])
				}
			}
		}
	}
	return out
}
func clamp8(v int) byte {
	if v > 255 {
		return 255
	}
	return byte(v)
}

// boxBlurRGB runs a separable box blur of the given radius over an RGB buffer,
// using tmp as the horizontal-pass scratch and writing the result to dst.
func boxBlurRGB(src, tmp, dst []byte, w, h, radius int) {
	div := 2*radius + 1
	// div is not a compile-time constant, so "sum / div" would be a real
	// hardware division for every channel of every pixel (the dominant cost of
	// the CRT path). Tabulate the quotient for every possible window sum.
	var divArr [255*9 + 1]byte
	divLUT := divArr[:]
	if n := 255*div + 1; n > len(divLUT) {
		divLUT = make([]byte, n)
	}
	for i := range 255*div + 1 {
		divLUT[i] = byte(i / div)
	}
	// Horizontal pass: src -> tmp
	for y := range h {
		row := y * w * 3
		for x := range w {
			var sr, sg, sb int
			for k := -radius; k <= radius; k++ {
				xx := x + k
				if xx < 0 {
					xx = 0
				} else if xx >= w {
					xx = w - 1
				}
				o := row + xx*3
				sr += int(src[o])
				sg += int(src[o+1])
				sb += int(src[o+2])
			}
			o := row + x*3
			tmp[o] = divLUT[sr]
			tmp[o+1] = divLUT[sg]
			tmp[o+2] = divLUT[sb]
		}
	}
	// Vertical pass: tmp -> dst
	for y := range h {
		for x := range w {
			var sr, sg, sb int
			for k := -radius; k <= radius; k++ {
				yy := y + k
				if yy < 0 {
					yy = 0
				} else if yy >= h {
					yy = h - 1
				}
				o := (yy*w + x) * 3
				sr += int(tmp[o])
				sg += int(tmp[o+1])
				sb += int(tmp[o+2])
			}
			o := (y*w + x) * 3
			dst[o] = divLUT[sr]
			dst[o+1] = divLUT[sg]
			dst[o+2] = divLUT[sb]
		}
	}
}

// mergeHires implements the interlace merge for HiresMode. The first field of
// each pair is stored and nothing is emitted (emit=false); when the second
// field arrives the two are averaged per pixel into a fresh ring buffer that is
// returned for display (emit=true). A change in frame bounds (e.g. CRT being
// toggled) resets the pairing so mismatched buffers are never blended.
func (r *guiVideoRenderer) mergeHires(cur *image.RGBA) (*image.RGBA, bool) {
	b := cur.Bounds()
	if r.prevField == nil || r.prevField.Bounds() != b {
		r.prevField = image.NewRGBA(b)
		copy(r.prevField.Pix, cur.Pix)
		r.havePrev = true
		return cur, false
	}
	if !r.havePrev {
		copy(r.prevField.Pix, cur.Pix)
		r.havePrev = true
		return cur, false
	}
	out := r.mergedFrames[r.backIdx]
	if out == nil || out.Bounds() != b {
		out = image.NewRGBA(b)
		r.mergedFrames[r.backIdx] = out
	}
	averageRGBA(r.prevField, cur, out)
	r.havePrev = false
	return out, true
}

// averageRGBA writes the per-channel average of a and b into dst. All three
// must share identical bounds (and therefore stride and pixel length).
func averageRGBA(a, b, dst *image.RGBA) {
	ap, bp, dp := a.Pix, b.Pix, dst.Pix
	for i := range dp {
		dp[i] = byte((int(ap[i]) + int(bp[i])) >> 1)
	}
}

func (a *guiApp) startVideo(dev *deviceUI) {
	if dev.videoActive {
		return
	}
	dev.videoActive = true
	streams.VideoStart(dev.device)

	reader := &streams.VideoReader{
		Device:   dev.device,
		Renderer: newGuiVideoRenderer(a, dev),
	}
	go reader.Read()
}

func (a *guiApp) stopVideo(dev *deviceUI) {
	if !dev.videoActive {
		return
	}
	dev.videoActive = false
	streams.VideoStop(dev.device)
	a.mu.Lock()
	dev.frameQueue = nil
	dev.shownFrame = monitorFrame{}
	a.mu.Unlock()
}

func (a *guiApp) startRecording(dev *deviceUI) {
	if dev.recording {
		return
	}

	recordMode := "both"
	if !dev.videoMonitor {
		recordMode = "audio"
	} else if !dev.audioMonitor {
		recordMode = "video"
	} else if config.GetConfig().RecordSplit {
		recordMode = streams.RecordSplit
	}

	recordPath := fmt.Sprintf("%sstream_%s.mp4",
		config.GetConfig().RecordingFolder,
		time.Now().Format("2006-01-02_15-04-05"))

	standard := a.videoStandard(dev)
	renderer := &streams.StreamRenderer{
		ScaleFactor: 100,
		Fps:         standard.FPS(),
		LogLevel:    config.GetConfig().LogLevel,
		RecordPath:  recordPath,
		RecordMode:  recordMode,
		Standard:    standard,
	}

	if err := renderer.Init(); err != nil {
		fmt.Printf("Recording init failed: %v\n", err)
		return
	}
	renderer.SetOverlay(dev.overlayOn)
	renderer.SetCrt(dev.crtMode != crtOff)

	a.mu.Lock()
	dev.recRenderer = renderer
	a.mu.Unlock()
	dev.recording = true
	a.ensureRawFrameCh(dev)

	fmt.Printf("Recording started: %s (mode: %s)\n", recordPath, recordMode)
}

// videoStandard returns the video system last seen on the device's monitor
// stream (PAL until a frame has arrived).
func (a *guiApp) videoStandard(dev *deviceUI) imaging.VideoStandard {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return dev.videoStandard
}

func (a *guiApp) ensureRawFrameCh(dev *deviceUI) {
	if dev.rawFrameCh != nil {
		return
	}
	dev.rawFrameCh = make(chan rawFrameMsg, 4)
	go func() {
		for msg := range dev.rawFrameCh {
			a.mu.RLock()
			rec := dev.recRenderer
			cast := dev.castRenderer
			a.mu.RUnlock()
			if rec != nil {
				rec.RenderAt(msg.data, msg.captureTime)
			}
			if cast != nil {
				cast.RenderAt(msg.data, msg.captureTime)
			}
		}
	}()
}

func (a *guiApp) stopRawFrameCh(dev *deviceUI) {
	if dev.rawFrameCh != nil && !dev.recording && !dev.casting {
		close(dev.rawFrameCh)
		dev.rawFrameCh = nil
	}
}

func (a *guiApp) startCasting(dev *deviceUI) {
	if dev.casting {
		return
	}

	targets := config.GetConfig().StreamingTargets
	url, ok := targets["twitch"]
	if !ok {
		fmt.Println("No 'twitch' streaming target configured")
		return
	}
	targetName := "twitch"

	source := dev.castSource
	if source == "" {
		source = streams.SourceUltimate
	}

	standard := a.videoStandard(dev)
	renderer := &streams.StreamRenderer{
		ScaleFactor: 100,
		Fps:         standard.FPS(),
		Url:         url,
		LogLevel:    config.GetConfig().LogLevel,
		Source:      source,
		WindowTitle: dev.castWindowTitle,
		Standard:    standard,
	}

	if err := renderer.Init(); err != nil {
		fmt.Printf("Cast init failed: %v\n", err)
		return
	}
	renderer.SetOverlay(dev.overlayOn)
	renderer.SetCrt(dev.crtMode != crtOff)

	a.mu.Lock()
	dev.castRenderer = renderer
	a.mu.Unlock()
	dev.casting = true
	a.ensureRawFrameCh(dev)
	fmt.Printf("Casting started to %s (%s)\n", targetName, url)
}

func (a *guiApp) stopCasting(dev *deviceUI) {
	if !dev.casting || dev.castRenderer == nil {
		return
	}
	dev.casting = false
	renderer := dev.castRenderer
	a.mu.Lock()
	dev.castRenderer = nil
	a.mu.Unlock()
	a.stopRawFrameCh(dev)
	renderer.Shutdown()
	fmt.Println("Casting stopped")
}

func (a *guiApp) stopRecording(dev *deviceUI) {
	if !dev.recording || dev.recRenderer == nil {
		return
	}
	dev.recording = false
	renderer := dev.recRenderer
	a.mu.Lock()
	dev.recRenderer = nil
	a.mu.Unlock()
	a.stopRawFrameCh(dev)
	renderer.Shutdown()
	fmt.Println("Recording stopped")
}

func (a *guiApp) startAudioReader(dev *deviceUI) {
	if dev.audioPlaying {
		return
	}
	dev.audioPlaying = true
	dev.audioStopCh = make(chan struct{})
	devIdx := a.indexOf(dev)
	var lastWaveform time.Time
	audioReader := streams.AudioReader{
		Device:       dev.device,
		AudioContext: a.otoCtx,
		StopChan:     dev.audioStopCh,
		// Only the selected device is audible; others still read & forward
		// audio (waveform, recording, casting) but play silently.
		ShouldPlay: func() bool { return a.isSelected(devIdx) },
		Renderer: func(data []byte) {

			a.mu.RLock()
			rec := dev.recRenderer
			cast := dev.castRenderer
			a.mu.RUnlock()
			if rec != nil {
				rec.WriteAudio(data)
			}
			if cast != nil {
				cast.WriteAudio(data)
			}

			if time.Since(lastWaveform) >= 33*time.Millisecond {
				lastWaveform = time.Now()
				wf := make([]byte, len(data))
				copy(wf, data)
				a.mu.Lock()
				dev.waveform = wf
				a.mu.Unlock()
				a.window.Invalidate()
			}
		},
	}
	go audioReader.Read()
}

func (a *guiApp) stopAudioReader(dev *deviceUI) {
	if !dev.audioPlaying {
		return
	}
	dev.audioPlaying = false
	if dev.audioStopCh != nil {
		close(dev.audioStopCh)
		dev.audioStopCh = nil
	}
	a.mu.Lock()
	dev.waveform = nil
	a.mu.Unlock()
}

func (a *guiApp) startAudio(dev *deviceUI) {
	dev.device.AudioChannel = make(chan struct{})
	streams.AudioStart(dev.device)

	if dev.audioMonitor {
		a.startAudioReader(dev)
	}
	fmt.Printf("stream on %s started\n", dev.name)

	if dev.videoMonitor {
		a.startVideo(dev)
	}
}

func (a *guiApp) stopAudio(dev *deviceUI) {
	a.stopCasting(dev)
	a.stopRecording(dev)
	if dev.videoActive {
		a.stopVideo(dev)
	}
	a.stopAudioReader(dev)

	if dev.device.AudioChannel != nil {
		fmt.Printf("stream on %s stopped\n", dev.name)
		close(dev.device.AudioChannel)
		dev.device.AudioChannel = nil
	}
	streams.AudioStop(dev.device)
}
