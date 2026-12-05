//go:build e2e

package integration

import (
	"image"
	"image/color"
	"math/rand/v2"
)

// Synthetic footage of a parking lot with two spots. No real camera pictures.
const (
	width  = 640
	height = 360
)

type scene struct {
	car1, car2 bool
	night      bool // grey, like an infrared picture
}

func fill(img *image.RGBA, r image.Rectangle, c color.RGBA, rng *rand.Rand, noise int) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			n := rng.IntN(2*noise+1) - noise
			clamp := func(v uint8) uint8 { return uint8(max(0, min(255, int(v)+n))) }
			img.SetRGBA(x, y, color.RGBA{clamp(c.R), clamp(c.G), clamp(c.B), 255})
		}
	}
}

func car(img *image.RGBA, x, y int, body color.RGBA, rng *rand.Rand) {
	dark := color.RGBA{25, 25, 30, 255}
	glass := color.RGBA{150, 185, 215, 255}
	fill(img, image.Rect(x-12, y+20, x+4, y+70), dark, rng, 5)    // wheels
	fill(img, image.Rect(x-12, y+120, x+4, y+170), dark, rng, 5)  //
	fill(img, image.Rect(x+146, y+20, x+162, y+70), dark, rng, 5) //
	fill(img, image.Rect(x+146, y+120, x+162, y+170), dark, rng, 5)
	fill(img, image.Rect(x, y, x+150, y+190), body, rng, 8)
	fill(img, image.Rect(x+18, y+35, x+132, y+75), glass, rng, 10)   // windscreen
	fill(img, image.Rect(x+18, y+140, x+132, y+165), glass, rng, 10) // rear window
	fill(img, image.Rect(x+12, y+4, x+36, y+14), color.RGBA{245, 240, 190, 255}, rng, 5)
	fill(img, image.Rect(x+114, y+4, x+138, y+14), color.RGBA{245, 240, 190, 255}, rng, 5)
}

// render draws a scene; different seeds vary light, position and texture.
func render(s scene, seed uint64) *image.RGBA {
	rng := rand.New(rand.NewPCG(seed, 77))
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	base := uint8(95 + rng.IntN(30))
	fill(img, img.Bounds(), color.RGBA{base, base - 4, base - 10, 255}, rng, 14)
	line := color.RGBA{215, 215, 205, 255}
	for _, x := range []int{30, 290, 350, 610} {
		fill(img, image.Rect(x, 90, x+6, 340), line, rng, 10)
	}
	jx := func() int { return rng.IntN(15) - 7 }
	if s.car1 {
		car(img, 85+jx(), 115+jx(), color.RGBA{185, 35, 35, 255}, rng)
	}
	if s.car2 {
		car(img, 405+jx(), 115+jx(), color.RGBA{40, 70, 170, 255}, rng)
	}
	light := 0.85 + rng.Float64()*0.3
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b := float64(img.Pix[i])*light, float64(img.Pix[i+1])*light, float64(img.Pix[i+2])*light
		if s.night {
			v := min(255, (0.35*r+0.5*g+0.15*b)*0.8+15)
			r, g, b = v, v, v
		}
		img.Pix[i], img.Pix[i+1], img.Pix[i+2] = uint8(min(255, r)), uint8(min(255, g)), uint8(min(255, b))
	}
	return img
}
