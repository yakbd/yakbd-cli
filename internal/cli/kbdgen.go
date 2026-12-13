package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/kbdgenkbl"
	"github.com/yakbd/yakbd-cli/format/kbdgen"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// A kbdgen bundle is a folder (docs/kbdgen.md): convert reads a bundle of several layouts with convertBundle, one
// output file per layout in a folder, and writes one with writeBundle. A bundle of one layout (or convert's -layout
// one) reads like a file, in every command.

// bundleLayout is the layout of a bundle input that convert's -layout names ("" for none).
var bundleLayout string

// isBundle reports whether path is a kbdgen bundle input: a folder named *.kbdgen, or any folder with -from kbdgen.
func isBundle(path string) bool {
	if forcedFormat.path == path && forcedFormat.name != "" {
		return forcedFormat.name == "kbdgen"
	}
	return strings.HasSuffix(strings.ToLower(filepath.Clean(path)), ".kbdgen")
}

// readBundle reads a bundle folder; a file that is not valid YAML, or a bundle without project.yaml or layouts/, is
// kbdgen.malformed; an entry outside the YAML subset is left out (kbdgen.entrySkipped).
func readBundle(path string) (*kbdgen.Bundle, *loss.Report) {
	r := &loss.Report{}
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		if err == nil {
			err = fmt.Errorf("a kbdgen bundle is a folder")
		}
		r.Errorf("io.read", loss.Where{File: path}, "%v", err)
		return nil, r
	}
	b, err := kbdgen.Read(os.DirFS(path))
	if err != nil {
		w := loss.Where{File: path}
		if fe, ok := err.(*kbdgen.FileError); ok {
			w = loss.Where{File: fe.File, Line: fe.Line()}
		}
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "kbdgen.malformed", Where: w, Message: err.Error()})
		return nil, r
	}
	for _, s := range b.Skipped {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "kbdgen.entrySkipped",
			Where: loss.Where{File: s.File, Line: s.Line()}, Message: s.Err.(*kbdgen.SyntaxError).Msg + ": the entry is left out with the lines under it"})
	}
	if len(b.Layouts) == 0 {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "kbdgen.malformed",
			Where: loss.Where{File: "layouts"}, Message: "the bundle has no layout"})
		return nil, r
	}
	return b, r
}

// importLayout imports one layout of a bundle, with the checks of SPEC §19.
func importLayout(b *kbdgen.Bundle, tag, path string) (*model.Layout, *loss.Report) {
	l, r := kbdgenkbl.FromBundle(b, tag, filepath.Base(filepath.Clean(path)))
	if l != nil {
		l.Add("kbdgen") // kbl D338
	}
	checked(l, r)
	return l, r
}

// readBundleLayout is readLayout of a bundle: the -layout layout, or the only one.
func readBundleLayout(path string) (*model.Layout, *loss.Report) {
	b, r := readBundle(path)
	if b == nil {
		return nil, r
	}
	tag := bundleLayout
	if tag == "" {
		if len(b.Layouts) != 1 {
			r.Errorf("io.layout", loss.Where{File: path}, "the bundle holds %d layouts (%s): name one with convert's -layout, "+
				"or convert the bundle to one file per layout first", len(b.Layouts), tags(b))
			return nil, r
		}
		tag = b.Layouts[0].Tag
	}
	if !strings.Contains(", "+tags(b)+", ", ", "+tag+", ") {
		r.Errorf("io.layout", loss.Where{File: path}, "-layout %s: the bundle has no such layout (it has: %s)", tag, tags(b))
		return nil, r
	}
	l, ir := importLayout(b, tag, path)
	r.Merge(ir)
	if l == nil {
		return nil, r
	}
	return l, r
}

// oneLayoutBundle returns the tag of a bundle input's only layout ("" for a bundle of several, or one that does not
// read): convert writes that layout to the output file like any other input, without a folder.
func oneLayoutBundle(path string) string {
	if b, _ := readBundle(path); b != nil && len(b.Layouts) == 1 {
		return b.Layouts[0].Tag
	}
	return ""
}

func tags(b *kbdgen.Bundle) string {
	var s []string
	for _, l := range b.Layouts {
		s = append(s, l.Tag)
	}
	return strings.Join(s, ", ")
}

