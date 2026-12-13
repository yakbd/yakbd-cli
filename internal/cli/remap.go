package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/qmkkbl"
	kanatabuild "github.com/yakbd/yakbd-cli/target/kanata/build"
	"github.com/yakbd/yakbd-cli/target/remap"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// readOther reads a second layout file during a command (the host layout of -host, a .kbl.json of -board): any format
// readLayout reads, an XKB symbols file (no suffix) by its default section. The running command's reader options are
// kept as they were.
func readOther(path string) (*model.Layout, *loss.Report) {
	ff, xo, dir := forcedFormat, xkbIO, inputDir
	defer func() { forcedFormat, xkbIO, inputDir = ff, xo, dir }()
	forcedFormat.path, forcedFormat.name = "", ""
	if f := formatByPath(path); f == nil {
		forcedFormat.path, forcedFormat.name = path, "xkb"
		xkbIO = xkbOptions{dir: filepath.Dir(path)}
	}
	return readLayout(path, "")
}

// readSecond is readOther, set in init: the formats table (which names readQMK) and readLayout refer to each other.
var readSecond remap.Reader

func init() { readSecond = readOther }

// remapFill is convert's -host, -board, -board-layout and -keyboard: the board and host table of a keymap.json input,
// and what a qmk or kanata output gets filled with.
var remapFill *remap.Fill

// readQMK reads a keymap.json with the board and host table of convert's -board and -host. An info.json board
// without -board-layout takes the keymap's own layout macro.
func readQMK(b []byte, name string) (*model.Layout, *loss.Report) {
	base := &model.Layout{}
	r := &loss.Report{}
	fill := remapFill
	if fill != nil && fill.BoardLayout == "" && len(b) <= qmkkbl.MaxSize {
		var k struct {
			Layout string `json:"layout"`
		}
		if json.Unmarshal(b, &k) == nil && k.Layout != "" {
			c := *fill
			c.KeymapLayout = k.Layout
			fill = &c
		}
	}
	if !fill.Apply(base, readSecond, r) {
		return nil, r
	}
	l, ir := qmkkbl.FromKeymap(b, name, base)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeQMK(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	return qmkkbl.ToKeymap(l, o.extra)
}

func writeKanata(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	res, r := kanatabuild.Build(l, kanatabuild.Options{Policy: o.extra})
	if res == nil {
		return nil, r
	}
	return kanatabuild.File(res), r
}

// formatOfInput is the format of convert's input: -from, else by its name.
func formatOfInput(path, from string) string {
	if from != "" {
		return from
	}
	return formatOf(path)
}

// unusedFill warns (cli.fillUnused) about the fill flags of a convert whose input and output use neither a host
// table nor a board: only a keymap.json input and a qmk, via, vial or kanata output read them.
func unusedFill(f *remap.Fill, r *loss.Report) {
	if f == nil {
		return
	}
	var names []string
	for _, x := range []struct{ flag, value string }{{"-host", f.Host}, {"-board", f.Board}, {"-board-layout", f.BoardLayout}, {"-keyboard", f.Keyboard}} {
		if x.value != "" {
			names = append(names, x.flag)
		}
	}
	if len(names) == 0 {
		return
	}
	r.Append(loss.Entry{Class: loss.Diagnostic, Severity: loss.Warning, Code: "cli.fillUnused",
		Detail:  map[string]any{"flags": names},
		Message: strings.Join(names, ", ") + ": not used; only a keymap.json input (-from qmk) and a qmk, via, vial or kanata output use the host table and the board"})
}

// readsBoard reports whether the output member reads the board or the host table that the fill flags fill: qmk,
// via, vial (the board of targets.qmk) and kanata (hostLayout).
func readsBoard(member string) bool {
	return member == "qmk" || member == "via" || member == "vial" || member == "kanata"
}
