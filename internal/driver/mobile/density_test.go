// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScaleForDensity(t *testing.T) {
	inPoints := func(density int) float32 { return float32(density) / 72 * 72 } // as android.go sends it
	for density, want := range map[int]float32{
		120: 0.75, 160: 1, 213: 1.33125, 240: 1.5, 320: 2, 480: 3, 640: 4,
		// The steps in between, which used to be rounded: 390 to 2, 420 to 3, 560 to 3.
		390: 2.4375, 420: 2.625, 450: 2.8125, 560: 3.5,
	} {
		assert.InDelta(t, want, scaleForDensity(inPoints(density)), 1e-6, "density %d", density)
	}
	assert.Equal(t, float32(1), scaleForDensity(0), "before the first size event")
	assert.Equal(t, float32(1), scaleForDensity(72), "a device that reports no density")

	// The "Display size" setting changes the layout with every notch, and never jumps.
	last := scaleForDensity(inPoints(100))
	for density := 101; density <= 700; density++ {
		scale := scaleForDensity(inPoints(density))
		assert.Greater(t, scale, last)
		assert.Less(t, scale-last, float32(0.01))
		last = scale
	}
}

func TestScaleForUIKit(t *testing.T) {
	const iPhone, iPad = 163, 132 // darwin_ios.go
	assert.Equal(t, float32(3), scaleForUIKit(iPhone*3))
	assert.Equal(t, float32(2), scaleForUIKit(iPhone*2))
	assert.Equal(t, float32(2), scaleForUIKit(iPad*2))
	assert.Equal(t, float32(1), scaleForUIKit(iPad*1), "a window on an external display")
	assert.Equal(t, float32(2), scaleForUIKit(0), "before the first size event")
}
