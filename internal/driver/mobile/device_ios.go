//go:build ios

package mobile

import "fyne.io/fyne/v2"

const tapYOffset = -8.0 // to compensate for how we hold our fingers on the device

func (*device) SystemScaleForWindow(_ fyne.Window) float32 {
	return scaleForUIKit(currentDPI)
}
