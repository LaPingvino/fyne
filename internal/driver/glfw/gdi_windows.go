//go:build gdi

package glfw

import (
	"errors"
	"image"
	"runtime"
	"syscall"
	"time"
	"unicode"
	"unicode/utf16"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
)

// A window of Windows' own, drawn with GDI alone: built with the tag "gdi"
// Fyne needs neither cgo nor OpenGL, for systems (ReactOS, old or virtual
// machines) that have no driver for it.

const desktopDefaultDoubleTapDelay = 300 * time.Millisecond

const (
	wmDestroy     = 0x0002
	wmSize        = 0x0005
	wmSetFocus    = 0x0007
	wmKillFocus   = 0x0008
	wmPaint       = 0x000F
	wmClose       = 0x0010
	wmEraseBkgnd  = 0x0014
	wmSetCursor   = 0x0020
	wmKeyDown     = 0x0100
	wmKeyUp       = 0x0101
	wmChar        = 0x0102
	wmSysKeyDown  = 0x0104
	wmSysKeyUp    = 0x0105
	wmSysChar     = 0x0106
	wmMouseMove   = 0x0200
	wmLButtonDown = 0x0201
	wmMButtonDblC = 0x0209
	wmMouseWheel  = 0x020A

	vkTab     = 0x09
	vkReturn  = 0x0D
	vkShift   = 0x10
	vkControl = 0x11
	vkMenu    = 0x12 // Alt
	vkF1      = 0x70
	vkF4      = 0x73
	vkF10     = 0x79
	vkF12     = 0x7B
	vkRMenu   = 0xA5
	vkLWin    = 0x5B
	vkRWin    = 0x5C

	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsVisible          = 0x10000000
	cwUseDefault       = 0x80000000

	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpFrameChanged = 0x0020

	cfUnicodeText = 13
	srcCopy       = 0x00CC0020
)

var (
	gdi32  = syscall.NewLazyDLL("gdi32.dll")
	module = kernel32.NewProc("GetModuleHandleW")

	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	moveMemory   = kernel32.NewProc("RtlMoveMemory")
	globalSize   = kernel32.NewProc("GlobalSize")

	registerClass     = user32.NewProc("RegisterClassExW")
	createWindowEx    = user32.NewProc("CreateWindowExW")
	defWindowProc     = user32.NewProc("DefWindowProcW")
	destroyWindow     = user32.NewProc("DestroyWindow")
	showWindow        = user32.NewProc("ShowWindow")
	peekMessage       = user32.NewProc("PeekMessageW")
	translateMessage  = user32.NewProc("TranslateMessage")
	dispatchMessage   = user32.NewProc("DispatchMessageW")
	adjustWindowRect  = user32.NewProc("AdjustWindowRect")
	setWindowPos      = user32.NewProc("SetWindowPos")
	getWindowRect     = user32.NewProc("GetWindowRect")
	getClientRect     = user32.NewProc("GetClientRect")
	getSystemMetrics  = user32.NewProc("GetSystemMetrics")
	setWindowLong     = user32.NewProc("SetWindowLongW")
	setWindowText     = user32.NewProc("SetWindowTextW")
	setForeground     = user32.NewProc("SetForegroundWindow")
	setCapture        = user32.NewProc("SetCapture")
	releaseCapture    = user32.NewProc("ReleaseCapture")
	screenToClient    = user32.NewProc("ScreenToClient")
	getCursorPos      = user32.NewProc("GetCursorPos")
	loadCursor        = user32.NewProc("LoadCursorW")
	loadIcon          = user32.NewProc("LoadIconW")
	setCursorProc     = user32.NewProc("SetCursor")
	getKeyState       = user32.NewProc("GetKeyState")
	mapVirtualKey     = user32.NewProc("MapVirtualKeyW")
	beginPaint        = user32.NewProc("BeginPaint")
	endPaint          = user32.NewProc("EndPaint")
	getDC             = user32.NewProc("GetDC")
	releaseDC         = user32.NewProc("ReleaseDC")
	openClipboard     = user32.NewProc("OpenClipboard")
	closeClipboard    = user32.NewProc("CloseClipboard")
	emptyClipboard    = user32.NewProc("EmptyClipboard")
	getClipboardData  = user32.NewProc("GetClipboardData")
	setClipboardData  = user32.NewProc("SetClipboardData")
	createDC          = gdi32.NewProc("CreateCompatibleDC")
	createDIBSection  = gdi32.NewProc("CreateDIBSection")
	selectObject      = gdi32.NewProc("SelectObject")
	deleteObject      = gdi32.NewProc("DeleteObject")
	deleteDC          = gdi32.NewProc("DeleteDC")
	bitBlt            = gdi32.NewProc("BitBlt")
	gdiFlush          = gdi32.NewProc("GdiFlush")
	windowClass       uintptr
	windowsByHandle   = map[uintptr]*gdiWindow{}
	windowBeingOpened *gdiWindow
)

