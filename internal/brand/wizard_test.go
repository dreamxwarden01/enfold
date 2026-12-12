package brand

import (
	"bytes"
	"image"
	"math"
	"testing"
)

// TestWizardSizes holds the fourteen sizes to Inno Setup's areas at 100 to
// 250 per cent, as the specification lists them (installer-inno.md, 3.2):
// a changed list would leave Setup scaling the nearest file instead.
func TestWizardSizes(t *testing.T) {
	small := []int{58, 77, 97, 116, 124, 143, 159}
	large := []image.Point{{202, 386}, {269, 515}, {336, 643}, {403, 772}, {430, 824}, {498, 953}, {534, 1022}}
	if len(WizardSmallSizes) != len(small) {
		t.Fatalf("%d small sizes, want %d", len(WizardSmallSizes), len(small))
	}
	for i, n := range small {
		if WizardSmallSizes[i] != n {
			t.Errorf("small size %d is %d, want %d", i, WizardSmallSizes[i], n)
		}
	}
	if len(WizardLargeSizes) != len(large) {
		t.Fatalf("%d large sizes, want %d", len(WizardLargeSizes), len(large))
	}
	for i, p := range large {
		if WizardLargeSizes[i] != p {
			t.Errorf("large size %d is %v, want %v", i, WizardLargeSizes[i], p)
		}
	}
}

// TestWizardSmallIsIcon holds the small pictures to the icon as it is: each
// is Icon(n), whose bounds are the square area and whose ground is clear.
func TestWizardSmallIsIcon(t *testing.T) {
	for _, n := range WizardSmallSizes {
		img := Icon(n)
		if b := img.Bounds(); b != image.Rect(0, 0, n, n) {
			t.Errorf("%d px: bounds %v", n, b)
		}
		for _, c := range []image.Point{{0, 0}, {n - 1, 0}, {0, n - 1}, {n - 1, n - 1}} {
			if a := img.NRGBAAt(c.X, c.Y).A; a != 0 {
				t.Errorf("%d px: the corner %v has alpha %d, want a transparent ground", n, c, a)
			}
		}
	}
}

// inkBox is the bounding box of an image's pixels that hold any ink.
func inkBox(img *image.NRGBA) image.Rectangle {
	var box image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.NRGBAAt(x, y).A != 0 {
				box = box.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return box
}

// TestWizardLarge reads each large picture back: its bounds, a border wholly
// transparent so that the Finished page shows through on all four sides,
// and the mark about 0.42 of the width, centred, its middle at 38 per cent
// of the height, each within the pixel or two that whole-pixel placement
// costs. The mark is the icon's own drawing at a size of its own, so its
// pixels are compared with that Icon's, not a scaled copy.
func TestWizardLarge(t *testing.T) {
	for _, s := range WizardLargeSizes {
		w, h := s.X, s.Y
		img := WizardImage(w, h)
		if b := img.Bounds(); b != image.Rect(0, 0, w, h) {
			t.Errorf("%dx%d: bounds %v", w, h, b)
			continue
		}
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, 0).A != 0 || img.NRGBAAt(x, h-1).A != 0 {
				t.Errorf("%dx%d: ink on the top or bottom border at x %d", w, h, x)
				break
			}
		}
		for y := 0; y < h; y++ {
			if img.NRGBAAt(0, y).A != 0 || img.NRGBAAt(w-1, y).A != 0 {
				t.Errorf("%dx%d: ink on the left or right border at y %d", w, h, y)
				break
			}
		}
		box := inkBox(img)
		if box.Empty() {
			t.Errorf("%dx%d: no mark", w, h)
			continue
		}
		width := float64(box.Dx())
		midX := float64(box.Min.X+box.Max.X) / 2
		midY := float64(box.Min.Y+box.Max.Y) / 2
		t.Logf("%dx%d: mark %v, %.3f of the width, middle at %.1f, %.1f (%.3f of the height)",
			w, h, box, width/float64(w), midX, midY, midY/float64(h))
		if math.Abs(width-0.42*float64(w)) > 2 {
			t.Errorf("%dx%d: the mark is %v px wide, want %.1f within 2", w, h, width, 0.42*float64(w))
		}
		if math.Abs(midX-float64(w)/2) > 1 {
			t.Errorf("%dx%d: the mark's middle at x %.1f, want %.1f within 1", w, h, midX, float64(w)/2)
		}
		if math.Abs(midY-0.38*float64(h)) > 2 {
			t.Errorf("%dx%d: the mark's middle at y %.1f, want %.1f within 2", w, h, midY, 0.38*float64(h))
		}
		// The mark is Icon(m) placed on whole pixels: its square, cut out
		// of the canvas, has exactly that icon's pixels.
		m := wizardMarkSize(w)
		at := wizardMarkAt(w, h)
		icon := Icon(m)
		cut := img.SubImage(image.Rect(at.X, at.Y, at.X+m, at.Y+m)).(*image.NRGBA)
		for y := 0; y < m; y++ {
			if !bytes.Equal(cut.Pix[y*cut.Stride:y*cut.Stride+4*m], icon.Pix[y*icon.Stride:y*icon.Stride+4*m]) {
				t.Errorf("%dx%d: row %d of the mark is not Icon(%d)'s", w, h, y, m)
				break
			}
		}
	}
}

// TestWizardDeterministic holds the encoding to the same bytes on two runs,
// so that a build which redraws the pictures leaves the installer's inputs
// unchanged.
func TestWizardDeterministic(t *testing.T) {
	for _, n := range WizardSmallSizes {
		if !bytes.Equal(PNG(Icon(n)), PNG(Icon(n))) {
			t.Errorf("%d px: two encodings differ", n)
		}
	}
	for _, s := range WizardLargeSizes {
		if !bytes.Equal(PNG(WizardImage(s.X, s.Y)), PNG(WizardImage(s.X, s.Y))) {
			t.Errorf("%dx%d: two encodings differ", s.X, s.Y)
		}
	}
}
