// winres embeds assets/icon.png as the Windows .exe icon.
//
//	go run ./tools/winres
//
// It writes rsrc_windows_amd64.syso and rsrc_windows_arm64.syso next to main.go;
// `go build` links them automatically on Windows. No external tools needed:
// the .syso is a tiny COFF object with one .rsrc section (RT_ICON + RT_GROUP_ICON).
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"

	xdraw "golang.org/x/image/draw"
)

var sizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

func main() {
	f, err := os.Open("assets/icon.png")
	if err != nil {
		fail(err)
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		fail(err)
	}
	var images [][]byte
	for _, s := range sizes {
		images = append(images, iconImage(src, s))
	}
	for _, t := range []struct {
		name    string
		machine uint16
		reloc   uint16 // ADDR32NB
	}{{"rsrc_windows_amd64.syso", 0x8664, 0x0003}, {"rsrc_windows_arm64.syso", 0xAA64, 0x0002}} {
		if err := os.WriteFile(t.name, coff(t.machine, t.reloc, images), 0o644); err != nil {
			fail(err)
		}
		fmt.Println("wrote", t.name)
	}
}

func fail(err error) { fmt.Fprintln(os.Stderr, "winres:", err); os.Exit(1) }

func scale(src image.Image, s int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, s, s))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	return dst
}

// iconImage: PNG for large sizes, classic 32-bit DIB (+ empty AND mask) for small ones,
// which every part of Windows (Explorer, taskbar, Alt+Tab, old dialogs) understands
func iconImage(src image.Image, s int) []byte {
	img := scale(src, s)
	var b bytes.Buffer
	if s >= 128 {
		png.Encode(&b, img)
		return b.Bytes()
	}
	maskRow := ((s + 31) / 32) * 4
	le := binary.LittleEndian
	hdr := make([]byte, 40)
	le.PutUint32(hdr[0:], 40)
	le.PutUint32(hdr[4:], uint32(s))
	le.PutUint32(hdr[8:], uint32(2*s)) // XOR + AND masks
	le.PutUint16(hdr[12:], 1)
	le.PutUint16(hdr[14:], 32)
	le.PutUint32(hdr[20:], uint32(s*s*4+maskRow*s))
	b.Write(hdr)
	for y := s - 1; y >= 0; y-- { // bottom-up BGRA
		for x := 0; x < s; x++ {
			c := img.NRGBAAt(x, y)
			b.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	b.Write(make([]byte, maskRow*s)) // alpha channel decides transparency
	return b.Bytes()
}

// coff builds the object file: resource tree + data, relocations for the data RVAs, one section symbol
func coff(machine, relocType uint16, images [][]byte) []byte {
	le := binary.LittleEndian
	n := len(images)
	var rsrc bytes.Buffer
	put16 := func(v uint16) { binary.Write(&rsrc, le, v) }
	put32 := func(v uint32) { binary.Write(&rsrc, le, v) }
	dir := func(entries int) { put32(0); put32(0); put16(0); put16(0); put16(0); put16(uint16(entries)) }

	// layout (offsets inside the section)
	const dirSize, entSize, dataEntSize = 16, 8, 16
	root := 0
	iconTypeDir := root + dirSize + 2*entSize
	groupTypeDir := iconTypeDir + dirSize + n*entSize
	iconLangDirs := groupTypeDir + dirSize + entSize
	groupLangDir := iconLangDirs + n*(dirSize+entSize)
	dataEntries := groupLangDir + dirSize + entSize
	dataStart := dataEntries + (n+1)*dataEntSize

	// group icon directory (GRPICONDIR)
	var grp bytes.Buffer
	binary.Write(&grp, le, [3]uint16{0, 1, uint16(n)})
	for i, im := range images {
		s := sizes[i]
		w := byte(s)
		if s >= 256 {
			w = 0
		}
		grp.Write([]byte{w, w, 0, 0})
		binary.Write(&grp, le, uint16(1))
		binary.Write(&grp, le, uint16(32))
		binary.Write(&grp, le, uint32(len(im)))
		binary.Write(&grp, le, uint16(i+1))
	}
	blobs := append(append([][]byte{}, images...), grp.Bytes())
	blobOff := make([]int, len(blobs))
	off := dataStart
	for i, b := range blobs {
		off = (off + 7) &^ 7
		blobOff[i] = off
		off += len(b)
	}

	// root: RT_ICON (3), RT_GROUP_ICON (14)
	dir(2)
	put32(3)
	put32(0x80000000 | uint32(iconTypeDir))
	put32(14)
	put32(0x80000000 | uint32(groupTypeDir))
	// RT_ICON: ids 1..n
	dir(n)
	for i := 0; i < n; i++ {
		put32(uint32(i + 1))
		put32(0x80000000 | uint32(iconLangDirs+i*(dirSize+entSize)))
	}
	// RT_GROUP_ICON: id 1
	dir(1)
	put32(1)
	put32(0x80000000 | uint32(groupLangDir))
	// language level (0x0409) → data entries
	for i := 0; i < n; i++ {
		dir(1)
		put32(0x0409)
		put32(uint32(dataEntries + i*dataEntSize))
	}
	dir(1)
	put32(0x0409)
	put32(uint32(dataEntries + n*dataEntSize))
	var relocs []uint32
	for i, b := range blobs {
		relocs = append(relocs, uint32(rsrc.Len())) // OffsetToData gets the section RVA added by the linker
		put32(uint32(blobOff[i]))
		put32(uint32(len(b)))
		put32(0)
		put32(0)
	}
	for i, b := range blobs {
		for rsrc.Len() < blobOff[i] {
			rsrc.WriteByte(0)
		}
		rsrc.Write(b)
	}
	for rsrc.Len()%4 != 0 {
		rsrc.WriteByte(0)
	}
	data := rsrc.Bytes()

	var out bytes.Buffer
	const fileHdr, secHdr = 20, 40
	rawPtr := fileHdr + secHdr
	relocPtr := rawPtr + len(data)
	symPtr := relocPtr + len(relocs)*10
	w16 := func(v uint16) { binary.Write(&out, le, v) }
	w32 := func(v uint32) { binary.Write(&out, le, v) }
	// file header
	w16(machine)
	w16(1)
	w32(0)
	w32(uint32(symPtr))
	w32(1)
	w16(0)
	w16(0)
	// section header
	out.Write([]byte(".rsrc\x00\x00\x00"))
	w32(0)
	w32(0)
	w32(uint32(len(data)))
	w32(uint32(rawPtr))
	w32(uint32(relocPtr))
	w32(0)
	w16(uint16(len(relocs)))
	w16(0)
	w32(0x40000040) // initialized data, readable
	out.Write(data)
	for _, r := range relocs {
		w32(r)
		w32(0) // symbol 0 = .rsrc
		w16(relocType)
	}
	// symbol table: the section symbol, then an empty string table
	out.Write([]byte(".rsrc\x00\x00\x00"))
	w32(0)
	w16(1)
	w16(0)
	out.WriteByte(3) // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)
	w32(4)
	return out.Bytes()
}