type (
	winPoint struct{ X, Y int32 }
	winRect  struct{ Left, Top, Right, Bottom int32 }

	winMessage struct {
		Window  uintptr
		Message uint32
		WParam  uintptr
		LParam  uintptr
		Time    uint32
		Point   winPoint
		_       uint32
	}

	winClass struct {
		Size, Style                        uint32
		WndProc                            uintptr
		ClsExtra, WndExtra                 int32
		Instance, Icon, Cursor, Background uintptr
		MenuName, ClassName                *uint16
		IconSm                             uintptr
	}

	winPaint struct {
		DC        uintptr
		Erase     int32
		Paint     winRect
		Restore   int32
		IncUpdate int32
		Reserved  [32]byte
	}

	bitmapInfo struct {
		Size                         uint32
		Width, Height                int32
		Planes, BitCount             uint16
		Compression, SizeImage       uint32
		XPelsPerMeter, YPelsPerMeter int32
		ClrUsed, ClrImportant        uint32
		Colors                       [1]uint32
	}
)

type gdiWindow struct {
	owner *window
	hwnd  uintptr

	memDC, bitmap, stock uintptr // the frame, as Windows keeps it
	pixels               []byte  // its memory: blue, green, red and one unused
	frame                image.Point
	last                 *image.NRGBA

	width, height int
	restore       winRect // where it was before full screen
	full          bool
	cursor        uintptr
	surrogate     uint16
	shouldClose   bool
	started       bool
	events        []func()
}

type nativeWindow = gdiWindow

func call(p *syscall.LazyProc, args ...uintptr) uintptr {
	if p.Find() != nil {
		return 0
	}
	r, _, _ := syscall.SyscallN(p.Addr(), args...)
	return r
}

func openWindow(w *window, width, height int) (*nativeWindow, error) {
	instance := call(module, 0)
	if windowClass == 0 {
		class := winClass{
			Style:     0x0002 | 0x0001, // redrawn at any change of size
			WndProc:   syscall.NewCallback(windowProc),
			Instance:  instance,
			Icon:      call(loadIcon, 0, 32512), // IDI_APPLICATION
			ClassName: toNativePtr("FyneGDI"),
		}
		class.Size = uint32(unsafe.Sizeof(class))
		windowClass = call(registerClass, uintptr(unsafe.Pointer(&class)))
		if windowClass == 0 {
			return nil, errors.New("could not register the window class")
		}
	}

	v := &gdiWindow{owner: w, cursor: standardCursor(desktop.DefaultCursor)}
	outer := outerSize(max(width, 1), max(height, 1))
	windowBeingOpened = v
	hwnd := call(createWindowEx, 0, uintptr(unsafe.Pointer(toNativePtr("FyneGDI"))), uintptr(unsafe.Pointer(toNativePtr(w.title))),
		wsOverlappedWindow, cwUseDefault, cwUseDefault, uintptr(outer.X), uintptr(outer.Y), 0, 0, instance, 0)
	windowBeingOpened = nil
	if hwnd == 0 {
		return nil, errors.New("could not create a window")
	}
	v.hwnd = hwnd
	windowsByHandle[hwnd] = v
	var r winRect
	call(getClientRect, hwnd, uintptr(unsafe.Pointer(&r)))
	v.width, v.height = int(r.Right), int(r.Bottom)
	return v, nil
}

