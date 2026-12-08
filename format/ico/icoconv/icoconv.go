// Package icoconv makes and checks the indicator icon of a Windows layout (kbl targets.windows.indicatorIcon): it
// turns a PNG image into an .ico file of the frame sizes Windows picks predictably for the input indicator, and it
// checks an .ico file (every frame decodable, square, the sizes present). Standard library only.
//
// Resampling: Lanczos3 (a = 3, the kernel widened by the reduction factor when shrinking), separable, on
// premultiplied alpha in the image's own (sRGB) values, edges extended. Frames are 32-bit RGBA PNG
// files (colour type 6, 8 bits); the .ico container is package ico.
package icoconv

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"

	"github.com/yakbd/yakbd-cli/format/ico"
)

// Sizes are the square frame sizes a converted icon has: the indicator draws the icon at 16 to 40 px (100 % to
// 250 % scaling) and picks a frame of about twice that size; with this set the pick was predictable at every
// scaling measured (kbl targets/windows.md, guest measurements of 2026-12-08). No 256 frame: it would be picked
// at 175 % and above and scaled down from far.
var Sizes = []int{16, 20, 24, 28, 32, 40, 48, 56, 64, 80}

// MinSource is the smallest PNG side that is not upscaled for the largest frame.
const MinSource = 80

// MaxSource is the largest PNG side read.
const MaxSource = 4096

// Diagnostic codes (tool diagnostics of kbl targets/windows.md, not loss kinds): an icon that cannot be used is an
// error, the rest warnings.
const (
	CodeInvalid = "icon.invalid"
	CodeShape   = "icon.notSquare"
	CodeSizes   = "icon.sizesMissing"
	CodeSmall   = "icon.small"
)

// Diag is one finding about an icon.
type Diag struct {
	Error   bool
	Code    string
	Message string
	// Missing lists the sizes of Sizes the file lacks (icon.sizesMissing).
	Missing []int
}

// FrameInfo describes one frame of an .ico file.
type FrameInfo struct {
	W, H   int
	Bits   int
	Format string // "png" or "bmp"
}

// Result is a checked or converted icon.
type Result struct {
	ICO    []byte
	Frames []FrameInfo
	Diags  []Diag
}

// HasErrors reports whether a diagnostic is an error.
func (r *Result) HasErrors() bool {
	for _, d := range r.Diags {
		if d.Error {
			return true
		}
	}
	return false
}

func (r *Result) warn(code, format string, a ...any) {
	r.Diags = append(r.Diags, Diag{Code: code, Message: fmt.Sprintf(format, a...)})
}

func (r *Result) fail(format string, a ...any) *Result {
	r.Diags = append(r.Diags, Diag{Error: true, Code: CodeInvalid, Message: fmt.Sprintf(format, a...)})
	r.ICO = nil
	return r
}

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// IsPNG reports whether b starts like a PNG file.
func IsPNG(b []byte) bool { return bytes.HasPrefix(b, pngMagic) }

// IsICO reports whether b starts like an .ico file.
func IsICO(b []byte) bool { return len(b) >= 4 && b[0] == 0 && b[1] == 0 && b[2] == 1 && b[3] == 0 }

// Load returns the .ico of an input file: a PNG is converted, an .ico is checked and kept byte for byte; anything
// else is an error.
func Load(b []byte) *Result {
	switch {
	case IsPNG(b):
		return FromPNG(b)
	case IsICO(b):
		return Check(b)
	}
	return (&Result{}).fail("the icon is neither a .png nor an .ico file")
}

