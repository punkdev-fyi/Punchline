package main

import (
	"cmp"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"slices"
)

// animate turns the pictures into one GIF. Each frame after the first holds only
// the rectangle that changed, with everything unchanged left transparent.
func animate(story []moment, pictures []*image.RGBA) *gif.GIF {
	palette := commonPalette(pictures)
	nearest := map[color.RGBA]uint8{}
	animation := &gif.GIF{Config: image.Config{ColorModel: palette, Width: canvasWidth, Height: canvasHeight}}
	var previous *image.Paletted
	for i, picture := range pictures {
		whole := image.NewPaletted(picture.Bounds(), palette)
		for offset := range whole.Pix {
			pixel := color.RGBA{picture.Pix[offset*4], picture.Pix[offset*4+1], picture.Pix[offset*4+2], 255}
			index, known := nearest[pixel]
			if !known {
				index = uint8(palette[1:].Index(pixel) + 1)
				nearest[pixel] = index
			}
			whole.Pix[offset] = index
		}
		frame := whole
		if previous != nil {
			frame = changes(previous, whole)
		}
		previous = whole
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, story[i].hundredths)
		animation.Disposal = append(animation.Disposal, gif.DisposalNone)
	}
	return animation
}

// commonPalette is one transparent entry and the 255 colours used most.
func commonPalette(pictures []*image.RGBA) color.Palette {
	uses := map[color.RGBA]int{}
	for _, picture := range pictures {
		for offset := 0; offset < len(picture.Pix); offset += 4 {
			uses[color.RGBA{picture.Pix[offset], picture.Pix[offset+1], picture.Pix[offset+2], 255}]++
		}
	}
	ranked := make([]color.RGBA, 0, len(uses))
	for used := range uses {
		ranked = append(ranked, used)
	}
	// Ties are broken by value, so that the same drawing always gives the same file.
	slices.SortFunc(ranked, func(first, second color.RGBA) int {
		return cmp.Or(
			cmp.Compare(uses[second], uses[first]),
			cmp.Compare(first.R, second.R), cmp.Compare(first.G, second.G), cmp.Compare(first.B, second.B))
	})
	palette := color.Palette{color.RGBA{}}
	for _, used := range ranked[:min(255, len(ranked))] {
		palette = append(palette, used)
	}
	return palette
}

// changes holds the rectangle of next that differs from previous. A frame may not
// be empty, so one with no change holds a single transparent pixel.
func changes(previous, next *image.Paletted) *image.Paletted {
	area := image.Rectangle{}
	for offset := range next.Pix {
		if next.Pix[offset] != previous.Pix[offset] {
			left, top := offset%next.Stride, offset/next.Stride
			area = area.Union(image.Rect(left, top, left+1, top+1))
		}
	}
	if area.Empty() {
		area = image.Rect(0, 0, 1, 1)
	}
	difference := image.NewPaletted(area, next.Palette)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if index := next.ColorIndexAt(x, y); index != previous.ColorIndexAt(x, y) {
				difference.SetColorIndex(x, y, index)
			}
		}
	}
	return difference
}

// overlay shows a frame over what was there, as a viewer does.
func overlay(shown *image.RGBA, frame *image.Paletted) {
	draw.Draw(shown, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
}
