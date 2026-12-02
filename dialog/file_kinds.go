package dialog

import (
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// classifyWorkers is how many files are classified at once.
const classifyWorkers = 4

// classifyFlush is how long classified files wait to be shown together.
const classifyFlush = 80 * time.Millisecond

// classifiedDo runs the showing of classified files on the main goroutine;
// a test runs it on its own.
var classifiedDo = fyne.Do

// SetFileKinds lets the user show the files of one kind at a time, such as "Screenplay"
// or "Novel": a row of toggles above the files, one per kind and "Everything" last,
// and a badge on each file naming its kind.
// The classify function tells which of the kinds a file is, or "" if it is none of them;
// it can look inside the file, as the dialog calls it in the background, a few files at a time,
// once per file while the dialog is open. Until a file's kind is known it shows only under
// "Everything". The first kind is shown when the dialog opens.
// A filter set with SetFilter or SetFilters still applies.
// It is normally called before the dialog is shown.
//
// Since: 2.9
func (f *FileDialog) SetFileKinds(kinds []string, classify func(fyne.URI) string) {
	var of func(fyne.URI) FileKind
	if classify != nil {
		of = func(u fyne.URI) FileKind {
			kind := strings.TrimSpace(classify(u))
			if kind == "" {
				return FileKind{}
			}
			return FileKind{Kinds: []string{kind}, Badge: kind}
		}
	}
	f.SetFileKindsOf(kinds, of, nil)
}

// FileKind is what the classify function of SetFileKindsOf tells of a file.
//
// Since: 2.9
type FileKind struct {
	// Kinds are the kinds the file is shown under: of the dialog's kinds, as many as it is
	// (a PDF a screenplay and a novel could be), and any kind a named filter's Kind names
	// that has no toggle of its own (a kind within a kind, such as scans among screenplays).
	Kinds []string
	// Badge is the word on the file, such as its kind, or "" for none.
	Badge string
}

// SetFileKindsOf is SetFileKinds for files that can be of more than one kind, or of a
// kind only a named filter shows, with a badge of their own: classify tells the kinds a
// file is shown under and its badge. Until it has, a file is shown under the kinds
// unknown gives (none if unknown is nil, as with SetFileKinds: only under "Everything");
// unknown is called while the files are listed, so it must not look inside them.
//
// Since: 2.9
func (f *FileDialog) SetFileKindsOf(kinds []string, classify func(fyne.URI) FileKind, unknown func(fyne.URI) []string) {
	if f.isDirectory() {
		fyne.LogError("Cannot set file kinds for a folder dialog", nil)
		return
	}
	f.kinds = nil
	f.classify = nil
	f.unknownKinds = nil
	f.kind = ""
	if len(kinds) > 0 && classify != nil {
		f.kinds = append([]string{}, kinds...)
		f.classify = classify
		f.unknownKinds = unknown
		f.kind = kinds[0]
	}
	if f.dialog != nil {
		f.dialog.updateKinds()
		f.dialog.refreshDir(f.dialog.dir)
	}
}

// SetFileKindLabels names the kind toggles: label gives the name shown for a kind
// (such as its translation), the kinds themselves staying what classify and the
// named filters' Kind say. Without it a toggle shows its kind as it is.
//
// Since: 2.9
func (f *FileDialog) SetFileKindLabels(label func(kind string) string) {
	f.kindLabel = label
	if f.dialog != nil {
		f.dialog.updateKinds()
		f.dialog.refreshDir(f.dialog.dir)
	}
}

// SelectFileKind shows the files of one of the kinds set with SetFileKinds,
// or every file if kind is "".
//
// Since: 2.9
func (f *FileDialog) SelectFileKind(kind string) {
	if kind != "" && !containsString(f.kinds, kind) {
		fyne.LogError("Unknown file kind "+kind, nil)
		return
	}
	if f.dialog != nil {
		f.dialog.setKind(kind)
		f.dialog.syncFilterToKind()
		return
	}
	f.kind = kind
	if len(f.filters) == 0 {
		return
	}
	if kind == "" {
		f.filterIndex = len(f.filters) - 1
	} else if f.filters[f.filterIndex].Kind != kind {
		f.filterIndex = len(f.filters) - 1
		for i, filter := range f.filters {
			if filter.Kind == kind {
				f.filterIndex = i
				break
			}
		}
	}
	f.filter = f.filters[f.filterIndex].Filter
}

func containsString(list []string, s string) bool {
	for _, item := range list {
		if item == s {
			return true
		}
	}
	return false
}

// fileKinds is the state of a dialog's kind toggles and the files it has classified.
type fileKinds struct {
	buttons []*widget.Button
	known   map[string]FileKind // by URI
	pending map[string]bool     // URIs being classified

	mu      sync.Mutex
	results map[string]FileKind // classified, not yet shown
	flush   *time.Timer
	queue   chan fyne.URI
	done    chan struct{} // closed when the dialog's classifying ends
}

// updateKinds makes the kind toggles if the dialog has kinds.
func (f *fileDialog) updateKinds() {
	f.stopClassifying()
	f.fileKinds.buttons = nil
	f.fileKinds.pending = map[string]bool{}
	if f.fileKinds.known == nil {
		f.fileKinds.known = map[string]FileKind{}
	}
	if len(f.file.kinds) == 0 {
		f.updateTypeRow()
		return
	}

	names := append(append([]string{}, f.file.kinds...), "")
	for _, kind := range names {
		kind := kind
		label := kind
		if f.file.kindLabel != nil && kind != "" {
			label = f.file.kindLabel(kind)
		}
		if kind == "" {
			label = lang.L("Everything")
		}
		b := widget.NewButton(label, func() {
			f.setKind(kind)
			f.syncFilterToKind()
		})
		f.fileKinds.buttons = append(f.fileKinds.buttons, b)
	}
	f.styleKindButtons()
	f.updateTypeRow()
}

// styleKindButtons marks the toggle of the kind shown.
func (f *fileDialog) styleKindButtons() {
	names := append(append([]string{}, f.file.kinds...), "")
	for i, b := range f.fileKinds.buttons {
		label := b.Text
		if names[i] == f.file.kind {
			b.Importance = widget.HighImportance
			fyne.SetAccessibleLabel(b, label+", "+lang.L("shown"))
		} else {
			b.Importance = widget.LowImportance
			fyne.SetAccessibleLabel(b, label)
		}
		b.Refresh()
	}
}

// setKind shows the files of a kind, or all of them for "".
func (f *fileDialog) setKind(kind string) {
	f.file.kind = kind
	f.styleKindButtons()
	f.applyKind()
}

// syncFilterToKind chooses the named filter of the kind just chosen,
// so the file type select does not hide its files.
func (f *fileDialog) syncFilterToKind() {
	if f.fileType == nil {
		return
	}
	filters := f.file.filters
	current := filters[f.file.filterIndex]
	if f.file.kind == "" {
		if current.Filter != nil {
			f.fileType.SetSelectedIndex(len(filters) - 1)
		}
		return
	}
	if current.Kind == f.file.kind {
		return
	}
	for i, filter := range filters {
		if filter.Kind == f.file.kind {
			f.fileType.SetSelectedIndex(i)
			return
		}
	}
	f.fileType.SetSelectedIndex(len(filters) - 1)
}

// syncKindToFilter shows the kind of the named filter just chosen.
func (f *fileDialog) syncKindToFilter(filter NamedFilter) {
	if len(f.file.kinds) == 0 {
		return
	}
	if filter.Filter == nil {
		f.setKind("")
	} else if filter.Kind != "" && filter.Kind != f.file.kind {
		f.setKind(filter.Kind)
	}
}

// ofKind is the listing with only the files of the kind shown; folders stay.
func (f *fileDialog) ofKind(listing []fyne.URI) []fyne.URI {
	if len(f.file.kinds) == 0 || f.file.kind == "" {
		return listing
	}
	var out []fyne.URI
	for i, u := range listing {
		if _, dir := u.(fyne.ListableURI); dir || (i == 0 && f.dir != nil && len(u.Path()) < len(f.dir.Path())) {
			out = append(out, u)
		} else if containsString(f.kindsOf(u), f.file.kind) {
			out = append(out, u)
		}
	}
	return out
}

// kindsOf are the kinds a file is shown under: the ones it is classified as, or until
// then the ones it may be (SetFileKindsOf's unknown).
func (f *fileDialog) kindsOf(u fyne.URI) []string {
	if kind, ok := f.fileKinds.known[u.String()]; ok {
		return kind.Kinds
	}
	if f.file.unknownKinds != nil {
		return f.file.unknownKinds(u)
	}
	return nil
}

// applyKind shows the files of the kind shown, keeping the file selected.
func (f *fileDialog) applyKind() {
	if f.files == nil {
		return
	}
	f.data = f.ofKind(f.listing)
	f.files.Unselect(f.selectedID)
	if f.selected != nil {
		for i, u := range f.data {
			if u.String() == f.selected.String() {
				f.selectedID = i
				switch files := f.files.(type) {
				case *widget.GridWrap:
					files.Select(i)
				case *widget.List:
					files.Select(i)
				}
				break
			}
		}
	}
	f.files.Refresh()
}

// kindOf is the kind badge of a file: its badge, "checking…" until its kind is known,
// or "" if the dialog has no kinds.
func (f *fileDialog) kindOf(u fyne.URI) string {
	if len(f.file.kinds) == 0 {
		return ""
	}
	if kind, ok := f.fileKinds.known[u.String()]; ok {
		return kind.Badge
	}
	if f.fileKinds.pending[u.String()] {
		return lang.L("checking…")
	}
	return ""
}

// classifyFiles classifies the files of a listing not yet known, in the background.
func (f *fileDialog) classifyFiles(listing []fyne.URI) {
	classify := f.file.classify
	if classify == nil {
		return
	}
	var todo []fyne.URI
	for _, u := range listing {
		if _, dir := u.(fyne.ListableURI); dir {
			continue
		}
		key := u.String()
		if _, ok := f.fileKinds.known[key]; ok || f.fileKinds.pending[key] {
			continue
		}
		f.fileKinds.pending[key] = true
		todo = append(todo, u)
	}
	if len(todo) == 0 {
		return
	}
	if f.fileKinds.queue == nil {
		f.fileKinds.queue = make(chan fyne.URI)
		f.fileKinds.done = make(chan struct{})
		for i := 0; i < classifyWorkers; i++ {
			go f.classifyWorker(f.fileKinds.queue, f.fileKinds.done, classify)
		}
	}
	queue, done := f.fileKinds.queue, f.fileKinds.done
	go func() {
		for _, u := range todo {
			select {
			case queue <- u:
			case <-done:
				return
			}
		}
	}()
}

func (f *fileDialog) classifyWorker(queue <-chan fyne.URI, done <-chan struct{}, classify func(fyne.URI) FileKind) {
	for {
		var u fyne.URI
		select {
		case u = <-queue:
		case <-done:
			return
		}
		kind := classify(u)
		k := &f.fileKinds
		k.mu.Lock()
		if k.results == nil {
			k.results = map[string]FileKind{}
		}
		k.results[u.String()] = kind
		if k.flush == nil {
			k.flush = time.AfterFunc(classifyFlush, func() { classifiedDo(f.showClassified) })
		}
		k.mu.Unlock()
	}
}

// showClassified shows the files classified since it last ran.
func (f *fileDialog) showClassified() {
	k := &f.fileKinds
	k.mu.Lock()
	results := k.results
	k.results = nil
	k.flush = nil
	k.mu.Unlock()
	for key, kind := range results {
		k.known[key] = kind
		delete(k.pending, key)
	}
	if f.file.kind != "" {
		f.applyKind()
	} else if f.files != nil {
		f.files.Refresh()
	}
}

// stopClassifying lets the background classification end with the dialog.
func (f *fileDialog) stopClassifying() {
	if f.fileKinds.done != nil {
		close(f.fileKinds.done)
		f.fileKinds.done = nil
		f.fileKinds.queue = nil
	}
}

// narrowWidth is the width of a window under which the kind toggles go over the file type select.
const narrowWidth = 600

// narrow reports whether the dialog's window is a phone's or as narrow.
func (f *fileDialog) narrow() bool {
	w := f.file.parent.Canvas().Size().Width
	return w > 0 && w < narrowWidth
}

// kindsTypeLayout sets the kind toggles before the file type select, or over it when narrow.
type kindsTypeLayout struct {
	narrow func() bool
}

func (l *kindsTypeLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	kinds, types := objects[0], objects[1]
	km, tm := kinds.MinSize(), types.MinSize()
	pad := theme.Padding()
	if l.narrow() {
		kinds.Resize(fyne.NewSize(size.Width, km.Height))
		kinds.Move(fyne.NewPos(0, 0))
		types.Resize(fyne.NewSize(size.Width, tm.Height))
		types.Move(fyne.NewPos(0, km.Height+pad))
		return
	}
	h := max(km.Height, tm.Height)
	kinds.Resize(fyne.NewSize(km.Width, h))
	kinds.Move(fyne.NewPos(0, 0))
	types.Resize(fyne.NewSize(size.Width-km.Width-pad, h))
	types.Move(fyne.NewPos(km.Width+pad, (h-tm.Height)/2))
}

func (l *kindsTypeLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	km, tm := objects[0].MinSize(), objects[1].MinSize()
	if l.narrow() {
		return fyne.NewSize(max(km.Width, tm.Width), km.Height+theme.Padding()+tm.Height)
	}
	return fyne.NewSize(km.Width+theme.Padding()+tm.Width, max(km.Height, tm.Height))
}
