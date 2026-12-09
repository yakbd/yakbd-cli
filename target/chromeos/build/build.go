// Package build turns a format-neutral layout (model.Layout) into a ChromeOS input method: the data the fixed
// runtime of package runtime reads (layout.js) and the extension's manifest. It follows the pins of
// targets.chromeos and, where the file is silent, the default rules of the kbl specification's
// targets/chromeos.md; every value a default rule decides is a `chromeosDefault.<rule>` entry and is kept in
// Result.Pins for `pin`. Everything the runtime cannot do is reported with the loss kinds of SPEC §17.3.
package build

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/internal/unicode/norm"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/chromeos/code"
	"github.com/yakbd/yakbd-cli/target/postable"
	"github.com/yakbd/yakbd-cli/target/xkb/build"
	"github.com/yakbd/yakbd-cli/transform"
)

// Options of a build.
type Options struct {
	// Policy, if set, is applied after the file's onLoss policies (for example the command line's -strict-defaults).
	Policy *model.OnLoss
}

// The bits of a state mask, as the runtime computes them (targets/chromeos.md §3); custom component i is
// CustomBit << i.
const (
	Shift     = 1
	Caps      = 2
	CtrlL     = 4
	CtrlR     = 8
	AltL      = 16
	AltR      = 32
	CustomBit = 64
	// MaxCustom is the most custom components a build compiles.
	MaxCustom = 4
)

// Value is what a key does in one state, as the runtime reads it: exactly one member is set.
type Value struct {
	Text      string `json:"t,omitempty"`
	Dead      string `json:"d,omitempty"`
	Backspace bool   `json:"b,omitempty"` // the backspace action
	Pass      string `json:"p,omitempty"` // a control character passed through on its own key
}

// Custom is one custom component the runtime tracks.
type Custom struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"`
	Bit   int      `json:"bit"`
	Codes []string `json:"codes"`
}

// DeadKey is one dead key of the data.
type DeadKey struct {
	Spacing string      `json:"s"`
	Display string      `json:"show,omitempty"`
	NoMatch string      `json:"nm"`
	Entries []DeadEntry `json:"e"`
}

// DeadEntry is one entry: base and result are Values with Text or Dead set.
type DeadEntry struct {
	Base   Value `json:"b"`
	Result Value `json:"r"`
}

// Rule is one literal transform rule.
type Rule struct {
	From string `json:"f"`
	To   string `json:"t"`
}

// Data is the layout as the runtime reads it (layout.js); its form is the tool's (targets/chromeos.md §5).
type Data struct {
	Format int `json:"format"`
	// Keys maps a code to its values per state mask (decimal) as an index into Values; a state without an entry
	// types nothing.
	Keys           map[string]map[string]int `json:"keys"`
	Values         []Value                   `json:"values"`
	Owned          []string                  `json:"owned"`
	Customs        []Custom                  `json:"customs"`
	NumLock        []string                  `json:"numLock"`
	Bidi           bool                      `json:"bidi"`
	BackspaceCodes []string                  `json:"backspaceCodes"`
	DeadKeys       map[string]DeadKey        `json:"deadKeys"`
	Simple         [][][]Rule                `json:"simple"`
	BackspaceRules [][][]Rule                `json:"backspace"`
}

// Result is a built layout.
type Result struct {
	Pins *model.ChromeOSTarget
	Data *Data
	// Codes maps each built position to its code; Positions are the built positions in table order.
	Codes     map[string]string
	Positions []string
	// Masks are the state masks the layout's layers can reach (for the expectations).
	Masks []int
}

// Build builds l. The result is nil when the report has errors after the file's onLoss policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	b := &builder{l: l, r: &loss.Report{}, file: &model.ChromeOSTarget{}, pin: &model.ChromeOSTarget{}}
	if l.Targets != nil && l.Targets.ChromeOS != nil {
		b.file = l.Targets.ChromeOS
	}
	res := b.run()
	policy.Resolve(b.r, l, "chromeos", opt.Policy)
	if b.r.HasErrors() || res == nil {
		return nil, b.r
	}
	return res, b.r
}

