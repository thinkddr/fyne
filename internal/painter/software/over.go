package software

import (
	"image"
	"image/color"
	"image/draw"
)

// overUniform composites a uniform color over dst within r using Porter-Duff Over.
// Go's image/draw has no specialized path for *image.NRGBA destinations and falls back
// to per-pixel RGBA64 interface dispatch; this operates directly on dst.Pix with
// row-copy fast paths for opaque fills and an immediate return for fully transparent fills.
func overUniform(dst *image.NRGBA, r image.Rectangle, c color.Color) {
	if c == nil {
		return
	}
	r = r.Intersect(dst.Rect)
	if r.Empty() {
		return
	}
	sr, sg, sb, sa := c.RGBA()
	if sa == 0 {
		return
	}
	if sa == 0xffff {
		fillOpaqueNRGBA(dst, r, uint8(sr>>8), uint8(sg>>8), uint8(sb>>8))
		return
	}
	const m = 0xffff
	inv := m - sa
	// Precomputed straight-alpha result when destination pixel is fully transparent (da == 0).
	zR := uint8(((sr * m) / sa) >> 8)
	zG := uint8(((sg * m) / sa) >> 8)
	zB := uint8(((sb * m) / sa) >> 8)
	zA := uint8(sa >> 8)

	w := r.Dx()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := dst.PixOffset(r.Min.X, y)
		row := dst.Pix[off : off+w*4]
		for i := 0; i < len(row); i += 4 {
			da := uint32(row[i+3])
			if da == 0 {
				row[i] = zR
				row[i+1] = zG
				row[i+2] = zB
				row[i+3] = zA
				continue
			}
			if da == 0xff {
				dr := uint32(row[i]) * 0x101
				dg := uint32(row[i+1]) * 0x101
				db := uint32(row[i+2]) * 0x101
				row[i] = uint8(((dr*inv)/m + sr) >> 8)
				row[i+1] = uint8(((dg*inv)/m + sg) >> 8)
				row[i+2] = uint8(((db*inv)/m + sb) >> 8)
				row[i+3] = 0xff
				continue
			}
			blendNRGBAPixel(row[i:i+4], sr, sg, sb, sa, inv)
		}
	}
}

// FillUniform fills dst within r with c using Porter-Duff Src, avoiding image/draw's
// per-pixel *image.NRGBA fallback when clearing or filling a software canvas background.
func FillUniform(dst *image.NRGBA, r image.Rectangle, c color.Color) {
	if c == nil {
		return
	}
	r = r.Intersect(dst.Rect)
	if r.Empty() {
		return
	}
	nc := color.NRGBAModel.Convert(c).(color.NRGBA)
	fillNRGBAColor(dst, r, nc.R, nc.G, nc.B, nc.A)
}

func fillOpaqueNRGBA(dst *image.NRGBA, r image.Rectangle, cr, cg, cb uint8) {
	fillNRGBAColor(dst, r, cr, cg, cb, 0xff)
}

func fillNRGBAColor(dst *image.NRGBA, r image.Rectangle, cr, cg, cb, ca uint8) {
	w := r.Dx()
	firstOff := dst.PixOffset(r.Min.X, r.Min.Y)
	first := dst.Pix[firstOff : firstOff+w*4]
	first[0] = cr
	first[1] = cg
	first[2] = cb
	first[3] = ca
	for filled := 4; filled < len(first); filled *= 2 {
		copy(first[filled:], first[:filled])
	}
	for y := r.Min.Y + 1; y < r.Max.Y; y++ {
		off := dst.PixOffset(r.Min.X, y)
		copy(dst.Pix[off:off+len(first)], first)
	}
}

// OverImage composites src (starting at sp) over dst within r using Porter-Duff Over,
// bypassing image/draw's slow *image.NRGBA generic fallback for *image.RGBA and *image.NRGBA.
func OverImage(dst *image.NRGBA, r image.Rectangle, src image.Image, sp image.Point) {
	if src == nil {
		return
	}
	orig := r.Min
	r = r.Intersect(dst.Rect)
	r = r.Intersect(src.Bounds().Add(orig.Sub(sp)))
	if r.Empty() {
		return
	}
	sp = sp.Add(r.Min.Sub(orig))

	switch s := src.(type) {
	case *image.RGBA:
		overRGBAOntoNRGBA(dst, r, s, sp)
	case *image.NRGBA:
		if s == dst {
			draw.Draw(dst, r, src, sp, draw.Over)
			return
		}
		overNRGBAOntoNRGBA(dst, r, s, sp)
	case *image.Uniform:
		overUniform(dst, r, s.C)
	default:
		draw.Draw(dst, r, src, sp, draw.Over)
	}
}