// convertBundle is convert of a bundle input of several layouts without -layout: every layout to <out>/<tag><suffix> in the output
// format f (by -to, default .kbl.json), and with -report one report per layout, <report>/<tag>.report.json.
func convertBundle(in, out string, f *fileFormat, rf *reportFlags, o writeOptions, stdout, stderr io.Writer) int {
	b, r := readBundle(in)
	if b == nil {
		rf.finish(r, stderr)
		return ExitError
	}
	if f == nil {
		f = formatByName("kbl")
	}
	if f.write == nil || f.name == "kbdgen" || f.ext == "" {
		fmt.Fprintf(stderr, "yakbd convert: a bundle's layouts are written as files with a suffix (-to kbl, klc, cldr or keylayout), not %s\n", f.name)
		return ExitUsage
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
		return ExitError
	}
	reports := rf.jsonPath
	if reports != "" {
		if err := os.MkdirAll(reports, 0o755); err != nil {
			fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
			return ExitError
		}
	}
	code := ExitOK
	for _, lf := range b.Layouts {
		fmt.Fprintf(stderr, "== %s: layouts/%s.yaml\n", in, lf.Tag)
		lr := &loss.Report{Entries: append([]loss.Entry(nil), r.Entries...)}
		l, ir := importLayout(b, lf.Tag, in)
		lr.Merge(ir)
		policy.Resolve(lr, l, f.policyTarget(), o.extra) // the import's kinds, under the layout's policies (SPEC §17.2)
		var data []byte
		target := filepath.Join(out, lf.Tag+f.ext)
		if l != nil && !lr.HasErrors() && f.writable(l, "kbdgen", lr) {
			o.out = target
			var side []sideFile
			o.side = &side
			var wr *loss.Report
			data, wr = f.write(l, o)
			lr.Merge(wr)
			if data != nil && !lr.HasErrors() {
				if err := os.WriteFile(target, data, 0o644); err != nil {
					lr.Errorf("io.write", loss.Where{File: target}, "%v", err)
				}
				for _, s := range side {
					if err := os.WriteFile(s.path, s.data, 0o644); err != nil {
						lr.Errorf("io.write", loss.Where{File: s.path}, "%v", err)
					}
				}
			}
		}
		if data == nil {
			mustSayWhy(lr, "nothing was written to "+target)
		}
		one := *rf
		one.jsonPath = ""
		if reports != "" {
			one.jsonPath = filepath.Join(reports, lf.Tag+".report.json")
		}
		if !one.finishLayout(lr, lf.Tag, stderr) || data == nil {
			code = ExitError
			continue
		}
		fmt.Fprintln(stdout, target)
	}
	return code
}

// finishLayout is finish for one layout of a bundle input: the report names the layout (input.layout).
func (rf *reportFlags) finishLayout(r *loss.Report, tag string, stderr io.Writer) bool {
	rf.layout = tag
	defer func() { rf.layout = "" }()
	return rf.finish(r, stderr)
}

// writeBundle writes a layout as a bundle folder holding that one layout; it refuses an existing output (yakbd
// never edits other layouts of a bundle).
func writeBundle(l *model.Layout, out string, extra *model.OnLoss) *loss.Report {
	b, r := kbdgenkbl.ToBundle(l, extra)
	if r.HasErrors() {
		return r
	}
	if _, err := os.Stat(out); err == nil {
		r.Errorf("io.exists", loss.Where{File: out}, "%s exists: convert writes a new bundle with this one layout; "+
			"adding it to an existing bundle is the author's step", out)
		return r
	}
	// kbdgen refuses a bundle without a resources or a targets folder, even an empty one
	for _, d := range []string{"resources", "targets"} {
		if err := os.MkdirAll(filepath.Join(out, d), 0o755); err != nil {
			r.Errorf("io.write", loss.Where{File: out}, "%v", err)
			return r
		}
	}
	for name, data := range b.Files() {
		p := filepath.Join(out, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			r.Errorf("io.write", loss.Where{File: p}, "%v", err)
			return r
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			r.Errorf("io.write", loss.Where{File: p}, "%v", err)
			return r
		}
	}
	return r
}
