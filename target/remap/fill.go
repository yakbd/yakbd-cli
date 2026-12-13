package remap

import (
	"flag"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/qmk/board"
)

// Fill names the files the command line fills targets.hostLayout and targets.qmk from (-host, -board,
// -board-layout, -keyboard): what the file has is replaced for this run, and pin writes it into the file.
type Fill struct {
	Host, Board, BoardLayout, Keyboard string
	// KeymapLayout is the layout macro of a keymap.json being read (its `layout`): the default of -board-layout
	// for an info.json board, reported as cli.boardLayout. Not a flag.
	KeymapLayout string
}

// Reader reads a layout file in any format the tool reads (the command line's reader).
type Reader func(path string) (*model.Layout, *loss.Report)

// Flags registers -host and, with qmk, -board, -board-layout and -keyboard on fs.
func Flags(fs *flag.FlagSet, qmk bool) *Fill {
	f := &Fill{}
	fs.StringVar(&f.Host, "host", "", "fill targets.hostLayout from the host's layout file (.klc, .dll, .keylayout, .kbl.json, or an XKB symbols file): per character the press that types it there")
	if qmk {
		fs.StringVar(&f.Board, "board", "", "fill targets.qmk.layout, keys and via from the board's QMK info.json (keyboard.json), positions by rule positions; or take targets.qmk of a .kbl.json (and its targets.hostLayout, without -host)")
		fs.StringVar(&f.BoardLayout, "board-layout", "", "with -board: the board's layout macro (LAYOUT_<name>; default: a keymap.json input's layout, else targets.qmk.layout, else the board's only layout)")
		fs.StringVar(&f.Keyboard, "keyboard", "", "set targets.qmk.keyboard: the QMK keyboard name (its folder under keyboards/)")
	}
	return f
}

// Empty reports whether no file or value is named.
func (f *Fill) Empty() bool { return f == nil || f.Host+f.Board+f.BoardLayout+f.Keyboard == "" }

// Apply fills l (changed in place) and reports what it took from where; false when a file cannot be read (the
// report says why).
func (f *Fill) Apply(l *model.Layout, read Reader, r *loss.Report) bool {
	if f.Empty() {
		return true
	}
	if f.Host != "" {
		host, hr := read(f.Host)
		if host == nil || hr.HasErrors() {
			for _, e := range hr.Entries {
				if e.Severity == loss.Error {
					r.Append(e)
				}
			}
			r.Errorf("io.host", loss.Where{File: f.Host}, "-host: the host layout was not read")
			return false
		}
		h := HostTable(host)
		if len(h.Characters) == 0 {
			r.Errorf("io.host", loss.Where{File: f.Host}, "-host: the layout types no character in one press")
			return false
		}
		targets(l).HostLayout = h
		r.Infof("cli.host", loss.Where{Path: "/targets/hostLayout"}, "targets.hostLayout from %s: %d characters", filepath.Base(f.Host), len(h.Characters))
	}
	switch {
	case f.Board != "" && strings.HasSuffix(strings.ToLower(f.Board), ".kbl.json"):
		src, sr := read(f.Board)
		if src == nil || sr.HasErrors() || src.Targets == nil || src.Targets.QMK == nil {
			r.Errorf("io.board", loss.Where{File: f.Board}, "-board: the file was not read or has no targets.qmk")
			return false
		}
		q := *src.Targets.QMK
		q.OnLoss = nil
		if t := targets(l).QMK; t != nil {
			q.OnLoss = t.OnLoss
		}
		targets(l).QMK = &q
		if f.Host == "" && src.Targets.HostLayout != nil {
			targets(l).HostLayout = src.Targets.HostLayout
		}
		for _, k := range q.Keys {
			if k != nil && k.Position != "" {
				if _, ok := l.Positions[k.Position]; !ok {
					if l.Positions == nil {
						l.Positions = map[string]*model.Position{}
					}
					l.Positions[k.Position] = &model.Position{}
				}
			}
		}
		r.Infof("cli.board", loss.Where{Path: "/targets/qmk"}, "targets.qmk (and targets.hostLayout, without -host) from %s", filepath.Base(f.Board))
	case f.Board != "":
		data, err := os.ReadFile(f.Board)
		if err != nil {
			r.Errorf("io.read", loss.Where{File: f.Board}, "%v", err)
			return false
		}
		name := f.BoardLayout
		fromKeymap := false
		if name == "" && f.KeymapLayout != "" {
			name, fromKeymap = f.KeymapLayout, true
		} else if name == "" && l.Targets != nil && l.Targets.QMK != nil {
			name = l.Targets.QMK.Layout
		}
		b, err := board.Read(data, name)
		if err != nil && fromKeymap {
			// the keymap names a layout the board lists under another name (an alias): its only layout still fits
			if b2, err2 := board.Read(data, ""); err2 == nil {
				b, err, fromKeymap = b2, nil, false
			}
		}
		if fromKeymap && err == nil {
			r.Infof("cli.boardLayout", loss.Where{Path: "/targets/qmk/layout"}, "targets.qmk.layout %s: the keymap.json's layout (default of -board-layout)", name)
		}
		if err != nil {
			r.Errorf("io.board", loss.Where{File: f.Board}, "-board: %v", err)
			return false
		}
		board.Fill(l, b, "", r)
		r.Infof("cli.board", loss.Where{Path: "/targets/qmk"}, "targets.qmk.layout %s and %d keys from %s", b.Layout, len(b.Keys), filepath.Base(f.Board))
	case f.BoardLayout != "":
		r.Errorf("io.board", loss.Where{}, "-board-layout names a layout of the board -board names; give -board too")
		return false
	}
	if f.Keyboard != "" {
		if !board.KeyboardRE.MatchString(f.Keyboard) {
			r.Errorf("io.board", loss.Where{}, "-keyboard %q is not a QMK keyboard name (letters, digits and _ . / + -, at most 250)", f.Keyboard)
			return false
		}
		q := targets(l).QMK
		if q == nil {
			q = &model.QMKTarget{}
		} else {
			c := *q
			q = &c
		}
		q.Keyboard = f.Keyboard
		targets(l).QMK = q
		r.Infof("cli.board", loss.Where{Path: "/targets/qmk/keyboard"}, "targets.qmk.keyboard %s from -keyboard", f.Keyboard)
	}
	return true
}

func targets(l *model.Layout) *model.Targets {
	if l.Targets == nil {
		l.Targets = &model.Targets{}
	}
	return l.Targets
}
