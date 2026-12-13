package gui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"drazil.de/go64u/util"

	drazui "github.com/guidobonerz/drazui_go"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

//go:embed keyboard_layout.json
var keyboardLayoutJSON []byte

const (
	optShift      = 1
	optCommodore  = 2
	optUpperLower = 4
	optReverse    = 8
	optCT         = 16
	optFrameColor = 32
	optBC         = 64
)

const (
	dispNormal    = 0
	dispShift     = 1
	dispCommodore = 2
)

const (
	codePlain     = 0
	codeShift     = 1
	codeCommodore = 2
	codeCtrl      = 3
)

type Key struct {
	ID               int        `json:"id"`
	Type             string     `json:"type"`
	Name             string     `json:"name"`
	Text             string     `json:"text"`
	Symbol           bool       `json:"symbol"`
	HasGraphicSymbol bool       `json:"hasGraphicSymbol"`
	ToggleButton     bool       `json:"toggleButton"`
	Size             float64    `json:"size"`
	Index            int        `json:"index"`
	CodeOptions      []*string  `json:"codeOptions"`
	DisplayOptions   [][]string `json:"displayOptions"`
}

type KeyRow struct {
	Keys []Key `json:"keys"`
}

type KeyMatrix struct {
	MaxOptions int      `json:"maxOptions"`
	KeyRows    []KeyRow `json:"keyRows"`
}

type KeyEvent struct {
	Key  Key
	Code int
}

type keyCell struct {
	key     Key
	on      bool // OPTION keys: latched
	hovered bool
}

type VirtualKeyboard struct {
	matrix      KeyMatrix
	rows        [][]*keyCell
	optionState int
	listeners   []func(KeyEvent)

	keyByText     map[string]*keyCell
	keyByPhysName map[string]*keyCell
	keyByASCII    map[rune]*keyCell

	layout kbLayout
}

func isLetterName(name string) bool {
	return len(name) == 1 && name[0] >= 'A' && name[0] <= 'Z'
}

type kbLayout int

const (
	layoutUS kbLayout = iota
	layoutDE
)

type hostSymbol struct{ plain, shifted rune }

type usSymbol = hostSymbol

var usHostSymbol = map[string]usSymbol{
	"1":  {'1', '!'},
	"2":  {'2', '@'},
	"3":  {'3', '#'},
	"4":  {'4', '$'},
	"5":  {'5', '%'},
	"6":  {'6', '^'},
	"7":  {'7', '&'},
	"8":  {'8', '*'},
	"9":  {'9', '('},
	"0":  {'0', ')'},
	"-":  {'-', '_'},
	"=":  {'=', '+'},
	"[":  {'[', '{'},
	"]":  {']', '}'},
	";":  {';', ':'},
	"'":  {'\'', '"'},
	",":  {',', '<'},
	".":  {'.', '>'},
	"/":  {'/', '?'},
	"\\": {'\\', '|'},
	"`":  {'`', '~'},
}

var deHostSymbol = map[string]hostSymbol{
	"0": {'0', '='},
	"1": {'1', '!'},
	"2": {'2', '"'},
	"3": {'3', 0},
	"4": {'4', '$'},
	"5": {'5', '%'},
	"6": {'6', '&'},
	"7": {'7', '/'},
	"8": {'8', '('},
	"9": {'9', ')'},
	"+": {'+', '*'},
	"-": {'-', '_'},
	",": {',', ';'},
	".": {'.', ':'},
}

func hostSymbolTable(l kbLayout) map[string]hostSymbol {
	if l == layoutDE {
		return deHostSymbol
	}
	return usHostSymbol
}

func NewVirtualKeyboard(listener func(KeyEvent)) (*VirtualKeyboard, error) {
	vk := &VirtualKeyboard{}
	if err := json.Unmarshal(keyboardLayoutJSON, &vk.matrix); err != nil {
		return nil, fmt.Errorf("parse keyboard_layout.json: %w", err)
	}
	vk.rows = make([][]*keyCell, len(vk.matrix.KeyRows))
	id := 0
	for r, row := range vk.matrix.KeyRows {
		cells := make([]*keyCell, len(row.Keys))
		for i, k := range row.Keys {
			k.ID = id
			id++
			cells[i] = &keyCell{key: k}
		}
		vk.rows[r] = cells
	}
	if listener != nil {
		vk.listeners = append(vk.listeners, listener)
	}
	vk.layout = detectHostLayout()
	vk.buildKeyIndices()
	return vk, nil
}

