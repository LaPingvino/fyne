package glfw

import (
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

type nativeWindow = rioWindow

func openWindow(w *window, _, _ int) (*nativeWindow, error) {
	view, err := openRioWindow()
	if err != nil {
		return nil, err
	}
	view.owner = w
	return view, nil
}

// start has the window's messages come in.
func (v *rioWindow) start() {
	v.SetSize(0, 0)
	go v.readMouse(v.owner.mouseMessage, v.owner.resized)
	go v.readKeyboard(v.owner.keyMessage)
	go v.readState(v.owner.stateMessage)
}

// The keys Plan 9 sends as runes of its own (keyboard.h).
const (
	runeHome     = 0xF00D
	runeUp       = 0xF00E
	runePageUp   = 0xF00F
	runePrint    = 0xF010
	runeLeft     = 0xF011
	runeRight    = 0xF012
	runePageDown = 0xF013
	runeInsert   = 0xF014
	runeAlt      = 0xF015
	runeShift    = 0xF016
	runeControl  = 0xF017
	runeEnd      = 0xF018
	runeDown     = 0xF800
	runeCaps     = 0xF864
	runeAltGr    = 0xF867
	runeMod4     = 0xF868

	runeBackspace = 0x08
	runeEscape    = 0x1B
	runeDelete    = 0x7F
)

// SetFullScreen is remembered and no more: rio's user sizes the windows.
func (w *window) SetFullScreen(full bool) {
	w.fullScreen = full
}

func (*window) doSetFullScreen(bool)  {}
func (*window) doSetFullScreen2(bool) {}

func (*window) SetOnDropped(func(pos fyne.Position, items []fyne.URI)) {
	// Plan 9 has no drag and drop between programs
}

func (w *window) RequestFocus() {
	if view := w.view(); view != nil {
		view.wctl("current")
	}
}

// SetSize is the size a program would like. The one it has is for rio's user
// to say, so only content that does not fit asks for more; the canvas then
// goes back to the window as it is.
func (v *rioWindow) SetSize(int, int) {
	v.post(func() {
		if v.owner == nil || v.owner.isClosing() {
			return
		}
		v.grow(v.owner.minSizeOnScreen())
		v.owner.fillWindow()
	})
}

// nativeKeys is what the keyboard's messages have told.
type nativeKeys struct {
	down  []rune // the keys last reported
	typed rune   // the key pressed last, repeating while it is down
	fresh bool   // its press is known, its character still to come
}

func (k *nativeKeys) modifiers() fyne.KeyModifier {
	return modifiersOf(k.down)
}

func modifiersOf(keys []rune) fyne.KeyModifier {
	var m fyne.KeyModifier
	for _, k := range keys {
		switch k {
		case runeShift:
			m |= fyne.KeyModifierShift
		case runeControl:
			m |= fyne.KeyModifierControl
		case runeAlt:
			m |= fyne.KeyModifierAlt
		case runeMod4:
			m |= fyne.KeyModifierSuper
		}
	}
	return m
}

// keyMessage handles what readKeyboard passes on. Which keys went down or up
// is the difference with the message before.
func (w *window) keyMessage(kind byte, keys []rune) {
	if w.isClosing() {
		return
	}
	if kind == 'c' {
		if len(keys) > 0 {
			w.characterMessage(keys[0])
		}
		return
	}

	before := w.keys.down
	w.keys.down = keys
	modifiers := modifiersOf(keys)
	for _, k := range before {
		if !containsRune(keys, k) {
			if k == w.keys.typed {
				w.keys.typed, w.keys.fresh = 0, false
			}
			w.key(k, release, modifiers)
		}
	}
	for _, k := range keys {
		if !containsRune(before, k) {
			if !isModifierRune(k) {
				w.keys.typed, w.keys.fresh = k, true
			}
			w.key(k, press, modifiers)
		}
	}
}

// characterMessage is a character typed, after its key's press or, again and
// again, while the key stays down.
func (w *window) characterMessage(r rune) {
	modifiers := modifiersOf(w.keys.down)
	if w.keys.typed != 0 && !w.keys.fresh {
		w.key(w.keys.typed, repeat, modifiers)
	}
	w.keys.fresh = false

	private := r >= 0xF000 && r < 0xF900
	if private || !unicode.IsPrint(r) || modifiers&(fyne.KeyModifierControl|fyne.KeyModifierSuper) != 0 || w.isClosing() {
		return
	}
	w.processCharInput(r)
}

func (w *window) key(k rune, a action, modifiers fyne.KeyModifier) {
	if k == runeAlt || k == runeAltGr || w.isClosing() {
		return // Alt starts a composed character here: it must not open the menu
	}
	name := runeToKeyName(k)
	w.processKeyPressed(name, name, int(k), a, modifiers)
}

func containsRune(keys []rune, k rune) bool {
	for _, key := range keys {
		if key == k {
			return true
		}
	}
	return false
}

func isModifierRune(k rune) bool {
	switch k {
	case runeShift, runeControl, runeAlt, runeAltGr, runeMod4, runeCaps:
		return true
	}
	return false
}

var runeKeyNames = map[rune]fyne.KeyName{
	runeHome: fyne.KeyHome, runeEnd: fyne.KeyEnd,
	runeUp: fyne.KeyUp, runeDown: fyne.KeyDown, runeLeft: fyne.KeyLeft, runeRight: fyne.KeyRight,
	runePageUp: fyne.KeyPageUp, runePageDown: fyne.KeyPageDown,
	runeInsert: fyne.KeyInsert, runeDelete: fyne.KeyDelete,
	runeBackspace: fyne.KeyBackspace, runeEscape: fyne.KeyEscape,
	'\n': fyne.KeyReturn, '\r': fyne.KeyReturn, '\t': fyne.KeyTab, ' ': fyne.KeySpace,

	0xF001: fyne.KeyF1, 0xF002: fyne.KeyF2, 0xF003: fyne.KeyF3, 0xF004: fyne.KeyF4,
	0xF005: fyne.KeyF5, 0xF006: fyne.KeyF6, 0xF007: fyne.KeyF7, 0xF008: fyne.KeyF8,
	0xF009: fyne.KeyF9, 0xF00A: fyne.KeyF10, 0xF00B: fyne.KeyF11, 0xF00C: fyne.KeyF12,

	runeShift: desktop.KeyShiftLeft, runeControl: desktop.KeyControlLeft, runeMod4: desktop.KeySuperLeft,
	runeCaps: desktop.KeyCapsLock, runePrint: desktop.KeyPrintScreen,
}

// runeToKeyName names a key by the character it gives without modifiers.
func runeToKeyName(k rune) fyne.KeyName {
	if name, ok := runeKeyNames[k]; ok {
		return name
	}
	switch {
	case k >= 'a' && k <= 'z':
		return fyne.KeyName(k - 'a' + 'A')
	case k > ' ' && k < runeDelete:
		return fyne.KeyName(k) // Fyne's names for these are the characters
	}
	return fyne.KeyUnknown
}

// SetInputMode hides the pointer or shows it, GLFW's way.
func (v *rioWindow) SetInputMode(_, value int) {
	if value == CursorHidden {
		v.setCursor(make([]byte, cursorBytes))
	} else {
		v.setCursor(nil)
	}
}

// Cursor is a pointer in the format of /dev/cursor.
type Cursor []byte

const cursorBytes = 2*4 + 2*32

// newCursor makes a pointer from its picture: '#' is black, '.' white, and
// anything else shows what is under it. Its hot spot is the middle.
func newCursor(rows [16]string) Cursor {
	c := make(Cursor, cursorBytes)
	for i := range 2 { // the offset: -8, -8, low byte first
		c[i*4], c[i*4+1], c[i*4+2], c[i*4+3] = 0xF8, 0xFF, 0xFF, 0xFF
	}
	for y, row := range rows {
		for x, dot := range row {
			bit := byte(0x80) >> (x % 8)
			switch dot {
			case '.':
				c[8+y*2+x/8] |= bit
			case '#':
				c[8+32+y*2+x/8] |= bit
			}
		}
	}
	return c
}

func transposed(rows [16]string) (t [16]string) {
	for y := range t {
		col := make([]byte, 16)
		for x := range col {
			col[x] = rows[x][y]
		}
		t[y] = string(col)
	}
	return t
}

var (
	textCursorRows = [16]string{
		"    .........   ",
		"    .###.###.   ",
		"    ....#....   ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"       .#.      ",
		"    ....#....   ",
		"    .###.###.   ",
		"    .........   ",
	}
	resizeCursorRows = [16]string{
		"                ",
		"                ",
		"                ",
		"    .      .    ",
		"   ..      ..   ",
		"  .#.      .#.  ",
		" .##........##. ",
		".##############.",
		".##############.",
		" .##........##. ",
		"  .#.      .#.  ",
		"   ..      ..   ",
		"    .      .    ",
		"                ",
		"                ",
		"                ",
	}
	crosshairCursorRows = [16]string{
		"      ....      ",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		".......##.......",
		".##############.",
		".##############.",
		".......##.......",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		"      .##.      ",
		"      ....      ",
	}

	defaultCursor = Cursor{0} // too short for a cursor: rio's arrow
	nativeCursors = map[desktop.Cursor]Cursor{
		desktop.TextCursor:      newCursor(textCursorRows),
		desktop.CrosshairCursor: newCursor(crosshairCursorRows),
		desktop.HResizeCursor:   newCursor(resizeCursorRows),
		desktop.VResizeCursor:   newCursor(transposed(resizeCursorRows)),
	}
)

func fyneToNativeCursor(cursor desktop.Cursor) (Cursor, bool) {
	if cursor == desktop.HiddenCursor {
		return nil, false
	}
	if _, ok := cursor.(desktop.StandardCursor); ok {
		if c, ok := nativeCursors[cursor]; ok {
			return c, false
		}
	}
	return defaultCursor, false
}

func (w *window) SetCursor(cursor Cursor) {
	if view := w.view(); view != nil {
		view.setCursor(cursor)
	}
}

func (*window) setCustomCursor(Cursor, bool) {}

// SwapBuffers shows the frame painted last.
func (v *rioWindow) SwapBuffers() {
	if v.owner == nil || v.owner.painter == nil {
		return
	}
	failed := v.err != nil
	v.draw(v.owner.painter.Image())
	if v.err != nil && !failed {
		v.owner.canvas.SetDirty() // once more, should rio have moved the window
	}
}
