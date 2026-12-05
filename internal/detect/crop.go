// Package detect turns a picture into an observation per parking spot.
package detect

import (
	"image"
	"math"

	"vehicledetector/internal/config"
)

// Thresholds for the day/night and darkness checks, on a 0-255 scale.
const (
	nightMaxSaturation = 6.0  // infrared pictures are grey
	darkMaxMean        = 15.0 // nearly black
	darkMaxStdDev      = 4.0  // almost no contrast
)

// PixelRect converts a spot to pixel coordinates inside bounds.
func PixelRect(b image.Rectangle, r config.Rect) image.Rectangle {
	w, h := float64(b.Dx()), float64(b.Dy())
	out := image.Rect(
		b.Min.X+int(math.Round(r.X*w)), b.Min.Y+int(math.Round(r.Y*h)),
		b.Min.X+int(math.Round((r.X+r.W)*w)), b.Min.Y+int(math.Round((r.Y+r.H)*h)),
	)
	return out.Intersect(b)
}

// Crop returns the part of the picture covered by a spot (sharing pixels).
func Crop(img *image.RGBA, r config.Rect) *image.RGBA {
	return img.SubImage(PixelRect(img.Bounds(), r)).(*image.RGBA)
}

// IsNight reports whether the picture looks like an infrared picture.
func IsNight(img *image.RGBA) bool {
	b := img.Bounds()
	var sum float64
	var n int
	for y := b.Min.Y; y < b.Max.Y; y += 4 {
		for x := b.Min.X; x < b.Max.X; x += 4 {
			i := img.PixOffset(x, y)
			r, g, bl := img.Pix[i], img.Pix[i+1], img.Pix[i+2]
			sum += float64(max(r, g, bl) - min(r, g, bl))
			n++
		}
	}
	return n > 0 && sum/float64(n) < nightMaxSaturation
}

// TooDark reports whether a crop is nearly black or has almost no contrast.
func TooDark(img *image.RGBA) bool {
	b := img.Bounds()
	var sum, sq float64
	var n int
	// Every pixel: skipping some would make fine patterns look flat.
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			i := img.PixOffset(x, y)
			l := 0.299*float64(img.Pix[i]) + 0.587*float64(img.Pix[i+1]) + 0.114*float64(img.Pix[i+2])
			sum += l
			sq += l * l
			n++
		}
	}
	if n == 0 {
		return true
	}
	mean := sum / float64(n)
	std := math.Sqrt(math.Max(0, sq/float64(n)-mean*mean))
	return mean < darkMaxMean || std < darkMaxStdDev
}