// Check checks an .ico file: it parses, has at least one frame, and every frame decodes. Non-square frames and sizes
// of Sizes the file lacks are warnings. The file is kept as it is.
func Check(b []byte) *Result {
	r := &Result{ICO: b}
	frames, err := ico.Parse(b)
	if err != nil {
		return r.fail("%v", err)
	}
	have := map[int]bool{}
	var odd []string
	for i, f := range frames {
		img, err := DecodeFrame(f)
		if err != nil {
			return r.fail("image %d of the .ico file (%dx%d) cannot be decoded: %v", i+1, f.Width, f.Height, err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		fi := FrameInfo{W: w, H: h, Bits: int(f.BitCount), Format: "bmp"}
		if f.IsPNG() {
			fi.Format = "png"
			if fi.Bits == 0 {
				fi.Bits = 32
			}
		}
		r.Frames = append(r.Frames, fi)
		if w != h {
			odd = append(odd, fmt.Sprintf("%dx%d", w, h))
		} else {
			have[w] = true
		}
	}
	if len(odd) > 0 {
		r.warn(CodeShape, "frames %s are not square; Windows squeezes them into a square", strings.Join(odd, ", "))
	}
	var miss []string
	var missN []int
	for _, s := range Sizes {
		if !have[s] {
			miss = append(miss, fmt.Sprint(s))
			missN = append(missN, s)
		}
	}
	if len(miss) > 0 {
		r.warn(CodeSizes, "the icon has no %s px frame; Windows then scales another frame for some display scalings (convert a PNG with `yakbd icon` for every size)", strings.Join(miss, ", "))
		r.Diags[len(r.Diags)-1].Missing = missN
	}
	return r
}

// FromPNG converts a PNG image into an .ico file with one frame per size of Sizes. A non-square image is centred on
// a transparent square, an image smaller than MinSource is upscaled; both are warnings.
func FromPNG(b []byte) *Result {
	r := &Result{}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return r.fail("the PNG file cannot be decoded: %v", err)
	}
	if cfg.Width == 0 || cfg.Height == 0 {
		return r.fail("the PNG image is empty")
	}
	if cfg.Width > MaxSource || cfg.Height > MaxSource {
		return r.fail("the PNG image is %dx%d; at most %d px a side", cfg.Width, cfg.Height, MaxSource)
	}
	src, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return r.fail("the PNG file cannot be decoded: %v", err)
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	sq := premultiply(src)
	if w != h {
		r.warn(CodeShape, "the image is %dx%d, not square: it is centred on a transparent %dx%d square", w, h, max(w, h), max(w, h))
	}
	if max(w, h) < MinSource {
		r.warn(CodeSmall, "the image is %d px; frames above that are upscaled and blurred (use at least %d px)", max(w, h), MinSource)
	}
	var frames []ico.Frame
	for _, n := range Sizes {
		px := resize(sq, n)
		data := encodePNG(n, n, px)
		frames = append(frames, ico.Frame{Width: n, Height: n, Planes: 1, BitCount: 32, Data: data})
		r.Frames = append(r.Frames, FrameInfo{W: n, H: n, Bits: 32, Format: "png"})
	}
	r.ICO = ico.Encode(frames)
	return r
}

// plane is premultiplied RGBA in float64, values 0..255 (alpha 0..1 scaled to 0..255 too).
type plane struct {
	w, h int
	p    []float64 // 4 per pixel
}

// premultiply reads an image into a square plane (side max(w, h)), the image centred, the rest transparent.
func premultiply(img image.Image) plane {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	n := max(w, h)
	ox, oy := (n-w)/2, (n-h)/2
	pl := plane{w: n, h: n, p: make([]float64, 4*n*n)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBA64Model.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA64)
			a := float64(c.A) / 65535
			i := 4 * ((y+oy)*n + x + ox)
			pl.p[i] = float64(c.R) / 65535 * 255 * a
			pl.p[i+1] = float64(c.G) / 65535 * 255 * a
			pl.p[i+2] = float64(c.B) / 65535 * 255 * a
			pl.p[i+3] = a * 255
		}
	}
	return pl
}

func lanczos3(x float64) float64 {
	x = math.Abs(x)
	if x < 1e-12 {
		return 1
	}
	if x >= 3 {
		return 0
	}
	px := math.Pi * x
	return 3 * math.Sin(px) * math.Sin(px/3) / (px * px)
}

// weights gives, for each output index, the first input index and the normalised kernel weights.
func weights(in, out int) ([]int, [][]float64) {
	scale := float64(in) / float64(out)
	fs := max(scale, 1)
	support := 3 * fs
	first := make([]int, out)
	ws := make([][]float64, out)
	for o := 0; o < out; o++ {
		c := (float64(o)+0.5)*scale - 0.5
		lo := int(math.Floor(c - support + 1))
		hi := int(math.Ceil(c + support - 1))
		var w []float64
		sum := 0.0
		for i := lo; i <= hi; i++ {
			k := lanczos3((float64(i) - c) / fs)
			w = append(w, k)
			sum += k
		}
		for i := range w {
			w[i] /= sum
		}
		first[o], ws[o] = lo, w
	}
	return first, ws
}

func clampi(i, n int) int { return min(max(i, 0), n-1) }

// resize scales a square plane to n x n and returns straight-alpha RGBA bytes.
func resize(src plane, n int) []byte {
	fx, wx := weights(src.w, n)
	fy, wy := weights(src.h, n)
	// horizontal pass: src.h rows x n columns
	tmp := make([]float64, 4*n*src.h)
	for y := 0; y < src.h; y++ {
		for o := 0; o < n; o++ {
			var acc [4]float64
			for k, w := range wx[o] {
				i := 4 * (y*src.w + clampi(fx[o]+k, src.w))
				acc[0] += w * src.p[i]
				acc[1] += w * src.p[i+1]
				acc[2] += w * src.p[i+2]
				acc[3] += w * src.p[i+3]
			}
			copy(tmp[4*(y*n+o):], acc[:])
		}
	}
	out := make([]byte, 4*n*n)
	for o := 0; o < n; o++ {
		for x := 0; x < n; x++ {
			var acc [4]float64
			for k, w := range wy[o] {
				i := 4 * (clampi(fy[o]+k, src.h)*n + x)
				acc[0] += w * tmp[i]
				acc[1] += w * tmp[i+1]
				acc[2] += w * tmp[i+2]
				acc[3] += w * tmp[i+3]
			}
			a := math.Min(math.Max(acc[3], 0), 255)
			j := 4 * (o*n + x)
			if a < 0.5 {
				continue // fully transparent: colour 0
			}
			for c := 0; c < 3; c++ {
				out[j+c] = byte(math.Round(math.Min(math.Max(acc[c]*255/a, 0), 255)))
			}
			out[j+3] = byte(math.Round(a))
		}
	}
	return out
}

