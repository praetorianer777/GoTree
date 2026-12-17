package media

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"runtime"
	"testing"
)

// quadrants draws a w×h PNG in four colours, so where each quadrant
// lands shows how the render turned and cropped it.
func quadrants(t *testing.T, w, h int) (image.Image, []byte) {
	t.Helper()
	cols := []color.RGBA{{220, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 220, 255}, {230, 230, 30, 255}}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			q := 0
			if x >= w/2 {
				q++
			}
			if y >= h/2 {
				q += 2
			}
			img.SetRGBA(x, y, cols[q])
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return img, buf.Bytes()
}

func similar(a, b color.Color) bool {
	ar, ag, ab, _ := a.RGBA()
	br, bg, bb, _ := b.RGBA()
	d := func(x, y uint32) bool { return x>>8 < y>>8+40 && y>>8 < x>>8+40 }
	return d(ar, br) && d(ag, bg) && d(ab, bb)
}

// Scaling before turning the image upright must give the same picture,
// with and without a crop, as turning the whole image first.
func TestRenderMatchesOrientingFirst(t *testing.T) {
	src, data := quadrants(t, 80, 40)
	crops := []*Crop{nil, {X: 0.5, Y: 0, W: 0.5, H: 0.5}, {X: 0.1, Y: 0.6, W: 0.3, H: 0.3}}
	for o := 1; o <= 8; o++ {
		upright := Orient(src, o)
		ub := upright.Bounds()
		for _, crop := range crops {
			out, err := RenderJPEG(bytes.NewReader(data), 128, o, crop)
			if err != nil {
				t.Fatal(err)
			}
			got, err := jpeg.Decode(bytes.NewReader(out))
			if err != nil {
				t.Fatal(err)
			}
			want := image.Rectangle(ub)
			if crop != nil {
				want = image.Rect(int(crop.X*float64(ub.Dx())), int(crop.Y*float64(ub.Dy())),
					int((crop.X+crop.W)*float64(ub.Dx())), int((crop.Y+crop.H)*float64(ub.Dy())))
			}
			gb := got.Bounds()
			if (gb.Dx() >= gb.Dy()) != (want.Dx() >= want.Dy()) {
				t.Errorf("orientation %d crop %v: %v, want the shape of %v", o, crop, gb, want)
				continue
			}
			for _, p := range [][2]float64{{0.2, 0.2}, {0.8, 0.2}, {0.2, 0.8}, {0.8, 0.8}} {
				g := got.At(gb.Min.X+int(p[0]*float64(gb.Dx())), gb.Min.Y+int(p[1]*float64(gb.Dy())))
				w := upright.At(want.Min.X+int(p[0]*float64(want.Dx())), want.Min.Y+int(p[1]*float64(want.Dy())))
				if !similar(g, w) {
					t.Errorf("orientation %d crop %v at %v: %v, want %v", o, crop, p, g, w)
				}
			}
		}
	}
}

func TestRenderTurnsOnlyTheThumbnail(t *testing.T) {
	_, data := quadrants(t, 2000, 1500)
	alloc := func(o int) uint64 {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		if _, err := RenderJPEG(bytes.NewReader(data), 128, o, nil); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	upright, turned := alloc(1), alloc(6)
	if turned > upright+upright/2 {
		t.Errorf("a turned photo took %d MB to render, an upright one %d MB", turned>>20, upright>>20)
	}
}

func TestRenderPutsTransparencyOnWhite(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	for x := range 20 {
		img.Set(x, 10, color.NRGBA{0, 0, 0, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	out, err := RenderJPEG(&buf, 128, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	if c := got.At(2, 2); !similar(c, color.White) {
		t.Errorf("transparent area: %v, want white", c)
	}
	if c := got.At(2, 10); !similar(c, color.Black) {
		t.Errorf("the black line: %v", c)
	}
}