func (vk *VirtualKeyboard) SetLayout(l kbLayout) { vk.layout = l }

func (vk *VirtualKeyboard) buildKeyIndices() {
	vk.keyByText = map[string]*keyCell{}
	vk.keyByASCII = map[rune]*keyCell{}
	byJSONName := map[string]*keyCell{}
	for _, row := range vk.rows {
		for _, c := range row {
			t := c.key.Type
			if t == "KEY" || t == "FUNCTION" || t == "COLOR" {
				if c.key.Text != "" {
					if _, dup := vk.keyByText[c.key.Text]; !dup {
						vk.keyByText[c.key.Text] = c
					}
				}
				if c.key.Name != "" {
					byJSONName[c.key.Name] = c
				}
			}

			if t == "KEY" {
				for slot, opt := range c.key.CodeOptions {
					if opt == nil {
						continue
					}
					n, err := strconv.Atoi(strings.TrimSpace(*opt))
					if err != nil || n < 32 || n > 126 {
						continue
					}
					r := rune(n)
					existing, ok := vk.keyByASCII[r]
					if !ok {
						vk.keyByASCII[r] = c
						continue
					}

					if slot == codePlain {
						vk.keyByASCII[r] = c
						_ = existing
					}
				}
			}
		}
	}

	pick := func(jsonName string) *keyCell { return byJSONName[jsonName] }
	pickText := func(t string) *keyCell { return vk.keyByText[t] }
	vk.keyByPhysName = map[string]*keyCell{
		drazui.KeyEnter:     pick("RETURN"),
		drazui.KeySpace:     pickText("SPACE"),
		drazui.KeyLeft:      pick("LEFT"),
		drazui.KeyRight:     pick("RIGHT"),
		drazui.KeyUp:        pick("UP"),
		drazui.KeyDown:      pick("DOWN"),
		drazui.KeyBackspace: pick("DELETE"),
		drazui.KeyDelete:    pick("INSERT"),
		drazui.KeyHome:      pick("HOME"),
		drazui.KeyEscape:    pick("RUN/STOP"),
		"F1":                pickText("F1"),
		"F2":                pickText("F2"),
		"F3":                pickText("F3"),
		"F4":                pickText("F4"),
		"F5":                pickText("F5"),
		"F6":                pickText("F6"),
		"F7":                pickText("F7"),
		"F8":                pickText("F8"),
	}
}

// HandlePhysicalKey maps a key of the host keyboard to a C64 key and fires it.
func (vk *VirtualKeyboard) HandlePhysicalKey(ev drazui.KeyEvent) bool {
	name := ev.Name
	if cell := vk.keyByPhysName[name]; cell != nil {
		vk.fire(KeyEvent{Key: cell.key, Code: cell.key.resolveCode(vk.modState(ev))})
		return true
	}

	if isLetterName(name) {
		if cell := vk.keyByText[name]; cell != nil {
			vk.fire(KeyEvent{Key: cell.key, Code: cell.key.resolveCode(vk.modState(ev))})
			return true
		}
		return false
	}

	if ev.Ctrl || ev.Meta || ev.Alt {
		if cell := vk.keyByText[name]; cell != nil {
			vk.fire(KeyEvent{Key: cell.key, Code: cell.key.resolveCode(vk.modState(ev))})
			return true
		}
	}

	if sym, ok := hostSymbolTable(vk.layout)[name]; ok {
		r := sym.plain
		if ev.Shift {
			r = sym.shifted
		}
		if r == 0 {
			return false
		}
		if cell := vk.keyByASCII[r]; cell != nil {
			vk.fire(KeyEvent{Key: cell.key, Code: int(r)})
			return true
		}
		return false
	}
	return false
}

func (vk *VirtualKeyboard) modState(ev drazui.KeyEvent) int {
	state := vk.optionState
	if ev.Shift {
		state |= optShift
	}
	if ev.Ctrl || ev.Meta {
		state |= optCommodore
	}
	if ev.Alt {
		state |= optCT
	}
	return state
}

func (vk *VirtualKeyboard) AddListener(l func(KeyEvent)) {
	if l != nil {
		vk.listeners = append(vk.listeners, l)
	}
}

func (vk *VirtualKeyboard) OptionState() int { return vk.optionState }

func (vk *VirtualKeyboard) fire(ev KeyEvent) {
	for _, l := range vk.listeners {
		l(ev)
	}
}