// start has the window's messages reach the canvas.
func (v *gdiWindow) start() {
	v.started = true
}

// outerSize is the size of a window, frame and title included, with the
// given room inside, no bigger than the screen.
func outerSize(width, height int) image.Point {
	r := winRect{Right: int32(width), Bottom: int32(height)}
	call(adjustWindowRect, uintptr(unsafe.Pointer(&r)), wsOverlappedWindow, 0)
	size := image.Pt(int(r.Right-r.Left), int(r.Bottom-r.Top))
	if w, h := int(call(getSystemMetrics, 16)), int(call(getSystemMetrics, 17)); w > 0 && h > 0 { // SM_CXFULLSCREEN, SM_CYFULLSCREEN
		size.X, size.Y = min(size.X, w), min(size.Y, h)
	}
	return size
}

func (v *gdiWindow) post(f func()) {
	if v.started {
		v.events = append(v.events, f)
	}
}

// poll takes the messages in, then has the canvas handle them: not from
// within windowProc, which Windows also calls in the middle of its own work.
func (v *gdiWindow) poll() {
	var m winMessage
	for call(peekMessage, uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1) != 0 {
		call(translateMessage, uintptr(unsafe.Pointer(&m)))
		call(dispatchMessage, uintptr(unsafe.Pointer(&m)))
	}
	events := v.events
	v.events = nil
	for _, f := range events {
		f()
	}
}

func windowProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	v := windowsByHandle[hwnd]
	if v == nil {
		v = windowBeingOpened
	}
	if v != nil {
		if result, done := v.message(hwnd, message, wParam, lParam); done {
			return result
		}
	}
	return call(defWindowProc, hwnd, uintptr(message), wParam, lParam)
}

func (v *gdiWindow) message(hwnd uintptr, message uint32, wParam, lParam uintptr) (uintptr, bool) {
	w := v.owner
	low, high := int(int16(lParam)), int(int16(lParam>>16)) //gosec:disable G115 -- two signed halves
	switch {
	case message == wmSize:
		if wParam != 1 && low > 0 && high > 0 { // 1: minimised
			v.width, v.height = low, high
			v.post(w.resized)
		}
		return 0, true
	case message == wmPaint:
		var p winPaint
		dc := call(beginPaint, hwnd, uintptr(unsafe.Pointer(&p)))
		v.blit(dc, image.Rectangle{Max: v.frame})
		call(endPaint, hwnd, uintptr(unsafe.Pointer(&p)))
		return 0, true
	case message == wmEraseBkgnd:
		return 1, true
	case message == wmClose:
		v.post(w.processClosed)
		return 0, true
	case message == wmSetFocus, message == wmKillFocus:
		v.post(func() { w.stateMessage(message == wmSetFocus) })
		return 0, true
	case message == wmSetCursor && low == 1: // over the inside
		call(setCursorProc, v.cursor)
		return 1, true
	case message >= wmMouseMove && message <= wmMButtonDblC:
		buttons := 0
		if wParam&0x01 != 0 {
			buttons |= mouseLeft
		}
		if wParam&0x10 != 0 {
			buttons |= mouseMiddle
		}
		if wParam&0x02 != 0 {
			buttons |= mouseRight
		}
		if message >= wmLButtonDown {
			if buttons != 0 {
				call(setCapture, hwnd) // a drag goes on outside the window
			} else {
				call(releaseCapture)
			}
		}
		modifiers := keyModifiers()
		v.post(func() {
			w.keys.now = modifiers
			w.mouseMessage(image.Pt(low, high), buttons)
		})
		return 0, true
	case message == wmMouseWheel:
		steps := float64(int16(wParam>>16)) / 120 //gosec:disable G115 -- a signed half
		shift := keyModifiers()&fyne.KeyModifierShift != 0
		v.post(func() {
			if w.isClosing() {
				return
			}
			w.ensurePositionProcessed()
			if shift {
				w.processMouseScrolled(steps, 0)
			} else {
				w.processMouseScrolled(0, steps)
			}
		})
		return 0, true
	case message == wmKeyDown, message == wmKeyUp, message == wmSysKeyDown, message == wmSysKeyUp:
		return v.keyMessage(message, wParam, lParam)
	case message == wmChar:
		v.charMessage(uint16(wParam)) //gosec:disable G115 -- one unit of UTF-16
		return 0, true
	case message == wmSysChar:
		return 0, wParam != ' ' // Alt+Space opens the window's own menu
	}
	return 0, false
}

