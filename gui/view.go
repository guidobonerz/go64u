package gui

import (
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"time"

	"drazil.de/go64u/commands"
	"drazil.de/go64u/config"
	"drazil.de/go64u/imaging"
	"drazil.de/go64u/streams"
	"drazil.de/go64u/util"

	drazui "github.com/guidobonerz/drazui_go"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var (
	colorBackground   = drazui.Hex(0x1e1e1e)
	colorText         = drazui.Hex(0xdcdcdc)
	colorActive       = drazui.Hex(0x67ff45)
	colorInactive     = drazui.Hex(0xffffff)
	colorToggleOff    = drazui.Hex(0x787878)
	colorStrike       = drazui.Hex(0xfe0000)
	colorHoverWhite   = drazui.Hex(0x96ff82)
	colorHoverGray    = drazui.Hex(0x00a000)
	colorWaveformBg   = drazui.Hex(0x000000)
	colorWaveformFg   = drazui.Hex(0xffffff)
	colorSpectrumBar  = drazui.Hex(0x00d200)
	colorSpectrumPeak = drazui.Hex(0xffdc00)
	colorSeparator    = drazui.Hex(0x505050)
	colorCardBg       = drazui.Hex(0x2d2d2d)
	colorButtonBg     = drazui.Hex(0x464646)
	colorRecording    = drazui.Hex(0xff2828)
	colorCasting      = drazui.Hex(0xffd700)

	iconPlay          = drazui.NewIcon(icons.AVPlayArrow)
	iconStop          = drazui.NewIcon(icons.AVStop)
	iconMusic         = drazui.NewIcon(icons.AVVolumeUp)
	iconMute          = drazui.NewIcon(icons.AVVolumeOff)
	iconEye           = drazui.NewIcon(icons.ActionVisibility)
	iconEyeOff        = drazui.NewIcon(icons.ActionVisibilityOff)
	iconRecord        = drazui.NewIcon(icons.AVFiberManualRecord)
	iconCast          = drazui.NewIcon(icons.HardwareCast)
	iconCastConnected = drazui.NewIcon(icons.HardwareCastConnected)
	iconOverlay       = drazui.NewIcon(icons.MapsLayers)
	iconOverlayOff    = drazui.NewIcon(icons.MapsLayersClear)
	iconCamera        = drazui.NewIcon(icons.ImagePhotoCamera)
	iconCameraMenu    = drazui.NewIcon(icons.AVVideocam)
	iconSource        = drazui.NewIcon(icons.HardwareDesktopWindows)
	iconCrt           = drazui.NewIcon(icons.HardwareTV)
	iconPause         = drazui.NewIcon(icons.AVPause)
	iconReset         = drazui.NewIcon(icons.NavigationRefresh)
	iconPower         = drazui.NewIcon(icons.ActionPowerSettingsNew)
	iconKeyboard      = drazui.NewIcon(icons.HardwareKeyboard)
	iconExpand        = drazui.NewIcon(icons.NavigationFullscreen)
	iconExpandExit    = drazui.NewIcon(icons.NavigationFullscreenExit)
	iconSidebarFold   = drazui.NewIcon(icons.NavigationChevronLeft)
	iconSidebarUnfold = drazui.NewIcon(icons.NavigationChevronRight)
	iconScan          = drazui.NewIcon(icons.ActionSearch)
	iconMenu          = drazui.NewIcon(icons.NavigationMenu)
)

// Layout metrics, in logical units.
const (
	viewInset    = 10
	viewGap      = 10
	viewBorder   = 2
	viewToolbarH = 60
	viewCardsW   = 280
	viewFoldedW  = 24 // folded sidebar: the fold button only
	viewFooterH  = 20
	viewKbUnit   = 25
	viewKbRows   = 7
)

// doubleClickTime is the longest pause between the two clicks of a double
// click.
const doubleClickTime = 400 * time.Millisecond

func Run() {
	a := newApp()
	go a.onlineCheckLoop()
	if !config.GetConfig().DisableAutoScan {
		a.startScan()
	}

	// Redraw the camera thumbnails when active cameras produce new frames.
	streams.SetCameraFrameCallback(func() { a.window.Invalidate() })

	a.window.Run(a.frame)
	os.Exit(0)
}

// computeTargetSize computes the window size. deviceCount controls whether the
// left device-card column is reserved (hidden for a single device); monitorPanels
// is the number of panels actually shown in the monitor grid, which is 1 in
// expansion mode and therefore drives the grid (and window) height.
// sidebarFolded shrinks that column to the fold-button strip.
func computeTargetSize(kb *VirtualKeyboard, deviceCount, monitorPanels int, keyboardVisible, sidebarFolded bool) (w, h float32) {
	const defaultW = 800

	// With a single configured device the left device-card column is hidden, so
	// it must not be reserved in the window width either.
	var leftW float32 = viewCardsW + viewGap
	if sidebarFolded {
		leftW = viewFoldedW + viewGap
	}
	if deviceCount <= 1 {
		leftW = 0
	}
	rightW := defaultW - 2*viewInset - leftW
	if kb != nil {
		rightW = max(rightW, kb.MaxWidth())
	}
	w = max(2*viewInset+leftW+rightW, defaultW)

	// inset, toolbar, gap, [monitors], [keyboard], gap, separator, gap, footer, inset
	h = 2*viewInset + viewToolbarH + viewGap + viewGap + 1 + 4 + viewFooterH
	if monitorPanels > 0 {
		cols, rows := monitorGrid(monitorPanels)
		cellW := (rightW - float32(cols-1)*viewGap) / float32(cols)
		cellH := cellW * imaging.HEIGHT / imaging.WIDTH
		h += float32(rows)*cellH + float32(rows-1)*viewGap
	}
	if keyboardVisible {
		h += viewGap + viewKbRows*viewKbUnit
	}
	return w, h
}

func (a *guiApp) syncWindowSize() {
	// Size to the panels actually shown: in expansion mode the single full-width
	// monitor is taller than the grid, so the window must grow to fit it. The
	// device-card column stays reserved based on the device count.
	a.mu.RLock()
	deviceCount := len(a.devices)
	monitorPanels := len(a.monitorPanelsLocked())
	a.mu.RUnlock()
	w, h := computeTargetSize(a.keyboard, deviceCount, monitorPanels, a.keyboardShown(), a.sidebarFolded)
	if w == a.lastWindowW && h == a.lastWindowH {
		return
	}
	a.lastWindowW = w
	a.lastWindowH = h
	a.window.SetSize(w, h)
}

// frame builds the whole UI; it runs on the main thread for every frame.
func (a *guiApp) frame(ui *drazui.Ui) {
	a.now = time.Now()
	a.adoptFoundDevices()
	a.syncWindowSize()

	// While a device is being renamed the keyboard types its name (see
	// viewCards) instead of going to the C64.
	if !a.renaming {
		for _, k := range ui.Input.Keys {
			a.keyboard.HandlePhysicalKey(k)
		}
	}
	a.dropHits = a.dropHits[:0]

	size := ui.Size()
	root := drazui.R(0, 0, size.X, size.Y).Inset(viewInset)
	toolbar := root.CutTop(viewToolbarH)
	root.CutTop(viewGap)
	footer := root.CutBottom(viewFooterH)
	root.CutBottom(4)
	separator := root.CutBottom(1)
	root.CutBottom(viewGap)

	a.hint = ""
	a.viewToolbar(ui, toolbar)
	// Hide the device-card column when only one device is configured; there is
	// nothing to switch between and the monitor uses the full width instead.
	if len(a.devices) > 1 {
		sidebarW := float32(viewCardsW)
		if a.sidebarFolded {
			sidebarW = viewFoldedW
		}
		a.viewCards(ui, root.CutLeft(sidebarW))
		root.CutLeft(viewGap)
	}
	a.viewMonitors(ui, &root)
	if a.keyboardShown() {
		root.CutTop(viewGap)
		a.keyboard.Draw(ui, drazui.Vec{X: root.X, Y: root.Y}, a.c64Font)
	}
	ui.Fill(separator, colorSeparator)
	ui.TextIn(footer.Inset(2), drazui.Left, nil, 13, a.hint, colorToggleOff)

	// Files dropped on a monitor panel go to that device, others to the
	// selected one. With shift held a disk image is only mounted.
	for _, name := range ui.Input.Dropped {
		devIdx := -1
		for _, h := range a.dropHits {
			if h.rect.Contains(ui.Mouse()) {
				devIdx = h.devIdx
				break
			}
		}
		go a.handleDrop(devIdx, name, ui.Input.Shift)
	}

	a.frameStats(time.Since(a.now))
}

// frameStats logs the UI build time once per second (LogLevel: debug).
func (a *guiApp) frameStats(d time.Duration) {
	s := &a.monStats
	s.frames++
	s.frameSum += d
	s.frameMax = max(s.frameMax, d)
	if a.now.Sub(s.frameReport) < time.Second {
		return
	}
	if debugLogEnabled() && !s.frameReport.IsZero() {
		fmt.Printf("[frame] n=%d layout avg=%.2fms max=%.2fms\n", s.frames,
			float64(s.frameSum.Microseconds())/float64(s.frames)/1000.0,
			float64(s.frameMax.Microseconds())/1000.0)
	}
	s.frames, s.frameSum, s.frameMax, s.frameReport = 0, 0, 0, a.now
}

// panel draws a card background with a border.
func panel(ui *drazui.Ui, r drazui.Rect, border drazui.Color) {
	ui.Fill(r, colorCardBg)
	ui.Border(r, viewBorder, border)
}

// tool is a toolbar icon button. A disabled one is gray and ignores clicks;
// hovering any of them shows hint in the footer.
func (a *guiApp) tool(ui *drazui.Ui, id string, box drazui.Rect, ic *drazui.Icon, enabled bool, col, hover drazui.Color, hint string) drazui.Resp {
	if !enabled {
		ui.Icon(ic, box, colorToggleOff)
		if ui.Hovered(box) {
			a.hint = hint
		}
		return drazui.Resp{}
	}
	resp := ui.IconButton(id, box, ic, col, hover)
	if resp.Hovered {
		a.hint = hint
	}
	return resp
}

// stateIcon picks icon and colors of a toggle that only matters while the
// stream is running: white when on, gray when off or when nothing streams.
func stateIcon(on, streamActive bool, iconOn, iconOff *drazui.Icon) (ic *drazui.Icon, col, hover drazui.Color) {
	switch {
	case !streamActive:
		return iconOff, colorToggleOff, colorToggleOff
	case on:
		return iconOn, colorInactive, colorHoverWhite
	}
	return iconOff, colorToggleOff, colorHoverGray
}

// actionColor is the color of a plain action button, green when highlighted.
func actionColor(highlighted bool) drazui.Color {
	if highlighted {
		return colorActive
	}
	return colorInactive
}

func (a *guiApp) viewToolbar(ui *drazui.Ui, r drazui.Rect) {
	if a.selectedIdx < 0 || a.selectedIdx >= len(a.devices) {
		return
	}
	dev := &a.devices[a.selectedIdx]
	enabled := dev.online

	panel(ui, r, colorSeparator)
	r = r.Inset(viewInset)

	// next cuts the box of the next button off the left and leaves a gap.
	next := func(size, gap float32) drazui.Rect {
		box := r.CutLeft(size).Centered(size, size)
		r.CutLeft(gap)
		return box
	}
	powerBox := r.CutRight(28)
	r.CutRight(6)
	resetBox := r.CutRight(28)
	r.CutRight(6)
	menuBox := r.CutRight(28)
	r.CutRight(10)
	scanBox := r.CutRight(28)
	r.CutRight(10)

	ic, col := iconPlay, colorActive
	if dev.active {
		ic, col = iconStop, colorStrike
	}
	if a.tool(ui, "toggle", next(40, 6), ic, enabled, col, col, "Start / stop the Ultimate stream").Clicked {
		dev.active = !dev.active
		if dev.active {
			a.startAudio(dev)
		} else {
			a.stopAudio(dev)
		}
	}

	if a.tool(ui, "pause", next(28, 10), iconPause, enabled, actionColor(dev.paused), colorHoverWhite, "Pause / resume the machine").Clicked {
		dev.paused = !dev.paused
		if dev.paused {
			commands.Pause()
		} else {
			commands.Resume()
		}
	}

	if a.tool(ui, "keyboard", next(28, 10), iconKeyboard, a.anyOnline(), actionColor(a.keyboardVisible), colorHoverWhite, "Toggle virtual keyboard").Clicked {
		a.keyboardVisible = !a.keyboardVisible
	}

	ic, col, hover := stateIcon(dev.audioMonitor, dev.active, iconMusic, iconMute)
	if a.tool(ui, "audio", next(28, 6), ic, enabled, col, hover, "Toggle local audio monitoring").Clicked {
		dev.audioMonitor = !dev.audioMonitor
		if dev.active {
			if dev.audioMonitor && !dev.audioPlaying {
				a.startAudioReader(dev)
			} else if !dev.audioMonitor && dev.audioPlaying {
				a.stopAudioReader(dev)
			}
		}
	}

	ic, col, hover = stateIcon(dev.videoMonitor, dev.active, iconEye, iconEyeOff)
	if a.tool(ui, "video", next(28, 6), ic, enabled, col, hover, "Toggle local video monitoring").Clicked {
		dev.videoMonitor = !dev.videoMonitor
		if dev.active {
			if dev.videoMonitor && !dev.videoActive {
				a.startVideo(dev)
			} else if !dev.videoMonitor && dev.videoActive {
				a.stopVideo(dev)
			}
		}
	}

	ic, col, hover = stateIcon(true, dev.active, iconCamera, iconCamera)
	if a.tool(ui, "snapshot", next(28, 6), ic, enabled, col, hover, "Take a screenshot").Clicked && dev.active {
		a.snapshot(dev)
	}

	ic, col, hover = stateIcon(true, dev.active, iconRecord, iconRecord)
	if dev.active && dev.recording {
		col, hover = colorRecording, colorRecording
	}
	if a.tool(ui, "record", next(28, 6), ic, enabled, col, hover, "Record the stream to a file").Clicked && dev.active {
		if !dev.recording {
			a.startRecording(dev)
		} else {
			a.stopRecording(dev)
		}
	}

	ic, col, hover = iconCast, colorInactive, colorHoverWhite
	if dev.casting {
		ic, col, hover = iconCastConnected, colorCasting, colorCasting
	}
	if a.tool(ui, "cast", next(28, 6), ic, enabled, col, hover, "Cast the stream to a streaming platform").Clicked && dev.active {
		if !dev.casting {
			a.startCasting(dev)
		} else {
			a.stopCasting(dev)
		}
	}

	// Always interactive (like the camera menu): the cast source is picked
	// before casting, independent of online state.
	a.viewSourceMenu(ui, dev, next(28, 6))

	ic, col, hover = stateIcon(dev.overlayOn, dev.active, iconOverlay, iconOverlayOff)
	if a.tool(ui, "overlay", next(28, 6), ic, enabled, col, hover, "Toggle overlay image on cast / recording").Clicked {
		dev.overlayOn = !dev.overlayOn
		if dev.castRenderer != nil {
			dev.castRenderer.SetOverlay(dev.overlayOn)
		}
		if dev.recRenderer != nil {
			dev.recRenderer.SetOverlay(dev.overlayOn)
		}
	}

	a.viewCameraMenu(ui, next(28, 6))

	ic, col, hover = stateIcon(dev.crtMode != crtOff, dev.active, iconCrt, iconCrt)
	if a.tool(ui, "crt", next(28, 6), ic, enabled, col, hover,
		"CRT effect: "+crtModeNames[dev.crtMode]+" (click for off / lite / CRT / TV; cast and recording use CRT)").Clicked {
		dev.setCrtMode((dev.crtMode + 1) % crtModes)
	}

	// View-only toggle: always enabled and white; the icon reflects the
	// current expand state.
	ic = iconExpand
	if a.expanded {
		ic = iconExpandExit
	}
	if a.tool(ui, "expand", next(28, 10), ic, true, colorInactive, colorHoverWhite, "Expand the selected monitor to full size").Clicked {
		a.expanded = !a.expanded
	}

	// Not tied to the selected device. Green while a scan is running; a click
	// then does nothing (startScan ignores it).
	scanning := a.scanning.Load()
	scanHover := colorHoverWhite
	if scanning {
		scanHover = colorActive
	}
	if a.tool(ui, "scan", scanBox, iconScan, true, actionColor(scanning), scanHover, "Scan the local network for Ultimate devices").Clicked {
		a.startScan()
	}
	if a.tool(ui, "menu", menuBox, iconMenu, enabled, colorInactive, colorHoverWhite, "Toggle the Ultimate menu").Clicked {
		go commands.ToggleMenu()
	}
	if a.tool(ui, "reset", resetBox, iconReset, enabled, colorInactive, colorHoverWhite, "Reset the machine").Clicked {
		commands.Reset()
	}
	if a.tool(ui, "poweroff", powerBox, iconPower, enabled, colorInactive, colorHoverWhite, "Power off the machine").Clicked {
		if dev.casting {
			a.stopCasting(dev)
		}
		if dev.recording {
			a.stopRecording(dev)
		}
		if dev.videoActive {
			a.stopVideo(dev)
		}
		if dev.active {
			a.stopAudio(dev)
		}
		// Clear active so that when the device powers back on the online
		// check sees an inactive device and re-triggers autostart. Without
		// this, active stays true, the autostart gate (!active) fails, and
		// the test card stays up instead of the resumed video.
		dev.active = false
		commands.PowerOff()
		dev.online = false
		dev.lastChecked = time.Now()
	}

	a.viewAnalyzer(ui, dev, r.Centered(r.W, 40))
}

// viewCameraMenu is the camera dropdown button; clicking it opens a floating
// panel of checkboxes to activate/deactivate each configured camera.
func (a *guiApp) viewCameraMenu(ui *drazui.Ui, box drazui.Rect) {
	names := streams.CameraNames()
	ic, col, hover := stateIcon(a.cameraMenuOpen, true, iconCameraMenu, iconCameraMenu)
	btn := a.tool(ui, "cameras", box, ic, len(names) > 0, col, hover, "Activate / deactivate cameras")
	if btn.Clicked {
		a.cameraMenuOpen = !a.cameraMenuOpen
	}
	if !a.cameraMenuOpen {
		return
	}
	const rowH = 26
	r := drazui.R(box.X, box.Bottom()+4, 220, float32(len(names))*rowH+16)
	outside := ui.Popup(r, func() {
		rows := r.Inset(8)
		for _, name := range names {
			on := streams.CameraActive(name)
			if ui.Checkbox(rows.CutTop(rowH), name, &on) {
				streams.SetCameraActive(name, on)
			}
		}
	})
	if outside && !btn.Hovered {
		a.cameraMenuOpen = false
	}
}

// viewSourceMenu is the toolbar button that opens the cast-source picker
// (Ultimate / Screen / a specific window). Selecting a source while casting
// restarts the cast on the new source.
func (a *guiApp) viewSourceMenu(ui *drazui.Ui, dev *deviceUI, box drazui.Rect) {
	ic, col, hover := stateIcon(dev.sourceMenuOpen, true, iconSource, iconSource)
	btn := a.tool(ui, "source", box, ic, true, col, hover, "Choose cast source: Ultimate, screen, or a window")
	if btn.Clicked {
		dev.sourceMenuOpen = !dev.sourceMenuOpen
		if dev.sourceMenuOpen {
			// Enumerate windows OFF the UI thread: GetWindowText sends a
			// synchronous WM_GETTEXT to same-process windows, which would wait
			// for the event loop that is busy right here. The popup opens
			// immediately with Ultimate/Screen and fills in the window list
			// when the scan returns.
			go func() {
				ws := streams.ListWindows()
				a.mu.Lock()
				dev.sourceWindows = ws
				a.mu.Unlock()
				a.window.Invalidate()
			}()
		}
	}
	if !dev.sourceMenuOpen {
		return
	}

	a.mu.RLock()
	items := buildSourceItems(dev.sourceWindows)
	a.mu.RUnlock()

	// Bound the popup height and scroll when there are many windows, otherwise a
	// long list runs off the bottom of the app window and entries (e.g. VS Code)
	// become unreachable.
	const maxVisible, rowH = 12, 26
	r := drazui.R(box.X, box.Bottom()+4, 340, float32(min(len(items), maxVisible))*rowH+16)
	outside := ui.Popup(r, func() {
		list := r.Inset(8)
		ui.Scroll("sources", list, float32(len(items))*rowH, func(y float32) {
			for i, it := range items {
				row := drazui.R(list.X, y+float32(i)*rowH, list.W-8, rowH)
				ui.PushID(i)
				clicked := ui.Selectable(row, it.label, dev.sourceMatches(it))
				ui.PopID()
				if !clicked {
					continue
				}
				changed := !dev.sourceMatches(it)
				dev.castSource = it.source
				dev.castWindowTitle = it.window
				dev.sourceMenuOpen = false
				if changed && dev.casting {
					a.stopCasting(dev)
					a.startCasting(dev)
				}
			}
		})
	})
	if outside && !btn.Hovered {
		dev.sourceMenuOpen = false
	}
}

// viewCards draws the device cards and, below them, live previews of the
// active cameras. Clicking a card selects its device.
func (a *guiApp) viewCards(ui *drazui.Ui, r drazui.Rect) {
	// The chevron at the top right folds the sidebar to a narrow strip.
	fold := r.CutTop(viewFoldedW)
	ic := iconSidebarFold
	if a.sidebarFolded {
		ic = iconSidebarUnfold
	}
	if a.tool(ui, "sidebar", fold.CutRight(viewFoldedW), ic, true, colorInactive, colorHoverWhite, "Fold / unfold the sidebar").Clicked {
		a.sidebarFolded = !a.sidebarFolded
	}
	if a.sidebarFolded {
		return
	}
	r.CutTop(6)

	for i := range a.devices {
		dev := &a.devices[i]
		card := r.CutTop(44)
		r.CutTop(viewGap)

		ui.PushID(i)
		resp := ui.Interact(ui.ID("card"), card)
		if resp.Clicked {
			a.selectedIdx = i
			config.GetConfig().SelectedDevice = dev.name
			if !a.renaming && a.lastCardIdx == i && a.now.Sub(a.lastCardClick) < doubleClickTime {
				a.startRename(i)
			}
			a.lastCardClick, a.lastCardIdx = a.now, i
		}
		ui.PopID()
		editing := a.renaming && a.renameIdx == i

		border := colorSeparator
		if a.selectedIdx == i {
			border = colorInactive
		}
		if editing {
			border = colorActive
			a.hint = "Rename device: Enter or a click elsewhere saves, Esc cancels"
		}
		panel(ui, card, border)
		card = card.Inset(viewInset)

		a.mu.RLock()
		online := colorStrike
		switch {
		case dev.lastChecked.IsZero():
			online = colorToggleOff
		case dev.online:
			online = colorActive
		}
		a.mu.RUnlock()
		ui.Fill(card.CutRight(10).Centered(10, 10), online)
		card.CutRight(6)
		// The name is lit up under the mouse (a double click edits it) and
		// while it is being edited.
		if resp.Hovered || editing {
			ui.Fill(card, colorButtonBg)
		}
		if resp.Hovered && !editing {
			a.hint = "Double-click to rename the device"
		}
		card.CutLeft(4)
		if editing {
			// Enter or a click elsewhere keeps the new name, Escape drops it.
			switch resp := ui.EditText("rename", card, a.renameEdit, nil, 18, colorText); {
			case resp.Cancelled:
				a.finishRename(false)
			case resp.Submitted, resp.Blurred:
				a.finishRename(true)
			}
		} else {
			ui.TextIn(card, drazui.Left, nil, 18, dev.description, colorText)
		}
	}

	for _, name := range streams.CameraNames() {
		cam := config.GetConfig().Cameras[name]
		if !streams.CameraActive(name) || cam == nil || cam.WIDTH <= 0 || cam.HEIGHT <= 0 {
			continue
		}
		preview := r.CutTop(r.W * float32(cam.HEIGHT) / float32(cam.WIDTH))
		r.CutTop(6)
		ui.Fill(preview, colorWaveformBg)

		if a.cameraRGBA == nil {
			a.cameraRGBA = map[string]*image.RGBA{}
			a.cameraTex = map[string]*drazui.Image{}
		}
		if img, ok := streams.CameraImage(name, a.cameraRGBA[name]); ok {
			a.cameraRGBA[name] = img
			tex := a.cameraTex[name]
			if tex == nil {
				tex = &drazui.Image{}
				a.cameraTex[name] = tex
			}
			tex.SetRGBA(img)
			ui.Image(tex, preview)
		}
	}
}

// viewAnalyzer is the audio analyzer slot: clicking it toggles between the
// waveform and the spectrum view for that device.
func (a *guiApp) viewAnalyzer(ui *drazui.Ui, dev *deviceUI, r drazui.Rect) {
	if ui.Interact(ui.ID("analyzer"), r).Clicked {
		dev.spectrumMode = !dev.spectrumMode
	}

	a.mu.RLock()
	data := dev.waveform
	panes := audioPaneCount(dev.sidSockets)
	a.mu.RUnlock()

	// One pane spans the full width; two split it with a gap between. Each
	// pane is clamped so the analyzer never stretches indefinitely on wide
	// monitors.
	const gap, maxPaneW = 6, 150
	paneW := min((r.W-gap*float32(panes-1))/float32(panes), maxPaneW)

	if len(dev.specPeaksL) != specBars {
		dev.specPeaksL = make([]float32, specBars)
		dev.specPeaksR = make([]float32, specBars)
	}
	peaks := [2][]float32{dev.specPeaksL, dev.specPeaksR}

	for p := range panes {
		pane := drazui.R(r.X+float32(p)*(paneW+gap), r.Y, paneW, r.H)
		ui.Fill(pane, colorWaveformBg)
		ui.PushClip(pane)
		// Left samples start at byte offset 2, right at 4 (16-bit interleaved).
		if dev.spectrumMode {
			drawSpectrum(ui, pane, computeSpectrum(data, 2+p*2), peaks[p])
		} else {
			drawWave(ui, pane, data, 2+p*2)
		}
		ui.PopClip()
	}
}

// audioPaneCount maps the enabled SID socket count to the number of analyzer
// panes: two only for a confirmed dual-SID (stereo) device, otherwise one.
func audioPaneCount(sidSockets int) int {
	if sidSockets >= 2 {
		return 2
	}
	return 1
}

// drawWave draws the waveform of the channel whose samples start at
// startOffset (stride 4 bytes) as a connected line of thin rectangles.
func drawWave(ui *drazui.Ui, r drazui.Rect, data []byte, startOffset int) {
	if len(data) <= 8 {
		return
	}
	halfH := r.H / 2
	xStep := r.W / float32(max((len(data)-6)/4, 1))
	var x, prev float32
	for i := startOffset; i < len(data)-4 && x < r.W; i += 4 {
		v := halfH - float32(util.GetSingedWord(i, data))/32768.0*halfH
		v = min(max(v, 0), r.H-1)
		if i == startOffset {
			prev = v
		}
		ui.Fill(drazui.R(r.X+x, r.Y+min(prev, v), max(xStep, 1), float32(math.Abs(float64(v-prev)))+1), colorWaveformFg)
		prev = v
		x += xStep
	}
}

// drawSpectrum draws green bars per frequency band with falling yellow
// peak-hold markers.
func drawSpectrum(ui *drazui.Ui, r drazui.Rect, levels, peaks []float32) {
	const barGap, peakH = 1, 2
	barW := max(float32(math.Floor(float64((r.W-barGap*(specBars-1))/specBars))), 1)

	for i := range specBars {
		lvl := float32(0)
		if i < len(levels) {
			lvl = levels[i]
		}
		// Falling peak-hold: jump up to a new max, otherwise decay.
		if lvl > peaks[i] {
			peaks[i] = lvl
		} else if peaks[i] -= specPeakDecay; peaks[i] < 0 {
			peaks[i] = 0
		}

		bx := r.X + float32(i)*(barW+barGap)
		if barH := min(lvl, 1) * r.H; barH > 0 {
			ui.Fill(drazui.R(bx, r.Bottom()-barH, barW, barH), colorSpectrumBar)
		}
		if peaks[i] > 0.01 {
			py := min(max(r.H-peaks[i]*r.H, 0), r.H-peakH)
			ui.Fill(drazui.R(bx, r.Y+py, barW, peakH), colorSpectrumPeak)
		}
	}
}

// viewMonitors draws one panel per device, each showing its own live stream
// or the test pattern, laid out in a 2×n grid cut off the top of area.
func (a *guiApp) viewMonitors(ui *drazui.Ui, area *drazui.Rect) {
	const framePeriod = 20 * time.Millisecond
	stats := &a.monStats
	now := a.now

	type monitorPanel struct {
		idx   int
		frame monitorFrame // img == nil: show the test pattern
		fresh bool         // frame was not shown before
	}
	var panels []monitorPanel
	anyLive := false

	a.mu.Lock()
	for _, i := range a.monitorPanelsLocked() {
		dev := &a.devices[i]
		confirmedOffline := !dev.online && !dev.lastChecked.IsZero()
		p := monitorPanel{idx: i}
		if dev.videoActive {
			if !now.Before(dev.nextFrameDue) {
				if len(dev.frameQueue) > 0 {
					dev.shownFrame = dev.frameQueue[0]
					dev.frameQueue = dev.frameQueue[1:]
					if now.Sub(dev.nextFrameDue) > 5*framePeriod {
						dev.nextFrameDue = now
					}
					dev.nextFrameDue = dev.nextFrameDue.Add(framePeriod)
					stats.consumed++
					p.fresh = true
				} else {
					stats.starved++
				}
			}
			if n := len(dev.frameQueue); n > 2 {
				dev.frameQueue = dev.frameQueue[n-2:]
				stats.trimmed += n - 2
			}
			if dev.shownFrame.img != nil && !confirmedOffline {
				p.frame = dev.shownFrame
				anyLive = true
			}
		}
		panels = append(panels, p)
	}
	a.mu.Unlock()

	if len(panels) == 0 {
		return
	}

	// Keep redrawing at display rate while any panel shows live video (pacing).
	if anyLive {
		a.window.Animate()

		stats.events++
		if !stats.lastEvent.IsZero() {
			if gap := now.Sub(stats.lastEvent); gap > stats.maxGap {
				stats.maxGap = gap
			}
		}
		stats.lastEvent = now
		if stats.lastReport.IsZero() {
			stats.lastReport = now
		} else if now.Sub(stats.lastReport) >= time.Second {
			if debugLogEnabled() {
				fmt.Printf("[monitor] ui=%d/s maxgap=%.1fms arrived=%d consumed=%d starved=%d trimmed=%d\n",
					stats.events, float64(stats.maxGap.Microseconds())/1000.0,
					stats.arrived.Swap(0), stats.consumed, stats.starved, stats.trimmed)
			} else {
				stats.arrived.Store(0)
			}
			stats.events, stats.consumed, stats.starved, stats.trimmed = 0, 0, 0, 0
			stats.maxGap = 0
			stats.lastReport = now
		}
	} else {
		stats.lastEvent = time.Time{}
		stats.lastReport = time.Time{}
	}

	cols, rows := monitorGrid(len(panels))
	totalW := area.W
	if a.keyboardShown() {
		totalW = max(totalW, a.keyboard.MaxWidth())
	}
	cellW := (totalW - float32(cols-1)*viewGap) / float32(cols)
	cellH := cellW * imaging.HEIGHT / imaging.WIDTH

	// The grid must end above the footer line (and the keyboard): when the
	// window is too low for full-width panels, shrink them to the height that
	// is there, keeping their aspect ratio, and center the grid.
	availH := area.H
	if a.keyboardShown() {
		availH -= viewGap + viewKbRows*viewKbUnit
	}
	gridX := area.X
	if maxCellH := (availH - float32(rows-1)*viewGap) / float32(rows); cellH > maxCellH {
		cellH = max(maxCellH, 0)
		cellW = cellH * imaging.WIDTH / imaging.HEIGHT
		gridX += max(area.W-(float32(cols)*cellW+float32(cols-1)*viewGap), 0) / 2
	}
	grid := area.CutTop(float32(rows)*cellH + float32(rows-1)*viewGap)
	grid.X = gridX

	for n, p := range panels {
		dev := &a.devices[p.idx]
		cell := drazui.R(grid.X+float32(n%cols)*(cellW+viewGap), grid.Y+float32(n/cols)*(cellH+viewGap), cellW, cellH)
		a.dropHits = append(a.dropHits, dropHit{rect: cell, devIdx: p.idx})

		// Clicking a monitor panel selects that device (same as clicking its
		// card), so the keyboard/audio follow what the user is looking at.
		ui.PushID(p.idx)
		if ui.Interact(ui.ID("monitor"), cell).Clicked {
			a.selectedIdx = p.idx
			config.GetConfig().SelectedDevice = dev.name
		}
		ui.PopID()

		shader := crtShaders[dev.crtMode]
		if f := p.frame; f.img == nil {
			ui.ImageShader(a.deviceTestCard(dev), cell, shader)
		} else {
			if dev.tex == nil {
				dev.tex = &drazui.Image{Nearest: true}
				dev.texAdd = &drazui.Image{Nearest: true}
			}
			if p.fresh || dev.tex.Pix == nil {
				dev.tex.SetRGBA(f.img)
				if f.crt {
					dev.texAdd.SetRGBA(f.add)
				}
			}
			if f.crt {
				shader = nil // a frame rendered as CRT layers
			}
			ui.ImageShader(dev.tex, cell, shader)
			if f.crt {
				// The GPU does the CRT composition: blank the dark scanlines of
				// the base layer, then add the dark-scanline layer on top.
				ui.Image(crtStrip(f.img.Bounds().Dy()), cell)
				ui.ImageAdd(dev.texAdd, cell)
			}
		}

		border := colorSeparator
		if len(panels) > 1 && p.idx == a.selectedIdx {
			border = colorInactive
		}
		ui.Border(cell, viewBorder, border)
	}
}

// snapshot saves the frame currently shown on the device's monitor as a PNG.
func (a *guiApp) snapshot(dev *deviceUI) {
	// Copy the pixels now: the frame buffers are recycled by the video
	// renderer while the PNG is still being encoded.
	clone := func(src *image.RGBA) *image.RGBA {
		if src == nil {
			return nil
		}
		dst := image.NewRGBA(src.Bounds())
		copy(dst.Pix, src.Pix)
		return dst
	}
	a.mu.RLock()
	shown := dev.shownFrame
	frame := clone(shown.img)
	crtAdd := clone(shown.add)
	a.mu.RUnlock()
	if frame == nil {
		return
	}
	go func() {
		if shown.crt && crtAdd != nil {
			frame = crtComposite(frame, crtAdd)
		}
		path := fmt.Sprintf("%sscreenshot_%s.png",
			config.GetConfig().ScreenshotFolder,
			time.Now().Format("2006-01-02_15-04-05"))
		f, err := os.Create(path)
		if err != nil {
			fmt.Printf("Screenshot failed: %v\n", err)
			return
		}
		defer f.Close()
		if err := png.Encode(f, frame); err != nil {
			fmt.Printf("Screenshot encode failed: %v\n", err)
			return
		}
		fmt.Printf("Screenshot saved: %s\n", path)
	}()
}

// anyOnline reports whether at least one device is connected.
func (a *guiApp) anyOnline() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for i := range a.devices {
		if a.devices[i].online {
			return true
		}
	}
	return false
}

// keyboardShown reports whether the virtual keyboard is displayed: it is
// switched on and there is a connected device to type on. While everything
// is disconnected it is hidden and its toolbar button is disabled.
func (a *guiApp) keyboardShown() bool {
	return a.keyboardVisible && a.anyOnline()
}
