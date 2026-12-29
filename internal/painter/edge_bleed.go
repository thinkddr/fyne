// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package painter

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal"
)

const (
	// edgeTolerance is how far from the edge something can be and still touch it: positions
	// are the sum of many roundings.
	edgeTolerance = 0.5
	// edgeMinWidth keeps marks and scroll bars at the edge as thin as they are. It is about
	// the whole rectangle: of the last column of a table only a slice may be on screen.
	edgeMinWidth = 24
)

// EdgeBleed prolongs to the sides of the screen the plain rectangles that reach the side of
// the interactive area. What a phone in landscape keeps for its camera then goes on with
// the color of the bar, the list or the row next to it, as native applications do, and
// nothing that can be read or touched moves.
type EdgeBleed struct {
	left, right, width float32
	wide               WideRectangle
}

// NewEdgeBleed returns nil if the interactive area of c already reaches both sides.
func NewEdgeBleed(c fyne.Canvas) *EdgeBleed {
	pos, size := c.InteractiveArea()
	b := &EdgeBleed{left: pos.X, right: pos.X + size.Width, width: c.Size().Width}
	if b.left <= 0 && b.right >= b.width {
		return nil
	}
	return b
}

// Prolong returns what to paint instead of r, where, and inside of which clip, or nil if r
// is painted as it is. What it returns is valid until the next call.
func (b *EdgeBleed) Prolong(r *canvas.Rectangle, pos fyne.Position, clip *internal.ClipItem) (*WideRectangle, fyne.Position, *internal.ClipItem) {
	if b == nil || r.Aspect != 0 || r.Painter != nil || IsShadowVisible(r.Shadow) {
		return nil, pos, clip
	}
	x0, x1 := pos.X, pos.X+r.Size().Width
	seen0, seen1 := x0, x1
	if clip != nil {
		clipPos, clipSize := clip.Rect()
		seen0, seen1 = max(seen0, clipPos.X), min(seen1, clipPos.X+clipSize.Width)
	}
	if r.Size().Width < edgeMinWidth || seen1-seen0 < 1 {
		return nil, pos, clip
	}

	atLeft := b.left > 0 && seen0 <= b.left+edgeTolerance && seen0 > 0
	atRight := b.right < b.width && seen1 >= b.right-edgeTolerance && seen1 < b.width
	// A rounded side is the end of something, unless it goes from side to side: a sheet.
	across := seen0 <= b.left+edgeTolerance && seen1 >= b.right-edgeTolerance
	if !across {
		atLeft = atLeft && max(r.CornerRadius, r.TopLeftCornerRadius, r.BottomLeftCornerRadius) == 0
		atRight = atRight && max(r.CornerRadius, r.TopRightCornerRadius, r.BottomRightCornerRadius) == 0
	}
	if !atLeft && !atRight {
		return nil, pos, clip
	}
	if atLeft {
		x0, seen0 = min(x0, 0), 0
	}
	if atRight {
		x1, seen1 = max(x1, b.width), b.width
	}
	if clip != nil {
		clipPos, clipSize := clip.Rect()
		var none *internal.ClipItem
		clip = none.Intersect(fyne.NewPos(seen0, clipPos.Y), fyne.NewSize(seen1-seen0, clipSize.Height))
	}
	b.wide = WideRectangle{Rectangle: r, Width: x1 - x0}
	return &b.wide, fyne.NewPos(x0, pos.Y), clip
}
