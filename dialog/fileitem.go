package dialog

import (
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/FyshOS/fancyfs"
)

const (
	cellWidthIcon = iconSize * 1.25

	folderInsetBottom       = 25
	folderInsetBottomInline = 6
	folderInsetTop          = 20
	folderInsetTopInline    = 6
	folderInsetX            = 10
	folderInsetXInline      = 4

	iconSize       = 64
	iconSizeInline = 24

	// minNameShare is the part of an inline row the name keeps before the
	// format or the badge give way.
	minNameShare = 0.45
)

type fileDialogItem struct {
	widget.BaseWidget
	picker *fileDialog

	name     string
	kind     string // its badge, if the dialog has file kinds
	id       int    // id in the parent container
	choose   func(id int)
	open     func()
	location fyne.URI
	dir      bool

	lastClick time.Time
}

func (i *fileDialogItem) CreateRenderer() fyne.WidgetRenderer {
	text := widget.NewLabelWithStyle(i.name, fyne.TextAlignCenter, fyne.TextStyle{})
	text.Truncation = fyne.TextTruncateEllipsis
	text.Wrapping = fyne.TextWrapBreak
	icon := widget.NewFileIcon(i.location)
	over := &canvas.Image{}
	th := i.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	badge := canvas.NewRectangle(th.Color(theme.ColorNameInputBackground, v))
	badge.CornerRadius = th.Size(theme.SizeNameInputRadius)
	kind := canvas.NewText("", th.Color(theme.ColorNameForeground, v))
	kind.TextSize = th.Size(theme.SizeNameCaptionText)
	kind.TextStyle.Bold = true
	format := canvas.NewText("", th.Color(theme.ColorNamePlaceHolder, v))
	format.TextSize = th.Size(theme.SizeNameCaptionText)

	return &fileItemRenderer{
		item:         i,
		icon:         icon,
		text:         text,
		over:         over,
		badge:        badge,
		kind:         kind,
		format:       format,
		objects:      []fyne.CanvasObject{icon, text, over, badge, kind, format},
		fileTextSize: widget.NewLabel("M\nM").MinSize().Height, // cache two-line label height,
	}
}

func (i *fileDialogItem) setLocation(l fyne.URI, dir, up bool) {
	i.dir = dir
	i.location = l
	i.name = l.Name()

	if i.picker.view == GridView {
		ext := filepath.Ext(i.name[1:])
		i.name = i.name[:len(i.name)-len(ext)]
	}

	if up {
		i.name = "(" + lang.X("file.parent", "Parent") + ")"
	}

	i.kind = ""
	if !dir {
		i.kind = i.picker.kindOf(l)
	}
	label := l.Name()
	if up {
		label = i.name
	}
	if i.kind != "" {
		label += ", " + i.kind
	}
	fyne.SetAccessibleLabel(i, label)

	i.Refresh()
}

func (i *fileDialogItem) Tapped(*fyne.PointEvent) {
	if i.choose != nil {
		i.choose(i.id)
	}
	now := time.Now()
	if !i.dir && now.Sub(i.lastClick) < fyne.CurrentApp().Driver().DoubleTapDelay() && i.open != nil {
		// It is a double click, so we ask the dialog to open
		i.open()
	}
	i.lastClick = now
}

func (f *fileDialog) newFileItem(location fyne.URI, dir, up bool) *fileDialogItem {
	item := &fileDialogItem{
		picker:   f,
		location: location,
		name:     location.Name(),
		dir:      dir,
	}

	if f.view == GridView {
		ext := filepath.Ext(item.name[1:])
		item.name = item.name[:len(item.name)-len(ext)]
	}

	if up {
		item.name = "(" + lang.X("file.parent", "Parent") + ")"
	}

	item.ExtendBaseWidget(item)
	return item
}

type fileItemRenderer struct {
	item         *fileDialogItem
	fileTextSize float32

	icon    *widget.FileIcon
	text    *widget.Label
	over    *canvas.Image
	objects []fyne.CanvasObject

	badge        *canvas.Rectangle
	kind, format *canvas.Text

	showBadge, showFormat bool
}

