// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/mobile"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
)

// restingHand is how long after a stroke a finger on the same object is still the hand
// that holds the pen, which lifts later and touches again between two strokes.
const restingHand = 500 * time.Millisecond

// penState is the pen that an object is drawing with, and the fingers on the screen.
type penState struct {
	target mobile.PenTarget // nil when no object has the pen
	id     touch.Sequence
	last   fyne.Position

	previous mobile.PenTarget // the last one, and when its stroke ended
	lifted   time.Time

	fingers map[touch.Sequence]touch.Event // the last event of each
	ignored map[touch.Sequence]bool        // until they lift
}

// handleTouch sends a touch where it belongs: to the object that draws with a pen, to
// nobody if it is the hand that holds it, or to the ordinary objects.
func (d *driver) handleTouch(w *window, e touch.Event) {
	p := &w.canvas.pen
	defer func() { d.frames.touching = p.target != nil || len(p.fingers) > 0 }()

	if p.target != nil && e.Sequence == p.id { // by its ID: a cancel may come without a tool
		d.drawCanvas(w, e)
		return
	}
	if p.ignores(w.canvas, e) {
		return
	}
	if e.Tool.IsPen() && e.Type == touch.TypeBegin && d.penDownCanvas(w, e) {
		return
	}

	switch e.Type {
	case touch.TypeBegin, touch.TypeMove:
		if p.fingers == nil {
			p.fingers = make(map[touch.Sequence]touch.Event)
		}
		p.fingers[e.Sequence] = e
	default:
		delete(p.fingers, e.Sequence)
	}
	d.fingerCanvas(w, e)
}

func (d *driver) fingerCanvas(w *window, e touch.Event) {
	phase := mobile.FilterBegin
	switch e.Type {
	case touch.TypeMove:
		phase = mobile.FilterMove
	case touch.TypeEnd:
		phase = mobile.FilterEnd
	case touch.TypeCancel:
		phase = mobile.FilterCancel
	}
	if e.Tool == touch.ToolFinger {
		d.touchCanvas(w, e.X, e.Y, e.Sequence, phase)
		return
	}
	d.touchCanvasAt(w, w.canvas.pointAt(e.X, e.Y), e.Sequence, phase)
}

// ignores tells whether a touch is of the hand that holds the pen.
func (p *penState) ignores(c *canvas, e touch.Event) bool {
	if e.Type != touch.TypeBegin {
		ignored := p.ignored[e.Sequence]
		if e.Type != touch.TypeMove {
			delete(p.ignored, e.Sequence)
		}
		return ignored
	}

	delete(p.ignored, e.Sequence)
	resting := p.target != nil
	if !resting && e.Tool == touch.ToolFinger && p.previous != nil {
		resting = time.Since(p.lifted) < restingHand && c.penTargetAt(c.pointAt(e.X, e.Y)) == p.previous
	}
	if resting {
		p.ignore(e.Sequence)
	}
	return resting
}

func (p *penState) ignore(id touch.Sequence) {
	if p.ignored == nil {
		p.ignored = make(map[touch.Sequence]bool)
	}
	p.ignored[id] = true
}

// penDownCanvas offers a stroke to the object under the pen.
func (d *driver) penDownCanvas(w *window, e touch.Event) bool {
	c, p := w.canvas, &w.canvas.pen
	pos := c.pointAt(e.X, e.Y)
	target := c.penTargetAt(pos)
	if target == nil || !target.PenDown(c.penEvent(target, pos, e)) {
		return false
	}

	p.target, p.id, p.last = target, e.Sequence, pos
	fingers := p.fingers
	p.fingers = nil
	for id, finger := range fingers {
		p.ignore(id)
		finger.Type = touch.TypeCancel
		d.fingerCanvas(w, finger)
	}
	if focused, ok := c.Focused().(mobile.PenTarget); !ok || focused != target {
		c.Unfocus() // as a tap there does: what was being written is done
	}
	return true
}

// drawCanvas continues or ends the stroke of the object that has the pen.
func (d *driver) drawCanvas(w *window, e touch.Event) {
	c, p := w.canvas, &w.canvas.pen
	target, pos := p.target, c.pointAt(e.X, e.Y)
	switch e.Type {
	case touch.TypeBegin: // the end of the last stroke got lost
		p.finish()
		target.PenCancelled(c.penEvent(target, p.last, touch.Event{Sequence: p.id}))
		d.handleTouch(w, e)
	case touch.TypeMove:
		p.last = pos
		target.PenMoved(c.penEvent(target, pos, e))
	case touch.TypeEnd:
		p.finish()
		target.PenUp(c.penEvent(target, pos, e))
	default: // the system may cancel without saying where
		p.finish()
		target.PenCancelled(c.penEvent(target, p.last, touch.Event{Sequence: e.Sequence, Tool: e.Tool}))
	}
}

func (p *penState) finish() {
	p.previous, p.lifted = p.target, time.Now()
	p.target = nil
}

// penPosition is where the tip of a pen is, without rounding it to a pixel and without
// the correction for how we hold our fingers.
func (c *canvas) pointAt(x, y float32) fyne.Position {
	return fyne.NewPos(x/c.scale, y/c.scale)
}

// penTargetAt is the object that draws with a pen there, or nil if there is none or
// another one that takes touches is above it.
func (c *canvas) penTargetAt(pos fyne.Position) mobile.PenTarget {
	object, _, _ := c.findObjectAtPositionMatching(pos, func(object fyne.CanvasObject) bool {
		switch object.(type) {
		case mobile.PenTarget, mobile.Touchable, fyne.Draggable:
			return true
		}
		return matchesTapTarget(object)
	})
	target, _ := object.(mobile.PenTarget)
	return target
}

func (c *canvas) penEvent(target mobile.PenTarget, pos fyne.Position, e touch.Event) *mobile.PenEvent {
	var origin fyne.Position
	if object, ok := target.(fyne.CanvasObject); ok {
		origin = intdriver.AbsolutePositionForObject(object, c.touchRoots())
	}
	event := &mobile.PenEvent{
		PointEvent: fyne.PointEvent{Position: pos.Subtract(origin), AbsolutePosition: pos},
		ID:         int(e.Sequence),
		Button:     e.Button,
		Pressure:   e.Pressure,
	}
	if e.Tool == touch.ToolEraser {
		event.Tool = mobile.PenEraser
	}
	for _, s := range e.Earlier {
		event.Earlier = append(event.Earlier, mobile.PenSample{
			Position: c.pointAt(s.X, s.Y).Subtract(origin), Pressure: s.Pressure,
		})
	}
	return event
}

// touchRoots are the object trees that touches can reach, from top to bottom.
func (c *canvas) touchRoots() []fyne.CanvasObject {
	return []fyne.CanvasObject{c.Overlays().Top(), c.menu, c.windowHead, c.content}
}

// penDoubleTapped tells the first visible object that takes it.
func (c *canvas) penDoubleTapped() {
	roots := c.touchRoots()
	if top := c.Overlays().Top(); top != nil {
		roots = []fyne.CanvasObject{top}
	}
	for _, root := range roots {
		var found mobile.PenTappable
		intdriver.WalkVisibleObjectTree(root, func(o fyne.CanvasObject, _, _ fyne.Position, _ fyne.Size) bool {
			if found == nil {
				found, _ = o.(mobile.PenTappable)
			}
			return found != nil
		}, nil)
		if found != nil {
			found.PenDoubleTapped()
			return
		}
	}
}
