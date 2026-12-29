package test

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	fynecanvas "fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/widget"
)

func TestCanvas_SetInteractiveInsets(t *testing.T) {
	NewTempApp(t)
	content := widget.NewLabel("Content")
	w := NewWindow(content)
	defer w.Close()
	w.SetPadded(false)
	w.Resize(fyne.NewSize(678, 466))

	phone, ok := w.Canvas().(interface {
		SetInteractiveInsets(left, top, right, bottom float32)
	})
	require.True(t, ok)
	phone.SetInteractiveInsets(84, 0, 0, 34)

	pos, size := w.Canvas().InteractiveArea()
	assert.Equal(t, fyne.NewPos(84, 0), pos)
	assert.Equal(t, fyne.NewSize(594, 432), size)
	assert.Equal(t, size, content.Size())
	assert.Equal(t, pos, content.Position())
	// As in the mobile driver, absolute positions count from the interactive area.
	assert.Equal(t, fyne.Position{}, fyne.CurrentApp().Driver().AbsolutePositionForObject(content))
}

func TestCanvas_SetEdgeBleed(t *testing.T) {
	NewTempApp(t)
	red, green := color.NRGBA{R: 255, A: 255}, color.NRGBA{G: 255, A: 255}
	bar, row := fynecanvas.NewRectangle(red), fynecanvas.NewRectangle(green)
	bar.SetMinSize(fyne.NewSize(10, 50))
	row.SetMinSize(fyne.NewSize(10, 500))
	w := NewWindow(container.NewBorder(bar, nil, nil, nil, container.NewVScroll(row)))
	defer w.Close()
	w.SetPadded(false)
	w.Resize(fyne.NewSize(400, 200))
	w.Canvas().(interface {
		SetInteractiveInsets(left, top, right, bottom float32)
	}).SetInteractiveInsets(80, 0, 40, 20)

	seen := func(x, y int) color.NRGBA {
		return color.NRGBAModel.Convert(w.Canvas().Capture().At(x, y)).(color.NRGBA)
	}
	background := seen(10, 190)
	assert.Equal(t, background, seen(10, 25))
	assert.Equal(t, background, seen(390, 100))

	phone, ok := w.Canvas().(mobile.EdgeBleedCanvas)
	require.True(t, ok)
	phone.SetEdgeBleed(true)
	for _, x := range []int{0, 79, 80, 200, 359, 360, 399} {
		assert.Equal(t, red, seen(x, 25), "bar at %d", x)
		assert.Equal(t, green, seen(x, 100), "scrolled row at %d", x)
		assert.Equal(t, background, seen(x, 190), "under the content at %d", x)
	}

	phone.SetEdgeBleed(false)
	assert.Equal(t, background, seen(10, 25))
}