func (v *gdiWindow) keyMessage(message uint32, vk, lParam uintptr) (uintptr, bool) {
	if message == wmSysKeyDown && vk == vkF4 {
		return 0, false // Alt+F4
	}
	name := keyName(vk, lParam&(1<<24) != 0)
	kind := press
	switch {
	case message == wmKeyUp || message == wmSysKeyUp:
		kind = release
	case lParam&(1<<30) != 0:
		kind = repeat
	}
	modifiers := keyModifiers()
	if call(getKeyState, vkRMenu)&0x8000 != 0 { // AltGr types; it is no shortcut
		modifiers &^= fyne.KeyModifierControl | fyne.KeyModifierAlt
		if vk == vkMenu || vk == vkControl {
			return 0, true
		}
	}
	scancode := int(lParam>>16) & 0xFF
	w := v.owner
	v.post(func() {
		w.keys.now = modifiers
		if !w.isClosing() {
			w.processKeyPressed(name, name, scancode, kind, modifiers)
		}
	})
	return 0, true
}

func (v *gdiWindow) charMessage(unit uint16) {
	r := rune(unit)
	switch {
	case unit >= 0xD800 && unit < 0xDC00:
		v.surrogate = unit
		return
	case unit >= 0xDC00 && unit < 0xE000:
		r = utf16.DecodeRune(rune(v.surrogate), r)
		v.surrogate = 0
	}
	if !unicode.IsPrint(r) {
		return
	}
	w := v.owner
	v.post(func() {
		if !w.isClosing() {
			w.processCharInput(r)
		}
	})
}

// nativeKeys is what the keyboard's messages have told.
type nativeKeys struct {
	now fyne.KeyModifier
}

func (k *nativeKeys) modifiers() fyne.KeyModifier {
	return k.now
}

func keyModifiers() (m fyne.KeyModifier) {
	for _, k := range []struct {
		vk uintptr
		m  fyne.KeyModifier
	}{
		{vkShift, fyne.KeyModifierShift},
		{vkControl, fyne.KeyModifierControl},
		{vkMenu, fyne.KeyModifierAlt},
		{vkLWin, fyne.KeyModifierSuper},
		{vkRWin, fyne.KeyModifierSuper},
	} {
		if call(getKeyState, k.vk)&0x8000 != 0 {
			m |= k.m
		}
	}
	return m
}

var virtualKeyNames = map[uintptr]fyne.KeyName{
	0x08: fyne.KeyBackspace, vkTab: fyne.KeyTab, vkReturn: fyne.KeyReturn, 0x1B: fyne.KeyEscape, 0x20: fyne.KeySpace,
	0x21: fyne.KeyPageUp, 0x22: fyne.KeyPageDown, 0x23: fyne.KeyEnd, 0x24: fyne.KeyHome,
	0x25: fyne.KeyLeft, 0x26: fyne.KeyUp, 0x27: fyne.KeyRight, 0x28: fyne.KeyDown,
	0x2C: desktop.KeyPrintScreen, 0x2D: fyne.KeyInsert, 0x2E: fyne.KeyDelete,
	0x14: desktop.KeyCapsLock, 0x5D: desktop.KeyMenu, vkLWin: desktop.KeySuperLeft, vkRWin: desktop.KeySuperRight,
	0x6A: fyne.KeyAsterisk, 0x6B: fyne.KeyPlus, 0x6D: fyne.KeyMinus, 0x6E: fyne.KeyPeriod, 0x6F: fyne.KeySlash,
}

