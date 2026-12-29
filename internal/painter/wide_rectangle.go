// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package painter

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
)

// WideRectangle paints a rectangle with another width. The rectangle itself cannot be
// resized for that: it would ask for a new frame, in every frame.
type WideRectangle struct {
	*canvas.Rectangle

	Width float32
}

// Size returns the size to paint.
func (w *WideRectangle) Size() fyne.Size {
	return fyne.NewSize(w.Width, w.Rectangle.Size().Height)
}

// CornerRadii returns the radius of each corner of r, its own or the common one.
func CornerRadii(r *canvas.Rectangle) (topRight, topLeft, bottomRight, bottomLeft float32) {
	return GetCornerRadius(r.TopRightCornerRadius, r.CornerRadius),
		GetCornerRadius(r.TopLeftCornerRadius, r.CornerRadius),
		GetCornerRadius(r.BottomRightCornerRadius, r.CornerRadius),
		GetCornerRadius(r.BottomLeftCornerRadius, r.CornerRadius)
}
