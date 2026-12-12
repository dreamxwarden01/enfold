// Command appicon draws the application's icon from internal/brand and
// writes it where the build reads it: build/windows/icon.ico, every entry
// drawn for its own size (brand.IconSizes), which the executable's
// resources, the installer and the .efd class's DefaultIcon all take; and
// build/appicon.png, the icon large. Given -wizard, it also writes the
// installer's fourteen wizard pictures into that folder (the installer on
// Inno Setup, ruled 2026-12-12). None of these files is kept in the
// repository: build/Taskfile.yml's generate:icons runs this before every
// build, so the icon is code, as the drawings in the window are.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/dreamxwarden01/enfold/internal/brand"
)

func main() {
	ico := flag.String("ico", "build/windows/icon.ico", "the Windows icon to write")
	png := flag.String("png", "build/appicon.png", "the large PNG to write")
	size := flag.Int("size", 1024, "the PNG's size in pixels")
	wizard := flag.String("wizard", "", "the folder to write the installer's wizard pictures into (none when empty)")
	flag.Parse()
	for _, out := range []struct {
		path string
		data []byte
	}{
		{*ico, brand.ICO()},
		{*png, brand.PNG(brand.Icon(*size))},
	} {
		if err := os.WriteFile(out.path, out.data, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if *wizard != "" {
		if err := writeWizard(*wizard); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

// writeWizard writes Inno Setup's wizard pictures into dir, creating it if
// it is absent: wizard-small-<n>.png, the icon at each of
// brand.WizardSmallSizes, for WizardSmallImageFile, and
// wizard-large-<w>x<h>.png, brand.WizardImage at each of
// brand.WizardLargeSizes, for WizardImageFile. The names carry the sizes so
// that the script's wildcards take all seven of each and Setup picks the
// nearest one itself.
func writeWizard(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, n := range brand.WizardSmallSizes {
		name := filepath.Join(dir, fmt.Sprintf("wizard-small-%d.png", n))
		if err := os.WriteFile(name, brand.PNG(brand.Icon(n)), 0o644); err != nil {
			return err
		}
	}
	for _, s := range brand.WizardLargeSizes {
		name := filepath.Join(dir, fmt.Sprintf("wizard-large-%dx%d.png", s.X, s.Y))
		if err := os.WriteFile(name, brand.PNG(brand.WizardImage(s.X, s.Y)), 0o644); err != nil {
			return err
		}
	}
	return nil
}
