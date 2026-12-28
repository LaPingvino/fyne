package software

import (
	"image"
	"image/draw"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/scale"
	"fyne.io/fyne/v2/theme"
)

// CanvasPainter draws a canvas object by object into an image in memory, as
// the GL painter does into a framebuffer: for drivers without OpenGL.
type CanvasPainter struct {
	canvas fyne.Canvas
	base   *image.NRGBA
	clip   image.Rectangle
}

// NewCanvasPainter creates a CanvasPainter for the given canvas.
func NewCanvasPainter(c fyne.Canvas) *CanvasPainter {
	return &CanvasPainter{canvas: c, base: image.NewNRGBA(image.Rectangle{})}
}

// Image returns the frame drawn last. It is drawn over by the next one.
func (p *CanvasPainter) Image() *image.NRGBA {
	return p.base
}

// Init is part of the driver's painter interface; there is nothing to set up.
func (*CanvasPainter) Init() {}

// Capture returns a copy of the frame drawn last.
func (p *CanvasPainter) Capture(fyne.Canvas) image.Image {
	img := image.NewNRGBA(p.base.Rect)
	copy(img.Pix, p.base.Pix)
	return img
}

// Clear fills the frame with the theme's background.
func (p *CanvasPainter) Clear() {
	p.clip = p.base.Rect
	bg := theme.Color(theme.ColorNameBackground)
	if !fillRectFastPath(p.base, p.base.Rect, bg) {
		draw.Draw(p.base, p.base.Rect, image.NewUniform(bg), image.Point{}, draw.Src)
	}
}

// Free is part of the driver's painter interface; no object has a texture.
func (*CanvasPainter) Free(fyne.CanvasObject) {}

// MaxTextureSize reports 0: only memory limits the size of a frame.
func (*CanvasPainter) MaxTextureSize() int { return 0 }

// SetFrameBufferScale is part of the driver's painter interface; a frame has
// one pixel for each of the output's.
func (*CanvasPainter) SetFrameBufferScale(float32) {}

// SetOutputSize sets the size of the frames, in pixels.
func (p *CanvasPainter) SetOutputSize(width, height int) {
	if r := image.Rect(0, 0, width, height); p.base.Rect != r {
		p.base = image.NewNRGBA(r)
		p.clip = r
	}
}

// StartClipping limits what follows to the given area of the canvas.
func (p *CanvasPainter) StartClipping(pos fyne.Position, size fyne.Size) {
	p.clip = image.Rect(
		scale.ToScreenCoordinate(p.canvas, pos.X),
		scale.ToScreenCoordinate(p.canvas, pos.Y),
		scale.ToScreenCoordinate(p.canvas, pos.X+size.Width),
		scale.ToScreenCoordinate(p.canvas, pos.Y+size.Height),
	).Intersect(p.base.Rect)
}

// StopClipping ends StartClipping.
func (p *CanvasPainter) StopClipping() {
	p.clip = p.base.Rect
}

// Paint draws one object, without its children.
func (p *CanvasPainter) Paint(obj fyne.CanvasObject, pos fyne.Position, frame fyne.Size, clip *internal.ClipItem) {
	if !obj.Visible() || p.clip.Empty() {
		return
	}

	clipPos, clipSize := fyne.Position{}, frame
	if clip != nil {
		clipPos, clipSize = clip.Rect()
	}
	size := obj.Size()
	if pos.Y > clipPos.Y+clipSize.Height || pos.Y+size.Height < clipPos.Y ||
		pos.X > clipPos.X+clipSize.Width || pos.X+size.Width < clipPos.X {
		return
	}

	paintObject(p.canvas, obj, pos, p.base, p.clip)
}

// paintObject draws one object into base, within clip.
func paintObject(c fyne.Canvas, obj fyne.CanvasObject, pos fyne.Position, base *image.NRGBA, clip image.Rectangle) {
	// a layout with too little room hands out negative sizes; only a text is
	// drawn at its own size whatever it was given
	if size := obj.Size(); size.Width < 0 || size.Height < 0 {
		if _, ok := obj.(*canvas.Text); !ok {
			return
		}
	}

	switch o := obj.(type) {
	case *canvas.Image:
		drawImage(c, o, pos, base, clip)
	case *canvas.Text:
		drawText(c, o, pos, base, clip)
	case gradient:
		drawGradient(c, o, pos, base, clip)
	case *canvas.Circle:
		drawCircle(c, o, pos, base, clip)
	case *canvas.Line:
		drawLine(c, o, pos, base, clip)
	case *canvas.RegularPolygon:
		drawPolygon(c, o, pos, base, clip)
	case *canvas.ArbitraryPolygon:
		drawArbitraryPolygon(c, o, pos, base, clip)
	case *canvas.Raster:
		drawRaster(c, o, pos, base, clip)
	case *canvas.Rectangle:
		drawRectangle(c, o, pos, base, clip)
	case *canvas.Blur:
		drawBlur(c, o, pos, base, clip)
	case *canvas.Arc:
		drawArc(c, o, pos, base, clip)
	case *canvas.BezierCurve:
		drawBezierCurve(c, o, pos, base, clip)
	case *canvas.Ellipse:
		drawEllipse(c, o, pos, base, clip)
	}
}
