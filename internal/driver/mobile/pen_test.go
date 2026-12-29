// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"
	fynecanvas "fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
	"fyne.io/fyne/v2/widget"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// page is something to draw on, with a finger or with a pen.
type page struct {
	widget.BaseWidget
	declines  bool
	log       []string
	events    []mobile.PenEvent
	dragged   int
	dragEnded int
	tapped    int
}

func newPage() *page {
	p := &page{}
	p.ExtendBaseWidget(p)
	return p
}

func (p *page) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(fynecanvas.NewRectangle(nil))
}

func (p *page) note(what string, e *mobile.PenEvent) {
	p.log, p.events = append(p.log, what), append(p.events, *e)
}

func (p *page) PenDown(e *mobile.PenEvent) bool  { p.note("down", e); return !p.declines }
func (p *page) PenMoved(e *mobile.PenEvent)      { p.note("move", e) }
func (p *page) PenUp(e *mobile.PenEvent)         { p.note("up", e) }
func (p *page) PenCancelled(e *mobile.PenEvent)  { p.note("cancel", e) }
func (p *page) PenDoubleTapped()                 { p.log = append(p.log, "double tap") }
func (p *page) Dragged(*fyne.DragEvent)          { p.dragged++ }
func (p *page) DragEnd()                         { p.dragEnded++ }
func (p *page) Tapped(*fyne.PointEvent)          { p.tapped++ }
func (p *page) last() mobile.PenEvent            { return p.events[len(p.events)-1] }
func pen(t touch.Type, x, y float32) touch.Event { return finger(9, t, x, y).with(touch.ToolPen) }
func finger(id touch.Sequence, t touch.Type, x, y float32) rawTouch {
	return rawTouch{X: x, Y: y, Sequence: id, Type: t}
}

type rawTouch touch.Event

func (e rawTouch) with(tool touch.Tool) touch.Event { e.Tool = tool; return touch.Event(e) }

// penCanvas is a page of 100x80 at 20,10 in a canvas with a scale of 2.5, as many phones.
func penCanvas(t *testing.T, objects ...fyne.CanvasObject) (*driver, *window, *page) {
	t.Helper()
	d := &driver{}
	c := newCanvas(fyne.CurrentDevice()).(*canvas)
	c.scale, c.padded = 2.5, false
	w := &window{canvas: c, visible: true}
	d.windows = append(d.windows, w)
	p := newPage()
	p.Move(fyne.NewPos(20, 10))
	p.Resize(fyne.NewSize(100, 80))
	c.setContent(container.NewWithoutLayout(append([]fyne.CanvasObject{p}, objects...)...))
	c.sizeContent(fyne.NewSize(200, 150))
	return d, w, p
}

func TestPen_StrokeGoesToItsTarget(t *testing.T) {
	d, w, p := penCanvas(t)

	down := pen(touch.TypeBegin, 101, 51)
	down.Pressure = 0.25
	d.handleTouch(w, down)
	assert.True(t, d.frames.touching)
	// Where the tip is: not moved up as a finger, nor rounded to a pixel.
	assert.Equal(t, fyne.NewPos(40.4, 20.4), p.last().AbsolutePosition)
	assert.InDelta(t, 20.4, p.last().Position.X, 1e-4)
	assert.InDelta(t, 10.4, p.last().Position.Y, 1e-4)
	assert.Equal(t, float32(0.25), p.last().Pressure)
	assert.Equal(t, mobile.PenTip, p.last().Tool)

	move := pen(touch.TypeMove, 150, 100)
	move.Pressure, move.Button = 0.75, true
	move.Earlier = []touch.Sample{{X: 125, Y: 75, Pressure: 0.5}}
	d.handleTouch(w, move)
	assert.True(t, p.last().Button)
	require.Len(t, p.last().Earlier, 1)
	assert.Equal(t, fyne.NewPos(30, 20), p.last().Earlier[0].Position)
	assert.Equal(t, float32(0.5), p.last().Earlier[0].Pressure)

	// It keeps the pen when it leaves, and there are no taps or drags of it.
	d.handleTouch(w, pen(touch.TypeMove, 490, 370))
	d.handleTouch(w, pen(touch.TypeEnd, 490, 370))
	assert.Equal(t, []string{"down", "move", "move", "up"}, p.log)
	assert.Zero(t, p.dragged+p.dragEnded+p.tapped)
	assert.False(t, d.frames.touching)
}