// DecodeFrame decodes one frame of an .ico file: a PNG file, or a DIB of 1, 4, 8, 24 or 32 bits per pixel
// (BI_RGB) with its AND mask. The result has straight alpha.
func DecodeFrame(f ico.Frame) (*image.NRGBA, error) {
	if f.IsPNG() {
		img, err := png.Decode(bytes.NewReader(f.Data))
		if err != nil {
			return nil, err
		}
		b := img.Bounds()
		out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				out.Set(x, y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return out, nil
	}
	return decodeDIB(f.Data)
}

func decodeDIB(d []byte) (*image.NRGBA, error) {
	le := binary.LittleEndian
	if len(d) < 40 {
		return nil, fmt.Errorf("neither a PNG file nor a bitmap")
	}
	hs := int(le.Uint32(d))
	if hs < 40 || hs > len(d) {
		return nil, fmt.Errorf("bitmap header size %d", hs)
	}
	w := int(int32(le.Uint32(d[4:])))
	h2 := int(int32(le.Uint32(d[8:])))
	bits := int(le.Uint16(d[14:]))
	comp := le.Uint32(d[16:])
	used := int(le.Uint32(d[32:]))
	if w <= 0 || w > 256 || h2 <= 0 || h2%2 != 0 || h2/2 > 256 {
		return nil, fmt.Errorf("bitmap of %dx%d (the height must be twice the image's)", w, h2)
	}
	h := h2 / 2
	if comp != 0 {
		return nil, fmt.Errorf("compressed bitmap (compression %d)", comp)
	}
	p := hs
	var pal [][4]byte
	switch bits {
	case 1, 4, 8:
		n := 1 << bits
		if used > 0 && used < n {
			n = used
		}
		if p+4*n > len(d) {
			return nil, fmt.Errorf("bitmap palette truncated")
		}
		for i := 0; i < n; i++ {
			pal = append(pal, [4]byte{d[p+4*i], d[p+4*i+1], d[p+4*i+2], d[p+4*i+3]})
		}
		p += 4 * n
	case 24, 32:
	default:
		return nil, fmt.Errorf("%d bits per pixel", bits)
	}
	stride := (w*bits + 31) / 32 * 4
	mstride := (w + 31) / 32 * 4
	if p+stride*h > len(d) {
		return nil, fmt.Errorf("bitmap pixels truncated")
	}
	xor := d[p : p+stride*h]
	var and []byte
	if q := p + stride*h; q+mstride*h <= len(d) {
		and = d[q : q+mstride*h]
	} else if bits != 32 {
		return nil, fmt.Errorf("bitmap mask truncated")
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for y := 0; y < h; y++ {
		row := xor[(h-1-y)*stride:]
		for x := 0; x < w; x++ {
			var c color.NRGBA
			switch bits {
			case 32:
				c = color.NRGBA{row[4*x+2], row[4*x+1], row[4*x], row[4*x+3]}
				anyAlpha = anyAlpha || c.A != 0
			case 24:
				c = color.NRGBA{row[3*x+2], row[3*x+1], row[3*x], 255}
			default:
				per := 8 / bits
				v := int(row[x/per]>>(8-bits*(x%per+1))) & (1<<bits - 1)
				if v >= len(pal) {
					return nil, fmt.Errorf("palette index %d of %d", v, len(pal))
				}
				c = color.NRGBA{pal[v][2], pal[v][1], pal[v][0], 255}
			}
			out.SetNRGBA(x, y, c)
		}
	}
	// The AND mask decides transparency unless a 32-bit image has alpha of its own.
	if and != nil && !(bits == 32 && anyAlpha) {
		for y := 0; y < h; y++ {
			row := and[(h-1-y)*mstride:]
			for x := 0; x < w; x++ {
				c := out.NRGBAAt(x, y)
				if row[x/8]>>(7-x%8)&1 == 1 {
					c.A = 0
				} else {
					c.A = 255
				}
				out.SetNRGBA(x, y, c)
			}
		}
	}
	return out, nil
}
