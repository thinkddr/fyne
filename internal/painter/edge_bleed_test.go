package painter

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal"
)

// A foldable of 678x466 with its camera at the left and nothing at the right.
type sideCamera struct{ fyne.Canvas }

func (sideCamera) Size() fyne.Size { return fyne.NewSize(678, 466) }
func (sideCamera) InteractiveArea() (fyne.Position, fyne.Size) {
	return fyne.NewPos(84, 0), fyne.NewSize(594, 432)
}

// A phone in landscape, with something at both sides.
type bothSides struct{ fyne.Canvas }

func (bothSides) Size() fyne.Size { return fyne.NewSize(874, 402) }
func (bothSides) InteractiveArea() (fyne.Position, fyne.Size) {
	return fyne.NewPos(62, 0), fyne.NewSize(750, 382)
}

type upright struct{ fyne.Canvas }

func (upright) Size() fyne.Size { return fyne.NewSize(402, 874) }
func (upright) InteractiveArea() (fyne.Position, fyne.Size) {
	return fyne.NewPos(0, 62), fyne.NewSize(402, 778)
}

func TestEdgeBleed_Prolong(t *testing.T) {
	round := func(r *canvas.Rectangle) { r.CornerRadius = 12 }
	roundLeft := func(r *canvas.Rectangle) { r.TopLeftCornerRadius = 12 }
	for name, tt := range map[string]struct {
		canvas  fyne.Canvas
		x, w    float32
		change  func(*canvas.Rectangle)
		x0, x1  float32
		prolong bool
	}{
		"a bar from side to side":         {bothSides{}, 62, 750, nil, 0, 874, true},
		"only one side has an inset":      {sideCamera{}, 84, 594, nil, 0, 678, true},
		"a menu at the left":              {bothSides{}, 62, 260, nil, 0, 322, true},
		"a panel at the right":            {bothSides{}, 512, 300, nil, 512, 874, true},
		"almost at the edge":              {bothSides{}, 62.3, 749.4, nil, 0, 874, true},
		"a card in the middle":            {bothSides{}, 78, 718, nil, 0, 0, false},
		"a mark at the edge":              {bothSides{}, 62, 3, nil, 0, 0, false},
		"already up to the screen edges":  {bothSides{}, 0, 874, nil, 0, 0, false},
		"a rounded panel at the right":    {bothSides{}, 512, 300, round, 0, 0, false},
		"rounded only on its inner side":  {bothSides{}, 512, 300, roundLeft, 512, 874, true},
		"rounded on the side of the edge": {bothSides{}, 62, 300, roundLeft, 0, 0, false},
		"a sheet, rounded and full width": {bothSides{}, 62, 750, round, 0, 874, true},
		"with an aspect of its own":       {bothSides{}, 62, 750, func(r *canvas.Rectangle) { r.Aspect = 2 }, 0, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := canvas.NewRectangle(color.Black)
			r.Resize(fyne.NewSize(tt.w, 40))
			if tt.change != nil {
				tt.change(r)
			}
			wide, pos, clip := NewEdgeBleed(tt.canvas).Prolong(r, fyne.NewPos(tt.x, 7), nil)
			assert.Nil(t, clip)
			require.Equal(t, tt.prolong, wide != nil)
			if tt.prolong {
				assert.InDelta(t, tt.x0, pos.X, 0.001)
				assert.InDelta(t, tt.x1, pos.X+wide.Size().Width, 0.001)
				assert.Equal(t, float32(7), pos.Y)
				assert.Equal(t, float32(40), wide.Size().Height)
			}
			assert.Equal(t, fyne.NewSize(tt.w, 40), r.Size()) // the object is as it was
		})
	}
}

func TestEdgeBleed_NoSideInsets(t *testing.T) {
	assert.Nil(t, NewEdgeBleed(upright{}))
}

func TestEdgeBleed_Clip(t *testing.T) {
	b := NewEdgeBleed(bothSides{})
	r := canvas.NewRectangle(color.Black)
	r.Resize(fyne.NewSize(2000, 40)) // the wide content of something that scrolls sideways
	at := func(x, w float32) *internal.ClipItem {
		var all *internal.ClipItem
		return all.Intersect(fyne.NewPos(x, 100), fyne.NewSize(w, 200))
	}

	wide, pos, clip := b.Prolong(r, fyne.NewPos(-300, 120), at(62, 750))
	require.NotNil(t, wide)
	assert.Equal(t, float32(-300), pos.X)
	clipPos, clipSize := clip.Rect()
	assert.Equal(t, fyne.NewPos(0, 100), clipPos)
	assert.Equal(t, fyne.NewSize(874, 200), clipSize)

	// Clipped before it reaches the edge, nothing of it goes on at the other side.
	wide, _, _ = b.Prolong(r, fyne.NewPos(-300, 120), at(100, 600))
	assert.Nil(t, wide)
	// A slice of the last column of a table still goes on; a thin mark does not.
	wide, _, _ = b.Prolong(r, fyne.NewPos(-1930, 120), at(62, 750))
	assert.NotNil(t, wide)
	wide, _, _ = b.Prolong(r, fyne.NewPos(-1938, 120), at(62, 750))
	assert.Nil(t, wide, "scrolled out")
	mark := canvas.NewRectangle(color.Black)
	mark.Resize(fyne.NewSize(4, 40))
	wide, _, _ = b.Prolong(mark, fyne.NewPos(62, 120), at(62, 750))
	assert.Nil(t, wide)
}
