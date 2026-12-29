// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package app

import (
	"testing"

	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
	"github.com/stretchr/testify/assert"
)

func TestMotionType(t *testing.T) {
	const second = 1 << motionActionPointerShift
	for name, tt := range map[string]struct {
		action, flags int
		want          touch.Type
		touching      bool
	}{
		"down":                {motionActionDown, 0, touch.TypeBegin, true},
		"second finger down":  {motionActionPointerDown | second, 0, touch.TypeBegin, true},
		"move":                {motionActionMove, 0, touch.TypeMove, true},
		"up":                  {motionActionUp, 0, touch.TypeEnd, true},
		"second finger up":    {motionActionPointerUp | second, 0, touch.TypeEnd, true},
		"palm, not a finger":  {motionActionPointerUp | second, motionFlagCanceled, touch.TypeCancel, true},
		"cancel":              {motionActionCancel, 0, touch.TypeCancel, true},
		"S Pen button down":   {motionActionSPenDown, 0, touch.TypeBegin, true},
		"S Pen button move":   {motionActionSPenMove, 0, touch.TypeMove, true},
		"S Pen button up":     {motionActionSPenUp, 0, touch.TypeEnd, true},
		"S Pen button cancel": {motionActionSPenCancel, 0, touch.TypeCancel, true},
		// These used to be moves, and dragged whatever the last touch had been on.
		"outside":        {4, 0, 0, false},
		"hover move":     {7, 0, 0, false},
		"scroll":         {motionActionScroll, 0, 0, false},
		"hover enter":    {9, 0, 0, false},
		"hover exit":     {10, 0, 0, false},
		"button press":   {11, 0, 0, false},
		"button release": {12, 0, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, touching := motionType(tt.action, tt.flags)
			assert.Equal(t, tt.touching, touching)
			if touching {
				assert.Equal(t, tt.want, got)
			}
		})
	}
	assert.Equal(t, 1, motionPointer(motionActionPointerUp|second))
	assert.Equal(t, 0, motionPointer(motionActionSPenMove))
	assert.True(t, motionCancelsAll(motionActionCancel))
	assert.False(t, motionCancelsAll(motionActionPointerUp|second), "a palm that leaves cancels only itself")
	assert.True(t, motionPenButton(motionActionSPenMove))
	assert.False(t, motionPenButton(motionActionMove))
}

func TestMotionTool(t *testing.T) {
	assert.Equal(t, touch.ToolPen, motionTool(motionToolStylus))
	assert.Equal(t, touch.ToolEraser, motionTool(motionToolEraser))
	assert.Equal(t, touch.ToolMouse, motionTool(motionToolMouse))
	for _, other := range []int{0, 1, 5} { // unknown, finger, palm
		assert.Equal(t, touch.ToolFinger, motionTool(other))
	}
	assert.Equal(t, float32(1), motionPressure(1.2))
	assert.Equal(t, float32(0), motionPressure(-0.1))
}
