package software

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestOverUniformMatchesStdlib(t *testing.T) {
	dsts := []color.NRGBA{
		{0, 0, 0, 0},
		{255, 255, 255, 255},
		{30, 80, 200, 255},
		{120, 45, 210, 128},
		{240, 10, 90, 17},
	}
	srcs := []color.Color{
		color.NRGBA{0, 0, 0, 0},
		color.NRGBA{10, 20, 30, 255},
		color.NRGBA{200, 100, 50, 128},
		color.NRGBA{255, 0, 127, 1},
		color.RGBA{40, 80, 100, 120},
		color.Black,
		color.White,
	}
	for _, sc := range srcs {
		got := image.NewNRGBA(image.Rect(-2, -3, 18, 13))
		want := image.NewNRGBA(got.Rect)
		for y := got.Rect.Min.Y; y < got.Rect.Max.Y; y++ {
			for x := got.Rect.Min.X; x < got.Rect.Max.X; x++ {
				dc := dsts[(x-got.Rect.Min.X+y-got.Rect.Min.Y)%len(dsts)]
				got.SetNRGBA(x, y, dc)
				want.SetNRGBA(x, y, dc)
			}
		}
		clip := image.Rect(0, -1, 15, 10)
		overUniform(got, clip, sc)
		draw.Draw(want, clip, image.NewUniform(sc), image.Point{}, draw.Over)
		_, _, _, sa := sc.RGBA()
		for i := range got.Pix {
			if sa == 0 && want.Pix[(i/4)*4+3] != 0 && want.Pix[(i/4)*4+3] != 255 {
				continue
			}
			if got.Pix[i] != want.Pix[i] {
				t.Fatalf("src=%#v pix[%d]: got %d want %d", sc, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}

func TestOverImageMatchesStdlib(t *testing.T) {
	dstBase := func() *image.NRGBA {
		im := image.NewNRGBA(image.Rect(1, 2, 17, 18))
		for y := im.Rect.Min.Y; y < im.Rect.Max.Y; y++ {
			for x := im.Rect.Min.X; x < im.Rect.Max.X; x++ {
				a := uint8(0)
				switch (x + y) % 3 {
				case 1:
					a = 255
				case 2:
					a = 140
				}
				im.SetNRGBA(x, y, color.NRGBA{uint8(x * 13), uint8(y * 11), uint8((x + y) * 7), a})
			}
		}
		return im
	}

	rgbaSrc := image.NewRGBA(image.Rect(-1, -2, 11, 10))
	nrgbaSrc := image.NewNRGBA(image.Rect(-1, -2, 11, 10))
	for y := rgbaSrc.Rect.Min.Y; y < rgbaSrc.Rect.Max.Y; y++ {
		for x := rgbaSrc.Rect.Min.X; x < rgbaSrc.Rect.Max.X; x++ {
			a := uint8(0)
			switch (x*3 + y*5) & 3 {
			case 1:
				a = 255
			case 2:
				a = 73
			case 3:
				a = 200
			}
			c := color.NRGBA{uint8(x*17 + 40), uint8(y*19 + 80), uint8((x ^ y) * 23), a}
			nrgbaSrc.SetNRGBA(x, y, c)
			rgbaSrc.Set(x, y, c)
		}
	}

	for _, tc := range []struct {
		name string
		src  image.Image
	}{
		{"rgba", rgbaSrc},
		{"nrgba", nrgbaSrc},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := dstBase()
			want := dstBase()
			r := image.Rect(3, 4, 15, 16)
			sp := image.Pt(0, -1)
			OverImage(got, r, tc.src, sp)
			draw.Draw(want, r, tc.src, sp, draw.Over)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					_, _, _, sa := tc.src.At(sp.X+x-r.Min.X, sp.Y+y-r.Min.Y).RGBA()
					g := got.NRGBAAt(x, y)
					w := want.NRGBAAt(x, y)
					if sa == 0 && (w.A == 0 && g.A == 0 || (w.A != 0 && w.A != 255)) {
						continue
					}
					if g != w {
						t.Fatalf("(%d,%d): got %v want %v", x, y, g, w)
					}
				}
			}
		})
	}
}

func TestFillUniformMatchesStdlib(t *testing.T) {
	srcs := []color.Color{
		color.Transparent,
		color.Black,
		color.White,
		color.NRGBA{10, 20, 30, 255},
		color.NRGBA{200, 100, 50, 128},
		color.RGBA{40, 80, 100, 120},
	}
	for _, sc := range srcs {
		got := image.NewNRGBA(image.Rect(-2, -1, 14, 11))
		want := image.NewNRGBA(got.Rect)
		for i := range got.Pix {
			got.Pix[i] = uint8(i)
			want.Pix[i] = uint8(i)
		}
		clip := image.Rect(0, 0, 10, 9)
		FillUniform(got, clip, sc)
		draw.Draw(want, clip, image.NewUniform(sc), image.Point{}, draw.Src)
		for i := range got.Pix {
			if got.Pix[i] != want.Pix[i] {
				t.Fatalf("src=%#v pix[%d]: got %d want %d", sc, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}
