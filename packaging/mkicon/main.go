// Command mkicon writes the application icon at the sizes Windows uses, as PNG
// files and as one icon.ico for the installer, so no image files need to be kept
// in the repository.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Y4GoD957/live-delay-controller/internal/desktop"
)

// sizes cover the display scales from 100% to 200%.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

func main() {
	dir := flag.String("dir", ".", "output directory")
	only := flag.String("sizes", "", "comma separated sizes, to write only those PNG files")
	flag.Parse()
	if *only != "" {
		sizes = nil
		for _, v := range strings.Split(*only, ",") {
			n, err := strconv.Atoi(v)
			if err != nil {
				log.Fatal(err)
			}
			sizes = append(sizes, n)
		}
	}

	accent := color.RGBA{R: 84, G: 87, B: 230, A: 255}
	var images [][]byte
	for _, size := range sizes {
		data, err := desktop.Icon(size, accent)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(*dir, fmt.Sprintf("icon%d.png", size)), data, 0o644); err != nil {
			log.Fatal(err)
		}
		images = append(images, data)
	}
	if *only != "" {
		return // larger sizes do not fit the icon format
	}
	if err := os.WriteFile(filepath.Join(*dir, "icon.ico"), ico(images), 0o644); err != nil {
		log.Fatal(err)
	}
}

// ico packs PNG images in the Windows icon format.
func ico(images [][]byte) []byte {
	var out bytes.Buffer
	write := func(values ...any) {
		for _, v := range values {
			// writing to a buffer cannot fail
			_ = binary.Write(&out, binary.LittleEndian, v)
		}
	}
	write(uint16(0), uint16(1), uint16(len(images)))
	offset := 6 + 16*len(images)
	for i, data := range images {
		side := uint8(sizes[i]) // 256 is stored as 0
		write(side, side, uint8(0), uint8(0), uint16(1), uint16(32), uint32(len(data)), uint32(offset))
		offset += len(data)
	}
	for _, data := range images {
		out.Write(data)
	}
	return out.Bytes()
}