var functionKeys = [...]fyne.KeyName{
	fyne.KeyF1, fyne.KeyF2, fyne.KeyF3, fyne.KeyF4, fyne.KeyF5, fyne.KeyF6,
	fyne.KeyF7, fyne.KeyF8, fyne.KeyF9, fyne.KeyF10, fyne.KeyF11, fyne.KeyF12,
}

// keyName names a virtual key; extended is the second key of its kind, the
// right one or the one of the numeric keypad.
func keyName(vk uintptr, extended bool) fyne.KeyName {
	switch {
	case vk == vkReturn && extended:
		return fyne.KeyEnter
	case vk == vkShift:
		return desktop.KeyShiftLeft
	case vk == vkControl && extended:
		return desktop.KeyControlRight
	case vk == vkControl:
		return desktop.KeyControlLeft
	case vk == vkMenu && extended:
		return desktop.KeyAltRight
	case vk == vkMenu:
		return desktop.KeyAltLeft
	case vk >= vkF1 && vk <= vkF12:
		return functionKeys[vk-vkF1]
	case vk >= 'A' && vk <= 'Z' || vk >= '0' && vk <= '9':
		return fyne.KeyName(rune(vk)) //gosec:disable G115 -- a letter or a digit
	case vk >= 0x60 && vk <= 0x69: // the numeric keypad's digits
		return fyne.KeyName(rune('0' + vk - 0x60)) //gosec:disable G115 -- a digit
	}
	if name, ok := virtualKeyNames[vk]; ok {
		return name
	}
	if c := call(mapVirtualKey, vk, 2) & 0xFFFF; c > ' ' && c < 0x7F { // the character without modifiers
		return fyne.KeyName(rune(c)) //gosec:disable G115 -- ASCII
	}
	return fyne.KeyUnknown
}

// attach is for windows that change under us; this one stays.
func (*gdiWindow) attach() error { return nil }

// SwapBuffers shows the frame painted last.
func (v *gdiWindow) SwapBuffers() {
	if v.owner == nil || v.owner.painter == nil {
		return
	}
	img := v.owner.painter.Image()
	if img.Rect.Empty() || !v.fit(img.Rect.Size()) {
		return
	}
	changed := changedRect(v.last, img)
	if changed.Empty() {
		return
	}
	call(gdiFlush)
	for y := changed.Min.Y; y < changed.Max.Y; y++ {
		src := img.Pix[img.PixOffset(changed.Min.X, y):img.PixOffset(changed.Max.X, y)]
		dst := v.pixels[(y*v.frame.X+changed.Min.X)*4:]
		dst = dst[:len(src)]
		for i := 0; i+3 < len(src); i += 4 {
			dst[i], dst[i+1], dst[i+2] = src[i+2], src[i+1], src[i]
		}
	}
	if v.last == nil || v.last.Rect != img.Rect {
		v.last = image.NewNRGBA(img.Rect)
	}
	copy(v.last.Pix, img.Pix)

	dc := call(getDC, v.hwnd)
	v.blit(dc, changed)
	call(releaseDC, v.hwnd, dc)
}

func (v *gdiWindow) blit(dc uintptr, r image.Rectangle) {
	if v.memDC == 0 || r.Empty() {
		return
	}
	call(bitBlt, dc, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), v.memDC, uintptr(r.Min.X), uintptr(r.Min.Y), srcCopy)
}