func TestPen_EraserAndDoubleTap(t *testing.T) {
	d, w, p := penCanvas(t)
	d.handleTouch(w, finger(3, touch.TypeBegin, 100, 50).with(touch.ToolEraser))
	assert.Equal(t, mobile.PenEraser, p.last().Tool)
	d.handleTouch(w, finger(3, touch.TypeEnd, 100, 50).with(touch.ToolEraser))

	p.log = nil
	w.canvas.penDoubleTapped()
	assert.Equal(t, []string{"double tap"}, p.log)

	// Behind a dialog it gets nothing.
	w.canvas.Overlays().Add(fynecanvas.NewRectangle(nil))
	w.canvas.penDoubleTapped()
	assert.Equal(t, []string{"double tap"}, p.log)
}

func TestPen_IsAFingerForTheRest(t *testing.T) {
	tapped := 0
	button := widget.NewButton("Over", func() { tapped++ })
	button.Resize(fyne.NewSize(60, 40))
	button.Move(fyne.NewPos(30, 20)) // on the page
	d, w, p := penCanvas(t, button)

	d.handleTouch(w, pen(touch.TypeBegin, 125, 90))
	d.handleTouch(w, pen(touch.TypeEnd, 125, 90))
	assert.Equal(t, 1, tapped, "a button on top of the page")
	assert.Empty(t, p.log)

	// And for the page itself if it declines the stroke.
	p.declines = true
	d.handleTouch(w, finger(0, touch.TypeBegin, 250, 200).with(touch.ToolPen))
	assert.True(t, d.frames.touching)
	d.handleTouch(w, finger(0, touch.TypeMove, 275, 210).with(touch.ToolPen))
	d.handleTouch(w, finger(0, touch.TypeMove, 276, 210).with(touch.ToolPen)) // it stops: no fling
	d.handleTouch(w, finger(0, touch.TypeEnd, 276, 210).with(touch.ToolPen))
	assert.Equal(t, []string{"down"}, p.log)
	assert.NotZero(t, p.dragged)
	assert.Equal(t, 1, p.dragEnded)
	assert.False(t, d.frames.touching)
}

func TestPen_IgnoresTheHandThatHoldsIt(t *testing.T) {
	d, w, p := penCanvas(t)

	// The palm arrives first and drags the page: the pen takes it over.
	d.handleTouch(w, finger(0, touch.TypeBegin, 200, 150).with(touch.ToolFinger))
	d.handleTouch(w, finger(0, touch.TypeMove, 220, 150).with(touch.ToolFinger))
	require.Equal(t, 1, p.dragged)
	d.handleTouch(w, pen(touch.TypeBegin, 100, 50))
	assert.Equal(t, 1, p.dragEnded, "the drag of the palm ends")
	d.handleTouch(w, finger(0, touch.TypeMove, 240, 150).with(touch.ToolFinger))
	assert.Equal(t, 1, p.dragged)

	// Another part of the hand, during the stroke: not even its end counts.
	d.handleTouch(w, finger(1, touch.TypeBegin, 210, 160).with(touch.ToolFinger))
	d.handleTouch(w, pen(touch.TypeMove, 120, 60))
	d.handleTouch(w, pen(touch.TypeEnd, 120, 60))
	d.handleTouch(w, finger(1, touch.TypeEnd, 210, 160).with(touch.ToolFinger))
	d.handleTouch(w, finger(0, touch.TypeEnd, 240, 150).with(touch.ToolFinger))
	assert.Zero(t, p.tapped)
	assert.Equal(t, []string{"down", "move", "up"}, p.log)

	// It touches again before the next stroke.
	d.handleTouch(w, finger(0, touch.TypeBegin, 200, 150).with(touch.ToolFinger))
	d.handleTouch(w, finger(0, touch.TypeEnd, 200, 150).with(touch.ToolFinger))
	assert.Zero(t, p.tapped)
	assert.Empty(t, w.canvas.pen.ignored, "nothing is left of the hand")

	// Later it is a finger again.
	w.canvas.pen.lifted = time.Now().Add(-restingHand)
	d.handleTouch(w, finger(0, touch.TypeBegin, 200, 150).with(touch.ToolFinger))
	d.handleTouch(w, finger(0, touch.TypeEnd, 200, 150).with(touch.ToolFinger))
	assert.Equal(t, 1, p.tapped)
}

