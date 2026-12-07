package term

import "image/color"

func rgbColor(r, g, b int) color.Color {
	return color.RGBA{uint8(clamp(r, 0, 255)), uint8(clamp(g, 0, 255)), uint8(clamp(b, 0, 255)), 0xff}
}
