// Package kmn reads and writes Keyman keyboard sources (`.kmn`): the stores, the begin statements, the groups
// and their rules, as a syntax tree. It knows the language's syntax (Keyman's language reference, help.keyman.com
// developer/language) but not what a rule means: convert/kmnkbl turns the tree into a layout and back (kbl-spec
// coverage/kmn.md).
package kmn

import "strings"

// File is one keyboard source.
type File struct {
	Stores []*Store
	Begins []*Begin
	Groups []*Group
}

// Store is a store statement, `store(name) items` (System: `store(&name)`), or a legacy header line
// (`NAME "x"`), kept as the system store of that name.
type Store struct {
	Name   string
	System bool
	Items  []Item
	Line   int
}

// Begin is `begin [mode] > use(group)`; Mode is lower case ("unicode", "ansi", "newcontext", "postkeystroke").
type Begin struct {
	Mode  string
	Group string
	Line  int
}

// Group is a group with its rules, in file order.
type Group struct {
	Name      string
	UsingKeys bool
	ReadOnly  bool
	Rules     []*Rule
	Line      int
}

// RuleKind tells a rule from the match and nomatch rules of a group.
type RuleKind int

const (
	RuleNormal RuleKind = iota
	RuleMatch
	RuleNoMatch
)

// Rule is `context [+ key] > output`. Key is nil for a rule without `+` (a context-only rule, or a match or
// nomatch rule).
type Rule struct {
	Kind    RuleKind
	Context []Item
	Key     *Item
	Output  []Item
	Line    int
}

// ItemKind is the kind of one item of a store, context, key or output.
type ItemKind int

const (
	// ItemText is literal text: a quoted string or a character code (U+xxxx, dNN, xNN, octal).
	ItemText ItemKind = iota
	// ItemConst is a named constant, `$name`.
	ItemConst
	// ItemVKey is a virtual key, `[MODS KEY]`.
	ItemVKey
	// ItemFunc is a statement with arguments, `name(args)`: any, index, notany, deadkey/dk, outs, use, call,
	// set, reset, save, if, platform, baselayout, layer, context(n).
	ItemFunc
	// ItemWord is a statement without arguments: nul, beep, context, return, or another bare word.
	ItemWord
)

// Item is one item.
type Item struct {
	Kind ItemKind
	// Text: the characters (ItemText); the name (ItemConst); the lower-case word or statement name (ItemWord,
	// ItemFunc).
	Text string
	// Args are a statement's arguments, trimmed, as written (ItemFunc).
	Args []string
	// Mods are a virtual key's modifier names, upper case, as written in order (ItemVKey).
	Mods []string
	// Key is a virtual key's code as written (K_A, T_x, U_0061, C01) or, when KeyChar is set, empty (ItemVKey).
	Key string
	// KeyChar is the character of a virtual character key, `['a']` (ItemVKey).
	KeyChar string
	// Quoted records how literal text was written: '\'' or '"' for a quoted string, 0 for a character code.
	Quoted byte
}

// Func is the statement name with the deadkey alias resolved: "dk" for deadkey and dk.
func (it Item) Func() string {
	if it.Kind != ItemFunc {
		return ""
	}
	if it.Text == "deadkey" {
		return "dk"
	}
	return it.Text
}

// Arg returns argument i, or "".
func (it Item) Arg(i int) string {
	if i < len(it.Args) {
		return it.Args[i]
	}
	return ""
}

// Store returns the store of a name (case-insensitive, as Keyman's compiler), or nil. System names are given
// without '&'.
func (f *File) Store(name string, system bool) *Store {
	for _, s := range f.Stores {
		if s.System == system && strings.EqualFold(s.Name, name) {
			return s
		}
	}
	return nil
}

// SystemText returns the literal text of a system store (its text items joined), and whether it exists.
func (f *File) SystemText(name string) (string, bool) {
	s := f.Store(name, true)
	if s == nil {
		return "", false
	}
	var b strings.Builder
	for _, it := range s.Items {
		if it.Kind == ItemText {
			b.WriteString(it.Text)
		}
	}
	return b.String(), true
}

// Group returns the group of a name (case-insensitive), or nil.
func (f *File) Group(name string) *Group {
	for _, g := range f.Groups {
		if strings.EqualFold(g.Name, name) {
			return g
		}
	}
	return nil
}

// Begin returns the begin statement of a mode, or nil.
func (f *File) Begin(mode string) *Begin {
	for _, b := range f.Begins {
		if b.Mode == mode {
			return b
		}
	}
	return nil
}
