package shape

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"reflect"
	"testing"

	"github.com/yakbd/yakbd-cli/convert/klckbl"
	"github.com/yakbd/yakbd-cli/format/ico"
	"github.com/yakbd/yakbd-cli/format/ico/icoconv"
	"github.com/yakbd/yakbd-cli/format/klc"
	"github.com/yakbd/yakbd-cli/installer/payload"
	"github.com/yakbd/yakbd-cli/target/windows"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

// TestIndicatorIconBuilds: a layout with an indicator icon (placement dll) builds every payload file; each passes the
// shape check the installer runs; the System32 builds (x64, x86, arm64x) read back with the icon's frames and the
// SysWOW64 build without them; without the icon nothing changes in any build.
func TestIndicatorIconBuilds(t *testing.T) {
	b, err := os.ReadFile("../../testdata/reference-spec/vm/kbdtst.klc")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := klc.Parse(b, "kbdtst.klc")
	l, _ := klckbl.FromKLC(f, "kbdtst.klc")
	img := image.NewNRGBA(image.Rect(0, 0, 96, 96))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	img.SetNRGBA(3, 3, color.NRGBA{255, 0, 0, 255})
	var pb bytes.Buffer
	png.Encode(&pb, img)
	conv := icoconv.FromPNG(pb.Bytes())
	frames, err := ico.Parse(conv.ICO)
	if err != nil {
		t.Fatal(err)
	}
	plain, r := build.Lower(l, build.Options{ToolVersion: [4]uint16{0, 2, 0, 0}})
	if plain == nil {
		t.Fatal(r.Summary())
	}
	withIcon := *plain.DLL
	withIcon.Icon = frames
	targets := []windows.Target{windows.TargetAMD64, windows.TargetWOW64, windows.TargetX86, windows.TargetARM64X}
	of := map[windows.Target]string{windows.TargetAMD64: payload.BuildX64, windows.TargetWOW64: payload.BuildWOW64,
		windows.TargetX86: payload.BuildX86, windows.TargetARM64X: payload.BuildARM64X}
	set := windows.CompileAll(&withIcon, targets)
	base := windows.CompileAll(plain.DLL, targets)
	if len(set.Builds) != 4 || len(base.Builds) != 4 {
		t.Fatalf("builds: %s %s", set.Report.Summary(), base.Report.Summary())
	}
	for i, bd := range set.Builds {
		if err := Check(of[bd.Target], bd.Bytes); err != nil {
			t.Errorf("%s: %v", bd.Target, err)
		}
		d, _, err := windows.Read(bd.Bytes)
		if err != nil {
			t.Fatalf("%s: %v", bd.Target, err)
		}
		if bd.Target == windows.TargetWOW64 {
			if d.Icon != nil || !bytes.Equal(bd.Bytes, base.Builds[i].Bytes) {
				t.Errorf("wow64: icon %d frames; same as without icon: %v", len(d.Icon), bytes.Equal(bd.Bytes, base.Builds[i].Bytes))
			}
			continue
		}
		if !reflect.DeepEqual(d.Icon, frames) {
			t.Errorf("%s: icon read back as %d frames, want %d", bd.Target, len(d.Icon), len(frames))
		}
		if bytes.Equal(bd.Bytes, base.Builds[i].Bytes) {
			t.Errorf("%s: the same bytes with and without the icon", bd.Target)
		}
	}
}
