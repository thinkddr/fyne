// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

import "fyne.io/fyne/v2"

// PenTool is the end of a pen that touches the screen.
type PenTool uint8

const (
	// PenTip is the end that writes.
	PenTip PenTool = iota
	// PenEraser is the other end, on the pens that have an eraser there.
	PenEraser
)

// PenSample is a position that a pen went through, relative to the object, and its
// pressure there.
type PenSample struct {
	Position fyne.Position
	Pressure float32
}

// PenEvent is what a pen does: an Apple Pencil, an S Pen, an M-Pencil, a USI pen.
// Unlike the position of a finger, which is moved up a little to make up for how we
// hold a phone, this one is where the tip is, and it may fall between two pixels.
type PenEvent struct {
	fyne.PointEvent

	// ID is the same for all the events of a stroke. It may be used again later.
	ID int
	// Tool is the end that touches the screen.
	Tool PenTool
	// Button is true while the button on the side is held.
	Button bool
	// Pressure goes from 0 to 1. It is 0 if the pen does not measure it, and also in the
	// events in which it is not known yet or not any more, such as lifting the pen.
	Pressure float32
	// Earlier are the positions since the previous event, oldest first and without this
	// one: a screen measures a pen up to four times for each event it sends. A line drawn
	// through all of them follows a fast stroke round its curves.
	Earlier []PenSample
}

// PenTarget is implemented by the objects that draw with a pen. In the others, and on the
// strokes that a target does not want, a pen does what a finger does.
//
// A pen that touches down on a target, with no other object that takes touches above it,
// is offered with PenDown. If it returns true, the rest of the stroke goes to that object
// wherever the pen moves, ends with one PenUp or one PenCancelled, and produces no taps
// or drags.
//
// The hand that holds the pen rests on the screen. While the stroke lasts, all fingers are
// ignored, and those already on the screen are cancelled right after PenDown; for a moment
// after it, so are the new ones on the same object. An object that a finger was dragging
// gets the usual DragEnd: it should have undone that drag in PenDown.
type PenTarget interface {
	PenDown(*PenEvent) bool
	PenMoved(*PenEvent)
	PenUp(*PenEvent)
	PenCancelled(*PenEvent)
}

// PenTappable is implemented by the objects that change tool when the person double taps
// the body of the pen, as with an Apple Pencil. It goes to the first visible object that
// implements it, and only if the system settings give that gesture an action.
type PenTappable interface {
	PenDoubleTapped()
}
