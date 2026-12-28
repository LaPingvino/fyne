package glfw

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// The window Plan 9 gives a program: rio(4)'s files in /dev, or the whole
// screen outside rio. It is drawn through draw(3), and reports its mouse,
// keyboard and state from a goroutine each; what they report waits in events
// until the driver polls for it on the main goroutine.

const (
	rioBorder = 4 // the frame rio draws around a window (Borderwidth in draw.h)

	drawWindow = 1 // image ids on our connection to draw(3)
	drawBuffer = 2
	drawOpaque = 3
	drawFill   = 4

	chanXRGB32 = 0x68081828 // x8r8g8b8 of image(6)
	chanGrey1  = 0x31       // k1

	defaultDrawChunk = 8000 // libdraw's, when the device does not say
)

type rioWindow struct {
	owner *window

	ctl, data *os.File // draw(3)'s /dev/draw/new and its data file
	chunk     int      // the longest message data takes in one write
	cursorFd  *os.File

	r      image.Rectangle // the window on the screen, without rio's border
	buffer image.Rectangle // the size of drawBuffer
	named  bool            // drawWindow is in use
	last   *image.NRGBA    // the frame on the screen, to send only what changes
	err    error           // the last drawing error reported

	asked       image.Point // the size grow asked rio for last
	shouldClose bool

	mu     sync.Mutex
	events []func()
}

// openRioWindow connects to the window the program was started in.
func openRioWindow() (*rioWindow, error) {
	ctl, err := os.OpenFile("/dev/draw/new", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	info, err := readDrawInfo(ctl)
	if err != nil {
		return nil, err
	}
	data, err := os.OpenFile("/dev/draw/"+strconv.Itoa(info[0])+"/data", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	v := &rioWindow{ctl: ctl, data: data, chunk: ioUnit(data)}

	// an opaque pixel, everywhere: the mask of plain copies
	if err := v.write(v.allocMsg(drawOpaque, chanGrey1, true, image.Rect(0, 0, 1, 1), 0xffffffff)); err != nil {
		return nil, err
	}
	return v, v.attach()
}

// readDrawInfo reads the 12 numbers that describe the connection and the
// current image; the channel format, not a number, reads as 0.
func readDrawInfo(f *os.File) (info [12]int, err error) {
	var buf [12 * 12]byte
	n, err := f.ReadAt(buf[:], 0)
	if n < len(buf)-1 {
		if err == nil || err == io.EOF {
			err = errors.New("short read from draw device")
		}
		return info, err
	}
	for i := range info {
		info[i], _ = strconv.Atoi(strings.TrimSpace(string(buf[i*12 : i*12+11])))
	}
	return info, nil
}

// ioUnit is iounit(2): the size of a write to f that arrives in one piece.
func ioUnit(f *os.File) int {
	b, _ := os.ReadFile(fmt.Sprintf("/fd/%dctl", f.Fd()))
	if fields := strings.Fields(string(b)); len(fields) >= 10 {
		if n, err := strconv.Atoi(fields[7]); err == nil && n >= 512 {
			return n
		}
	}
	return defaultDrawChunk
}

// attach finds the window's image. Rio gives it a new name whenever the
// window changes size or place.
func (v *rioWindow) attach() error {
	if v.named {
		_ = v.write(binary.LittleEndian.AppendUint32([]byte{'f'}, drawWindow))
		v.named = false
	}
	v.last = nil

	border := rioBorder
	name, err := os.ReadFile("/dev/winname")
	if err != nil || len(name) == 0 {
		name, border = []byte("noborder.screen"), 0 // no rio: the screen itself
	}
	msg := binary.LittleEndian.AppendUint32([]byte{'n'}, drawWindow)
	msg = append(msg, byte(len(name)))
	if err := v.write(append(msg, name...)); err != nil {
		return err
	}
	v.named = true
	info, err := readDrawInfo(v.ctl)
	if err != nil {
		return err
	}
	v.r = image.Rect(info[4], info[5], info[6], info[7]).Inset(border)
	return v.keepPicture()
}

// keepPicture puts the last frame in a new window, and its first pixel's color
// where that does not reach, until there is a frame of the new size. Without it
// the window shows rio's white, and the text under it, for that long.
func (v *rioWindow) keepPicture() error {
	if v.buffer.Empty() {
		return nil
	}
	msg := v.allocMsg(drawFill, chanXRGB32, true, image.Rect(0, 0, 1, 1), 0xffffffff)
	msg = append(msg, copyMsg(drawFill, drawBuffer, image.Rect(0, 0, 1, 1))...)
	msg = append(msg, copyMsg(drawWindow, drawFill, v.r)...)
	msg = append(msg, copyMsg(drawWindow, drawBuffer, v.buffer.Add(v.r.Min).Intersect(v.r))...)
	msg = binary.LittleEndian.AppendUint32(append(msg, 'f'), drawFill)
	return v.write(append(msg, 'v'))
}

// copyMsg copies the image src, from its corner, to r in dst.
func copyMsg(dst, src uint32, r image.Rectangle) []byte {
	msg := binary.LittleEndian.AppendUint32([]byte{'d'}, dst)
	msg = binary.LittleEndian.AppendUint32(msg, src)
	msg = binary.LittleEndian.AppendUint32(msg, drawOpaque)
	return append(appendRect(msg, r), make([]byte, 2*2*4)...) // the source and the mask start at 0, 0
}

func appendRect(b []byte, r image.Rectangle) []byte {
	for _, n := range [4]int{r.Min.X, r.Min.Y, r.Max.X, r.Max.Y} {
		b = binary.LittleEndian.AppendUint32(b, uint32(int32(n))) //gosec:disable G115 -- screen coordinates
	}
	return b
}

func (*rioWindow) allocMsg(id, channels uint32, repl bool, r image.Rectangle, rgba uint32) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{'b'}, id)
	b = binary.LittleEndian.AppendUint32(b, 0) // on no screen(2)
	b = append(b, 0)                           // Refbackup
	b = binary.LittleEndian.AppendUint32(b, channels)
	clip := r
	if repl {
		b = append(b, 1)
		clip = image.Rect(-0x3fffffff, -0x3fffffff, 0x3fffffff, 0x3fffffff)
	} else {
		b = append(b, 0)
	}
	b = appendRect(appendRect(b, r), clip)
	return binary.LittleEndian.AppendUint32(b, rgba)
}

