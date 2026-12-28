package r07sim

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// Samples adds a synthetic picture and a text note to the simulated
// phone so previews can be shown (R0.10). Generated, not real photos.
func Samples(scopes map[string]string) error {
	if d, ok := scopes["DCIM"]; ok {
		p := filepath.Join(d, "Camera", "Sunset_synthetic.png")
		if _, err := os.Stat(p); err != nil {
			img := image.NewRGBA(image.Rect(0, 0, 480, 300))
			for y := 0; y < 300; y++ {
				for x := 0; x < 480; x++ {
					c := color.RGBA{R: uint8(250 - y/3), G: uint8(140 + y/4 - x/12), B: uint8(60 + y/2), A: 255}
					if dx, dy := x-300, y-190; dx*dx+dy*dy < 55*55 {
						c = color.RGBA{255, 214, 120, 255}
					}
					if y > 220 {
						c = color.RGBA{uint8(40 + x/20), uint8(70 + y/10), 110, 255}
					}
					img.Set(x, y, c)
				}
			}
			f, err := os.Create(p)
			if err != nil {
				return err
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
	if d, ok := scopes["Documents"]; ok {
		p := filepath.Join(d, "shopping-list.txt")
		if _, err := os.Stat(p); err != nil {
			if err := os.WriteFile(p, []byte("Synthetic note for the R0.10 simulation\n\n- bread\n- tomatoes\n- batteries (AA)\n"), 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}
