package cli

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/format/ico/icoconv"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// iconJSON is what `yakbd icon -json` prints.
type iconJSON struct {
	ICO         string          `json:"ico"`
	Frames      []iconFrameJSON `json:"frames"`
	Diagnostics []loss.Entry    `json:"diagnostics"`
}

type iconFrameJSON struct {
	W      int    `json:"w"`
	H      int    `json:"h"`
	Bits   int    `json:"bits"`
	Format string `json:"format"`
}

// iconCmd is `yakbd icon`: the indicator icon of a Windows layout (kbl targets.windows.indicatorIcon, format 0.5)
// from a .png (converted) or an .ico (checked and kept byte for byte), written as an .ico file, printed as JSON, or
// put into a layout file (docs/commands.md).
func iconCmd(args []string, stdout, stderr io.Writer) int {
	fs := newFlags("icon", "<image.png|image.ico>", stderr)
	out := fs.String("o", "", "write the .ico file here (default for a .png: the input's name with .ico)")
	asJSON := fs.Bool("json", false, `print {"ico": base64, "frames": [...], "diagnostics": [...]} instead of writing a file`)
	into := fs.String("into", "", "set targets.windows.indicatorIcon of this .kbl.json file (format 0.5)")
	placement := fs.String("placement", "", `with -into: where the installer puts the icon, "dll" (default) or "file"`)
	quiet := fs.Bool("q", false, "print only errors and warnings")
	pos, err := parseInterleaved(fs, args)
	if err != nil {
		return ExitUsage
	}
	if !argsFit(fs, "icon", pos, 1, 1, "the image file (.png or .ico)", "", stderr) {
		return ExitUsage
	}
	if *placement != "" && *placement != model.IconInDLL && *placement != model.IconAsFile {
		fmt.Fprintf(stderr, "yakbd icon: -placement %q: want dll or file\n", *placement)
		return ExitUsage
	}
	if *placement != "" && *into == "" {
		fmt.Fprintln(stderr, "yakbd icon: -placement goes with -into")
		return ExitUsage
	}
	in := pos[0]
	r := &loss.Report{}
	where := loss.Where{File: filepath.Base(in)}
	data, err := os.ReadFile(in)
	if err != nil {
		r.Errorf("io.read", where, "%v", err)
		return iconDone(r, *quiet, *asJSON, nil, stdout, stderr)
	}
	res := icoconv.Load(data)
	for _, d := range res.Diags {
		sev := loss.Warning
		if d.Error {
			sev = loss.Error
		}
		r.Add(sev, d.Code, where, "%s", d.Message)
		if d.Missing != nil {
			r.Entries[len(r.Entries)-1].Detail = map[string]any{"sizes": d.Missing}
		}
	}
	if res.HasErrors() {
		return iconDone(r, *quiet, *asJSON, nil, stdout, stderr)
	}
	outPath := *out
	if outPath == "" && !*asJSON && *into == "" && icoconv.IsPNG(data) {
		outPath = strings.TrimSuffix(in, filepath.Ext(in)) + ".ico"
	}
	var written []string
	if outPath != "" {
		if err := os.WriteFile(outPath, res.ICO, 0o644); err != nil {
			r.Errorf("io.write", loss.Where{File: outPath}, "%v", err)
			return iconDone(r, *quiet, *asJSON, nil, stdout, stderr)
		}
		written = append(written, outPath)
	}
	if *into != "" {
		if !iconInto(*into, res.ICO, *placement, r) {
			return iconDone(r, *quiet, *asJSON, nil, stdout, stderr)
		}
		written = append(written, *into)
	}
	if !*asJSON && !*quiet {
		var fr []string
		for _, f := range res.Frames {
			fr = append(fr, fmt.Sprintf("%dx%d %d-bit %s", f.W, f.H, f.Bits, f.Format))
		}
		r.Infof("icon.frames", where, "%d bytes, %d frames: %s", len(res.ICO), len(res.Frames), strings.Join(fr, ", "))
	}
	code := iconDone(r, *quiet, *asJSON, res, stdout, stderr)
	if !*asJSON {
		for _, w := range written {
			fmt.Fprintln(stdout, w)
		}
	}
	return code
}

// iconDone prints the report (or, with -json, the JSON on stdout) and gives the exit code.
func iconDone(r *loss.Report, quiet, asJSON bool, res *icoconv.Result, stdout, stderr io.Writer) int {
	if asJSON {
		j := iconJSON{Frames: []iconFrameJSON{}, Diagnostics: r.Entries}
		if j.Diagnostics == nil {
			j.Diagnostics = []loss.Entry{}
		}
		if res != nil && !r.HasErrors() {
			j.ICO = base64.StdEncoding.EncodeToString(res.ICO)
			for _, f := range res.Frames {
				j.Frames = append(j.Frames, iconFrameJSON{f.W, f.H, f.Bits, f.Format})
			}
		}
		b, _ := json.MarshalIndent(j, "", "  ")
		fmt.Fprintf(stdout, "%s\n", b)
	} else if quiet {
		for _, e := range r.Entries {
			if e.Severity >= loss.Warning {
				fmt.Fprintln(stderr, e.String())
			}
		}
	} else {
		fmt.Fprint(stderr, r.Summary())
	}
	if r.HasErrors() {
		return ExitError
	}
	return ExitOK
}

// iconInto sets targets.windows.indicatorIcon of a .kbl.json file and writes the file back (in the writer's form):
// "kbl" becomes 0.5 when it was older, and a "$schema" that named the old version's schema names 0.5's. A placement
// of "" keeps the file's placement.
func iconInto(path string, icoData []byte, placement string, r *loss.Report) bool {
	w := loss.Where{File: filepath.Base(path)}
	if formatOf(path) != "kbl" {
		r.Errorf("io.format", w, "-into takes a .kbl.json file")
		return false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		r.Errorf("io.read", w, "%v", err)
		return false
	}
	l, lr := kbljson.Read(b, filepath.Base(path))
	r.Merge(lr)
	if l == nil {
		return false
	}
	if l.Targets == nil {
		l.Targets = &model.Targets{}
	}
	if l.Targets.Windows == nil {
		l.Targets.Windows = &model.WindowsTarget{}
	}
	ic := &model.IndicatorIcon{ICO: base64.StdEncoding.EncodeToString(icoData), Placement: placement}
	if old := l.Targets.Windows.IndicatorIcon; old != nil && placement == "" {
		ic.Placement = old.Placement
	}
	l.Targets.Windows.IndicatorIcon = ic
	if v := kbljson.VersionOf(l.Kbl); v != nil && l.Kbl != l.MinFormatVersion() && l.Kbl == model.FormatVersion {
		nv := kbljson.VersionOf(l.MinFormatVersion())
		if l.Schema == v.SchemaID {
			l.Schema = nv.SchemaID
		}
		r.Infof("icon.formatRaised", w, "kbl %s -> %s (targets.windows.indicatorIcon is a member of format %s)", l.Kbl, nv.Kbl, nv.Kbl)
		l.Kbl = nv.Kbl
	}
	data, wr := kbljson.Write(l)
	r.Merge(wr)
	if data == nil {
		return false
	}
	tmp := path + ".yakbd-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		r.Errorf("io.write", w, "%v", err)
		return false
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		r.Errorf("io.write", w, "%v", err)
		return false
	}
	return true
}
