package mobile

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/animation"
)

func (d *driver) StartAnimation(a *fyne.Animation) {
	d.animation.Start(a)
	d.frames.wake()
}

func (d *driver) StopAnimation(a *fyne.Animation) {
	d.animation.Stop(a)
}

// HoldAnimation is called from inside the Tick callback of an animation to say that it has
// nothing to change for the duration d, so that the app can sleep meanwhile. It is not part
// of [fyne.Driver]: an app reaches it with a type assertion on an interface of its own.
// See [animation.SkipFor].
func (d *driver) HoldAnimation(still time.Duration) {
	animation.SkipFor(still)
}
