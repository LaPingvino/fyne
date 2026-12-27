//go:build plan9 || gdi

package glfw

// A window drawn by the software painter, for systems where there is no
// OpenGL to count on: nativeWindow is the system's part of it.

import (
	"context"
	"image"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal/painter/software"
)

const defaultTitle = "Fyne Application"

// Input modes and cursor mode values, as GLFW has them.
const (
	CursorMode   = 0
	CursorNormal = 0
	CursorHidden = 1
)

// The bits of a mouse message's buttons, as mouse(3) has them.
const (
	mouseLeft = 1 << iota
	mouseMiddle
	mouseRight
	mouseWheelUp
	mouseWheelDown
)

// Declare conformity to Window interface
var _ fyne.Window = (*window)(nil)

type window struct {
	viewport  *nativeWindow
	frame     presentGate
	created   bool
	decorate  bool
	closing   bool
	fixedSize bool

	cursor   desktop.Cursor
	canvas   *glCanvas
	driver   *gLDriver
	painter  *software.CanvasPainter
	title    string
	icon     fyne.Resource
	mainmenu *fyne.MainMenu

	master                          bool
	fullScreen, fullScreenSecondary bool
	centered, visible               bool

	mousePosUpdateProcessed    bool
	newMousePosX, newMousePosY float64
	mousePos                   fyne.Position
	mouseDragged               fyne.Draggable
	mouseDraggedObjStart       fyne.Position
	mouseDraggedOffset         fyne.Position
	mouseDragPos               fyne.Position
	mouseDragStarted           bool
	mouseButton                desktop.MouseButton
	mouseOver                  desktop.Hoverable
	mouseLastClick             fyne.CanvasObject
	mousePressed               fyne.CanvasObject
	mouseClickCount            int
	mouseCancelFunc            context.CancelFunc

	buttons   int // the mouse buttons last reported
	keys      nativeKeys
	isCurrent bool

	onClosed           func()
	onCloseIntercepted func()

	menuTogglePending       fyne.KeyName
	menuDeactivationPending fyne.KeyName

	xpos, ypos                      int
	width, height                   int
	requestedWidth, requestedHeight int
	shouldWidth, shouldHeight       int
	shouldExpand                    bool

	pending []func()

	lastWalkedTime   time.Time
	sizeLimitWarning sync.Once
}

func (w *window) CenterOnScreen() {
	w.centered = true
}

func (*window) doCenterOnScreen() {}

func (w *window) SetIcon(icon fyne.Resource) {
	w.icon = icon
}

func (w *window) SetMaster() {
	w.master = true
}

func (w *window) fitContent() {
	if w.canvas.Content() == nil || w.isClosing() {
		return
	}
	minWidth, minHeight := w.minSizeOnScreen()
	w.shouldWidth, w.shouldHeight = max(w.width, minWidth), max(w.height, minHeight)
	if w.width < minWidth || w.height < minHeight {
		w.shouldExpand = true
	}
}

func (*window) detectScale() float32 {
	return 1.0 // the screen's size is not known here; FYNE_SCALE tells
}

// fillWindow lays the canvas out in the window's own size.
func (w *window) fillWindow() {
	width, height := w.viewport.GetSize()
	size := w.computeCanvasSize(width, height)
	if w.width == width && w.height == height && w.canvas.size == size {
		return
	}
	w.width, w.height = width, height
	w.canvas.Resize(size)
	w.canvas.SetDirty()
}

func (w *window) resized() {
	if err := w.viewport.attach(); err != nil {
		fyne.LogError("Lost the window", err)
		return
	}
	w.fillWindow()
	w.canvas.SetDirty()
}

func (*window) DetachCurrentContext() {}

func (w *window) RescaleContext() {
	if w.isClosing() {
		return
	}
	w.width = 0 // whatever the size, at the new scale
	w.fillWindow()
	w.canvas.content.Refresh()
}

func (w *window) create() {
	width, height := w.screenSize(w.canvas.size)
	view, err := openWindow(w, width, height)
	if err != nil {
		w.driver.initFailed("window creation error", err)
		return
	}
	w.viewport = view

	w.painter = software.NewCanvasPainter(w.canvas)
	w.canvas.SetPainter(w.painter)

	w.canvas.detectedScale = w.detectScale()
	w.canvas.scale = w.calculatedScale()
	w.canvas.texScale = 1.0
	w.setDarkMode()
	w.fitContent()
	w.drainPendingEvents()
	w.requestedWidth, w.requestedHeight = w.width, w.height
	w.fillWindow()
	view.start()
}

func (w *window) view() *nativeWindow {
	if w.closing {
		return nil
	}
	return w.viewport
}

func (w *window) closed(*nativeWindow) {
	w.processClosed()
}

func (w *window) stateMessage(current bool) {
	if w.isClosing() || w.isCurrent == current {
		return
	}
	w.isCurrent = current
	w.processFocused(current)
}

func (w *window) mouseMessage(p image.Point, buttons int) {
	if w.isClosing() {
		return
	}
	w.newMousePosX, w.newMousePosY = float64(p.X), float64(p.Y)
	w.mousePosUpdateProcessed = false

	before := w.buttons
	w.buttons = buttons
	if before == buttons {
		return
	}
	w.ensurePositionProcessed()

	modifiers := w.keys.modifiers()
	for _, b := range []struct {
		bit    int
		button desktop.MouseButton
	}{
		{mouseLeft, desktop.MouseButtonPrimary},
		{mouseMiddle, desktop.MouseButtonTertiary},
		{mouseRight, desktop.MouseButtonSecondary},
	} {
		switch {
		case w.isClosing():
			return // a click can close the window
		case buttons&^before&b.bit != 0:
			w.processMouseClicked(b.button, press, modifiers)
		case before&^buttons&b.bit != 0:
			w.processMouseClicked(b.button, release, modifiers)
		}
	}

	scroll := 0.0
	if buttons&^before&mouseWheelUp != 0 {
		scroll++
	}
	if buttons&^before&mouseWheelDown != 0 {
		scroll--
	}
	if scroll != 0 && !w.isClosing() {
		if modifiers&fyne.KeyModifierShift != 0 {
			w.processMouseScrolled(scroll, 0)
		} else {
			w.processMouseScrolled(0, scroll)
		}
	}
}

// changedRect is the smallest rectangle around what differs between two
// frames of one size: all of it when there is no last one.
func changedRect(last, img *image.NRGBA) image.Rectangle {
	if last == nil || last.Rect != img.Rect {
		return img.Rect
	}
	width, height := img.Rect.Dx(), img.Rect.Dy()
	row := func(m *image.NRGBA, y int) []byte { return m.Pix[y*m.Stride : y*m.Stride+width*4] }
	same := func(y int) bool { return string(row(last, y)) == string(row(img, y)) }

	top, bottom := 0, height
	for top < bottom && same(top) {
		top++
	}
	for bottom > top && same(bottom-1) {
		bottom--
	}
	left, right := width*4, 0
	for y := top; y < bottom; y++ {
		a, b := row(last, y), row(img, y)
		for i := 0; i < left; i++ {
			if a[i] != b[i] {
				left = i
				break
			}
		}
		for i := len(a) - 1; i >= right; i-- {
			if a[i] != b[i] {
				right = i + 1
				break
			}
		}
	}
	if left >= right {
		return image.Rectangle{}
	}
	return image.Rect(left/4, top, (right+3)/4, bottom)
}
