// Command icon draws the booter's icons into winres: go run ./scripts/icon
package main

import (
	"image/png"
	"log"
	"math"
	"os"

	"github.com/egoist/mygo/ui"
)

var glyph = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">
<path d="M3 9.5a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v6a2 2 0 0 1-2 2h-3.2a2 2 0 0 1-1.7-1l-.4-.7a2 2 0 0 0-3.4 0l-.4.7a2 2 0 0 1-1.7 1H5a2 2 0 0 1-2-2v-6z"/>
<path d="M10.4 9.2v4.2l3.6-2.1-3.6-2.1z" fill="currentColor"/>
</svg>`))

func draw(path string, size int) {
	s := float32(size)
	view := func(c *ui.Context) {
		ui.Box(c).Fill().Center().Children(func() {
			ui.Box(c).Size(s*0.9, s*0.9).Radius(s * 0.2).Background(ui.Hex("#1B2A41")).Center().Children(func() {
				ui.Icon(c, glyph).Size(s*0.66, s*0.66).TextColor(ui.Hex("#8AB4F8"))
			})
		})
	}
	tt := ui.NewTesterWith(view, size, size, ui.TesterOptions{Dark: true})
	tt.Frame()
	img := tt.Image()
	// The tester paints its window's background around the square: what
	// is outside the square's rounded corners is made clear.
	inset, radius := float64(s*0.05), float64(s*0.2)
	lo, hi := inset+radius, float64(size)-inset-radius
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5
			dx := math.Max(math.Max(lo-px, px-hi), 0)
			dy := math.Max(math.Max(lo-py, py-hi), 0)
			// How far the pixel is inside the edge, over one pixel of it.
			cover := math.Min(math.Max(radius-math.Hypot(dx, dy)+0.5, 0), 1)
			at := img.PixOffset(x, y)
			for k := 0; k < 4; k++ {
				img.Pix[at+k] = uint8(float64(img.Pix[at+k]) * cover)
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
}

func main() {
	draw("winres/appicon.png", 1024)
	draw("winres/icon.png", 256)
}
