package glfw

import (
	"os"
	"os/signal"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
)

// A window of rio's that is full of text and does not scroll blocks what is
// printed there until its user scrolls on. The program's messages land in the
// window it covers, so one too many would stop it for good, on its main
// goroutine as likely as not: have the text scroll.
func init() {
	prepareSystem = func() { (*rioWindow)(nil).wctl("scroll") }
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

func (*gLDriver) HasSecondaryDisplay() bool {
	return false
}

func (*gLDriver) SetSystemTrayMenu(*fyne.Menu) {
	// Plan 9 has no system tray
}

// catchTerm quits when rio deletes the window or the user interrupts.
func (d *gLDriver) catchTerm() {
	terminate := make(chan os.Signal, 1)
	signal.Notify(terminate, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)

	<-terminate
	fyne.Do(d.Quit)
}

func setDisableScreenBlank(bool) {}

func (*gLDriver) DoubleTapDelay() time.Duration {
	return 300 * time.Millisecond
}

// Declare conformity with Clipboard interface
var _ fyne.Clipboard = clipboard{}

func NewClipboard() fyne.Clipboard {
	return clipboard{}
}

// clipboard is rio's snarf buffer.
type clipboard struct{}

// Content returns the clipboard content
func (clipboard) Content() string {
	b, err := os.ReadFile("/dev/snarf")
	if err != nil {
		return ""
	}
	return string(b)
}

// SetContent sets the clipboard content
func (clipboard) SetContent(content string) {
	if err := os.WriteFile("/dev/snarf", []byte(content), 0o666); err != nil {
		fyne.LogError("Could not write the snarf buffer", err)
	}
}
