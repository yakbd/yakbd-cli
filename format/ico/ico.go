// Package ico reads and writes the .ico container and the icon group resource made from it, without decoding any
// image: ICONDIR (reserved 0, type 1, count), one ICONDIRENTRY per image (width, height, colour count, reserved,
// planes, bits per pixel, size, offset; a width or height of 0 means 256) and the images, each a PNG file or a DIB
// (BITMAPINFOHEADER with twice the height, the XOR pixels, the AND mask), as Microsoft Learn's archived "Icons"
// article describes them (https://learn.microsoft.com/en-us/previous-versions/ms997538(v=msdn.10)). In a PE file an
// icon is one RT_ICON resource per image and one RT_GROUP_ICON resource that lists them: GRPICONDIR and
// GRPICONDIRENTRY, the ICONDIRENTRY with a 2-byte resource id in place of the 4-byte offset
// (https://learn.microsoft.com/en-us/windows/win32/menurc/newheader and resdir).
//
// It is standard library only and imports no image package: target/windows uses it, and the layout installer stub
// compiles target/windows. Decoding and drawing images is package icoconv.
package ico

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// MaxFrames bounds the number of images a file may list.
const MaxFrames = 64

// Frame is one image of an icon: its directory entry and its bytes (a PNG file or a DIB).
type Frame struct {
	Width, Height int // 1 to 256
	Colors        uint8
	Reserved      uint8
	Planes        uint16
	BitCount      uint16
	Data          []byte
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// IsPNG reports whether the frame's bytes are a PNG file.
func (f Frame) IsPNG() bool { return bytes.HasPrefix(f.Data, pngMagic) }

// Parse reads the frames of an .ico file. It checks the container only: the header, the entries, and that every
// image lies inside the file.
func Parse(b []byte) ([]Frame, error) {
	le := binary.LittleEndian
	if len(b) < 6 || le.Uint16(b) != 0 || le.Uint16(b[2:]) != 1 {
		return nil, fmt.Errorf("not an .ico file (no icon directory)")
	}
	n := int(le.Uint16(b[4:]))
	if n == 0 {
		return nil, fmt.Errorf("the .ico file has no images")
	}
	if n > MaxFrames {
		return nil, fmt.Errorf("the .ico file lists %d images; at most %d are read", n, MaxFrames)
	}
	if len(b) < 6+16*n {
		return nil, fmt.Errorf("the .ico file lists %d images in %d bytes", n, len(b))
	}
	out := make([]Frame, 0, n)
	for i := 0; i < n; i++ {
		e := b[6+16*i:]
		ln, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		if ln == 0 || uint64(off)+uint64(ln) > uint64(len(b)) || off < uint32(6+16*n) {
			return nil, fmt.Errorf("image %d of the .ico file lies outside the file", i+1)
		}
		out = append(out, Frame{Width: dim(e[0]), Height: dim(e[1]), Colors: e[2], Reserved: e[3],
			Planes: le.Uint16(e[4:]), BitCount: le.Uint16(e[6:]), Data: b[off : off+ln]})
	}
	return out, nil
}

func dim(b byte) int {
	if b == 0 {
		return 256
	}
	return int(b)
}

func dimByte(n int) byte {
	if n >= 256 {
		return 0
	}
	return byte(n)
}

func (f Frame) entry12() []byte {
	e := make([]byte, 12)
	e[0], e[1], e[2], e[3] = dimByte(f.Width), dimByte(f.Height), f.Colors, f.Reserved
	binary.LittleEndian.PutUint16(e[4:], f.Planes)
	binary.LittleEndian.PutUint16(e[6:], f.BitCount)
	binary.LittleEndian.PutUint32(e[8:], uint32(len(f.Data)))
	return e
}

// Encode writes an .ico file: the directory, then the images in order.
func Encode(frames []Frame) []byte {
	le := binary.LittleEndian
	b := make([]byte, 6, 6+16*len(frames))
	le.PutUint16(b[2:], 1)
	le.PutUint16(b[4:], uint16(len(frames)))
	off := uint32(6 + 16*len(frames))
	for _, f := range frames {
		b = append(b, f.entry12()...)
		b = le.AppendUint32(b, off)
		off += uint32(len(f.Data))
	}
	for _, f := range frames {
		b = append(b, f.Data...)
	}
	return b
}

// Group writes the RT_GROUP_ICON resource for frames whose RT_ICON resources have the ids firstID, firstID+1, ...
func Group(frames []Frame, firstID uint16) []byte {
	le := binary.LittleEndian
	b := make([]byte, 6, 6+14*len(frames))
	le.PutUint16(b[2:], 1)
	le.PutUint16(b[4:], uint16(len(frames)))
	for i, f := range frames {
		b = append(b, f.entry12()...)
		b = le.AppendUint16(b, firstID+uint16(i))
	}
	return b
}

// GroupEntry is one entry of an RT_GROUP_ICON resource: the frame without its data, and the RT_ICON id.
type GroupEntry struct {
	Frame
	ID uint16
}

// ParseGroup reads an RT_GROUP_ICON resource.
func ParseGroup(b []byte) ([]GroupEntry, error) {
	le := binary.LittleEndian
	if len(b) < 6 || le.Uint16(b) != 0 || le.Uint16(b[2:]) != 1 {
		return nil, fmt.Errorf("not an icon group")
	}
	n := int(le.Uint16(b[4:]))
	if n == 0 || n > MaxFrames || len(b) < 6+14*n {
		return nil, fmt.Errorf("icon group of %d entries in %d bytes", n, len(b))
	}
	var out []GroupEntry
	for i := 0; i < n; i++ {
		e := b[6+14*i:]
		out = append(out, GroupEntry{Frame: Frame{Width: dim(e[0]), Height: dim(e[1]), Colors: e[2], Reserved: e[3],
			Planes: le.Uint16(e[4:]), BitCount: le.Uint16(e[6:])}, ID: le.Uint16(e[12:])})
	}
	return out, nil
}
