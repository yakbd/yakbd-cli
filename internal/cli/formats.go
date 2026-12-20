package cli

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/dllkbl"
	"github.com/yakbd/yakbd-cli/convert/kcmkbl"
	"github.com/yakbd/yakbd-cli/convert/keylayoutkbl"
	"github.com/yakbd/yakbd-cli/convert/klckbl"
	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/format/keylayout"
	"github.com/yakbd/yakbd-cli/format/klc"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	androidbuild "github.com/yakbd/yakbd-cli/target/android/build"
	macbuild "github.com/yakbd/yakbd-cli/target/macos/build"
	"github.com/yakbd/yakbd-cli/target/windows/build"
)

// fileFormat is one file format the tool reads (every command's input) or writes (convert's output). A native
// format of a new target is one more row of formats (docs/targets.md).
type fileFormat struct {
	name   string // internal name: what formatOf returns
	report string // input.format of the -report file (docs/report-file.md §2)
	ext    string // the file name suffix, lower case; "" for a format named only by convert's -from and -to
	// target names the output member of the format (SPEC §16.11): a conversion to the format needs it in the file
	// (target.notAdded otherwise, kbl D335), and its onLoss governs the conversion (SPEC §17.2); "" for none.
	target string
	// adds are the members an import of the format adds to the layout it reads (SPEC §16, kbl D338).
	adds []string
	// read reads a file of the format into the model, with the checks of SPEC §19 (Layout.Check) for every format
	// other than .kbl.json, whose reader runs them itself. nil: the format is not read.
	read func(data []byte, name string) (*model.Layout, *loss.Report)
	// write writes a layout in the format, its losses resolved under the file's policies and extra. nil: the
	// format is not written.
	write func(l *model.Layout, o writeOptions) ([]byte, *loss.Report)
	// readMany reads a file that holds several layouts (a package): one layout and one report each, convert's
	// output then names a folder (bundle.go); the other commands take its only layout (readOneOfMany). nil: the format holds one layout.
	readMany func(path string, o manyOptions) []bundleItem
}

// writeOptions are convert's options of the output.
type writeOptions struct {
	extra *model.OnLoss // the command line's policy
	msklc bool          // -msklc
	out   string        // the output path
	side  *[]sideFile   // files a writer makes next to the output (the Compose file of an XKB output)
}

var formats = []fileFormat{
	{name: "kbl", report: "kbl.json", ext: ".kbl.json", read: readKBL, write: writeKBL},
	{name: "klc", report: "klc", ext: ".klc", target: "klc", adds: []string{"windows", "klc"}, read: readKLC, write: writeKLC},
	{name: "cldr", report: "cldr", ext: ".xml", target: "cldr", adds: []string{"cldr"}, read: readCLDR, write: writeCLDR},
	{name: "dll", report: "dll", ext: ".dll", adds: []string{"windows"}, read: readDLL},
	{name: "keylayout", report: "keylayout", ext: ".keylayout", target: "macos", adds: []string{"macos"}, read: readKeylayout, write: writeKeylayout},
	{name: "kcm", report: "kcm", ext: ".kcm", target: "android", adds: []string{"android"}, read: readKCM, write: writeKCM},
	// XKB symbols files have no suffix: convert names the format with -from / -to (internal/cli/xkb.go)
	{name: "xkb", report: "xkb", target: "xkb", adds: []string{"xkb"}, read: readXKB, write: writeXKB},
	// a kbdgen bundle is a folder: convert reads and writes it itself (internal/cli/kbdgen.go)
	{name: "kbdgen", report: "kbdgen", ext: ".kbdgen", target: "kbdgen", adds: []string{"kbdgen"}, read: readNone, write: writeNone},
	{name: "kmn", report: "kmn", ext: ".kmn", target: "keyman", adds: []string{"keyman"}, read: readKMN, write: writeKMN},
	{name: "keymantouch", report: "keymantouch", ext: ".keyman-touch-layout", target: "keyman", adds: []string{"keyman"}, read: readKeymanTouch, write: writeKeymanTouch},
	{name: "kps", report: "kps", ext: ".kps", adds: []string{"keyman"}, readMany: readKPS},
	// VIA and Vial saved layouts of a programmable keyboard: written only (internal/cli/via.go)
	{name: "via", report: "via", ext: ".layout.json", target: "via", write: writeVIA},
	{name: "vial", report: "vial", ext: ".vil", target: "vial", write: writeVial},
	// a QMK keymap.json is named by its file name (keymap.json, <name>.keymap.json) or by -from / -to qmk (internal/cli/remap.go)
	{name: "qmk", report: "qmk", ext: ".keymap.json", target: "qmk", adds: []string{"qmk"}, read: readQMK, write: writeQMK},
	{name: "kanata", report: "kanata", ext: ".kbd", target: "kanata", write: writeKanata},
	// a keyd .conf, or one of keyd's layout snippets (no suffix: convert -from keyd); the compose lines go next to the output (internal/cli/keyd.go)
	{name: "keyd", report: "keyd", ext: ".conf", target: "keyd", adds: []string{"keyd"}, read: readKeyd, write: writeKeyd},
	// the .dof file of libdof and the layout .jsonc file of akl.gg (internal/cli/dofakl.go)
	{name: "dof", report: "dof", ext: ".dof", target: "dof", adds: []string{"dof"}, read: readDof, write: writeDof},
	{name: "akl", report: "akl", ext: ".jsonc", target: "akl", adds: []string{"akl"}, read: readAkl, write: writeAkl},
}

