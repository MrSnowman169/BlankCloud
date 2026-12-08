package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"path/filepath"
	"strings"
)

// The picture of a local file: the one embedded in its tags (FLAC, MP3, M4A),
// or cover.jpg / folder.jpg / front.jpg lying next to it.

// localCover reads the cover of an audio file; nil when it has none
func localCover(path string) *Cover {
	for _, data := range [][]byte{embeddedArt(path), folderArt(path)} {
		if len(data) == 0 {
			continue
		}
		if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
			return coverFromImage(img)
		}
	}
	return nil
}

func folderArt(path string) []byte {
	dir := filepath.Dir(path)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	best, rank := "", 99
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		ext := filepath.Ext(n)
		if e.IsDir() || (ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".webp") {
			continue
		}
		base := strings.TrimSuffix(n, ext)
		for i, w := range []string{"cover", "folder", "front", "albumart", "album"} {
			if strings.HasPrefix(base, w) && i < rank {
				best, rank = e.Name(), i
			}
		}
	}
	if best == "" {
		return nil
	}
	if st, err := os.Stat(filepath.Join(dir, best)); err != nil || st.Size() > 16<<20 {
		return nil
	}
	data, _ := os.ReadFile(filepath.Join(dir, best))
	return data
}

func embeddedArt(path string) []byte {
	st, err := os.Stat(path)
	if err != nil || st.Size() > 1<<30 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	head := make([]byte, 12)
	if _, err := f.ReadAt(head, 0); err != nil {
		return nil
	}
	switch {
	case string(head[:4]) == "fLaC":
		return flacArt(f)
	case string(head[:3]) == "ID3":
		if art := id3Art(f, head); art != nil {
			return art
		}
		// a FLAC file with an ID3 tag glued in front of it
		size := int64(head[6]&0x7f)<<21 | int64(head[7]&0x7f)<<14 | int64(head[8]&0x7f)<<7 | int64(head[9]&0x7f)
		sig := make([]byte, 4)
		if _, err := f.ReadAt(sig, 10+size); err == nil && string(sig) == "fLaC" {
			return flacArt(io2{f, 10 + size})
		}
	case string(head[4:8]) == "ftyp":
		return mp4Art(f, st.Size())
	}
	return nil
}

// readerAt with an offset: a FLAC stream that does not start the file
type io2 struct {
	f   *os.File
	off int64
}

func (r io2) ReadAt(p []byte, off int64) (int, error) { return r.f.ReadAt(p, off+r.off) }

type readerAt interface {
	ReadAt(p []byte, off int64) (int, error)
}

// flacArt: the first PICTURE block (type 6) of the metadata
func flacArt(f readerAt) []byte {
	off := int64(4)
	hdr := make([]byte, 4)
	for i := 0; i < 64; i++ {
		if _, err := f.ReadAt(hdr, off); err != nil {
			return nil
		}
		size := int64(hdr[1])<<16 | int64(hdr[2])<<8 | int64(hdr[3])
		if hdr[0]&0x7f == 6 && size > 32 && size < 32<<20 {
			b := make([]byte, size)
			if _, err := f.ReadAt(b, off+4); err != nil {
				return nil
			}
			p := 4                   // picture type
			for k := 0; k < 2; k++ { // mime, description
				if p+4 > len(b) {
					return nil
				}
				p += 4 + int(binary.BigEndian.Uint32(b[p:]))
			}
			p += 16 // width, height, depth, colors
			if p+4 > len(b) {
				return nil
			}
			n := int(binary.BigEndian.Uint32(b[p:]))
			if p+4+n > len(b) {
				return nil
			}
			return b[p+4 : p+4+n]
		}
		if hdr[0]&0x80 != 0 {
			return nil
		}
		off += 4 + size
	}
	return nil
}

// id3Art: the APIC frame (PIC in ID3v2.2) of the tag at the start of the file
func id3Art(f *os.File, head []byte) []byte {
	ver := head[3]
	size := int(head[6]&0x7f)<<21 | int(head[7]&0x7f)<<14 | int(head[8]&0x7f)<<7 | int(head[9]&0x7f)
	if size <= 0 || size > 64<<20 {
		return nil
	}
	tag := make([]byte, size)
	if _, err := f.ReadAt(tag, 10); err != nil {
		return nil
	}
	p := 0
	if head[5]&0x40 != 0 && len(tag) >= 4 { // extended header
		if ver == 4 {
			p = int(tag[0]&0x7f)<<21 | int(tag[1]&0x7f)<<14 | int(tag[2]&0x7f)<<7 | int(tag[3]&0x7f)
		} else {
			p = 4 + int(binary.BigEndian.Uint32(tag))
		}
	}
	idLen, hdrLen := 4, 10
	if ver == 2 {
		idLen, hdrLen = 3, 6
	}
	for p+hdrLen <= len(tag) && tag[p] != 0 {
		id := string(tag[p : p+idLen])
		n := 0
		switch ver {
		case 2:
			n = int(tag[p+3])<<16 | int(tag[p+4])<<8 | int(tag[p+5])
		case 4:
			n = int(tag[p+4]&0x7f)<<21 | int(tag[p+5]&0x7f)<<14 | int(tag[p+6]&0x7f)<<7 | int(tag[p+7]&0x7f)
		default:
			n = int(binary.BigEndian.Uint32(tag[p+4:]))
		}
		body := p + hdrLen
		if n <= 0 || body+n > len(tag) {
			return nil
		}
		if id == "APIC" || id == "PIC" {
			b := tag[body : body+n]
			enc := b[0]
			q := 1
			if ver == 2 {
				q += 3 // "JPG" / "PNG"
			} else {
				z := bytes.IndexByte(b[q:], 0)
				if z < 0 {
					return nil
				}
				q += z + 1
			}
			q++ // picture type
			if q >= len(b) {
				return nil
			}
			if enc == 1 || enc == 2 { // UTF-16 description ends with two zero bytes on an even offset
				for ; q+1 < len(b); q += 2 {
					if b[q] == 0 && b[q+1] == 0 {
						q += 2
						break
					}
				}
			} else {
				z := bytes.IndexByte(b[q:], 0)
				if z < 0 {
					return nil
				}
				q += z + 1
			}
			if q >= len(b) {
				return nil
			}
			return b[q:]
		}
		p = body + n
	}
	return nil
}

// mp4Art: the "covr" item of an M4A file (its "data" atom holds the picture)
func mp4Art(f *os.File, size int64) []byte {
	if size > 256<<20 {
		return nil
	}
	b, err := os.ReadFile(f.Name())
	if err != nil {
		return nil
	}
	i := bytes.Index(b, []byte("covr"))
	if i < 0 || i+24 > len(b) || string(b[i+8:i+12]) != "data" {
		return nil
	}
	n := int(binary.BigEndian.Uint32(b[i+4:])) // size of the data atom
	if n < 16 || i+4+n > len(b) {
		return nil
	}
	return b[i+20 : i+4+n]
}
