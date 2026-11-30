package typing

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/transform"
)

// Report kinds of the test runner (tool diagnostics, docs/report-file.md §8).
const (
	KindFailed = "kbl.testFailed" // error: a check step does not hold
	KindNotRun = "kbl.testNotRun" // info: a test or repertoire the runner does not model
	KindTests  = "kbl.tests"      // info: how many tests ran, passed, failed and were not run
)

// notRun stops a test the runner cannot model.
type notRun string

// RunTests runs the file's `tests` (SPEC §15) on the format's model: positions by SPEC §14.1 and §9.3, keys by
// §14.4, the dead-key machine of §14.2, `transforms.simple` by §13.2 where every transform expands to literal rules
// (package transform). A failed check is an error naming the suite and test; a test that needs what the runner does
// not model (markers, reorders, backspace transforms, a long-press index, a function key other than backspace,
// space and the layer keys) is listed as not run, never as passed. Repertoires are not run. No entry at all for a
// file without tests.
func RunTests(l *model.Layout) *loss.Report {
	r := &loss.Report{}
	if len(l.Tests) == 0 {
		return r
	}
	groups, why := simpleRules(l)
	var ran, failed, skipped int
	for fi, tf := range l.Tests {
		for ri, rep := range tf.Repertoires {
			r.Infof(KindNotRun, loss.Where{Path: fmt.Sprintf("/tests/%d/repertoires/%d", fi, ri)},
				"repertoire %q: repertoires are not run", rep.Name)
		}
		for si, s := range tf.Suites {
			for ti, t := range s.Tests {
				path := fmt.Sprintf("/tests/%d/suites/%d/tests/%d", fi, si, ti)
				id := s.Name + "/" + t.Name
				if why != "" {
					r.Infof(KindNotRun, loss.Where{Path: path}, "test %q not run: %s", id, why)
					skipped++
					continue
				}
				step, got, want, nr := runTest(l, groups, t)
				switch {
				case nr != "":
					r.Infof(KindNotRun, loss.Where{Path: path}, "test %q not run: %s", id, nr)
					skipped++
				case step >= 0:
					r.Errorf(KindFailed, loss.Where{Path: fmt.Sprintf("%s/steps/%d", path, step)},
						"test %q, step %d: check wants %s, the layout types %s", id, step+1, quote(want), quote(got))
					failed++
				default:
					ran++
				}
			}
		}
	}
	r.Infof(KindTests, loss.Where{Path: "/tests"}, "tests: %d passed, %d failed, %d not run (the format's model, SPEC §14; no target build)",
		ran, failed, skipped)
	return r
}

func quote(s string) string { return fmt.Sprintf("%q", s) }

// group is one group of transforms.simple: the literal rules of each transform, in order.
type group [][]transform.Rule

// simpleRules expands transforms.simple; why says why tests cannot run (a reorder group, a transform that does not
// expand).
func simpleRules(l *model.Layout) ([]group, string) {
	if l.Transforms == nil {
		return nil, ""
	}
	var gs []group
	for _, g := range l.Transforms.Simple {
		if len(g.Reorders) > 0 {
			return nil, "reorder transforms are not modelled"
		}
		var gr group
		for _, t := range g.Transforms {
			rules, err := transform.Expand(l, t, l.Normalizes())
			if err != nil {
				return nil, fmt.Sprintf("the transform %q: %v", t.From, err)
			}
			gr = append(gr, rules)
		}
		gs = append(gs, gr)
	}
	return gs, ""
}

// runner is the state of one test: the context and the dead-key machine.
type runner struct {
	l      *model.Layout
	groups []group
	ctx    []rune
	m      *Machine
	nr     notRun
}

func (u *runner) norm(s string) string {
	if u.l.Normalizes() {
		return string(utf16.Decode(model.Output{Units: utf16.Encode([]rune(s))}.NFC().Units))
	}
	return s
}

