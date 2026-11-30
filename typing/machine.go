// Package typing types on a layout by the format's own event model (SPEC §14): positions or keys in, text out,
// with no target build in between. It holds the one dead-key machine of SPEC §14.2 that the tool uses outside the
// targets' native forms, and the runner of a file's own `tests` (SPEC §15), which `yakbd validate` uses.
package typing

import (
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/model"
)

// Machine is the dead-key machine of SPEC §14.2. Emit receives every text the machine emits, in order (exact for
// CodeUnits, which are never normalised).
type Machine struct {
	L       *model.Layout
	Emit    func(units []uint16, exact bool)
	Pending string // the pending dead key, "" for none
}

func (m *Machine) spacing(id string) []uint16 {
	if dk := m.L.DeadKeys[id]; dk != nil {
		return dk.Spacing.UTF16()
	}
	return nil
}

// sameText compares an entry's base with an input text as the builds do: in NFC when the layout normalises.
func (m *Machine) sameText(base model.Value, units []uint16, exact bool) bool {
	b := model.Output{Units: base.UTF16(), Exact: base.Kind == model.ValueUnits}
	o := model.Output{Units: units, Exact: exact}
	if m.L.Normalizes() {
		if !b.Exact {
			b = b.NFC()
		}
		if !o.Exact {
			o = o.NFC()
		}
	}
	return string(utf16.Decode(b.Units)) == string(utf16.Decode(o.Units))
}

// Input feeds one input (a text or a dead key; nothing does nothing) to the machine.
func (m *Machine) Input(o model.Output) {
	if o.None() {
		return
	}
	if m.Pending == "" {
		if o.DeadKey != "" {
			m.Pending = o.DeadKey
		} else {
			m.Emit(o.Units, o.Exact)
		}
		return
	}
	dk := m.L.DeadKeys[m.Pending]
	if dk == nil { // an undefined dead key (a check error elsewhere): it gives nothing
		m.Pending = ""
		m.Input(o)
		return
	}
	var entry *model.DeadKeyEntry
	for i := range dk.Entries {
		e := &dk.Entries[i]
		if o.DeadKey != "" && e.Base.Kind == model.ValueDeadKey && e.Base.DeadKey == o.DeadKey ||
			o.DeadKey == "" && e.Base.Kind != model.ValueDeadKey && m.sameText(e.Base, o.Units, o.Exact) {
			entry = e
			break
		}
	}
	if entry != nil {
		if entry.Result.Kind == model.ValueDeadKey {
			m.Pending = entry.Result.DeadKey
		} else {
			m.Pending = ""
			m.Emit(entry.Result.UTF16(), entry.Result.Kind == model.ValueUnits)
		}
		return
	}
	t := o.Units
	if o.DeadKey != "" {
		t = m.spacing(o.DeadKey)
	}
	old := m.Pending
	m.Pending = ""
	switch dk.NoMatch {
	case "emitText":
		m.Emit(t, false)
	case "emitSpacing":
		m.Emit(m.spacing(old), false)
	case "emitNothing":
	default: // emitBoth
		m.Emit(m.spacing(old), false)
		m.Emit(t, false)
	}
}

// Stroke is one hardware key press: a position in a modifier state.
type Stroke struct {
	Pos   string
	State model.State
}

// Type types strokes and returns the text emitted (markers dropped, each emitted text NFC per
// settings.normalization, a dead key still pending at the end emits nothing). U+0008 is text here, not the
// backspace action.
func Type(l *model.Layout, strokes []Stroke) string {
	var out []uint16
	m := &Machine{L: l, Emit: func(u []uint16, exact bool) {
		if l.Normalizes() && !exact {
			u = model.Output{Units: u}.NFC().Units
		}
		out = append(out, u...)
	}}
	for _, s := range strokes {
		m.Input(l.Effective(l.Resolve(s.Pos, s.State)))
	}
	return string(utf16.Decode(out))
}