// Pin returns a copy of l with every value of targets.chromeos a build decides written into the file.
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
	p := *res.Pins
	if l.Targets != nil && l.Targets.ChromeOS != nil {
		p.OnLoss = l.Targets.ChromeOS.OnLoss
	}
	t.ChromeOS = &p
	out.Targets = &t
	return &out, r
}

type builder struct {
	l         *model.Layout
	r         *loss.Report
	file, pin *model.ChromeOSTarget
	wide      *model.Layout
	customs   []string // the compiled custom components, sorted
	seen      map[string]bool
}

const tp = "/targets/chromeos/"

func (b *builder) lost(kind, path, format string, args ...any) *loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	b.r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{Path: path},
		Message: fmt.Sprintf(format, args...)})
	return &b.r.Entries[len(b.r.Entries)-1]
}

func (b *builder) once(key string) bool {
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	if b.seen[key] {
		return false
	}
	b.seen[key] = true
	return true
}

func (b *builder) defaulted(rule, path string, value any, format string, args ...any) {
	b.r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "chromeosDefault." + rule,
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

func (b *builder) run() *Result {
	b.drops()
	if b.l.Hardware == nil || len(b.l.Hardware.Layers) == 0 {
		policy.Way(b.lost("chromeos.noHardwareLayers", "/hardware", "the file has no hardware layers: a ChromeOS input method types a physical keyboard"),
			"chromeos", "hardware layers", "the input method has no key handlers, so its systemLayout types every key")
		l := *b.l
		l.Hardware = &model.Hardware{}
		b.l = &l
	}
	b.names()
	b.layers()
	res := &Result{Pins: b.pin, Data: &Data{Format: 1, Keys: map[string]map[string]int{}, DeadKeys: map[string]DeadKey{},
		Owned: []string{}, Customs: []Custom{}, NumLock: []string{}, BackspaceCodes: []string{},
		Simple: [][][]Rule{}, BackspaceRules: [][][]Rule{}}}
	b.positions(res)
	b.keys(res)
	b.deadKeys(res)
	b.transforms(res)
	b.shortcuts(res)
	return res
}

// drops reports the general data a ChromeOS input method has no place for (targets/chromeos.md §7).
func (b *builder) drops() {
	l := b.l
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		b.lost("general.touchDropped", "/touch", "touch layouts and gestures are not part of a ChromeOS input method (no input_view is built)")
	} else {
		for _, id := range sortedKeys(l.Keys) {
			if k := l.Keys[id]; len(k.LongPressKeyIDs) > 0 || len(k.MultiTapKeyIDs) > 0 {
				b.lost("general.touchDropped", "/keys/"+model.Escape(id), "long-press and multi-tap choices are not part of a ChromeOS input method")
				break
			}
		}
	}
	if l.Displays != nil {
		b.lost("general.displayDropped", "/displays", "displays are not part of a ChromeOS input method")
	}
	if len(l.Tests) > 0 {
		b.lost("general.testsDropped", "/tests", "tests are not part of a ChromeOS input method")
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		b.lost("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of a ChromeOS input method")
	}
	m := l.Metadata
	if len(m.Locales) > 0 || len(m.Authors) > 0 || m.Attribution != "" || m.LayoutPattern != "" || m.Indicator != "" ||
		m.License != "" || m.Copyright != "" || m.Organization != "" || m.Draft != "" || m.Provenance != nil {
		b.lost("general.metadataDropped", "/metadata", "metadata beyond the name, description and version is not part of a ChromeOS input method")
	}
	if s := l.Settings; s != nil && s.CapsLockOffBy == "shift" {
		b.lost("chromeos.settingNotCompiled", "/settings/capsLockOffBy", "Shift turning Caps Lock off is not compiled: Caps Lock is the system's")
	}
	if l.Normalizes() {
		b.lost("general.normalizationNotApplied", "/settings/normalization", "each text is NFC-normalised at build time; text that several keystrokes make together is not")
	}
}