func (s *fileItemRenderer) Layout(size fyne.Size) {
	if s.item.picker.view == GridView {
		s.icon.Resize(fyne.NewSquareSize(iconSize))
		s.icon.Move(fyne.NewPos((size.Width-iconSize)/2, 0))

		s.over.Resize(fyne.NewSize(iconSize-folderInsetX*2, iconSize-folderInsetX-folderInsetBottom))
		s.over.Move(s.icon.Position().AddXY(folderInsetX, folderInsetTop))

		s.text.Alignment = fyne.TextAlignCenter
		s.text.Resize(fyne.NewSize(size.Width, s.fileTextSize))
		s.text.Move(fyne.NewPos(0, size.Height-s.fileTextSize))

		// the kind on the icon's foot
		kindSize := s.kind.MinSize()
		pad := theme.Padding()
		s.badge.Resize(kindSize.AddWidthHeight(pad*2, 0))
		s.badge.Move(fyne.NewPos((size.Width-kindSize.Width)/2-pad, iconSize-kindSize.Height))
		s.kind.Move(s.badge.Position().AddXY(pad, 0))
		s.showBadge, s.showFormat = s.item.kind != "", false
	} else {
		s.icon.Resize(fyne.NewSquareSize(iconSizeInline))
		s.icon.Move(fyne.NewPos(theme.Padding(), (size.Height-iconSizeInline)/2))

		s.over.Resize(fyne.NewSize(iconSizeInline-folderInsetXInline*2, iconSizeInline-folderInsetXInline-folderInsetBottomInline))
		s.over.Move(s.icon.Position().AddXY(folderInsetXInline, folderInsetTopInline))

		s.text.Alignment = fyne.TextAlignLeading
		textMin := s.text.MinSize()
		s.text.Resize(fyne.NewSize(size.Width, textMin.Height))
		s.text.Move(fyne.NewPos(iconSizeInline, (size.Height-textMin.Height)/2))

		// the kind and format at the row's end, in columns: the formats as wide as the widest
		// usual one, the badges' right edges in line; where the name would have too little
		// room (a phone), the format goes, then the badge
		pad := theme.Padding()
		formatSize := s.format.MinSize()
		column := max(formatSize.Width, fyne.MeasureText("FOUNTAIN", s.format.TextSize, s.format.TextStyle).Width)
		kindSize := s.kind.MinSize()
		room := func(right float32) bool { return right-kindSize.Width-pad*3-iconSizeInline >= size.Width*minNameShare }
		right := size.Width - column - pad*2
		showFormat := room(right)
		if !showFormat {
			right = size.Width - pad
		}
		s.showBadge = s.item.kind != "" && room(right)
		s.showFormat = s.showBadge && showFormat
		s.format.Move(fyne.NewPos(size.Width-column-pad, (size.Height-formatSize.Height)/2))
		s.badge.Resize(kindSize.AddWidthHeight(pad*2, 0))
		s.badge.Move(fyne.NewPos(right-kindSize.Width-pad*2, (size.Height-kindSize.Height)/2))
		s.kind.Move(s.badge.Position().AddXY(pad, 0))
		if s.showBadge {
			s.text.Resize(fyne.NewSize(s.badge.Position().X-iconSizeInline, textMin.Height))
		}
	}
	s.badge.Hidden = !s.showBadge
	s.kind.Hidden = !s.showBadge
	s.format.Hidden = !s.showFormat
}

func (s *fileItemRenderer) MinSize() fyne.Size {
	if s.item.picker.view == GridView {
		return fyne.NewSize(cellWidthIcon, iconSize+s.fileTextSize)
	}

	textMin := s.text.MinSize()
	return fyne.NewSize(iconSizeInline+textMin.Width+theme.Padding(), textMin.Height)
}

func (s *fileItemRenderer) Refresh() {
	s.fileTextSize = widget.NewLabel("M\nM").MinSize().Height // cache two-line label height

	s.text.SetText(s.item.name)
	s.icon.SetURI(s.item.location)
	s.kind.Text = s.item.kind
	s.format.Text = ""
	if s.item.kind != "" {
		s.format.Text = strings.ToUpper(strings.TrimPrefix(s.item.location.Extension(), "."))
	}
	th := s.item.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()
	s.badge.FillColor = th.Color(theme.ColorNameInputBackground, v)
	s.kind.Color = th.Color(theme.ColorNameForeground, v)
	s.format.Color = th.Color(theme.ColorNamePlaceHolder, v)
	s.Layout(s.item.Size())
	s.badge.Refresh()
	s.kind.Refresh()
	s.format.Refresh()

	loc := s.item.location
	if loc.Path()[len(loc.Path())-1] == '/' {
		loc, _ = storage.ParseURI(loc.String()[:len(loc.String())-1])
	}

	if ff, _ := fancyfs.DetailsForFolder(loc); ff != nil {
		if ff.BackgroundURI != nil {
			s.over.File = ff.BackgroundURI.Path()
		} else {
			s.over.File = ""
		}
		if ff.BackgroundResource != nil {
			s.over.Resource = theme.NewColoredResource(ff.BackgroundResource, theme.ColorNameBackground)
		} else {
			s.over.Resource = nil
		}
		s.over.FillMode = ff.BackgroundFill
	} else {
		s.over.File = ""
		s.over.Resource = nil
		s.over.Image = nil
	}

	s.over.Refresh()
}

func (s *fileItemRenderer) Objects() []fyne.CanvasObject {
	return s.objects
}

func (*fileItemRenderer) Destroy() {
}