// emit is the machine's output: the backspace action, or text into the context and then the transforms.
func (u *runner) emit(units []uint16, exact bool) {
	if len(units) == 1 && units[0] == 0x08 {
		u.backspace()
		return
	}
	if len(units) == 0 {
		return
	}
	s := string(utf16.Decode(units))
	if !exact {
		s = u.norm(s)
	}
	u.ctx = append(u.ctx, []rune(s)...)
	if u.l.Normalizes() {
		u.ctx = []rune(u.norm(string(u.ctx))) // transforms match the NFC rules of transform.Expand across emitted texts
	}
	u.transforms()
}

// transforms runs the groups of transforms.simple (SPEC §13.2): in each group the first transform with a rule
// that matches at the end of the context replaces the match (its longest matching rule).
func (u *runner) transforms() {
	for _, g := range u.groups {
		for _, rules := range g {
			best := -1
			for i, rl := range rules {
				f := []rune(rl.From)
				if len(f) == 0 || len(f) > len(u.ctx) || string(u.ctx[len(u.ctx)-len(f):]) != rl.From {
					continue
				}
				if best < 0 || len(f) > len([]rune(rules[best].From)) {
					best = i
				}
			}
			if best >= 0 {
				u.ctx = append(u.ctx[:len(u.ctx)-len([]rune(rules[best].From))], []rune(rules[best].To)...)
				break
			}
		}
	}
}

// backspace is the backspace action reaching the application (SPEC §14.3).
func (u *runner) backspace() {
	if u.l.Transforms != nil && len(u.l.Transforms.Backspace) > 0 {
		u.nr = "backspace transforms are not modelled"
		return
	}
	if len(u.ctx) > 0 {
		u.ctx = u.ctx[:len(u.ctx)-1]
	}
}

func (u *runner) input(o model.Output) {
	if o.Markers {
		u.nr = "markers are not modelled"
		return
	}
	u.m.Input(o)
}

// state is the modifier state of a hardware keystroke (SPEC §15) and whether a right Shift alone is held.
func state(l *model.Layout, k *model.Keystroke) (model.State, bool, bool) {
	var s model.State
	left, right := false, false
	for _, c := range k.Modifiers {
		switch c {
		case "shift", "shiftL":
			s.Shift, left = true, true
		case "shiftR":
			s.Shift, right = true, true
		case "ctrl", "ctrlL":
			s.CtrlL = true
		case "ctrlR":
			s.CtrlR = true
		case "alt", "altL":
			s.AltL = true
		case "altR":
			s.AltR = true
		default:
			if s.Custom == nil {
				s.Custom = map[string]bool{}
			}
			s.Custom[c] = true
		}
	}
	for _, c := range k.Locks {
		if c == "caps" {
			s.Caps = true
			continue
		}
		if s.Custom == nil {
			s.Custom = map[string]bool{}
		}
		s.Custom[c] = true
	}
	return s, left, right && !left
}

// press is a hardware keystroke (SPEC §14.1). Num Lock counts as on (a test cannot set it).
func (u *runner) press(k *model.Keystroke) {
	l := u.l
	s, shiftL, onlyR := state(l, k)
	if l.Settings != nil && l.Settings.BidiMarksOnShiftBackspace != nil && *l.Settings.BidiMarksOnShiftBackspace && s.Shift && isBackspacePos(l, k.Position) {
		mark := uint16(0x200E)
		if onlyR && !shiftL {
			mark = 0x200F
		}
		u.emit([]uint16{mark}, true) // past the machine: a pending dead key stays pending
		return
	}
	if p := l.Positions[k.Position]; p != nil && p.NumLock != nil && *p.NumLock && s.Shift {
		return // a navigation key
	}
	u.input(l.Effective(l.Resolve(k.Position, s)))
}