// fit makes the bitmap the frames are kept in the given size.
func (v *gdiWindow) fit(size image.Point) bool {
	if v.frame == size && v.bitmap != 0 {
		return true
	}
	v.freeBitmap()
	info := bitmapInfo{Width: int32(size.X), Height: -int32(size.Y), Planes: 1, BitCount: 32} //gosec:disable G115 -- from the top down
	info.Size = 40
	var bits unsafe.Pointer
	v.memDC = call(createDC, 0)
	v.bitmap = call(createDIBSection, v.memDC, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if v.memDC == 0 || v.bitmap == 0 || bits == nil {
		v.freeBitmap()
		return false
	}
	v.stock = call(selectObject, v.memDC, v.bitmap)
	v.pixels = unsafe.Slice((*byte)(bits), size.X*size.Y*4)
	v.frame = size
	return true
}

func (v *gdiWindow) freeBitmap() {
	if v.stock != 0 {
		call(selectObject, v.memDC, v.stock)
	}
	if v.bitmap != 0 {
		call(deleteObject, v.bitmap)
	}
	if v.memDC != 0 {
		call(deleteDC, v.memDC)
	}
	v.memDC, v.bitmap, v.stock, v.pixels, v.frame, v.last = 0, 0, 0, nil, image.Point{}, nil
}

// What the shared window code asks of a window.

func (v *gdiWindow) GetSize() (width, height int) { return v.width, v.height }

func (v *gdiWindow) GetFramebufferSize() (width, height int) { return v.width, v.height }

func (*gdiWindow) GetContentScale() (x, y float32) { return 1, 1 }

func (v *gdiWindow) GetPos() (x, y int) {
	var r winRect
	call(getWindowRect, v.hwnd, uintptr(unsafe.Pointer(&r)))
	return int(r.Left), int(r.Top)
}

func (v *gdiWindow) GetCursorPos() (x, y float64) {
	var p winPoint
	call(getCursorPos, uintptr(unsafe.Pointer(&p)))
	call(screenToClient, v.hwnd, uintptr(unsafe.Pointer(&p)))
	return float64(p.X), float64(p.Y)
}

func (*gdiWindow) SetPos(int, int) {} // it stays where its user put it

func (v *gdiWindow) SetSize(width, height int) {
	if v.full || width <= 0 || height <= 0 || width == v.width && height == v.height {
		return
	}
	outer := outerSize(width, height)
	call(setWindowPos, v.hwnd, 0, 0, 0, uintptr(outer.X), uintptr(outer.Y), swpNoMove|swpNoZOrder)
	v.post(v.owner.fillWindow) // the screen can be smaller than what was asked for
}

func (v *gdiWindow) Show() { call(showWindow, v.hwnd, 5) }

func (v *gdiWindow) Hide() { call(showWindow, v.hwnd, 0) }

func (v *gdiWindow) ShouldClose() bool { return v.shouldClose }

func (v *gdiWindow) SetShouldClose(c bool) { v.shouldClose = c }

func (v *gdiWindow) SetTitle(title string) {
	call(setWindowText, v.hwnd, uintptr(unsafe.Pointer(toNativePtr(title))))
}

func (*gdiWindow) MakeContextCurrent() {}

func (v *gdiWindow) Destroy() {
	v.freeBitmap()
	v.started = false
	call(destroyWindow, v.hwnd)
	delete(windowsByHandle, v.hwnd)
}

// GetWin32Window is the window's handle.
func (v *gdiWindow) GetWin32Window() unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&v.hwnd))
}

func (w *window) SetFullScreen(full bool) {
	w.fullScreen = full
	if w.view() != nil && w.visible {
		w.doSetFullScreen(full)
	}
}

func (w *window) doSetFullScreen(full bool) {
	v := w.view()
	if v == nil || v.full == full {
		return
	}
	v.full = full
	const styleIndex = ^uintptr(15)                                                                 // GWL_STYLE, -16
	r := winRect{Right: int32(call(getSystemMetrics, 0)), Bottom: int32(call(getSystemMetrics, 1))} //gosec:disable G115 -- the screen's size
	if full {
		call(getWindowRect, v.hwnd, uintptr(unsafe.Pointer(&v.restore)))
		call(setWindowLong, v.hwnd, styleIndex, wsPopup|wsVisible)
	} else {
		r = v.restore
		call(setWindowLong, v.hwnd, styleIndex, wsOverlappedWindow|wsVisible)
	}
	call(setWindowPos, v.hwnd, 0, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoZOrder|swpFrameChanged)
}

func (w *window) doSetFullScreen2(full bool) {
	w.doSetFullScreen(full)
}

