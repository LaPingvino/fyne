package glfw

import (
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"fyne.io/fyne/v2"
)

func init() {
	prepareSystem = messagesToFile
}

// messagesToFile sends what the program prints to /tmp/NAME.log from here on, if
// it would land in the window that the program is about to cover: rio paints it
// over the picture, and once that window is full of text it blocks the program
// until somebody scrolls. Output that already goes elsewhere stays as it is.
func messagesToFile() {
	var file *os.File
	for fd := 1; fd <= 2; fd++ {
		if name, err := syscall.Fd2path(fd); err != nil || !strings.HasSuffix(name, "/dev/cons") {
			continue
		}
		if file == nil {
			var err error
			name := filepath.Join("/tmp", filepath.Base(os.Args[0])+".log")
			if file, err = os.Create(name); err != nil {
				(*rioWindow)(nil).wctl("scroll") // then at least it does not block
				return
			}
			defer file.Close()
		}
		_, _ = syscall.Dup(int(file.Fd()), fd)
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
