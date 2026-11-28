package kcm

// Meta-state bits of Android key events (android.view.KeyEvent META_*; AOSP include/android/input.h AMETA_*).
const (
	MetaShiftOn      int32 = 0x01
	MetaAltOn        int32 = 0x02
	MetaSymOn        int32 = 0x04
	MetaFunctionOn   int32 = 0x08
	MetaAltLeftOn    int32 = 0x10
	MetaAltRightOn   int32 = 0x20
	MetaShiftLeftOn  int32 = 0x40
	MetaShiftRightOn int32 = 0x80
	MetaCtrlOn       int32 = 0x1000
	MetaCtrlLeftOn   int32 = 0x2000
	MetaCtrlRightOn  int32 = 0x4000
	MetaMetaOn       int32 = 0x10000
	MetaMetaLeftOn   int32 = 0x20000
	MetaMetaRightOn  int32 = 0x40000
	MetaCapsLockOn   int32 = 0x100000
	MetaNumLockOn    int32 = 0x200000
	MetaScrollLockOn int32 = 0x400000
)

// Normalize adds the generic bit of each modifier whose left or right bit is set, as KeyEvent.normalizeMetaState
// does before a lookup.
func Normalize(m int32) int32 {
	if m&(MetaShiftLeftOn|MetaShiftRightOn) != 0 {
		m |= MetaShiftOn
	}
	if m&(MetaAltLeftOn|MetaAltRightOn) != 0 {
		m |= MetaAltOn
	}
	if m&(MetaCtrlLeftOn|MetaCtrlRightOn) != 0 {
		m |= MetaCtrlOn
	}
	if m&(MetaMetaLeftOn|MetaMetaRightOn) != 0 {
		m |= MetaMetaOn
	}
	return m
}

// Matches is the platform's test whether a behaviour for meta state beh applies to an event with meta state ev:
// the event has at least the behaviour's modifiers, and Control, Alt and Meta match exactly (a behaviour naming
// one side, or the generic bit, of a pair covers the other bits of that pair).
func Matches(ev, beh int32) bool {
	if ev&beh != beh {
		return false
	}
	const exact = MetaCtrlOn | MetaCtrlLeftOn | MetaCtrlRightOn | MetaAltOn | MetaAltLeftOn | MetaAltRightOn |
		MetaMetaOn | MetaMetaLeftOn | MetaMetaRightOn
	un := ev &^ beh & exact
	pair := func(on, l, r int32) {
		if beh&on != 0 {
			un &^= l | r
		} else if beh&(l|r) != 0 {
			un &^= on
		}
	}
	pair(MetaCtrlOn, MetaCtrlLeftOn, MetaCtrlRightOn)
	pair(MetaAltOn, MetaAltLeftOn, MetaAltRightOn)
	pair(MetaMetaOn, MetaMetaLeftOn, MetaMetaRightOn)
	return un == 0
}

// Behaviors returns the key's modifier behaviours in the order the platform tries them: the last declared first
// (it adds each one in front). Label and number lines are not behaviours.
func (k *Key) Behaviors() []MetaBehavior {
	var out []MetaBehavior
	for _, l := range k.Lines {
		for _, n := range l.Names {
			if n == "label" || n == "number" {
				continue
			}
			m, err := ParseModifier(n)
			if err != nil {
				continue
			}
			out = append([]MetaBehavior{{Meta: m, Behavior: l.Behavior}}, out...)
		}
	}
	return out
}

// MetaBehavior is one behaviour with the meta state of its property.
type MetaBehavior struct {
	Meta int32
	Behavior
}

// Lookup returns the behaviour the platform uses for the key in meta state ev (normalised first), and false when no
// behaviour applies (the key types nothing).
func (k *Key) Lookup(ev int32) (Behavior, bool) {
	ev = Normalize(ev)
	for _, b := range k.Behaviors() {
		if Matches(ev, b.Meta) {
			return b.Behavior, true
		}
	}
	return Behavior{}, false
}

// Char returns the character the key types in meta state ev (0 for nothing), as KeyCharacterMap.getCharacter does.
func (k *Key) Char(ev int32) uint16 {
	b, ok := k.Lookup(ev)
	if !ok {
		return 0
	}
	return b.Char
}

// Label returns the key's label property (0 when it has none).
func (k *Key) Label() uint16 {
	for _, l := range k.Lines {
		for _, n := range l.Names {
			if n == "label" {
				return l.Behavior.Char
			}
		}
	}
	return 0
}

// KeyByCode returns f's block for a key code label, or nil.
func (f *File) KeyByCode(kc string) *Key {
	for _, k := range f.Keys {
		if k.KeyCode == kc {
			return k
		}
	}
	return nil
}
