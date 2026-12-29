// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

import "math"

// scaleForDensity is how many pixels Android puts in one of its density-independent
// units, which are 160 to the inch: the "density" of its DisplayMetrics.
//
// Rounding it to a few steps gave two phones of the same size different layouts, up to a
// quarter wider or narrower than their other apps, and turned the "Display size" setting
// into a jump or into nothing. Foldables change it when they open, and a window that moves
// to another display may too.
func scaleForDensity(dpi float32) float32 {
	if dpi < 100 { // before the first size event, or a device that reports none
		return 1
	}
	// Android reports whole densities, but they come here in points of 1/72 of an inch.
	return float32(math.Round(float64(dpi))) / 160
}

// scaleForUIKit is the scale of the view in UIKit: 3 on the current iPhones, 2 on an iPad
// and 1 on many of the displays that can be connected to it.
func scaleForUIKit(dpi float32) float32 {
	switch {
	case dpi >= 450:
		return 3
	case dpi >= 340:
		return 2.5
	case dpi >= 200 || dpi <= 0: // before the first size event, the usual one
		return 2
	}
	return 1
}
