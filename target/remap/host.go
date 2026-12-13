package remap

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/qmk/keycode"
)

// HostStates are the host modifier sets a host table is read in, in the order they are tried: fewer modifiers
// first, AltGr before Alt and Control. Caps Lock and GUI are not read.
var HostStates = [][]string{
	{}, {"shift"}, {"altR"}, {"shift", "altR"}, {"alt"}, {"shift", "alt"},
	{"ctrl"}, {"ctrl", "shift"}, {"ctrl", "alt"}, {"ctrl", "shift", "alt"}, {"ctrl", "altR"}, {"ctrl", "shift", "altR"},
}

var hostKeyRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

// HostTable builds targets.hostLayout from the layout of a host (read from its .klc, DLL, .keylayout, XKB or
// .kbl.json file): for each state of HostStates in turn and each of its positions in the order of the qmk position
// table (then the others in code-point order), a binding that types exactly one character gives that character the
// press, unless an earlier state or position gave it one. Dead keys, strings, markers and Caps Lock states are not
// read. A .kbl.json that has targets.hostLayout gives that table as it stands. Name is the table's name: the
// layout's metadata.name.
func HostTable(host *model.Layout) *model.HostLayout {
	if t := host.Targets; t != nil && t.HostLayout != nil {
		return t.HostLayout
	}
	h := &model.HostLayout{Name: hostName(host.Metadata.Name), Characters: map[string]*model.HostStroke{}}
	var order []string
	in := map[string]bool{}
	for _, p := range Bound(host) {
		in[p] = true
	}
	for _, row := range keycode.Rows {
		if in[row.Position] {
			order = append(order, row.Position)
			delete(in, row.Position)
		}
	}
	var rest []string
	for p := range in {
		rest = append(rest, p)
	}
	sort.Strings(rest)
	order = append(order, rest...)
	for _, mods := range HostStates {
		s := StateOf(model.ModifierSet(mods))
		for _, p := range order {
			if !hostKeyRE.MatchString(p) {
				continue
			}
			out := host.Effective(host.Resolve(p, s))
			if out.DeadKey != "" || out.Markers || out.Unresolved != "" {
				continue
			}
			text := string(utf16.Decode(out.Units))
			if utf8.RuneCountInString(text) != 1 || text == string(utf8.RuneError) {
				continue
			}
			if _, done := h.Characters[text]; done {
				continue
			}
			st := &model.HostStroke{Position: p}
			if len(mods) > 0 {
				st.Modifiers = append([]string(nil), mods...)
			}
			h.Characters[text] = st
		}
	}
	return h
}

// hostName is a layout name as a host table's name: control characters left out, at most 128 characters; "" for
// none.
func hostName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	r := []rune(s)
	if len(r) > 128 {
		r = r[:128]
	}
	return string(r)
}