func (k *Key) resolveDisplay(state int) string {
	if k.Type != "KEY" || len(k.DisplayOptions) == 0 {
		return k.Text
	}
	outer := dispNormal
	switch {
	case state&optCommodore != 0:
		outer = dispCommodore
	case state&optShift != 0:
		outer = dispShift
	}
	if outer >= len(k.DisplayOptions) {
		outer = 0
	}
	inner := 0
	if state&optUpperLower != 0 {
		inner |= 1
	}
	if state&optReverse != 0 {
		inner |= 2
	}
	row := k.DisplayOptions[outer]
	if inner >= len(row) {
		inner = 0
	}
	if len(row) == 0 {
		return k.Text
	}
	return row[inner]
}

func (k *Key) resolveCode(state int) int {
	if len(k.CodeOptions) == 0 {
		return -1
	}
	idx := codePlain
	switch {
	case state&optCommodore != 0 && len(k.CodeOptions) > codeCommodore && k.CodeOptions[codeCommodore] != nil:
		idx = codeCommodore
	case state&optShift != 0 && len(k.CodeOptions) > codeShift && k.CodeOptions[codeShift] != nil:
		idx = codeShift
	case state&optCT != 0 && len(k.CodeOptions) > codeCtrl && k.CodeOptions[codeCtrl] != nil:
		idx = codeCtrl
	}
	if idx >= len(k.CodeOptions) || k.CodeOptions[idx] == nil {
		return -1
	}
	v, err := strconv.Atoi(strings.TrimSpace(*k.CodeOptions[idx]))
	if err != nil {
		return -1
	}
	return v
}

func (k *Key) resolveToggleCode(on bool) int {
	idx := 0
	if on {
		idx = 1
	}
	if idx >= len(k.CodeOptions) || k.CodeOptions[idx] == nil {
		return -1
	}
	v, err := strconv.Atoi(strings.TrimSpace(*k.CodeOptions[idx]))
	if err != nil {
		return -1
	}
	return v
}

var iconByKeyName = func() map[string]*drazui.Icon {
	m := map[string]*drazui.Icon{}
	for name, data := range map[string][]byte{
		"UP":          icons.HardwareKeyboardArrowUp,
		"DOWN":        icons.HardwareKeyboardArrowDown,
		"LEFT":        icons.HardwareKeyboardArrowLeft,
		"RIGHT":       icons.HardwareKeyboardArrowRight,
		"SHIFT":       icons.NavigationArrowUpward,
		"COMMODORE":   icons.SocialSentimentSatisfied,
		"REVERSE":     icons.ActionInvertColors,
		"UPPER_LOWER": icons.ActionSwapVert,
		"CLEAR":       icons.ToggleCheckBoxOutlineBlank,
		"HOME":        icons.ActionHome,
		"INSERT":      icons.ContentAdd,
		"DELETE":      icons.NavigationArrowBack,
		"RETURN":      icons.HardwareKeyboardReturn,
	} {
		m[name] = drazui.NewIcon(data)
	}
	return m
}()

var (
	kbBg          = drazui.Hex(0x1e1e1e)
	kbKeyBg       = drazui.Hex(0x464646)
	kbFunctionBg  = drazui.Hex(0x5f5f5f)
	kbOptionBg    = drazui.Hex(0x3c3c50)
	kbOptionOn    = drazui.Hex(0x67ff45)
	kbBorder      = drazui.Hex(0x191919)
	kbText        = drazui.Hex(0xe6e6e6)
	kbTextOnLight = drazui.Hex(0x000000)
)

// MaxWidth is the width of the widest key row, in logical units.
func (vk *VirtualKeyboard) MaxWidth() float32 {
	maxRowSize := 0.0
	for _, row := range vk.rows {
		var sum float64
		for _, c := range row {
			sum += c.key.Size
		}
		if sum > maxRowSize {
			maxRowSize = sum
		}
	}
	return float32(maxRowSize * viewKbUnit)
}

