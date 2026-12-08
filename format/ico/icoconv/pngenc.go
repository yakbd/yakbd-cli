package icoconv

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"hash/crc32"
)

// encodePNG writes straight-alpha RGBA bytes as a PNG file of colour type 6 (RGBA, 8 bits) always: image/png would
// write an opaque image as RGB, and a frame of an icon is a 32-bit image (https://www.w3.org/TR/png-3/). Each row gets
// the filter with the smallest sum of absolute differences (the heuristic of the PNG specification, §12.8); zlib at
// its best compression.
func encodePNG(w, h int, px []byte) []byte {
	var out bytes.Buffer
	out.Write(pngMagic)
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8], ihdr[9] = 8, 6 // bit depth 8, colour type RGBA; compression, filter, interlace 0
	chunk(&out, "IHDR", ihdr)

	stride := 4 * w
	raw := make([]byte, 0, (stride+1)*h)
	prev := make([]byte, stride)
	cand := make([][]byte, 5)
	for f := range cand {
		cand[f] = make([]byte, stride)
	}
	for y := 0; y < h; y++ {
		cur := px[y*stride : (y+1)*stride]
		best, bestSum := 0, -1
		for f := 0; f < 5; f++ {
			sum := 0
			for i := 0; i < stride; i++ {
				var a, c byte
				if i >= 4 {
					a, c = cur[i-4], prev[i-4]
				}
				b := prev[i]
				var v byte
				switch f {
				case 0:
					v = cur[i]
				case 1:
					v = cur[i] - a
				case 2:
					v = cur[i] - b
				case 3:
					v = cur[i] - byte((int(a)+int(b))/2)
				case 4:
					v = cur[i] - paeth(a, b, c)
				}
				cand[f][i] = v
				sum += int(int8(v)) * sign(int8(v))
			}
			if bestSum < 0 || sum < bestSum {
				best, bestSum = f, sum
			}
		}
		raw = append(raw, byte(best))
		raw = append(raw, cand[best]...)
		copy(prev, cur)
	}
	var z bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	zw.Write(raw)
	zw.Close()
	chunk(&out, "IDAT", z.Bytes())
	chunk(&out, "IEND", nil)
	return out.Bytes()
}

func sign(v int8) int {
	if v < 0 {
		return -1
	}
	return 1
}

func paeth(a, b, c byte) byte {
	p := int(a) + int(b) - int(c)
	pa, pb, pc := abs(p-int(a)), abs(p-int(b)), abs(p-int(c))
	switch {
	case pa <= pb && pa <= pc:
		return a
	case pb <= pc:
		return b
	}
	return c
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func chunk(out *bytes.Buffer, typ string, data []byte) {
	binary.Write(out, binary.BigEndian, uint32(len(data)))
	crc := crc32.NewIEEE()
	crc.Write([]byte(typ))
	crc.Write(data)
	out.WriteString(typ)
	out.Write(data)
	binary.Write(out, binary.BigEndian, crc.Sum32())
}
