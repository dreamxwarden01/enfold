package brand

import (
	"image"
	"image/draw"
	"math"
)

// The installer's wizard pictures (the installer on Inno Setup, ruled
// 2026-12-12; installer-inno.md, 3.2). Inno Setup's modern wizard shows a
// small picture at the top right of every page and a large one at the left
// of the Finished page, and picks for each the file nearest the area it has
// at the screen's scale. Without a picture of its own the top right shows
// Inno's built-in disc, which is what the owner asked to be rid of. The
// pictures are drawn here and written by tools/appicon, never committed,
// as the icon is, so that no binary asset is kept in the repository.

// WizardSmallSizes are the square areas, in pixels, of WizardSmallImageFile
// at 100, 125, 150, 175, 200, 225 and 250 per cent. Each is Icon(n) as it
// is, on its transparent ground.
var WizardSmallSizes = []int{58, 77, 97, 116, 124, 143, 159}

// WizardLargeSizes are the areas, width by height in pixels, of
// WizardImageFile at the same seven scales, each drawn by WizardImage.
var WizardLargeSizes = []image.Point{
	{202, 386}, {269, 515}, {336, 643}, {403, 772}, {430, 824}, {498, 953}, {534, 1022},
}

// wizardMarkSize is the size of the icon drawn on a large picture w pixels
// wide: the one whose mark, 2*round(0.4*m) wide, is nearest 0.42 of w. The
// half-width is fixed first, in whole pixels, and m is the size that
// rounds to it (2.5 times it, rounded: 0.4*m is then within 0.2 of it).
func wizardMarkSize(w int) int {
	a := math.Round(0.21 * float64(w))
	return int(math.Round(2.5 * a))
}

// wizardMarkAt is where the icon's square stands on a w x h picture, in
// whole pixels, so that its pixels are Icon's as drawn: the mark centred
// across (the left of two columns when the widths' difference is odd, as
// Sheet does) and its middle, F, at 38 per cent of the height.
func wizardMarkAt(w, h int) image.Point {
	m := wizardMarkSize(w)
	a := int(math.Round(0.4 * float64(m)))
	// The mark spans m/2-a to m/2+a across the icon's square (iconFigure).
	x := (w-2*a)/2 - (m/2 - a)
	y := int(math.Round(0.38*float64(h) - float64(m)/2))
	return image.Point{x, y}
}

// WizardImage draws the large picture of the Finished page, w x h pixels:
// a transparent canvas with the mark about 0.42 of the width, centred
// across, its middle at 38 per cent of the height, and nothing else, so
// that the page stays flat like the others (WizardImageBackColor=none).
// The mark is the icon drawn for its own pixels at the size that gives it
// that width, never a scaled copy of another size, and placed on whole
// pixels, so its sides keep the crisp edges Icon gives them.
func WizardImage(w, h int) *image.NRGBA {
	m := wizardMarkSize(w)
	at := wizardMarkAt(w, h)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, image.Rect(at.X, at.Y, at.X+m, at.Y+m), Icon(m), image.Point{}, draw.Src)
	return img
}
