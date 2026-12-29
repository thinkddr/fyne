// Package mouse defines an event for mouse input.
//
// Clicks and drags are reported as touches. What is reported here is the wheel of a
// mouse and the two finger scroll of a trackpad: in the simulator on a desktop machine
// (Linux, BSD or macOS) and with a mouse or keyboard cover on a phone or a tablet.
package mouse // import "fyne.io/fyne/v2/internal/driver/mobile/event/mouse"

// ScrollEvent is a mouse scroll event.
type ScrollEvent struct {
	// X and Y are the mouse location, in pixels from the top-left of the screen.
	X, Y float32

	// ScrollX and ScrollY are how far the scroll wheel moved at that location, in
	// lines: positive moves the view left and up.
	ScrollX, ScrollY float32

	// Precise is that ScrollX and ScrollY are not lines but the distance to move, in the
	// density-independent units of the layout, as a trackpad gives it.
	Precise bool
}
