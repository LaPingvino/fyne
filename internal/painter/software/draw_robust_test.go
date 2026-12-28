package software_test

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	swdriver "fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/internal/painter/software"
	"fyne.io/fyne/v2/test"
)

// Layouts hand out sizes that are zero or negative on one side (a dialog
// opening, a window made very small), and an image may have nothing to show.
// The OpenGL painter draws nothing then; so must this one, instead of ending
// the app where it draws the windows.
func TestCanvasPainter_DegenerateObjects(t *testing.T) {
	test.NewTempApp(t)
	red := color.NRGBA{R: 0xff, A: 0xff}
	pic := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	img := func(i image.Image, fill canvas.ImageFill, mode canvas.ImageScale, radius float32) func() fyne.CanvasObject {
		return func() fyne.CanvasObject {
			o := canvas.NewImageFromImage(i)
			o.FillMode, o.ScaleMode, o.CornerRadius = fill, mode, radius
			return o
		}
	}

	kinds := map[string]func() fyne.CanvasObject{
		"arc":      func() fyne.CanvasObject { return canvas.NewArc(0, 90, 0.5, red) },
		"blur":     func() fyne.CanvasObject { return canvas.NewBlur(3) },
		"circle":   func() fyne.CanvasObject { return canvas.NewCircle(red) },
		"ellipse":  func() fyne.CanvasObject { return canvas.NewEllipse(red) },
		"gradient": func() fyne.CanvasObject { return canvas.NewHorizontalGradient(red, color.Transparent) },
		"radial":   func() fyne.CanvasObject { return canvas.NewRadialGradient(red, color.Transparent) },
		"line":     func() fyne.CanvasObject { return canvas.NewLine(red) },
		"polygon":  func() fyne.CanvasObject { return canvas.NewPolygon(5, red) },
		"rectangle": func() fyne.CanvasObject {
			return canvas.NewRectangle(red)
		},
		"arc without colour":       func() fyne.CanvasObject { return &canvas.Arc{EndAngle: 90} },
		"circle without colour":    func() fyne.CanvasObject { return &canvas.Circle{} },
		"ellipse without colour":   func() fyne.CanvasObject { return &canvas.Ellipse{} },
		"line without colour":      func() fyne.CanvasObject { return &canvas.Line{StrokeWidth: 1} },
		"polygon without sides":    func() fyne.CanvasObject { return &canvas.RegularPolygon{FillColor: red} },
		"polygon without points":   func() fyne.CanvasObject { return &canvas.ArbitraryPolygon{FillColor: red} },
		"rectangle without colour": func() fyne.CanvasObject { return &canvas.Rectangle{} },
		"rounded rectangle": func() fyne.CanvasObject {
			return &canvas.Rectangle{FillColor: red, StrokeColor: red, StrokeWidth: 2, CornerRadius: 6}
		},
		"aspect rectangle": func() fyne.CanvasObject { return &canvas.Rectangle{FillColor: red, Aspect: 2} },
		"raster": func() fyne.CanvasObject {
			return canvas.NewRaster(func(w, h int) image.Image { return image.NewNRGBA(image.Rect(0, 0, w, h)) })
		},
		"raster without generator": func() fyne.CanvasObject { return canvas.NewRaster(nil) },
		"raster without picture": func() fyne.CanvasObject {
			return canvas.NewRaster(func(int, int) image.Image { return nil })
		},
		"text":       func() fyne.CanvasObject { return canvas.NewText("Hi", red) },
		"empty text": func() fyne.CanvasObject { return &canvas.Text{} },
	}
	for _, fill := range []canvas.ImageFill{canvas.ImageFillStretch, canvas.ImageFillContain, canvas.ImageFillOriginal, canvas.ImageFillCover} {
		for _, mode := range []canvas.ImageScale{canvas.ImageScaleSmooth, canvas.ImageScalePixels, canvas.ImageScaleFastest} {
			kinds[fmt.Sprintf("image %d/%d", fill, mode)] = img(pic, fill, mode, 0)
			kinds[fmt.Sprintf("rounded image %d/%d", fill, mode)] = img(pic, fill, mode, 3)
			kinds[fmt.Sprintf("no image %d/%d", fill, mode)] = img(nil, fill, mode, 0)
			kinds[fmt.Sprintf("blank image %d/%d", fill, mode)] = img(image.NewNRGBA(image.Rectangle{}), fill, mode, 0)
		}
	}

	sides := []float32{-20, -0.4, 0, 0.2, 1, 30}
	positions := []fyne.Position{{}, {X: -15, Y: -15}, {X: 45, Y: 45}, {X: 500, Y: 500}}
	c := swdriver.NewCanvas()
	c.SetPadded(false)
	c.Resize(fyne.NewSize(50, 50))
	for _, scale := range []float32{1, 1.7} {
		c.SetScale(scale)
		for name, create := range kinds {
			t.Run(fmt.Sprintf("%s at %v", name, scale), func(t *testing.T) {
				for _, w := range sides {
					for _, h := range sides {
						for _, pos := range positions {
							func() {
								defer func() {
									if r := recover(); r != nil {
										t.Errorf("size %vx%v at %v: %v", w, h, pos, r)
									}
								}()
								o := create()
								o.Resize(fyne.NewSize(w, h))
								p := software.NewCanvasPainter(c)
								p.SetOutputSize(50, 50)
								p.StopClipping()
								p.Paint(o, pos, fyne.NewSize(50, 50), nil)
							}()
						}
					}
				}
			})
		}
	}
}
