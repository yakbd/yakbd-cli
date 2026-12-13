// Package build is the kanata target's build (kbl-spec targets/kanata.md): one Kanata configuration file (.kbd) that
// remaps the keys the hardware layers bind, by the pins of targets.kanata and its default rules, the characters sent
// as the chords of the host presses of targets.hostLayout (package remap).
package build

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/kanata/keyname"
	"github.com/yakbd/yakbd-cli/target/remap"
)

// Options are the build's options.
type Options struct {
	// Policy is the command line's policy, applied after the file's.
	Policy *model.OnLoss
}

// Result is a built Kanata file.
type Result struct {
	// Pins holds every value of targets.kanata, pinned or decided: Keys (the name of every position of defsrc) and
	// Layers.
	Pins *model.KanataTarget
	// Source are the positions of defsrc in order, Names their key names.
	Source, Names []string
	// Layers holds one action per key of defsrc for each layer, the base layer first.
	Layers [][]string
	// Name is the layout's name, HostName the host table's ("" for none), for the first line.
	Name, HostName string
}

// Build builds l. The result is nil when the report has errors after the file's onLoss policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	r := &loss.Report{}
	res := build(l, r)
	policy.Resolve(r, l, "kanata", opt.Policy)
	if r.HasErrors() {
		return nil, r
	}
	return res, r
}

const tp = "/targets/kanata/"

func build(l *model.Layout, r *loss.Report) *Result {
	file := &model.KanataTarget{}
	if l.Targets != nil && l.Targets.Kanata != nil {
		file = l.Targets.Kanata
	}
	pins := *file
	pins.Keys = map[string]*model.KanataKey{}
	for p, k := range file.Keys {
		pins.Keys[p] = k
	}
	noHardware := l.Hardware == nil || len(l.Hardware.Layers) == 0
	// the positions of defsrc: bound in a hardware layer, or a layer key; all table rows for a file without hardware
	// layers
	want := map[string]bool{}
	for _, p := range remap.Bound(l) {
		want[p] = true
	}
	if file.Layers != nil {
		for _, rl := range *file.Layers {
			for _, k := range rl.Keys {
				want[k] = true
			}
		}
	}
	if noHardware {
		for _, row := range keyname.Rows {
			want[row.Position] = true
		}
	}
	var order []string
	for _, row := range keyname.Rows {
		if want[row.Position] {
			order = append(order, row.Position)
			delete(want, row.Position)
		}
	}
	var rest []string
	for p := range want {
		rest = append(rest, p)
	}
	sort.Strings(rest)
	order = append(order, rest...)

	// key names (rule keyName), missing and duplicate names
	ruled := map[string]any{}
	used := map[string]string{}
	var src, names []string
	for _, p := range order {
		name := ""
		if k := file.Keys[p]; k != nil {
			name = k.Name
		} else if row, ok := keyname.ForPosition(p); ok {
			name = row.Name
			ruled[p] = name
		}
		if name == "" {
			e := remap.Lost(r, "kanata.keyNameMissing", tp+"keys", "%s has no Kanata key name (no pin, no row in the position table)", p)
			policy.Way(e, "kanata", fmt.Sprintf("targets.kanata.keys.%s.name", p), "the position is left out")
			delete(ruled, p)
			continue
		}
		if q, dup := used[name]; dup {
			e := remap.Lost(r, "kanata.keyNameDuplicate", tp+"keys/"+model.Escape(p), "%s and %s both have the Kanata key name %s", q, p, name)
			policy.Way(e, "kanata", fmt.Sprintf("targets.kanata.keys.%s.name (another name for one of them)", p), "the later position in defsrc order is left out")
			delete(ruled, p)
			continue
		}
		used[name] = p
		src = append(src, p)
		names = append(names, name)
		pins.Keys[p] = &model.KanataKey{Name: name}
	}
	if len(ruled) > 0 {
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "kanataDefault.keyName", Where: loss.Where{Path: tp + "keys"},
			Message: fmt.Sprintf("Kanata key names of %d positions from the position table", len(ruled)), Detail: map[string]any{"value": ruled}})
	}

	plan := remap.Build(l, file.Layers, src, remap.Options{Family: "kanata", HasKey: hasKey, No: "XX", Trans: "_",
		OneCharWay: "a binding of one character"}, r)
	if plan.LayersRule {
		empty := []*model.RemapLayer{}
		pins.Layers = &empty
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "kanataDefault.layers", Where: loss.Where{Path: tp + "layers"},
			Message: "no layers above the base layer: Shift, AltGr and the other modifier keys are the host's own keys", Detail: map[string]any{"value": []any{}}})
	}
	res := &Result{Pins: &pins, Source: src, Names: names, Name: l.Metadata.Name}
	if t := l.Targets; t != nil && t.HostLayout != nil {
		res.HostName = t.HostLayout.Name
	}
	res.Layers = make([][]string, len(plan.Layers)+1)
	for n := range res.Layers {
		for i, p := range src {
			c := plan.Cells[p][n]
			a := "_"
			switch c.Kind {
			case remap.Own:
				a = names[i]
			case remap.LayerKey:
				a = fmt.Sprintf("(layer-while-held layer%d)", c.Layer)
			case remap.Press:
				a = Chord(c.Stroke)
			case remap.Nothing:
				a = "XX"
			}
			res.Layers[n] = append(res.Layers[n], a)
		}
	}
	return res
}

func hasKey(p string) bool {
	_, ok := keyname.ForPosition(p)
	return ok
}

// Chord is the Kanata action of a host press (targets/kanata.md §4): the prefixes C- (ctrl), A- (alt) or RA- (altR),
// S- (shift) and M- (gui) in that order, then the host key's name in the position table.
func Chord(st *model.HostStroke) string {
	row, _ := keyname.ForPosition(st.Position)
	var b strings.Builder
	for _, m := range []struct{ mod, prefix string }{{"ctrl", "C-"}, {"alt", "A-"}, {"altR", "RA-"}, {"shift", "S-"}, {"gui", "M-"}} {
		for _, x := range st.Modifiers {
			if x == m.mod {
				b.WriteString(m.prefix)
			}
		}
	}
	b.WriteString(row.Name)
	return b.String()
}

// File writes the .kbd file (targets/kanata.md §5): the comment line, defsrc, deflayer base and one deflayer per
// built layer, UTF-8 with LF line ends.
func File(res *Result) []byte {
	var b strings.Builder
	oneLine := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	b.WriteString(";; " + oneLine(res.Name))
	if res.HostName != "" {
		b.WriteString(", for the host layout " + oneLine(res.HostName))
	}
	b.WriteString("\n(defsrc " + strings.Join(res.Names, " ") + ")\n")
	for n, layer := range res.Layers {
		name := "base"
		if n > 0 {
			name = fmt.Sprintf("layer%d", n)
		}
		b.WriteString("(deflayer " + name + " " + strings.Join(layer, " ") + ")\n")
	}
	return []byte(b.String())
}

// Pin returns l with every value a rule of the kanata target decided written into targets.kanata (targets/kanata.md
// §6): the key name of every position of defsrc, and layers ([] for rule layers); and the build's report. It is nil
// when the build fails.
func Pin(l *model.Layout, opt Options) (*model.Layout, *loss.Report) {
	res, r := Build(l, opt)
	if res == nil {
		return nil, r
	}
	out := *l
	t := model.Targets{}
	if l.Targets != nil {
		t = *l.Targets
	}
	t.Kanata = res.Pins
	out.Targets = &t
	return &out, r
}
