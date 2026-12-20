//go:build ci || no_glfw || android || ios || mobile

package widget

import "fyne.io/fyne/v2"

// DragEnd will stop scrolling on mobile has stopped.
// Where the bars only show while scrolling, they hide shortly after.
func (s *Scroll) DragEnd() {
	if s.scrolling {
		s.endScrollingAfterDelay()
	}
}

// Dragged will scroll on any drag - bar or otherwise - for mobile.
// Where the bars only show while scrolling, they show until the drag ends.
func (s *Scroll) Dragged(e *fyne.DragEvent) {
	shown := s.startScrolling()
	moved := s.scrollTo(s.Content.Size(), -e.Dragged.DX, -e.Dragged.DY)
	if shown {
		// the bars change visibility, which only a full refresh of their renderers does
		s.refreshWithoutOffsetUpdate()
	} else if moved {
		s.offsetUpdated()
	}
}

// startScrolling shows the bars, where they only show while scrolling, until
// endScrollingAfterDelay. It is for a drag: the bars stay while the finger is down,
// even if it rests. It reports whether the bars were hidden and need a refresh.
func (s *Scroll) startScrolling() bool {
	if scrollBarAlwaysVisible() {
		return false
	}
	if s.scrollEndTimer != nil {
		s.scrollEndTimer.Stop()
	}
	if s.scrolling {
		return false
	}
	s.scrolling = true
	return true
}
