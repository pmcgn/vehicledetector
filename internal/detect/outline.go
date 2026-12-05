package detect

import (
	"image"
	"image/color"
	"image/draw"

	"vehicledetector/internal/config"
)

// Outline returns a copy of the picture with both spots framed: the first
// vehicle's in red, the second's in blue.
func Outline(img *image.RGBA, vehicles [2]config.Vehicle) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	colours := [2]color.RGBA{{230, 40, 40, 255}, {40, 110, 240, 255}}
	width := max(2, img.Bounds().Dx()/320)
	for i, v := range vehicles {
		r := PixelRect(out.Bounds(), v.Spot)
		for _, edge := range []image.Rectangle{
			image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+width),
			image.Rect(r.Min.X, r.Max.Y-width, r.Max.X, r.Max.Y),
			image.Rect(r.Min.X, r.Min.Y, r.Min.X+width, r.Max.Y),
			image.Rect(r.Max.X-width, r.Min.Y, r.Max.X, r.Max.Y),
		} {
			draw.Draw(out, edge, image.NewUniform(colours[i]), image.Point{}, draw.Src)
		}
	}
	return out
}
