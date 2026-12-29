// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 Daniel Delgado Ramos

package mobile

// EdgeBleedCanvas is an optional mobile canvas API. A phone in landscape, and a foldable in
// any posture, keeps some space at the side of the screen for the camera, and the content
// of a window is laid out next to it. With edge bleed on, every plain rectangle that
// reaches the side of that content is painted up to the side of the screen, so a bar or a
// list does not end where the camera begins.
//
// It is only paint: layout, clipping and touches are the same. Rectangles with a rounded
// corner on that side bleed only if they go from side to side, as a sheet does, and those
// narrower than 24 units, such as marks and scroll bars, never do. It is off by default.
type EdgeBleedCanvas interface {
	SetEdgeBleed(bool)
}
