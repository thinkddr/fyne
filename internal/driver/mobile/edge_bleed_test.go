package mobile

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	fynecanvas "fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/painter"
	pgl "fyne.io/fyne/v2/internal/painter/gl"
)

type painted struct {
	x, width       float32
	clipX, clipEnd float32
}

// recorder notes what is painted, and the clip that is on at that moment.
type recorder struct {
	pgl.Painter
	clipPos  fyne.Position
	clipSize fyne.Size
	seen     map[string]painted
	name     map[fyne.CanvasObject]string
	cleared  int
}

// Clear is what tells the GL painter that it can skip the background.
func (r *recorder) Clear() { r.cleared++ }

func (r *recorder) SetOutputSize(int, int) {}
func (r *recorder) StopClipping()          { r.clipPos, r.clipSize = fyne.Position{}, fyne.Size{} }
func (r *recorder) StartClipping(p fyne.Position, s fyne.Size) {
	r.clipPos, r.clipSize = p, s
}

func (r *recorder) Paint(o fyne.CanvasObject, pos fyne.Position, _ fyne.Size, _ *internal.ClipItem) {
	key := o
	if w, ok := o.(*painter.WideRectangle); ok {
		key = w.Rectangle
	}
	if name, ok := r.name[key]; ok {
		r.seen[name] = painted{pos.X, o.Size().Width, r.clipPos.X, r.clipPos.X + r.clipSize.Width}
	}
}

func TestPaintWindow_EdgeBleed(t *testing.T) {
	d := NewGoMobileDriver().(*driver)
	w := d.CreateWindow("").(*window)
	c := w.Canvas().(*canvas)
	bar, row, card := fynecanvas.NewRectangle(color.Black), fynecanvas.NewRectangle(color.White), fynecanvas.NewRectangle(color.Black)
	bar.SetMinSize(fyne.NewSize(10, 40))
	row.SetMinSize(fyne.NewSize(10, 900))
	card.CornerRadius = 8
	w.SetPadded(false)
	w.SetContent(container.NewBorder(bar, nil, nil, nil, container.NewVScroll(container.NewStack(row, container.NewPadded(card)))))
	c.scale = 1
	c.device.safeLeft, c.device.safeRight = 84, 0
	defer func() { c.device.safeLeft = 0 }()
	c.Resize(fyne.NewSize(678, 466))

	paint := func() map[string]painted {
		r := &recorder{seen: map[string]painted{}, name: map[fyne.CanvasObject]string{bar: "bar", row: "row", card: "card"}}
		c.SetPainter(r)
		d.paintWindow(w, c.size)
		assert.Equal(t, 1, r.cleared, "each frame is cleared by its painter")
		return r.seen
	}
	seen := paint()
	assert.Equal(t, painted{x: 84, width: 594}, seen["bar"])
	assert.Equal(t, painted{84, 594, 84, 678}, seen["row"])

	phone, ok := fyne.Canvas(c).(mobile.EdgeBleedCanvas)
	require.True(t, ok)
	phone.SetEdgeBleed(true)
	assert.True(t, c.CheckDirtyAndClear(), "turning it on asks for a frame")
	before := seen["card"]
	seen = paint()
	assert.Equal(t, painted{x: 0, width: 678}, seen["bar"])
	assert.Equal(t, painted{0, 678, 0, 678}, seen["row"])
	// The card stays where it was, inside of the clip of the scroll.
	assert.Equal(t, before, seen["card"])
	assert.False(t, c.CheckDirtyAndClear(), "painting must not ask for another frame")
	assert.Equal(t, float32(594), bar.Size().Width)

	c.device.safeLeft = 0 // turned upright
	c.Resize(fyne.NewSize(466, 678))
	assert.Equal(t, painted{x: 0, width: 466}, paint()["bar"])
}

func TestHomeIndicatorScrollClip(t *testing.T) {
	c := &canvas{device: &device{safeBottom: 102, homeInset: 102}, scale: 3}
	assert.Zero(t, c.ScrollUnderlay())
	c.SetEdgeBleed(true)
	assert.Equal(t, float32(34), c.ScrollUnderlay())
	c.device.safeBottom = 900 // docked keyboard
	assert.Zero(t, c.ScrollUnderlay())
	c.device.safeBottom, c.device.homeInset = 60, 60 // landscape
	assert.Equal(t, float32(20), c.ScrollUnderlay())

	page := container.NewVScroll(fynecanvas.NewRectangle(color.White))
	extent := fyne.NewSize(750, 308)
	page.Resize(extent)
	clip := func(y float32) fyne.Size {
		return scrollClip(page, fyne.NewPos(62, y), extent, 382, c.ScrollUnderlay())
	}
	assert.Equal(t, fyne.NewSize(750, 328), clip(74))
	assert.Equal(t, extent, page.Size())
	assert.Equal(t, extent, clip(30), "fixed footer below")
	page.Direction = container.ScrollHorizontalOnly
	assert.Equal(t, extent, clip(74))
}