func (v *rioWindow) write(msg []byte) error {
	_, err := v.data.Write(msg)
	return err
}

// draw puts a frame in the window, sending only the part that changed.
func (v *rioWindow) draw(img *image.NRGBA) {
	err := v.drawFrame(img)
	if err != nil {
		v.last = nil // rio may have replaced the window: its resize message follows
	}
	v.err = err
}

func (v *rioWindow) drawFrame(img *image.NRGBA) error {
	if !v.named || img.Rect.Empty() {
		return nil
	}
	if v.buffer != img.Rect {
		if !v.buffer.Empty() {
			if err := v.write(binary.LittleEndian.AppendUint32([]byte{'f'}, drawBuffer)); err != nil {
				return err
			}
			v.buffer = image.Rectangle{}
		}
		if err := v.write(v.allocMsg(drawBuffer, chanXRGB32, false, img.Rect, 0xffffffff)); err != nil {
			return err
		}
		v.buffer, v.last = img.Rect, nil
	}

	if changed := changedRect(v.last, img); !changed.Empty() {
		if err := v.load(img, changed); err != nil {
			return err
		}
	}

	// all of the window: copying within the device costs next to nothing
	msg := copyMsg(drawWindow, drawBuffer, img.Rect.Add(v.r.Min).Intersect(v.r))
	if err := v.write(append(msg, 'v')); err != nil {
		return err
	}

	if v.last == nil {
		v.last = image.NewNRGBA(img.Rect)
	}
	copy(v.last.Pix, img.Pix)
	return nil
}

// load sends the pixels of r to drawBuffer, in as many messages as it takes.
func (v *rioWindow) load(img *image.NRGBA, r image.Rectangle) error {
	const header = 1 + 4 + 4*4
	pixels := (v.chunk - header) / 4
	width := min(r.Dx(), pixels)
	rows := pixels / width
	msg := make([]byte, 0, v.chunk)
	for x := r.Min.X; x < r.Max.X; x += width {
		for y := r.Min.Y; y < r.Max.Y; y += rows {
			part := image.Rect(x, y, x+width, y+rows).Intersect(r)
			msg = binary.LittleEndian.AppendUint32(append(msg[:0], 'y'), drawBuffer)
			msg = appendRect(msg, part)
			for row := part.Min.Y; row < part.Max.Y; row++ {
				pix := img.Pix[img.PixOffset(part.Min.X, row):img.PixOffset(part.Max.X, row)]
				for i := 0; i < len(pix); i += 4 {
					msg = append(msg, pix[i+2], pix[i+1], pix[i], 0xff)
				}
			}
			if err := v.write(msg); err != nil {
				return err
			}
		}
	}
	return nil
}

// post leaves an event for the main goroutine.
func (v *rioWindow) post(f func()) {
	v.mu.Lock()
	v.events = append(v.events, f)
	v.mu.Unlock()
}

// poll runs the events that came in since the last time.
func (v *rioWindow) poll() {
	v.mu.Lock()
	events := v.events
	v.events = nil
	v.mu.Unlock()
	for _, f := range events {
		f()
	}
}