// Draw handles the mouse and draws the keyboard with its top left corner at
// pos. c64 is the font of the C64 glyphs.
func (vk *VirtualKeyboard) Draw(ui *drazui.Ui, pos drazui.Vec, c64 *drazui.Font) {
	ui.Fill(drazui.R(pos.X, pos.Y, vk.MaxWidth(), float32(len(vk.rows))*viewKbUnit), kbBg)

	// Input first, so that every key is drawn with the new option state.
	newState := 0
	vk.eachCell(pos, func(c *keyCell, rect drazui.Rect) {
		ui.PushID(c.key.ID)
		resp := ui.Interact(ui.ID("key"), rect)
		ui.PopID()
		c.hovered = resp.Hovered
		if c.key.Type == "OPTION" {
			if resp.Clicked {
				c.on = !c.on
			}
			if c.on {
				newState |= c.key.Index
			}
		} else if resp.Clicked {
			vk.fire(KeyEvent{Key: c.key, Code: c.key.resolveCode(vk.optionState)})
		}
	})
	if changed := newState ^ vk.optionState; changed != 0 {
		vk.optionState = newState
		for _, row := range vk.rows {
			for _, c := range row {
				if c.key.Type == "OPTION" && c.key.Index&changed != 0 {
					vk.fire(KeyEvent{Key: c.key, Code: c.key.resolveToggleCode(c.on)})
				}
			}
		}
	}

	vk.eachCell(pos, func(c *keyCell, rect drazui.Rect) { vk.drawCell(ui, c, rect, c64) })
}

// eachCell walks every key with its on-screen rectangle; fillers are skipped.
func (vk *VirtualKeyboard) eachCell(pos drazui.Vec, fn func(c *keyCell, rect drazui.Rect)) {
	const gap = 2
	for r, row := range vk.rows {
		x := pos.X
		for _, c := range row {
			w := float32(c.key.Size * viewKbUnit)
			if w > gap && c.key.Type != "FILLER" {
				fn(c, drazui.R(x+gap/2, pos.Y+float32(r)*viewKbUnit+gap/2, w-gap, viewKbUnit-gap))
			}
			x += w
		}
	}
}

// darken returns a slightly darker shade of c (~82% brightness).
func darken(c drazui.Color) drazui.Color {
	return c.Mix(drazui.RGBA(0, 0, 0, c.A()), 0.18)
}

// keyTextColor returns the color the cell's label/glyph is drawn in.
func keyTextColor(c *keyCell) drazui.Color {
	switch c.key.Type {
	case "OPTION":
		if c.on {
			return kbTextOnLight
		}
	case "COLOR":
		if luminance(paletteColor(c.key.Index)) > 140 {
			return kbTextOnLight
		}
	}
	return kbText
}

func (vk *VirtualKeyboard) drawCell(ui *drazui.Ui, c *keyCell, rect drazui.Rect, c64 *drazui.Font) {
	bg := kbKeyBg
	switch c.key.Type {
	case "FUNCTION":
		bg = kbFunctionBg
	case "OPTION":
		bg = kbOptionBg
		if c.on {
			bg = kbOptionOn
		}
	case "COLOR":
		bg = paletteColor(c.key.Index)
	}
	textCol := keyTextColor(c)

	ui.Fill(rect, bg)
	border := kbBorder
	if c.hovered {
		border = textCol
	}
	ui.Border(rect, 1, border)

	// While a glyph-altering modifier is latched (shift / reverse / commodore),
	// fill a narrow rectangle behind the glyph slightly darker than the base key
	// color, as a cue that an alternate glyph is active. KEY cells only.
	if c.key.Type == "KEY" && vk.optionState&(optShift|optReverse|optCommodore) != 0 {
		ui.Fill(rect.Inset(3), darken(bg))
	}

	if c.key.Type == "COLOR" || c.key.Text == "SPACE" {
		return
	}
	if ic, ok := iconByKeyName[c.key.Name]; ok {
		side := min(rect.W, rect.H) * 0.7
		ui.Icon(ic, rect.Centered(side, side), textCol)
		return
	}

	k := &c.key
	var font *drazui.Font
	var size float32 = 12
	if k.Type == "FUNCTION" || k.Type == "COLOR" || k.Type == "OPTION" {
		size = 11
	}
	if k.Symbol || (k.Type == "KEY" && len(k.DisplayOptions) > 0) {
		font, size = c64, 16
	}
	ui.TextIn(rect, drazui.Center, font, size, k.resolveDisplay(vk.optionState), textCol)
}

func paletteColor(idx int) drazui.Color {
	pal := util.GetPalette()
	if idx < 0 || idx >= len(pal) {
		return drazui.Hex(0)
	}
	r, g, b, a := pal[idx].RGBA()
	return drazui.RGBA(uint8(r>>8), uint8(g>>8), uint8(b>>8), uint8(a>>8))
}

func luminance(c drazui.Color) int {
	return (int(c.R())*299 + int(c.G())*587 + int(c.B())*114) / 1000
}