// formatByPath returns the format of a file by its name's suffix.
func formatByPath(path string) *fileFormat {
	p := strings.ToLower(path)
	if filepath.Base(p) == "keymap.json" {
		return formatByName("qmk")
	}
	for i := range formats {
		if formats[i].ext != "" && strings.HasSuffix(p, formats[i].ext) {
			return &formats[i]
		}
	}
	return nil
}

// formatOf returns the internal name of a file's format by extension, "" for none.
func formatOf(path string) string {
	if f := formatByPath(path); f != nil {
		return f.name
	}
	return ""
}

// extList lists the suffixes of the formats that can (read) or (write): ".kbl.json, .klc or .xml".
func extList(write bool) string {
	var s []string
	for _, f := range formats {
		if f.ext != "" && ((write && f.write != nil) || (!write && (f.read != nil || f.readMany != nil))) {
			s = append(s, f.ext)
		}
	}
	if len(s) < 2 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " or " + s[len(s)-1]
}

func readKBL(b []byte, name string) (*model.Layout, *loss.Report) { return kbljson.Read(b, name) }

func readKLC(b []byte, name string) (*model.Layout, *loss.Report) {
	f, r := klc.Parse(b, name)
	if f == nil || r.HasErrors() {
		return nil, r
	}
	l, ir := klckbl.FromKLC(f, name)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func readCLDR(b []byte, name string) (*model.Layout, *loss.Report) {
	l, r := cldr.ReadIn(b, name, inputDir)
	checked(l, r)
	return l, r
}

func readDLL(b []byte, name string) (*model.Layout, *loss.Report) {
	l, r := dllkbl.FromDLL(b, name, importOptions)
	if l == nil || r.HasErrors() {
		return nil, r
	}
	checked(l, r)
	return l, r
}

// checked adds the checks of SPEC §19 of a layout read from a format other than .kbl.json.
func checked(l *model.Layout, r *loss.Report) {
	if l != nil {
		r.Merge(l.Check())
	}
}

func writeKBL(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	data, r := kbljson.Write(l)
	policy.Resolve(r, l, "", o.extra)
	return data, r
}

func writeKLC(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	// the Windows build inside resolves its own kinds (targets.klc kinds and -accept first, then targets.windows)
	f, wr := klckbl.ToKLC(l, build.Options{ToolVersion: Version, Policy: o.extra})
	var data []byte
	if f != nil {
		msklc := o.msklc
		if t := l.Targets; t != nil && t.KLC != nil && t.KLC.MSKLCEditorCompatible != nil {
			msklc = msklc || *t.KLC.MSKLCEditorCompatible
		}
		var kr *loss.Report
		data, kr = klc.Write(f, klc.WriteOptions{ForMSKLC: msklc})
		for i := range kr.Entries {
			if strings.HasPrefix(kr.Entries[i].Code, "klc.msklc.") {
				kr.Entries[i].Class, kr.Entries[i].Code = loss.Loss, "klc.editorDropped"
			}
		}
		wr.Merge(kr)
	}
	// the export's own klc.* kinds under targets.klc; the Windows build's entries keep what it resolved
	var at []int
	mine := &loss.Report{}
	for i, e := range wr.Entries {
		if strings.HasPrefix(e.Code, "klc.") {
			at = append(at, i)
			mine.Entries = append(mine.Entries, e)
		}
	}
	policy.Resolve(mine, l, "klc", o.extra)
	for j, i := range at {
		wr.Entries[i] = mine.Entries[j]
	}
	return data, wr
}

func writeCLDR(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	data, r := cldr.Write(l)
	policy.Resolve(r, l, "cldr", o.extra)
	return data, r
}

func readKeylayout(b []byte, name string) (*model.Layout, *loss.Report) {
	k, r := keylayout.Read(b, name)
	if k == nil || r.HasErrors() {
		return nil, r
	}
	l, ir := keylayoutkbl.FromKeylayout(k, filepath.Base(name), "")
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeKeylayout(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	return keylayoutkbl.ToKeylayout(l, macbuild.Options{Policy: o.extra})
}

func readKCM(b []byte, name string) (*model.Layout, *loss.Report) {
	f, r := kcm.Read(b, name)
	if f == nil || r.HasErrors() {
		return nil, r
	}
	l, ir := kcmkbl.FromKCM(f, filepath.Base(name))
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeKCM(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	return kcmkbl.ToKCM(l, androidbuild.Options{Policy: o.extra})
}

// readNone and writeNone stand for a format that is a folder (a kbdgen bundle), which readLayout and convert read
// and write themselves; they are never called.
func readNone(b []byte, name string) (*model.Layout, *loss.Report) {
	panic("cli: a folder format is read by readLayout")
}

func writeNone(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	panic("cli: a folder format is written by convert")
}

// policyTarget is the targets.T of a conversion to f; "" for none or an unknown format.
func (f *fileFormat) policyTarget() string {
	if f == nil {
		return ""
	}
	return f.target
}

// imported adds to a layout read from f the members an import of f adds (SPEC §16, kbl D338).
func (f *fileFormat) imported(l *model.Layout) {
	if f == nil || l == nil {
		return
	}
	for _, m := range f.adds {
		l.Add(m)
	}
}

// writable reports whether a layout can be written in f: the layout adds f's output member (SPEC §16, kbl D335).
// When it does not, it reports target.notAdded; inFormat is the input's format, and for an input other than
// .kbl.json the message says that the member is added to the .kbl.json file the input converts to.
func (f *fileFormat) writable(l *model.Layout, inFormat string, r *loss.Report) bool {
	if f == nil || f.target == "" || l.Adds(f.target) {
		return true
	}
	notAdded(r, f.target, "convert to "+f.name, inFormat)
	return false
}

// notAdded reports target.notAdded for an operation on the output member of a layout read from a file of
// inFormat ("kbl" or "" for a .kbl.json file).
func notAdded(r *loss.Report, member, what, inFormat string) {
	model.NotAdded(r, member, what)
	if in := formatByName(inFormat); in != nil && len(in.adds) > 0 {
		e := &r.Entries[len(r.Entries)-1]
		e.Message += fmt.Sprintf(" (the input is a %s file, which adds only %s: convert it to .kbl.json, add the output there, and use that file)",
			inFormat, strings.Join(in.adds, " and "))
	}
}
