package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/dreamxwarden01/enfold/internal/brand"
)

// decode reads one written picture back as the NRGBA image it was drawn as.
func decode(t *testing.T, name string) *image.NRGBA {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	got, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("%s: %T, want an NRGBA image (colour type 6)", name, img)
	}
	return got
}

// TestWriteWizard runs -wizard's work into a folder that does not exist
// yet: it is created, it holds the fourteen pictures and nothing else, and
// each has the pixels internal/brand draws for its name.
func TestWriteWizard(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inno")
	if err := writeWizard(dir); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := len(brand.WizardSmallSizes) + len(brand.WizardLargeSizes); len(entries) != want {
		t.Errorf("%d files, want %d", len(entries), want)
	}
	for _, n := range brand.WizardSmallSizes {
		got := decode(t, filepath.Join(dir, fmt.Sprintf("wizard-small-%d.png", n)))
		if !bytes.Equal(got.Pix, brand.Icon(n).Pix) || got.Bounds() != image.Rect(0, 0, n, n) {
			t.Errorf("wizard-small-%d.png is not Icon(%d)", n, n)
		}
	}
	for _, s := range brand.WizardLargeSizes {
		got := decode(t, filepath.Join(dir, fmt.Sprintf("wizard-large-%dx%d.png", s.X, s.Y)))
		if !bytes.Equal(got.Pix, brand.WizardImage(s.X, s.Y).Pix) || got.Bounds() != image.Rect(0, 0, s.X, s.Y) {
			t.Errorf("wizard-large-%dx%d.png is not WizardImage(%d, %d)", s.X, s.Y, s.X, s.Y)
		}
	}
}
