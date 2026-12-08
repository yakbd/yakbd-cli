package icoconv

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/yakbd/yakbd-cli/format/ico"
)

func testPNG(t *testing.T, w, h int, f func(x, y int) color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, f(x, y))
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func codes(r *Result) []string {
	var out []string
	for _, d := range r.Diags {
		out = append(out, d.Code)
	}
	return out
}

// TestFromPNG: every size of Sizes as a 32-bit RGBA PNG frame (also for an opaque image), the frames decode, and a
// flat colour stays that colour; the .ico passes Check without findings.
func TestFromPNG(t *testing.T) {
	red := color.NRGBA{200, 30, 40, 255}
	in := testPNG(t, 128, 128, func(x, y int) color.NRGBA { return red })
	r := FromPNG(in)
	if r.HasErrors() || len(r.Diags) != 0 {
		t.Fatalf("diags %v", r.Diags)
	}
	frames, err := ico.Parse(r.ICO)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != len(Sizes) {
		t.Fatalf("%d frames", len(frames))
	}
	for i, f := range frames {
		if f.Width != Sizes[i] || f.Height != Sizes[i] || f.BitCount != 32 || f.Planes != 1 || !f.IsPNG() {
			t.Errorf("frame %d: %+v", i, f)
		}
		if f.Data[25] != 6 { // IHDR colour type
			t.Errorf("frame %d: colour type %d, want 6", i, f.Data[25])
		}
		img, err := DecodeFrame(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range [][2]int{{0, 0}, {f.Width / 2, f.Height / 2}, {f.Width - 1, f.Height - 1}} {
			if c := img.NRGBAAt(p[0], p[1]); c != red {
				t.Errorf("frame %d pixel %v = %v", f.Width, p, c)
			}
		}
	}
	if c := Check(r.ICO); len(c.Diags) != 0 || len(c.Frames) != len(Sizes) {
		t.Errorf("check: %v", c.Diags)
	}
	if again := FromPNG(in); !bytes.Equal(again.ICO, r.ICO) {
		t.Error("the conversion is not deterministic")
	}
}

// TestFromPNGWarnings: a small, non-square image is centred on a transparent square, with both warnings.
func TestFromPNGWarnings(t *testing.T) {
	in := testPNG(t, 40, 20, func(x, y int) color.NRGBA { return color.NRGBA{0, 0, 0, 255} })
	r := FromPNG(in)
	if r.HasErrors() || len(r.Diags) != 2 || r.Diags[0].Code != CodeShape || r.Diags[1].Code != CodeSmall {
		t.Fatalf("diags %v", r.Diags)
	}
	frames, _ := ico.Parse(r.ICO)
	img, _ := DecodeFrame(frames[len(frames)-1]) // 80
	if a := img.NRGBAAt(40, 2).A; a != 0 {
		t.Errorf("top band alpha %d, want 0", a)
	}
	if c := img.NRGBAAt(40, 40); c.A != 255 || c.R > 2 {
		t.Errorf("centre %v, want opaque black", c)
	}
}

// dib32 is a 32-bit DIB frame of n x n with one colour and alpha.
func dib32(n int, c color.NRGBA) []byte {
	b := make([]byte, 40)
	le := binary.LittleEndian
	le.PutUint32(b, 40)
	le.PutUint32(b[4:], uint32(n))
	le.PutUint32(b[8:], uint32(2*n))
	le.PutUint16(b[12:], 1)
	le.PutUint16(b[14:], 32)
	for i := 0; i < n*n; i++ {
		b = append(b, c.B, c.G, c.R, c.A)
	}
	return append(b, make([]byte, (n+31)/32*4*n)...)
}

// dib1 is a 1-bit DIB frame: left half palette 1 (white), right half masked out.
func dib1(n int) []byte {
	le := binary.LittleEndian
	b := make([]byte, 40)
	le.PutUint32(b, 40)
	le.PutUint32(b[4:], uint32(n))
	le.PutUint32(b[8:], uint32(2*n))
	le.PutUint16(b[12:], 1)
	le.PutUint16(b[14:], 1)
	b = append(b, 0, 0, 0, 0, 255, 255, 255, 0)
	stride := (n + 31) / 32 * 4
	for y := 0; y < n; y++ {
		row := make([]byte, stride)
		for x := 0; x < n; x++ {
			row[x/8] |= 1 << (7 - x%8)
		}
		b = append(b, row...)
	}
	for y := 0; y < n; y++ {
		row := make([]byte, stride)
		for x := n / 2; x < n; x++ {
			row[x/8] |= 1 << (7 - x%8)
		}
		b = append(b, row...)
	}
	return b
}

// TestCheckICO: bitmap frames decode (32-bit alpha, 1-bit with mask); a non-square frame and missing sizes are
// warnings; the file is kept byte for byte; broken files are errors.
func TestCheckICO(t *testing.T) {
	file := ico.Encode([]ico.Frame{
		{Width: 16, Height: 16, Planes: 1, BitCount: 32, Data: dib32(16, color.NRGBA{1, 2, 3, 128})},
		{Width: 32, Height: 32, Colors: 2, Planes: 1, BitCount: 1, Data: dib1(32)},
	})
	r := Check(file)
	if r.HasErrors() || !bytes.Equal(r.ICO, file) {
		t.Fatalf("diags %v", r.Diags)
	}
	if got := codes(r); len(got) != 1 || got[0] != CodeSizes {
		t.Errorf("codes %v", got)
	}
	frames, _ := ico.Parse(file)
	img, err := DecodeFrame(frames[0])
	if err != nil || img.NRGBAAt(3, 3) != (color.NRGBA{1, 2, 3, 128}) {
		t.Errorf("32-bit frame: %v %v", err, img.NRGBAAt(3, 3))
	}
	img, err = DecodeFrame(frames[1])
	if err != nil || img.NRGBAAt(0, 0) != (color.NRGBA{255, 255, 255, 255}) || img.NRGBAAt(31, 0).A != 0 {
		t.Errorf("1-bit frame: %v", err)
	}

	wide := ico.Encode([]ico.Frame{{Width: 32, Height: 16, Planes: 1, BitCount: 32, Data: encodePNG(32, 16, make([]byte, 4*32*16))}})
	if got := codes(Check(wide)); len(got) != 2 || got[0] != CodeShape {
		t.Errorf("non-square: %v", got)
	}
	for name, b := range map[string][]byte{
		"empty":     {0, 0, 1, 0, 0, 0},
		"truncated": file[:len(file)-10],
		"garbage":   ico.Encode([]ico.Frame{{Width: 16, Height: 16, Data: []byte("not an image at all, not at all......................")}}),
	} {
		if r := Check(b); !r.HasErrors() || r.ICO != nil {
			t.Errorf("%s: no error", name)
		}
	}
	if r := Load([]byte("GIF89a")); !r.HasErrors() {
		t.Error("a GIF is accepted")
	}
}
