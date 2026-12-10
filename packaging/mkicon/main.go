// Command mkicon writes the application icon at the sizes Windows uses, so no
// image files need to be kept in the repository.
package main

import (
	"flag"
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"

	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
)

func main() {
	dir := flag.String("dir", ".", "output directory")
	flag.Parse()

	accent := color.RGBA{R: 75, G: 109, B: 217, A: 255}
	for _, size := range []int{16, 32, 48, 256} {
		data, err := desktop.Icon(size, accent)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*dir, fmt.Sprintf("icon%d.png", size)), data, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
