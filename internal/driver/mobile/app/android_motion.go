// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package app

import "fyne.io/fyne/v2/internal/driver/mobile/event/touch"

// What a MotionEvent of Android says, from android/input.h. It is here, without cgo, so
// that it can be tested on any system.
const (
	motionActionMask         = 0xff
	motionActionPointerMask  = 0xff00
	motionActionPointerShift = 8

	motionActionDown        = 0
	motionActionUp          = 1
	motionActionMove        = 2
	motionActionCancel      = 3
	motionActionPointerDown = 5
	motionActionPointerUp   = 6
	motionActionScroll      = 8

	// An S Pen has actions of its own while its button is held, which are not in the
	// Android documentation. Chromium handles them too (SPenSupport.java).
	motionActionSPenDown   = 211
	motionActionSPenUp     = 212
	motionActionSPenMove   = 213
	motionActionSPenCancel = 214

	// motionFlagCanceled marks a pointer that goes up because it was a palm.
	motionFlagCanceled = 0x20

	motionToolStylus = 2
	motionToolMouse  = 3
	motionToolEraser = 4
)

// motionType is what happens to the pointer of motionPointer, and false when nothing
// touches the screen: a pen or a mouse that hovers over it, or a button on its own.
func motionType(action, flags int) (touch.Type, bool) {
	switch action & motionActionMask {
	case motionActionDown, motionActionPointerDown, motionActionSPenDown:
		return touch.TypeBegin, true
	case motionActionMove, motionActionSPenMove:
		return touch.TypeMove, true
	case motionActionUp, motionActionPointerUp, motionActionSPenUp:
		if flags&motionFlagCanceled != 0 {
			return touch.TypeCancel, true
		}
		return touch.TypeEnd, true
	case motionActionCancel, motionActionSPenCancel:
		return touch.TypeCancel, true
	}
	return touch.TypeMove, false
}

// motionPointer is the index of the pointer that the action is about.
func motionPointer(action int) int {
	return action & motionActionPointerMask >> motionActionPointerShift
}

// motionCancelsAll tells whether the action ends all the pointers and not only one.
func motionCancelsAll(action int) bool {
	action &= motionActionMask
	return action == motionActionCancel || action == motionActionSPenCancel
}

// motionPenButton tells whether the action itself says that the button of the pen is held.
func motionPenButton(action int) bool {
	action &= motionActionMask
	return action >= motionActionSPenDown && action <= motionActionSPenCancel
}

func motionTool(tool int) touch.Tool {
	switch tool {
	case motionToolStylus:
		return touch.ToolPen
	case motionToolEraser:
		return touch.ToolEraser
	case motionToolMouse:
		return touch.ToolMouse
	}
	return touch.ToolFinger
}

// motionPressure is between 0 and 1: Android calibrates it so, but allows a bit more.
func motionPressure(p float32) float32 {
	return min(1, max(0, p))
}
