package detect

import (
	"image"
	"image/color"
	"testing"

	"vehicledetector/internal/config"
)

func filled(w, h int, f func(x, y int) color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, f(x, y))
		}
	}
	return img
}

func TestCrop(t *testing.T) {
	img := filled(100, 50, func(x, y int) color.RGBA { return color.RGBA{uint8(x), uint8(y), 0, 255} })
	c := Crop(img, config.Rect{X: 0.5, Y: 0.5, W: 0.25, H: 0.5})
	if c.Bounds() != image.Rect(50, 25, 75, 50) {
		t.Fatalf("bounds %v", c.Bounds())
	}
	if got := c.RGBAAt(50, 25); got.R != 50 || got.G != 25 {
		t.Fatalf("pixel %v", got)
	}
}

func TestIsNight(t *testing.T) {
	grey := filled(64, 64, func(x, y int) color.RGBA { v := uint8(x * 3); return color.RGBA{v, v, v, 255} })
	colour := filled(64, 64, func(x, y int) color.RGBA { return color.RGBA{120, 140, 90, 255} })
	if !IsNight(grey) || IsNight(colour) {
		t.Fatal("day/night detection")
	}
}

func TestTooDark(t *testing.T) {
	black := filled(64, 64, func(x, y int) color.RGBA { return color.RGBA{3, 3, 3, 255} })
	flat := filled(64, 64, func(x, y int) color.RGBA { return color.RGBA{128, 128, 128, 255} })
	scene := filled(64, 64, func(x, y int) color.RGBA { v := uint8((x/8)*30 + 20); return color.RGBA{v, v, v, 255} })
	if !TooDark(black) || !TooDark(flat) || TooDark(scene) {
		t.Fatal("darkness check")
	}
}
