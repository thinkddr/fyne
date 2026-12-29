package software_test

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

func Test_canvas_Capture(t *testing.T) {
	c := software.NewCanvas()
	c.Resize(fyne.NewSquareSize(100))

	img := c.Capture()
	assert.Positive(t, img.Bounds().Size().X)
	assert.Positive(t, img.Bounds().Size().Y)

	r1, g1, b1, a1 := theme.Color(theme.ColorNameBackground).RGBA()
	r2, g2, b2, a2 := img.At(1, 1).RGBA()
	assert.Equal(t, r1, r2)
	assert.Equal(t, g1, g2)
	assert.Equal(t, b1, b2)
	assert.Equal(t, a1, a2)
}

func Test_canvas_InteractiveArea(t *testing.T) {
	c := software.NewCanvas()
	c.Resize(fyne.NewSize(600, 400))
	pos, size := c.InteractiveArea()
	assert.Equal(t, fyne.NewPos(0, 0), pos)
	assert.Equal(t, fyne.NewSize(600, 400), size)
}

func Test_canvas_SetInteractiveInsets(t *testing.T) {
	content, overlay := canvas.NewRectangle(color.Black), canvas.NewRectangle(color.Black)
	c := software.NewCanvas()
	c.SetPadded(false)
	c.SetContent(content)
	c.Resize(fyne.NewSize(678, 466))
	c.Overlays().Add(overlay)

	phone, ok := c.(interface {
		SetInteractiveInsets(left, top, right, bottom float32)
	})
	require.True(t, ok)
	phone.SetInteractiveInsets(84, 10, 5, 34)

	pos, size := c.InteractiveArea()
	assert.Equal(t, fyne.NewPos(84, 10), pos)
	assert.Equal(t, fyne.NewSize(589, 422), size)
	assert.Equal(t, fyne.NewSize(678, 466), c.Size())
	for _, o := range []fyne.CanvasObject{content, overlay} {
		assert.Equal(t, pos, o.Position())
		assert.Equal(t, size, o.Size())
	}

	c.Resize(fyne.NewSize(466, 678)) // turning it keeps them until the system says otherwise
	assert.Equal(t, fyne.NewSize(377, 634), content.Size())
	c.SetPadded(true)
	assert.Equal(t, pos.AddXY(theme.Padding(), theme.Padding()), content.Position())
	assert.Equal(t, fyne.NewSize(377-2*theme.Padding(), 634-2*theme.Padding()), content.Size())
	phone.SetInteractiveInsets(0, 0, 0, 0)
	c.SetPadded(false)
	assert.Equal(t, fyne.NewSize(466, 678), content.Size())
}

func Test_canvas_PixelCoordinateAtPosition(t *testing.T) {
	c := software.NewCanvas()

	pos := fyne.NewPos(4, 4)
	c.SetScale(2.5)
	x, y := c.PixelCoordinateForPosition(pos)
	assert.Equal(t, 10, x)
	assert.Equal(t, 10, y)
}

func Test_canvas_TransparentCapture(t *testing.T) {
	c := software.NewTransparentCanvasWithPainter(nil)
	c.Resize(fyne.NewSquareSize(10))

	img := c.Capture()
	assert.Positive(t, img.Bounds().Size().X)
	assert.Positive(t, img.Bounds().Size().Y)

	r1, g1, b1, a1 := color.Transparent.RGBA()
	r2, g2, b2, a2 := img.At(1, 1).RGBA()
	assert.Equal(t, r1, r2)
	assert.Equal(t, g1, g2)
	assert.Equal(t, b1, b2)
	assert.Equal(t, a1, a2)
}

func Test_canvas_Resize(t *testing.T) {
	c := software.NewCanvas()
	assert.Equal(t, float32(100), c.Size().Width) // backwards compatible

	smallSize := fyne.NewSize(10, 5)
	c.Resize(smallSize)
	c.SetContent(widget.NewLabel("Bigger"))
	assert.NotEqual(t, float32(100), c.Size().Width) // backwards compatible
	assert.Greater(t, c.Size().Width, smallSize.Width)
	assert.Greater(t, c.Size().Height, smallSize.Height)

	c = software.NewCanvas()
	largeSize := fyne.NewSize(100, 75)
	c.Resize(largeSize)
	c.SetContent(widget.NewLabel("Smaller"))
	assert.Equal(t, largeSize, c.Size())
}
