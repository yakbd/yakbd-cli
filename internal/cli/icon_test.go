package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/ico"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/target/windows"
)

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y), 200, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestIconCommand: a .png becomes an .ico (default name beside it); -json prints the icon, frames and diagnostics;
// -into puts it into targets.windows of a file that adds windows, which validates and whose DLL builds carry the icon;
// a file without the windows output and a broken icon are errors.
func TestIconCommand(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "fo.png")
	writePNG(t, pngPath, 120, 100)
	code, out, errs := run("icon", pngPath)
	icoPath := filepath.Join(dir, "fo.ico")
	if code != ExitOK || strings.TrimSpace(out) != icoPath || !strings.Contains(errs, "icon.notSquare") {
		t.Fatalf("icon: %d %q %s", code, out, errs)
	}
	icoBytes, _ := os.ReadFile(icoPath)
	if fs, err := ico.Parse(icoBytes); err != nil || len(fs) != 10 {
		t.Fatalf("written .ico: %v", err)
	}

	code, out, _ = run("icon", "-json", icoPath)
	var j iconJSON
	if code != ExitOK || json.Unmarshal([]byte(out), &j) != nil || len(j.Frames) != 10 || j.Frames[0].Format != "png" || len(j.Diagnostics) != 0 {
		t.Fatalf("-json: %d %s", code, out)
	}
	if got, _ := base64.StdEncoding.DecodeString(j.ICO); !bytes.Equal(got, icoBytes) {
		t.Error("-json of an .ico does not keep its bytes")
	}

	layout := filepath.Join(dir, "demo.kbl.json")
	src, _ := os.ReadFile(example)
	os.WriteFile(layout, src, 0o644)
	code, _, errs = run("icon", icoPath, "-into", layout, "-placement", "file")
	if code != ExitOK {
		t.Fatalf("-into: %s", errs)
	}
	b, _ := os.ReadFile(layout)
	l, r := kbljson.Read(b, "demo")
	if l == nil {
		t.Fatal(r.Summary())
	}
	ic := l.Targets.Windows.IndicatorIcon
	if l.Kbl != "0.12" || ic == nil || ic.Placement != "file" || ic.ICO != j.ICO {
		t.Fatalf("after -into: kbl %s $schema %s icon %+v", l.Kbl, l.Schema, ic)
	}
	if code, _, errs := run("validate", "-windows", layout); code != ExitOK {
		t.Fatalf("validate: %s", errs)
	}
	// Placement dll (kept file before; -placement dll now): the System32 DLL builds carry it.
	if code, _, errs := run("icon", icoPath, "-into", layout, "-placement", "dll"); code != ExitOK {
		t.Fatal(errs)
	}
	if code, _, errs := run("compile", "-o", dir, layout); code != ExitOK {
		t.Fatalf("compile: %s", errs)
	}
	dll, _ := filepath.Glob(filepath.Join(dir, "*", "*.dll"))
	withIcon := 0
	for _, p := range dll {
		d, _ := os.ReadFile(p)
		if w, _, err := windows.Read(d); err == nil && len(w.Icon) == 10 {
			withIcon++
		}
	}
	if withIcon == 0 {
		t.Errorf("no built DLL carries the icon: %v", dll)
	}

	// A file without the windows output: refused, the file unchanged.
	core := coreOnly(t, example, dir)
	before, _ := os.ReadFile(core)
	if code, _, errs := run("icon", icoPath, "-into", core); code != ExitError || !strings.Contains(errs, "target.notAdded") {
		t.Errorf("-into a file without windows: %d %s", code, errs)
	}
	if after, _ := os.ReadFile(core); !bytes.Equal(before, after) {
		t.Error("-into a file without windows changed it")
	}
	// A broken icon.
	broken := strings.Replace(string(b), j.ICO, "AAABAAEAEBA=", 1)
	os.WriteFile(layout, []byte(broken), 0o644)
	if code, _, errs := run("validate", "-windows", layout); code != ExitError || !strings.Contains(errs, "icon.invalid") {
		t.Errorf("broken icon: %d %s", code, errs)
	}
	// Neither .png nor .ico.
	os.WriteFile(filepath.Join(dir, "x.gif"), []byte("GIF89a"), 0o644)
	if code, _, errs := run("icon", filepath.Join(dir, "x.gif")); code != ExitError || !strings.Contains(errs, "icon.invalid") {
		t.Errorf("gif: %d %s", code, errs)
	}
}