var (
	versionRE = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}`)
	langRE    = regexp.MustCompile(`^[A-Za-z]{2,8}$`)
)

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// names are the rules name, engineId, version, language, description and systemLayout.
func (b *builder) names() {
	f, p, m := b.file, b.pin, b.l.Metadata
	if p.Name = f.Name; p.Name == "" {
		p.Name = cut(m.Name, 75)
		b.defaulted("name", tp+"name", p.Name, "the extension's name from metadata.name")
	}
	if p.EngineID = f.EngineID; p.EngineID == "" {
		p.EngineID = "yakbd-" + build.Slug(m.ID)
		if len(p.EngineID) > 64 {
			p.EngineID = strings.TrimRight(p.EngineID[:64], "-")
		}
		b.defaulted("engineId", tp+"engineId", p.EngineID, "the input component's id from metadata.id")
	}
	if p.Version = f.Version; p.Version == "" {
		p.Version = DefaultVersion(m.Version)
		b.defaulted("version", tp+"version", p.Version, "the manifest version from metadata.version")
	}
	if p.Language = f.Language; p.Language == "" {
		lang, _, _ := strings.Cut(m.ID, "-")
		p.Language = strings.ToLower(lang)
		if !langRE.MatchString(p.Language) {
			p.Language = "und"
		}
		b.defaulted("language", tp+"language", p.Language, "the input component's language from metadata.id")
	}
	if p.Description = f.Description; p.Description == "" {
		d := m.Description
		if d == "" {
			d = m.Name
		}
		p.Description = cut(d, 132)
		b.defaulted("description", tp+"description", p.Description, "the manifest description from the metadata")
	}
	if p.SystemLayout = f.SystemLayout; p.SystemLayout == "" {
		p.SystemLayout = "us"
		b.defaulted("systemLayout", tp+"systemLayout", "us", "the system layout under the input method (shortcuts and the keys the layout leaves alone)")
	}
}

// DefaultVersion is rule version: the leading a, a.b, a.b.c or a.b.c.d digits of a metadata version when each is
// 0-65535 without a leading zero and not all are 0; "1.0" otherwise.
func DefaultVersion(v string) string {
	s := versionRE.FindString(v)
	if s == "" {
		return "1.0"
	}
	nonzero := false
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n > 65535 || len(part) > 1 && part[0] == '0' {
			return "1.0"
		}
		nonzero = nonzero || n != 0
	}
	if !nonzero {
		return "1.0"
	}
	return s
}

// layers keeps the modifier sets the runtime can compute: built-in components and at most MaxCustom custom ones.
func (b *builder) layers() {
	used := map[string]bool{}
	for _, layer := range b.l.Hardware.Layers {
		for _, m := range layer.Modifiers {
			for _, c := range m {
				if !model.Builtin[c] {
					used[c] = true
				}
			}
		}
	}
	all := sortedKeys(used)
	keep := map[string]bool{}
	for i, c := range all {
		if i < MaxCustom {
			b.customs = append(b.customs, c)
			keep[c] = true
		}
	}
	w := *b.l
	w.Hardware = &model.Hardware{}
	for i, layer := range b.l.Hardware.Layers {
		var sets []model.ModifierSet
		for j, m := range layer.Modifiers {
			ok := true
			for _, c := range m {
				if !model.Builtin[c] && !keep[c] {
					b.lost("chromeos.modifierUnmapped", fmt.Sprintf("/hardware/layers/%d/modifiers/%d", i, j), "the modifier set needs %q, a custom component beyond the %d the runtime tracks (left out)", c, MaxCustom)
					ok = false
					break
				}
			}
			if ok {
				sets = append(sets, m)
			}
		}
		if len(sets) > 0 {
			nl := *layer
			nl.Modifiers = sets
			w.Hardware.Layers = append(w.Hardware.Layers, &nl)
		}
	}
	b.wide = &w
}

// positions are the bound positions of the kept layers and the custom components' positions; rule code.
func (b *builder) positions(res *Result) {
	used := map[string]bool{}
	for _, layer := range b.wide.Hardware.Layers {
		for p := range layer.Bindings {
			used[p] = true
		}
	}
	for _, c := range b.customs {
		if cm := b.l.CustomModifiers[c]; cm != nil {
			for _, p := range cm.Positions {
				used[p] = true
			}
		}
	}
	idx := map[string]int{}
	for i, r := range code.Rows {
		idx[r.Position] = i
	}
	ps := sortedKeys(used)
	sort.SliceStable(ps, func(i, j int) bool {
		a, aok := idx[ps[i]]
		c, cok := idx[ps[j]]
		if aok != cok {
			return aok
		}
		return aok && a < c
	})
	res.Codes = map[string]string{}
	byCode := map[string]string{}
	var fromRule []string
	pins := map[string]*model.ChromeOSKey{}
	for _, p := range ps {
		c := ""
		if k := b.file.Keys[p]; k != nil && k.Code != "" {
			c = k.Code
		} else if r, ok := code.ForPosition(p); ok {
			c = r.Code
			fromRule = append(fromRule, p)
		} else if postable.Known(p) {
			b.lost("chromeos.positionWithoutCode", "/positions/"+model.Escape(p), "ChromeOS reports no code for the position %s: its bindings are left out (pin targets.chromeos.keys.%s.code to build them)", p, p)
			continue
		} else {
			b.lost("chromeos.codeMissing", "/positions/"+model.Escape(p), "the position %s has no DOM code: pin targets.chromeos.keys.%s.code", p, p)
			continue
		}
		if other, dup := byCode[c]; dup {
			b.lost("chromeos.codeDuplicate", tp+"keys/"+model.Escape(p), "the positions %s and %s have the same code %s", other, p, c)
			continue
		}
		byCode[c] = p
		res.Codes[p] = c
		res.Positions = append(res.Positions, p)
		pins[p] = &model.ChromeOSKey{Code: c}
	}
	if len(fromRule) > 0 {
		v := map[string]string{}
		for _, p := range fromRule {
			v[p] = res.Codes[p]
		}
		b.defaulted("code", tp+"keys", v, "DOM codes of %d positions from the position table", len(fromRule))
	}
	if len(pins) > 0 {
		b.pin.Keys = pins
	}
	for i, c := range b.customs {
		cm := b.l.CustomModifiers[c]
		if cm == nil {
			continue
		}
		cu := Custom{Name: c, Kind: cm.Kind, Bit: CustomBit << i, Codes: []string{}}
		for _, p := range cm.Positions {
			if k, ok := res.Codes[p]; ok {
				cu.Codes = append(cu.Codes, k)
			}
		}
		res.Data.Customs = append(res.Data.Customs, cu)
	}
}

// Named reports whether a layer names state s in a modifier set (["other"] does not count), directly or through
// the Caps Lock fallback: the states with Control or Alt the runtime types in (targets/chromeos.md §3).
func Named(l *model.Layout, s model.State) bool {
	return l.Layer(s) != nil || s.Caps && l.CapsLockFallback() && l.Layer(s.WithCaps(false)) != nil
}

// State is the modifier state of a mask.
func (b *builder) State(mask int) model.State {
	return StateOf(mask, b.customs)
}

// StateOf is the modifier state of a mask with the given custom components.
func StateOf(mask int, customs []string) model.State {
	s := model.State{Shift: mask&Shift != 0, Caps: mask&Caps != 0, CtrlL: mask&CtrlL != 0, CtrlR: mask&CtrlR != 0,
		AltL: mask&AltL != 0, AltR: mask&AltR != 0, Custom: map[string]bool{}}
	for i, c := range customs {
		if mask&(CustomBit<<i) != 0 {
			s.Custom[c] = true
		}
	}
	return s
}

var controlKeys = map[string]string{"\r": "Enter NumpadEnter", "\n": "Enter NumpadEnter", "\t": "Tab", "\x1b": "Escape", "\x7f": "Backspace"}

// keys fills Keys, Values, Owned, NumLock and the bidi data: resolve (SPEC §9.3) for every built position
// in every state mask.
func (b *builder) keys(res *Result) {
	d := res.Data
	n := 1 << (6 + len(b.customs))
	custom := map[string]bool{}
	for _, c := range b.customs {
		if cm := b.l.CustomModifiers[c]; cm != nil {
			for _, p := range cm.Positions {
				custom[p] = true
			}
		}
	}
	reach := map[int]bool{}
	for m := 0; m < n; m++ {
		s := b.State(m)
		if Named(b.wide, s) {
			reach[m] = true
		}
	}
	for m := range reach {
		res.Masks = append(res.Masks, m)
	}
	sort.Ints(res.Masks)
	valueIdx := map[Value]int{}
	for _, p := range res.Positions {
		if custom[p] {
			continue
		}
		c := res.Codes[p]
		d.Owned = append(d.Owned, c)
		if pos := b.l.Positions[p]; pos != nil && pos.NumLock != nil && *pos.NumLock {
			d.NumLock = append(d.NumLock, c)
		}
		vals := map[string]int{}
		for m := 0; m < n; m++ {
			v, ok := b.value(p, c, m)
			if !ok {
				continue
			}
			i, have := valueIdx[v]
			if !have {
				i = len(d.Values)
				valueIdx[v] = i
				d.Values = append(d.Values, v)
			}
			vals[strconv.Itoa(m)] = i
		}
		if len(vals) > 0 {
			d.Keys[c] = vals
		}
		if v, ok := b.value(p, c, 0); ok && v.Backspace {
			d.BackspaceCodes = append(d.BackspaceCodes, c)
		}
	}
	d.Bidi = b.l.Settings != nil && b.l.Settings.BidiMarksOnShiftBackspace != nil && *b.l.Settings.BidiMarksOnShiftBackspace
}

// value is what position p (code c) does in mask m; false for nothing.
func (b *builder) value(p, c string, m int) (Value, bool) {
	if m&(CtrlL|CtrlR|AltL|AltR) != 0 && !Named(b.wide, b.State(m)) {
		return Value{}, false // a shortcut: only a layer that names the state types with Control or Alt
	}
	o := b.wide.Effective(b.wide.Resolve(p, b.State(m)))
	if o.Markers && b.once("marker:"+p) {
		b.lost("chromeos.markerNotCompiled", "/positions/"+model.Escape(p), "markers of %s are not compiled", p)
	}
	if o.DeadKey != "" {
		if b.l.DeadKeys[o.DeadKey] == nil {
			return Value{}, false
		}
		return Value{Dead: o.DeadKey}, true
	}
	if len(o.Units) == 0 {
		return Value{}, false
	}
	t, ok := b.text(o, "/positions/"+model.Escape(p))
	if !ok {
		return Value{}, false
	}
	switch {
	case t == "\b":
		return Value{Backspace: true}, true
	case controlKeys[t] != "" && strings.Contains(" "+controlKeys[t]+" ", " "+c+" "):
		return Value{Pass: t}, true
	case hasControl(t) && m&(CtrlL|CtrlR) != 0 && utf8.RuneCountInString(t) == 1:
		return Value{}, false // a Control shortcut: passed through to the system (targets/chromeos.md §3)
	case hasControl(t):
		if b.once("control:" + p) {
			b.lost("chromeos.controlCharacterDropped", "/positions/"+model.Escape(p), "an output of %s has a control character (%q): built as nothing", p, t)
		}
		return Value{}, false
	}
	return Value{Text: t}, true
}

// text is an output as text, NFC-normalised when the file says so; false for units that are not text.
func (b *builder) text(o model.Output, path string) (string, bool) {
	if b.l.Normalizes() {
		n := o.NFC()
		if string(utf16.Decode(n.Units)) != string(utf16.Decode(o.Units)) && b.once("nfc:"+path+string(utf16.Decode(o.Units))) {
			b.lost("general.outputNormalized", path, "an output is NFC-normalised")
		}
		o = n
	}
	t, ok := unitsText(o.Units)
	if !ok && b.once("units:"+path) {
		b.lost("chromeos.outputUnencodable", path, "an output that is not text (a lone surrogate): built as nothing")
	}
	return t, ok
}

func hasControl(t string) bool {
	for _, r := range t {
		if r < 0x20 || r >= 0x7f && r < 0xa0 {
			return true
		}
	}
	return false
}

// unitsText is the text of UTF-16 units; false when they hold a lone surrogate.
func unitsText(u []uint16) (string, bool) {
	r := utf16.Decode(u)
	if !slicesEqual(utf16.Encode(r), u) {
		return "", false
	}
	s := string(r)
	return s, utf8.ValidString(s)
}

func slicesEqual(a, b []uint16) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// deadKeys copies every dead key with its entries, values NFC-normalised when the file says so.
func (b *builder) deadKeys(res *Result) {
	for _, id := range sortedKeys(b.l.DeadKeys) {
		dk := b.l.DeadKeys[id]
		path := "/deadKeys/" + model.Escape(id)
		out := DeadKey{NoMatch: dk.NoMatch, Entries: []DeadEntry{}}
		if out.NoMatch == "" {
			out.NoMatch = "emitBoth"
		}
		sp := dk.Spacing
		if b.l.Normalizes() {
			sp = sp.NFC()
		}
		out.Spacing = sp.Text
		if sp.Units != nil {
			out.Spacing, _ = unitsText(sp.Units)
		}
		if dk.Display != nil {
			o := b.l.Effective(&model.Binding{Kind: model.BindOutput, Output: *dk.Display})
			out.Display, _ = unitsText(o.Units)
		}
		val := func(v model.Value) (Value, bool) {
			switch v.Kind {
			case model.ValueDeadKey:
				return Value{Dead: v.DeadKey}, b.l.DeadKeys[v.DeadKey] != nil
			default:
				if b.l.Normalizes() {
					v = v.NFC()
				}
				t, ok := unitsText(v.UTF16())
				if !ok && b.once("units:"+path) {
					b.lost("chromeos.outputUnencodable", path, "a dead-key value that is not text (a lone surrogate): the entry is left out")
				}
				return Value{Text: t}, ok
			}
		}
		for _, e := range dk.Entries {
			bv, ok1 := val(e.Base)
			rv, ok2 := val(e.Result)
			if ok1 && ok2 {
				out.Entries = append(out.Entries, DeadEntry{Base: bv, Result: rv})
			}
		}
		res.Data.DeadKeys[id] = out
	}
}

// transforms expands the transform groups into literal rules (targets/chromeos.md §4).
func (b *builder) transforms(res *Result) {
	t := b.l.Transforms
	if t == nil {
		return
	}
	expand := func(groups []*model.TransformGroup, kind string) [][][]Rule {
		out := [][][]Rule{}
		for i, g := range groups {
			gp := fmt.Sprintf("/transforms/%s/%d", kind, i)
			if len(g.Reorders) > 0 {
				b.lost("chromeos.reorderNotCompiled", gp, "a reorders group is not compiled")
				continue
			}
			var group [][]Rule
			for j, tr := range g.Transforms {
				// from stays as written: the context is not normalised either (targets/chromeos.md §4)
				rules, err := transform.Expand(b.l, tr, false)
				if err != nil {
					b.lost("chromeos.transformNotCompiled", fmt.Sprintf("%s/transforms/%d", gp, j), "the transform %q is not compiled: %v", tr.From, err)
					continue
				}
				rs := make([]Rule, len(rules))
				for k, r := range rules {
					rs[k] = Rule{From: r.From, To: r.To}
					if b.l.Normalizes() {
						rs[k].To = norm.NFC(r.To)
					}
				}
				group = append(group, rs)
			}
			if len(group) > 0 {
				out = append(out, group)
			}
		}
		return out
	}
	res.Data.Simple = expand(t.Simple, "simple")
	res.Data.BackspaceRules = expand(t.Backspace, "backspace")
}

// shortcuts reports chromeos.shortcutsFollowSystemLayout: with the system layout us, positions whose base layer
// types another ASCII letter than us has there.
func (b *builder) shortcuts(res *Result) {
	if b.pin.SystemLayout != "us" {
		return
	}
	var ps []string
	for _, p := range res.Positions {
		c := res.Codes[p]
		v, ok := res.Data.Keys[c]["0"]
		if !ok {
			continue
		}
		t := res.Data.Values[v].Text
		if len(t) != 1 || !(t[0] >= 'a' && t[0] <= 'z' || t[0] >= 'A' && t[0] <= 'Z') {
			continue
		}
		us := ""
		if len(c) == 4 && strings.HasPrefix(c, "Key") {
			us = strings.ToLower(c[3:])
		}
		if strings.ToLower(t) != us {
			ps = append(ps, p)
		}
	}
	if len(ps) > 0 {
		r := loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "chromeos.shortcutsFollowSystemLayout", Where: loss.Where{Path: "/hardware"},
			Message: fmt.Sprintf("Control and Alt shortcuts go to the system layout us: at %s the layout types another letter than the shortcut uses", strings.Join(ps, ", ")),
			Detail:  map[string]any{"positions": ps}}
		b.r.Append(r)
	}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
