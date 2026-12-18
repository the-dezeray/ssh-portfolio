package images

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"
)

const asciiRamp = " .:-=+*#%@"

// renderHalfblocks draws the image with the Unicode upper half-block character,
// using the foreground colour for the top pixel and the background colour for
// the bottom pixel. It always fills the requested width and height so the
// surrounding layout is stable. When plain is true it emits luminance ASCII
// instead, which keeps the screen usable with NO_COLOR or TERM=dumb.
func renderHalfblocks(img image.Image, width, height int, plain bool) string {
	width = clamp(width, 1, 160)
	height = clamp(height, 1, 60)
	pixelRows := height * 2

	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return blankBlock(width, height)
	}

	scale := math.Min(float64(width)/float64(srcW), float64(pixelRows)/float64(srcH))
	drawW := max(1, int(math.Round(float64(srcW)*scale)))
	drawH := max(1, int(math.Round(float64(srcH)*scale)))
	if drawW > width {
		drawW = width
	}
	if drawH > pixelRows {
		drawH = pixelRows
	}
	offsetX := (width - drawW) / 2
	offsetY := (pixelRows - drawH) / 2

	src := image.NewNRGBA(image.Rect(0, 0, srcW, srcH))
	draw.Draw(src, src.Bounds(), img, bounds.Min, draw.Src)

	// Sample the source once for every canvas pixel. The canvas is small (one
	// pixel per half-cell), so this stays cheap even for large artwork.
	pixels := make([]color.RGBA, width*pixelRows)
	inside := make([]bool, width*pixelRows)
	for py := 0; py < pixelRows; py++ {
		for px := 0; px < width; px++ {
			idx := py*width + px
			dx := px - offsetX
			dy := py - offsetY
			if dx < 0 || dx >= drawW || dy < 0 || dy >= drawH {
				continue
			}
			fx := (float64(dx)+0.5)/float64(drawW)*float64(srcW) - 0.5
			fy := (float64(dy)+0.5)/float64(drawH)*float64(srcH) - 0.5
			pixels[idx] = sampleBilinear(src, fx, fy)
			inside[idx] = true
		}
	}

	var out strings.Builder
	out.Grow(width * height * 24)
	for cy := 0; cy < height; cy++ {
		topRow := cy * 2 * width
		bottomRow := (cy*2 + 1) * width
		for x := 0; x < width; x++ {
			topIn := inside[topRow+x]
			bottomIn := inside[bottomRow+x]
			if !topIn && !bottomIn {
				out.WriteByte(' ')
				continue
			}

			top := pixels[topRow+x]
			bottom := pixels[bottomRow+x]
			if !topIn {
				top = backgroundColor
			}
			if !bottomIn {
				bottom = backgroundColor
			}

			if plain {
				lum := (luminance(top) + luminance(bottom)) / 2
				idx := int(lum * float64(len(asciiRamp)-1))
				out.WriteByte(asciiRamp[clamp(idx, 0, len(asciiRamp)-1)])
				continue
			}

			// U+2580 occupies the top half of the cell; its background colour
			// paints the bottom half. Truecolour is widely supported, and
			// Bubble Tea leaves these sequences intact.
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
				top.R, top.G, top.B, bottom.R, bottom.G, bottom.B)
		}
		if !plain {
			out.WriteString("\x1b[0m")
		}
		if cy < height-1 {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func blankBlock(width, height int) string {
	line := strings.Repeat(" ", width)
	lines := make([]string, height)
	for i := range lines {
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}

// sampleBilinear blends the four nearest source pixels and composites the
// result against the dashboard background.
func sampleBilinear(src *image.NRGBA, fx, fy float64) color.RGBA {
	b := src.Bounds()
	maxX, maxY := b.Dx()-1, b.Dy()-1

	x := int(math.Floor(fx))
	y := int(math.Floor(fy))
	tx := fx - float64(x)
	ty := fy - float64(y)

	x0 := clamp(x, 0, maxX)
	x1 := clamp(x+1, 0, maxX)
	y0 := clamp(y, 0, maxY)
	y1 := clamp(y+1, 0, maxY)

	c00 := src.NRGBAAt(x0, y0)
	c10 := src.NRGBAAt(x1, y0)
	c01 := src.NRGBAAt(x0, y1)
	c11 := src.NRGBAAt(x1, y1)

	// Interpolate premultiplied-ish channels. The sample artwork is opaque, so
	// the simple channel interpolation is visually identical and avoids a
	// heavier colour pipeline.
	mix := func(a, b, c, d uint8) float64 {
		v00 := float64(a)
		v10 := float64(b)
		v01 := float64(c)
		v11 := float64(d)
		top := v00 + (v10-v00)*tx
		bottom := v01 + (v11-v01)*tx
		return top + (bottom-top)*ty
	}

	r := mix(c00.R, c10.R, c01.R, c11.R)
	g := mix(c00.G, c10.G, c01.G, c11.G)
	bl := mix(c00.B, c10.B, c01.B, c11.B)
	a := mix(c00.A, c10.A, c01.A, c11.A) / 255

	bgR := float64(backgroundColor.R)
	bgG := float64(backgroundColor.G)
	bgB := float64(backgroundColor.B)

	return color.RGBA{
		R: uint8(clampFloat(r*a+bgR*(1-a), 0, 255)),
		G: uint8(clampFloat(g*a+bgG*(1-a), 0, 255)),
		B: uint8(clampFloat(bl*a+bgB*(1-a), 0, 255)),
		A: 0xff,
	}
}

func luminance(c color.RGBA) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