// readMouse passes on each message of mouse(3): buttons as its bit mask, the
// position in the window; resized for rio's "r" messages.
func (v *rioWindow) readMouse(moved func(p image.Point, buttons int), resized func()) {
	f, err := os.OpenFile("/dev/mouse", os.O_RDWR, 0)
	if err != nil {
		return
	}
	defer f.Close()
	buf := make([]byte, 1+5*12)
	for {
		n, err := f.Read(buf)
		if err != nil || n == 0 {
			return
		}
		fields := strings.Fields(string(buf[1:n]))
		if len(fields) < 3 {
			continue
		}
		x, _ := strconv.Atoi(fields[0])
		y, _ := strconv.Atoi(fields[1])
		buttons, _ := strconv.Atoi(fields[2])
		resize := buf[0] == 'r'
		v.post(func() {
			if resize {
				resized()
			}
			moved(image.Pt(x, y).Sub(v.r.Min), buttons)
		})
	}
}

// readKeyboard passes on the messages of kbdfs(8)'s kbd file: 'k' and 'K'
// with every key now down, 'c' with a character typed or repeated.
func (v *rioWindow) readKeyboard(message func(kind byte, keys []rune)) {
	f, err := os.Open("/dev/kbd")
	if err != nil {
		return
	}
	defer f.Close()
	buf := make([]byte, 1024)
	for {
		n, err := f.Read(buf)
		if err != nil || n == 0 {
			return
		}
		for _, m := range strings.Split(strings.TrimSuffix(string(buf[:n]), "\x00"), "\x00") {
			if m == "" || !utf8.ValidString(m) {
				continue
			}
			v.post(func() { message(m[0], []rune(m[1:])) })
		}
	}
}

// readState passes on, whenever rio reports it, whether the window is the
// current one.
func (v *rioWindow) readState(current func(bool)) {
	f, err := os.Open("/dev/wctl")
	if err != nil {
		v.post(func() { current(true) }) // no rio: the only window there is
		return
	}
	defer f.Close()
	buf := make([]byte, 128)
	for {
		n, err := f.Read(buf)
		if err != nil || n == 0 {
			return
		}
		fields := strings.Fields(string(buf[:n]))
		v.post(func() { current(len(fields) > 4 && fields[4] == "current") })
	}
}

// wctl sends rio a command for this window.
func (*rioWindow) wctl(command string) {
	f, err := os.OpenFile("/dev/wctl", os.O_WRONLY, 0)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(command)
}

// grow asks rio, once for each size, for a window at least this big.
func (v *rioWindow) grow(width, height int) {
	size := image.Pt(max(width, v.r.Dx()), max(height, v.r.Dy()))
	if size == v.r.Size() || size == v.asked {
		return
	}
	v.asked = size
	v.wctl(fmt.Sprintf("resize -dx %d -dy %d", size.X+2*rioBorder, size.Y+2*rioBorder))
}

// setCursor sets the pointer in the window; nil is rio's own arrow.
func (v *rioWindow) setCursor(cursor []byte) {
	if v.cursorFd == nil {
		f, err := os.OpenFile("/dev/cursor", os.O_WRONLY, 0)
		if err != nil {
			return
		}
		v.cursorFd = f // rio forgets the cursor when it is closed
	}
	if cursor == nil {
		cursor = []byte{0}
	}
	_, _ = v.cursorFd.Write(cursor)
}

// What the shared window code asks of a window. Rio decides on place and
// visibility, and a program has no closed or iconified state of its own.

func (v *rioWindow) GetSize() (width, height int) { return v.r.Dx(), v.r.Dy() }

func (v *rioWindow) GetFramebufferSize() (width, height int) { return v.GetSize() }

func (*rioWindow) GetContentScale() (x, y float32) { return 1, 1 }

func (*rioWindow) GetPos() (x, y int) { return 0, 0 }

func (*rioWindow) GetCursorPos() (x, y float64) { return 0, 0 }

func (*rioWindow) SetPos(int, int) {}

func (v *rioWindow) Show() { v.wctl("unhide") }

func (v *rioWindow) Hide() { v.wctl("hide") }

func (v *rioWindow) ShouldClose() bool { return v.shouldClose }

func (v *rioWindow) SetShouldClose(c bool) { v.shouldClose = c }

func (*rioWindow) SetTitle(title string) {
	_ = os.WriteFile("/dev/label", []byte(title), 0o666)
}

func (*rioWindow) MakeContextCurrent() {}

func (v *rioWindow) Destroy() {
	_ = v.data.Close()
	_ = v.ctl.Close()
	if v.cursorFd != nil {
		_ = v.cursorFd.Close()
	}
}
