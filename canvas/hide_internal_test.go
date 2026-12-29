package canvas

import (
	"image"
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"github.com/stretchr/testify/assert"
)

// dirtyCanvas counts the frames it is asked for.
type dirtyCanvas struct {
	fyne.Canvas
	frames int
}

func (c *dirtyCanvas) SetDirty()                 { c.frames++ }
func (c *dirtyCanvas) Refresh(fyne.CanvasObject) { c.frames++ }

type dirtyDriver struct {
	fyne.Driver
	c *dirtyCanvas
}

func (d dirtyDriver) CanvasForObject(fyne.CanvasObject) fyne.Canvas { return d.c }

type dirtyApp struct {
	fyne.App
	d dirtyDriver
}

func (a dirtyApp) Driver() fyne.Driver { return a.d }

// A layout that hides what it does not use runs again and again. When hiding a hidden object
// asked for a frame, and that frame ran the layout, the window was painted for ever.
func TestHideTwiceAsksForOneFrame(t *testing.T) {
	old := fyne.CurrentApp()
	c := &dirtyCanvas{}
	fyne.SetCurrentApp(dirtyApp{d: dirtyDriver{c: c}})
	defer fyne.SetCurrentApp(old)

	objects := []fyne.CanvasObject{
		&ArbitraryPolygon{},
		NewArc(0, 90, 0.5, color.Black),
		&BezierCurve{},
		&Blur{},
		NewCircle(color.Black),
		&Ellipse{},
		NewHorizontalGradient(color.Black, color.White),
		NewRadialGradient(color.Black, color.White),
		&Image{},
		NewLine(color.Black),
		NewRaster(func(int, int) image.Image { return nil }),
		NewRectangle(color.Black),
		&RegularPolygon{},
		&Shader{},
		&Text{Text: "text"},
	}
	for _, o := range objects {
		c.frames = 0
		o.Hide()
		assert.Equal(t, 1, c.frames, "%T: the first Hide must be seen", o)
		o.Hide()
		assert.Equal(t, 1, c.frames, "%T: hidden already", o)
		o.Show()
		c.frames = 0
		o.Hide()
		assert.Equal(t, 1, c.frames, "%T: hidden again after Show", o)
	}

	g := NewRadialGradient(color.Black, color.White)
	c.frames = 0
	g.Move(fyne.NewPos(1, 2))
	g.Move(fyne.NewPos(1, 2))
	assert.Equal(t, 1, c.frames, "moved to where it was")
}