// The other hand presses a button of the toolbar right after a stroke.
func TestPen_LeavesTheRestOfTheScreenToTheOtherHand(t *testing.T) {
	tapped := 0
	button := widget.NewButton("Undo", func() { tapped++ })
	button.Resize(fyne.NewSize(60, 40))
	button.Move(fyne.NewPos(130, 100))
	d, w, _ := penCanvas(t, button)

	d.handleTouch(w, pen(touch.TypeBegin, 100, 50))
	d.handleTouch(w, pen(touch.TypeEnd, 100, 50))
	d.handleTouch(w, finger(0, touch.TypeBegin, 390, 310).with(touch.ToolFinger))
	d.handleTouch(w, finger(0, touch.TypeEnd, 390, 310).with(touch.ToolFinger))
	assert.Equal(t, 1, tapped)
}

func TestPen_CancelAndLostEnd(t *testing.T) {
	d, w, p := penCanvas(t)
	d.handleTouch(w, pen(touch.TypeBegin, 100, 50))
	d.handleTouch(w, pen(touch.TypeMove, 150, 100))
	// UIKit cancels everything without a position or a tool when the app leaves.
	d.handleTouch(w, touch.Event{Sequence: 9, Type: touch.TypeCancel})
	assert.Equal(t, []string{"down", "move", "cancel"}, p.log)
	assert.Equal(t, fyne.NewPos(60, 40), p.last().AbsolutePosition, "where it was")
	assert.Nil(t, w.canvas.pen.target)

	// If the end of a stroke never came, the next one starts well.
	p.log = nil
	d.handleTouch(w, pen(touch.TypeBegin, 100, 50))
	d.handleTouch(w, pen(touch.TypeBegin, 110, 60))
	d.handleTouch(w, pen(touch.TypeEnd, 110, 60))
	assert.Equal(t, []string{"down", "cancel", "down", "up"}, p.log)
}

func TestPen_EndsWriting(t *testing.T) {
	entry := widget.NewEntry()
	entry.Resize(fyne.NewSize(60, 40))
	entry.Move(fyne.NewPos(130, 100))
	d, w, _ := penCanvas(t, entry)
	w.canvas.Focus(entry)
	d.handleTouch(w, pen(touch.TypeBegin, 100, 50))
	assert.Nil(t, w.canvas.Focused())
}

func TestMouse_ClicksWhereItPoints(t *testing.T) {
	d, w, p := penCanvas(t)
	// Two units below the top of the page: a finger is moved up, out of it.
	d.handleTouch(w, finger(0, touch.TypeBegin, 100, 30).with(touch.ToolMouse))
	d.handleTouch(w, finger(0, touch.TypeEnd, 100, 30).with(touch.ToolMouse))
	assert.Equal(t, 1, p.tapped)
	assert.Empty(t, p.log, "it is not a pen")
}

func TestFrameClock_IsFasterWhileTouching(t *testing.T) {
	f := &frameClock{}
	assert.Equal(t, frameInterval, f.interval())
	f.touching = true
	assert.Equal(t, touchFrameInterval, f.interval())
	now := time.Now()
	f.sent(now)
	assert.Equal(t, now.Add(touchFrameInterval), f.due)
}