func overRGBAOntoNRGBA(dst *image.NRGBA, r image.Rectangle, src *image.RGBA, sp image.Point) {
	const m = 0xffff
	w := r.Dx()
	for dy := 0; dy < r.Dy(); dy++ {
		dOff := dst.PixOffset(r.Min.X, r.Min.Y+dy)
		sOff := src.PixOffset(sp.X, sp.Y+dy)
		dRow := dst.Pix[dOff : dOff+w*4]
		sRow := src.Pix[sOff : sOff+w*4]
		for i := 0; i < len(dRow); i += 4 {
			sa8 := sRow[i+3]
			if sa8 == 0 {
				continue
			}
			if sa8 == 0xff {
				dRow[i] = sRow[i]
				dRow[i+1] = sRow[i+1]
				dRow[i+2] = sRow[i+2]
				dRow[i+3] = 0xff
				continue
			}
			sr := uint32(sRow[i]) * 0x101
			sg := uint32(sRow[i+1]) * 0x101
			sb := uint32(sRow[i+2]) * 0x101
			sa := uint32(sa8) * 0x101
			blendNRGBAPixel(dRow[i:i+4], sr, sg, sb, sa, m-sa)
		}
	}
}

func overNRGBAOntoNRGBA(dst *image.NRGBA, r image.Rectangle, src *image.NRGBA, sp image.Point) {
	const m = 0xffff
	w := r.Dx()
	for dy := 0; dy < r.Dy(); dy++ {
		dOff := dst.PixOffset(r.Min.X, r.Min.Y+dy)
		sOff := src.PixOffset(sp.X, sp.Y+dy)
		dRow := dst.Pix[dOff : dOff+w*4]
		sRow := src.Pix[sOff : sOff+w*4]
		for i := 0; i < len(dRow); i += 4 {
			sa8 := sRow[i+3]
			if sa8 == 0 {
				continue
			}
			if sa8 == 0xff {
				dRow[i] = sRow[i]
				dRow[i+1] = sRow[i+1]
				dRow[i+2] = sRow[i+2]
				dRow[i+3] = 0xff
				continue
			}
			if dRow[i+3] == 0 {
				dRow[i] = sRow[i]
				dRow[i+1] = sRow[i+1]
				dRow[i+2] = sRow[i+2]
				dRow[i+3] = sa8
				continue
			}
			sa32 := uint32(sa8)
			sr := (uint32(sRow[i]) * 0x101 * sa32) / 0xff
			sg := (uint32(sRow[i+1]) * 0x101 * sa32) / 0xff
			sb := (uint32(sRow[i+2]) * 0x101 * sa32) / 0xff
			sa := sa32 * 0x101
			blendNRGBAPixel(dRow[i:i+4], sr, sg, sb, sa, m-sa)
		}
	}
}

func blendNRGBAPixel(d []byte, sr, sg, sb, sa, inv uint32) {
	const m = 0xffff
	da8 := uint32(d[3])
	if da8 == 0 {
		outR := (sr * m) / sa
		outG := (sg * m) / sa
		outB := (sb * m) / sa
		d[0] = uint8(outR >> 8)
		d[1] = uint8(outG >> 8)
		d[2] = uint8(outB >> 8)
		d[3] = uint8(sa >> 8)
		return
	}
	if da8 == 0xff {
		dr := uint32(d[0]) * 0x101
		dg := uint32(d[1]) * 0x101
		db := uint32(d[2]) * 0x101
		d[0] = uint8(((dr*inv)/m + sr) >> 8)
		d[1] = uint8(((dg*inv)/m + sg) >> 8)
		d[2] = uint8(((db*inv)/m + sb) >> 8)
		d[3] = 0xff
		return
	}
	dr := (uint32(d[0]) * 0x101 * da8) / 0xff
	dg := (uint32(d[1]) * 0x101 * da8) / 0xff
	db := (uint32(d[2]) * 0x101 * da8) / 0xff
	da := da8 * 0x101
	outR := (dr*inv)/m + sr
	outG := (dg*inv)/m + sg
	outB := (db*inv)/m + sb
	outA := (da*inv)/m + sa
	if outA != 0 && outA != m {
		outR = (outR * m) / outA
		outG = (outG * m) / outA
		outB = (outB * m) / outA
	}
	d[0] = uint8(outR >> 8)
	d[1] = uint8(outG >> 8)
	d[2] = uint8(outB >> 8)
	d[3] = uint8(outA >> 8)
}