// isBackspacePos: the position's base-layer binding is the backspace action.
func isBackspacePos(l *model.Layout, p string) bool {
	o := l.Effective(l.Resolve(p, model.State{}))
	return len(o.Units) == 1 && o.Units[0] == 0x08
}

// key is a key keystroke (SPEC §14.4 step 3, gestures steps 4 and 5; flicks §11.1): the chosen Key's input. On
// a hardware layout it is the same text as a position that binds the key (coverage/cldr-keyboard3.md §3.7).
func (u *runner) key(k *model.Keystroke) {
	id := k.Key
	key := lookupKey(u.l, id)
	if key == nil {
		u.nr = notRun(fmt.Sprintf("the key %q is not defined", id))
		return
	}
	switch {
	case len(k.Flick) > 0:
		f := u.l.Flicks[key.FlickID]
		if f == nil {
			u.nr = notRun(fmt.Sprintf("the key %q has no flick", id))
			return
		}
		id = ""
		for _, sg := range f.Segments {
			if strings.Join(sg.Directions, " ") == strings.Join(k.Flick, " ") {
				id = sg.KeyID
				break
			}
		}
		if id == "" {
			return // a flick no segment names gives nothing
		}
	case k.LongPress != nil:
		if *k.LongPress != 0 {
			u.nr = notRun(fmt.Sprintf("long press %d (only 0, the default choice, is modelled)", *k.LongPress))
			return
		}
		if id = key.LongPressDefaultKeyID; id == "" {
			u.nr = notRun(fmt.Sprintf("long press 0 on the key %q, which has no longPressDefaultKeyId", k.Key))
			return
		}
	case k.TapCount >= 2:
		if k.TapCount-2 >= len(key.MultiTapKeyIDs) {
			u.nr = notRun(fmt.Sprintf("tap count %d is beyond the key's multi-taps", k.TapCount))
			return
		}
		id = key.MultiTapKeyIDs[k.TapCount-2]
	}
	if key = lookupKey(u.l, id); key == nil {
		u.nr = notRun(fmt.Sprintf("the key %q is not defined", id))
		return
	}
	if key.Output == nil && key.DeadKey == "" {
		switch key.Function {
		case "backspace":
			u.input(model.Output{Units: []uint16{0x08}})
		case "space":
			u.input(model.Output{Units: []uint16{' '}})
		case "", "shift", "capsLock":
		default:
			u.nr = notRun(fmt.Sprintf("the function %q is not modelled", key.Function))
		}
		return
	}
	u.input(u.l.Effective(&model.Binding{Kind: model.BindKey, Key: id}))
}

func lookupKey(l *model.Layout, id string) *model.Key {
	if k := l.Keys[id]; k != nil {
		return k
	}
	if k, ok := model.ImpliedKey(id); ok {
		return k
	}
	return nil
}

// runTest runs one test. It returns the index of the first failing step (-1: passed) with the text there and the
// text wanted, or why it was not run.
func runTest(l *model.Layout, groups []group, t *model.Test) (int, string, string, notRun) {
	u := &runner{l: l, groups: groups}
	u.m = &Machine{L: l, Emit: u.emit}
	if t.StartContext != nil {
		u.ctx = []rune(*t.StartContext)
	}
	for i, st := range t.Steps {
		switch {
		case st.Keystroke != nil && st.Keystroke.Position != "":
			u.press(st.Keystroke)
		case st.Keystroke != nil:
			u.key(st.Keystroke)
		case st.Emit != nil:
			u.input(model.Output{Units: utf16.Encode([]rune(*st.Emit))})
		case st.Backspace:
			u.input(model.Output{Units: []uint16{0x08}})
		case st.Check != nil:
			got, want := string(u.ctx), *st.Check
			if u.l.Normalizes() {
				got, want = u.norm(got), u.norm(want)
			}
			if u.nr == "" && got != want {
				return i, got, want, ""
			}
		}
		if u.nr != "" {
			return -1, "", "", u.nr
		}
	}
	return -1, "", "", ""
}