func (*window) SetOnDropped(func(pos fyne.Position, items []fyne.URI)) {
	// FIXME: not implemented yet
}

func (w *window) RequestFocus() {
	if v := w.view(); v != nil {
		call(setForeground, v.hwnd)
	}
}

// Cursor is one of Windows' own pointers.
type Cursor uintptr

func standardCursor(c desktop.Cursor) uintptr {
	id := uintptr(32512) // IDC_ARROW
	switch c {
	case desktop.TextCursor:
		id = 32513
	case desktop.CrosshairCursor:
		id = 32515
	case desktop.PointerCursor:
		id = 32649
	case desktop.HResizeCursor:
		id = 32644
	case desktop.VResizeCursor:
		id = 32645
	case desktop.NESWResizeCursor:
		id = 32643
	case desktop.NWSEResizeCursor:
		id = 32642
	}
	return call(loadCursor, 0, id)
}

func fyneToNativeCursor(cursor desktop.Cursor) (*Cursor, bool) {
	if cursor == desktop.HiddenCursor {
		return nil, false
	}
	c := Cursor(standardCursor(cursor))
	return &c, false
}

func (w *window) SetCursor(cursor *Cursor) {
	if v := w.view(); v != nil {
		v.cursor = uintptr(*cursor)
		call(setCursorProc, v.cursor)
	}
}

func (*window) setCustomCursor(*Cursor, bool) {}

// SetInputMode hides the pointer; SetCursor shows it.
func (v *gdiWindow) SetInputMode(_, value int) {
	if value == CursorHidden {
		v.cursor = 0
		call(setCursorProc, 0)
	}
}

func (*gLDriver) initGLFW() {}

func (d *gLDriver) pollEvents() {
	for _, win := range d.windows {
		if w, ok := win.(*window); ok && w.viewport != nil {
			w.viewport.poll()
			return // the program's one window; the others are inside it
		}
	}
}

func (*gLDriver) Terminate() {}

func (*gLDriver) HasSecondaryDisplay() bool { return false }

func (*gLDriver) SetSystemTrayMenu(*fyne.Menu) {
	// FIXME: not implemented yet
}

// The app package asks for all three on Windows.

func (*gLDriver) SetSystemTrayIcon(fyne.Resource) {}

func (*gLDriver) SetSystemTrayWindow(fyne.Window) {}

func (*gLDriver) catchTerm() {}

// Declare conformity with Clipboard interface
var _ fyne.Clipboard = clipboard{}

func NewClipboard() fyne.Clipboard {
	return clipboard{}
}

// clipboard represents the system clipboard
type clipboard struct{}

func openedClipboard() bool {
	for range 5 { // another program may have it open
		if call(openClipboard, 0) != 0 {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

// Content returns the clipboard content
func (clipboard) Content() string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !openedClipboard() {
		return ""
	}
	defer call(closeClipboard)
	handle := call(getClipboardData, cfUnicodeText)
	if handle == 0 {
		return ""
	}
	size := call(globalSize, handle)
	memory := call(globalLock, handle)
	if memory == 0 || size < 2 {
		return ""
	}
	defer call(globalUnlock, handle)
	text := make([]uint16, size/2)
	call(moveMemory, uintptr(unsafe.Pointer(&text[0])), memory, size/2*2)
	return syscall.UTF16ToString(text)
}

// SetContent sets the clipboard content
func (clipboard) SetContent(content string) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	text := append(utf16.Encode([]rune(content)), 0)
	if !openedClipboard() {
		fyne.LogError("Could not open the clipboard", nil)
		return
	}
	defer call(closeClipboard)
	call(emptyClipboard)
	size := uintptr(len(text) * 2)
	handle := call(globalAlloc, 2, size) // GMEM_MOVEABLE; the clipboard owns it from here
	memory := call(globalLock, handle)
	if memory == 0 {
		return
	}
	call(moveMemory, memory, uintptr(unsafe.Pointer(&text[0])), size)
	call(globalUnlock, handle)
	call(setClipboardData, cfUnicodeText, handle)
}
