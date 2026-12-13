package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// manyOptions are the options of an input holding several layouts (convert's -include; none outside convert).
type manyOptions struct {
	dirs []string // folders searched for the layouts' sources (-include), after the input's folder
}

// bundleItem is one layout of such an input, with its own report (SPEC §16.11: one file and one report per layout).
type bundleItem struct {
	id string
	l  *model.Layout
	r  *loss.Report
}

// readKPS imports every keyboard of a Keyman package source: <ID>.kmn next to the .kps or in a -include folder,
// the package's languages as metadata.id and locales (kbl-spec coverage/kmn.md §4 item 5, D253).
func readKPS(path string, o manyOptions) []bundleItem {
	b, err := os.ReadFile(path)
	if err != nil {
		r := &loss.Report{}
		r.Errorf("io.read", loss.Where{File: path}, "%v", err)
		return []bundleItem{{id: "", r: r}}
	}
	p, pr := kmn.ReadPackage(b, filepath.Base(path))
	if p == nil {
		return []bundleItem{{r: pr}}
	}
	dirs := append([]string{filepath.Dir(path)}, o.dirs...)
	var out []bundleItem
	for _, k := range p.Keyboards {
		r := &loss.Report{}
		r.Merge(pr)
		var src, dir string
		for _, d := range dirs {
			if _, err := os.Stat(filepath.Join(d, k.ID+".kmn")); err == nil {
				src, dir = filepath.Join(d, k.ID+".kmn"), d
				break
			}
		}
		if src == "" {
			r.Errorf("kmn.sourceMissing", loss.Where{File: filepath.Base(path)},
				"keyboard %s: %s.kmn is in none of %s; name its folder with -include (folders separated by '%c')", k.ID, k.ID, strings.Join(dirs, ", "), filepath.ListSeparator)
			out = append(out, bundleItem{id: k.ID, r: r})
			continue
		}
		kb, err := os.ReadFile(src)
		if err != nil {
			r.Errorf("io.read", loss.Where{File: src}, "%v", err)
			out = append(out, bundleItem{id: k.ID, r: r})
			continue
		}
		io := kmnkbl.ImportOptions{}
		if len(k.Languages) > 0 {
			io.ID, io.Locales = k.Languages[0], k.Languages[1:]
		}
		l, lr := readKMNWith(kb, filepath.Base(src), dir, io)
		r.Merge(lr)
		if l != nil && l.Metadata.Version == "" {
			l.Metadata.Version = k.Version
		}
		if l != nil {
			l.Add("keyman") // kbl D338
		}
		out = append(out, bundleItem{id: k.ID, l: l, r: r})
	}
	return out
}

// convertMany converts every layout of an input that holds several: one layout gives the output file; several
// give a folder of <id> files (and a folder of <id>.report.json with -report); -layout picks one.
func convertMany(f *fileFormat, in, outPath, to, pick string, o manyOptions, rf *reportFlags, stdout, stderr io.Writer) int {
	items := f.readMany(in, o)
	if pick != "" {
		var keep []bundleItem
		for _, it := range items {
			if it.id == pick {
				keep = append(keep, it)
			}
		}
		if len(keep) == 0 {
			var ids []string
			for _, it := range items {
				ids = append(ids, it.id)
			}
			fmt.Fprintf(stderr, "yakbd convert: %s has no layout %q (it has: %s)\n", in, pick, strings.Join(ids, ", "))
			return ExitUsage
		}
		items = keep
	}
	of := formatByPath(outPath)
	if to != "" {
		of = formatByName(to)
	}
	single := len(items) == 1
	ext := ".kbl.json"
	if !single {
		if to != "" {
			if of == nil || of.ext == "" {
				fmt.Fprintf(stderr, "yakbd convert: -to %s cannot name the files of a folder\n", to)
				return ExitUsage
			}
			ext = of.ext
		} else {
			of = formatByName("kbl")
		}
		if err := os.MkdirAll(outPath, 0o755); err != nil {
			fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
			return ExitError
		}
		if rf.jsonPath != "" {
			if err := os.MkdirAll(rf.jsonPath, 0o755); err != nil {
				fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
				return ExitError
			}
		}
	}
	if of == nil || of.write == nil {
		fmt.Fprintf(stderr, "yakbd convert: unknown output format of %s (want %s; an XKB symbols file has no suffix: -to xkb; an input of one layout is written as one file)\n", outPath, extList(true))
		return ExitUsage
	}
	code := ExitOK
	reportDir := rf.jsonPath
	for _, it := range items {
		out := outPath
		irf := *rf
		if !single {
			out = filepath.Join(outPath, it.id+ext)
			if reportDir != "" {
				irf.jsonPath = filepath.Join(reportDir, it.id+".report.json")
			}
			fmt.Fprintf(stderr, "== %s\n", it.id)
		}
		r := it.r
		var data []byte
		var side []sideFile
		policy.Resolve(r, it.l, of.policyTarget(), rf.extra()) // the reader's kinds (SPEC §17.2)
		if it.l != nil && !r.HasErrors() && of.writable(it.l, f.name, r) {
			var wr *loss.Report
			data, wr = of.write(it.l, writeOptions{extra: rf.extra(), out: out, side: &side})
			r.Merge(wr)
		}
		if data == nil {
			mustSayWhy(r, "nothing was written to "+out)
		}
		if !irf.finish(r, stderr) || data == nil {
			code = ExitError
			continue
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
			code = ExitError
			continue
		}
		for _, s := range side {
			if err := os.WriteFile(s.path, s.data, 0o644); err != nil {
				fmt.Fprintf(stderr, "yakbd convert: %v\n", err)
				code = ExitError
			}
		}
		if !single {
			fmt.Fprintln(stdout, out)
		}
	}
	return code
}

// readOneOfMany is readLayout of an input that holds several layouts (a .kps) outside convert: its only layout, the
// .kmn sources found next to it. Several layouts are an error, as for a kbdgen bundle (readBundleLayout).
func readOneOfMany(f *fileFormat, path string) (*model.Layout, *loss.Report) {
	items := f.readMany(path, manyOptions{})
	if len(items) == 1 {
		return items[0].l, items[0].r
	}
	var ids []string
	for _, it := range items {
		ids = append(ids, it.id)
	}
	r := &loss.Report{}
	r.Errorf("io.layout", loss.Where{File: path}, "the package holds %d keyboards (%s): name one with convert's -layout, "+
		"or convert the package to one file per keyboard first", len(items), strings.Join(ids, ", "))
	return nil, r
}
