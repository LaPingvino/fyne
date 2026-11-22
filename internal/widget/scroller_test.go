package widget_test

import (
	"image/color"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/internal/widget"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/stretchr/testify/assert"
)

func TestScrollContainer_Theme(t *testing.T) {
	rect := canvas.NewRectangle(color.Transparent)
	rect.SetMinSize(fyne.NewSize(250, 250))
	scroll := widget.NewScroll(rect)

	w := test.NewTempWindow(t, scroll)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(100, 100))
	test.AssertImageMatches(t, "scroll/theme_initial.png", w.Canvas().Capture())

	test.WithTestTheme(t, func() {
		time.Sleep(100 * time.Millisecond)
		scroll.Refresh()
		test.AssertImageMatches(t, "scroll/theme_changed.png", w.Canvas().Capture())
	})
}

func TestScrollContainer_ThemeOverride(t *testing.T) {
	rect := canvas.NewRectangle(color.Transparent)
	rect.SetMinSize(fyne.NewSize(250, 250))
	scroll := widget.NewScroll(rect)
	scroll.Resize(fyne.NewSize(100, 100))

	w := test.NewTempWindow(t, scroll)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(100, 100))
	test.ApplyTheme(t, test.NewTheme())
	test.AssertImageMatches(t, "scroll/theme_changed.png", w.Canvas().Capture())

	normal := test.Theme()
	bg := canvas.NewRectangle(normal.Color(theme.ColorNameBackground, theme.VariantDark))
	w.SetContent(container.NewStack(bg, container.NewThemeOverride(scroll, normal)))
	w.Resize(fyne.NewSize(100, 100))
	// TODO why is this off by a 1bit RGB difference?
	// test.AssertImageMatches(t, "scroll/theme_initial.png", w.Canvas().Capture())
}

func TestScrollContainer_AccessibilityRoleAndLabel(t *testing.T) {
	scroll := widget.NewScroll(canvas.NewRectangle(color.Transparent))

	assert.Equal(t, fyne.AccessibleRoleContainer, scroll.AccessibilityRole())
	assert.Equal(t, "", scroll.AccessibilityLabel())
}

func TestScrollContainer_AccessibilityChildren(t *testing.T) {
	content := canvas.NewRectangle(color.Transparent)
	scroll := widget.NewScroll(content)

	children := scroll.AccessibilityChildren()

	assert.Equal(t, []fyne.CanvasObject{content}, children)
}

func TestScrollContainer_AccessibilityChildren_NilContent(t *testing.T) {
	scroll := &widget.Scroll{}

	assert.Nil(t, scroll.AccessibilityChildren())
}

func TestScroll_CanScroll(t *testing.T) {
	rect := canvas.NewRectangle(color.Black)
	rect.SetMinSize(fyne.NewSize(100, 300))
	s := widget.NewVScroll(rect)
	s.Resize(fyne.NewSize(100, 100))
	assert.False(t, s.CanScroll(0, 10), "at the top, scrolling up has nowhere to go")
	assert.True(t, s.CanScroll(0, -10))
	s.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.NewDelta(0, -500)})
	assert.False(t, s.CanScroll(0, -10), "at the end")
	assert.True(t, s.CanScroll(0, 10))

	short := canvas.NewRectangle(color.Black)
	short.SetMinSize(fyne.NewSize(100, 50))
	fits := widget.NewVScroll(short)
	fits.Resize(fyne.NewSize(100, 100))
	assert.False(t, fits.CanScroll(0, -10), "content that fits never scrolls")

	none := widget.NewVScroll(rect)
	none.Direction = widget.ScrollNone
	none.Resize(fyne.NewSize(100, 100))
	assert.False(t, none.CanScroll(0, -10))
}
