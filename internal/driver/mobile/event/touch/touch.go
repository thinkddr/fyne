// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package touch defines an event for touch input.
//
// See the golang.org/x/mobile/app package for details on the event model.
package touch // import "fyne.io/fyne/v2/internal/driver/mobile/event/touch"

// The best source on android input events is the NDK: include/android/input.h
//
// iOS event handling guide:
// https://developer.apple.com/library/ios/documentation/EventHandling/Conceptual/EventHandlingiPhoneOS

import (
	"fmt"
)

// Event is a touch event.
type Event struct {
	// X and Y are the touch location, in pixels.
	X, Y float32

	// Sequence is the sequence number. The same number is shared by all events
	// in a sequence. A sequence begins with a single TypeBegin, is followed by
	// zero or more TypeMoves, and ends with a single TypeEnd. A Sequence
	// distinguishes concurrent sequences but its value is subsequently reused.
	Sequence Sequence

	// Type is the touch type.
	Type Type

	// Tool is what touches the screen.
	Tool Tool

	// Pressure is how hard a pen presses, from 0 to 1, or 0 if it does not say.
	Pressure float32

	// Button is true while the button on the side of a pen is held.
	Button bool

	// Earlier are the positions that a pen went through since its previous event,
	// oldest first: screens measure a pen more often than they report it.
	Earlier []Sample
}

// Sample is a position that a pen went through, in pixels, and its pressure there.
type Sample struct {
	X, Y, Pressure float32
}

// Tool is what touches the screen.
type Tool byte

const (
	// ToolFinger is a finger, or anything that the system does not tell apart.
	ToolFinger Tool = iota
	// ToolPen is the tip of a stylus.
	ToolPen
	// ToolEraser is the other end of a stylus.
	ToolEraser
	// ToolMouse is the pointer of a mouse or a trackpad, with its button pressed.
	ToolMouse
)

// IsPen reports whether it is a stylus, by either end.
func (t Tool) IsPen() bool {
	return t == ToolPen || t == ToolEraser
}

// PenTapEvent is a double tap on the body of a pen, which asks for another tool.
type PenTapEvent struct{}

// Sequence identifies a sequence of touch events.
type Sequence int64

// Type describes the type of a touch event.
type Type byte

const (
	// TypeBegin is a user first touching the device.
	//
	// On Android, this is a AMOTION_EVENT_ACTION_DOWN.
	// On iOS, this is a call to touchesBegan.
	TypeBegin Type = iota

	// TypeMove is a user dragging across the device.
	//
	// A TypeMove is delivered between a TypeBegin and TypeEnd.
	//
	// On Android, this is a AMOTION_EVENT_ACTION_MOVE.
	// On iOS, this is a call to touchesMoved.
	TypeMove

	// TypeEnd is a user no longer touching the device.
	//
	// On Android, this is a AMOTION_EVENT_ACTION_UP.
	// On iOS, this is a call to touchesEnded.
	TypeEnd

	// TypeCancel terminates a touch without a tap or fling.
	TypeCancel
)

func (t Type) String() string {
	switch t {
	case TypeBegin:
		return "begin"
	case TypeMove:
		return "move"
	case TypeEnd:
		return "end"
	case TypeCancel:
		return "cancel"
	}
	return fmt.Sprintf("touch.Type(%d)", t)
}
