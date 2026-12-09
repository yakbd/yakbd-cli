// Package kmnkbl converts between Keyman keyboard sources (`.kmn` with their `.keyman-touch-layout`) and the
// layout model, as kbl-spec coverage/kmn.md and coverage/keymantouch.md describe: the part of the rule language
// that maps exactly onto hardware layers, dead keys and transforms is kept, every other rule is reported (kbl
// D250).
package kmnkbl

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// ImportOptions are the choices of FromKMN.
type ImportOptions struct {
	// Touch is the touch layout &LAYOUTFILE names, already read (nil: none).
	Touch *keymantouch.Layout
	// TouchOnly imports a touch layout alone (convert -from keymantouch): no hardware layers, outputs without rules.
	TouchOnly bool
	// ID is the BCP 47 tag to use as metadata.id (a package's first language); "" derives it from
	// &ETHNOLOGUECODE, else "und".
	ID string
	// Locales are further languages (a package's), written as metadata.locales.
	Locales []string
}

// event is one keystroke: a hardware key in a modifier state, or a touch key on a layer of a platform.
type event struct {
	row   *keyRow  // hardware key, or the K_ key of a touch key (nil for T_ and U_ keys)
	code  string   // the key code as Keyman names it (K_A, T_X, U_0041)
	comps []string // modifier components without caps, sorted
	caps  bool
	touch string // "" hardware; "phone" or "tablet"
}

// result is what a rule (or Keyman's fallback) makes an event do.
type result struct {
	ok     bool   // something is known (false: the rule is not expressible)
	none   bool   // nothing
	dk     string // a dead key alone
	items  []model.MarkedItem
	layer  string // touch: layer('x') / set(&layer = 'x')
	passed bool   // Keyman's US fallback, not a rule
}

func (r result) text() string {
	var b strings.Builder
	for _, it := range r.items {
		b.WriteString(it.Text)
	}
	return b.String()
}

func (r result) plain() bool {
	for _, it := range r.items {
		if it.Marker != "" {
			return false
		}
	}
	return true
}

type importer struct {
	f           *kmn.File
	name        string
	o           ImportOptions
	r           *loss.Report
	l           *model.Layout
	main        *kmn.Group
	rules       []*kmn.Rule // the main group's rules in Keyman's order
	markers     map[string]bool
	deadKeys    map[string]bool
	options     map[string]bool // option stores read at their initial value (reported once)
	lostRule    map[*kmn.Rule]bool
	chiral      map[string]bool // "ctrl", "alt": the file names left/right variants, so either-side rules widen
	vars        map[string]string
	passed      int
	keyIDs      map[string]string      // KeyId -> its definition, for one meaning per KeyId
	labels      map[*model.Key]string  // key cap labels, written as displays once the key has its id
	touchEvents []event                // every touch key event, for the dead-key tables
	curReturn   string                 // the Keyman layer the current touch layer returns to (returnLayer)
	start       string                 // the Keyman start layer of the current touch platform (default, or the first layer)
	byCode      map[string][]*kmn.Rule // rulesFor
	noOutput    map[string][]string    // platform+layer -> touch keys without output
	overrides   map[string][]string    // platform+layer -> keys with a layer member
	elemCache   map[string][]elem
	altCache    map[*kmn.Item][]kmn.Item
	evalCache   map[string]evalOut
}

// FromKMN converts a parsed keyboard source (and its touch layout) into a layout.
func FromKMN(f *kmn.File, name string, o ImportOptions) (*model.Layout, *loss.Report) {
	im := &importer{f: f, name: name, o: o, r: &loss.Report{}, markers: map[string]bool{}, deadKeys: map[string]bool{},
		options: map[string]bool{}, lostRule: map[*kmn.Rule]bool{}, chiral: map[string]bool{}, vars: map[string]string{},
		keyIDs: map[string]string{}, labels: map[*model.Key]string{}, elemCache: map[string][]elem{}, altCache: map[*kmn.Item][]kmn.Item{},
		evalCache: map[string]evalOut{}, noOutput: map[string][]string{}, overrides: map[string][]string{}}
	im.l = &model.Layout{Kbl: model.FormatVersion, Metadata: model.Metadata{Provenance: &model.Provenance{Format: "kmn", Source: name}}}
	im.metadata()
	b := f.Begin("unicode")
	if b == nil {
		b = f.Begin("ansi")
	}
	for _, x := range f.Begins {
		if x != b {
			im.r.Lost(loss.Warning, "kmn.beginDropped", im.at(x.Line), "begin %s > use(%s) is not part of the layout", x.Mode, x.Group)
		}
	}
	if b == nil {
		im.r.Errorf("kmn.malformed", loss.Where{File: name}, "no begin statement")
		return nil, im.r
	}
	im.main = f.Group(b.Group)
	if im.main == nil {
		im.r.Errorf("kmn.malformed", im.at(b.Line), "begin names group %q, which does not exist", b.Group)
		return nil, im.r
	}
	if !im.main.UsingKeys {
		im.r.Lost(loss.Warning, "kmn.ruleNotExpressible", im.at(im.main.Line),
			"group %s, where processing begins, is not 'using keys': its rules with a key are read as key rules", im.main.Name)
	}
	im.rules = ordered(im.main.Rules)
	im.classifyDeadKeys()
	im.findChiral()
	if !o.TouchOnly {
		im.hardware()
	}
	if o.Touch != nil {
		im.touch(o.Touch)
	}
	im.deadKeyTables()
	im.transforms()
	im.reportRules()
	if im.passed > 0 {
		im.r.Lost(loss.Accepted, "kmn.passThroughKeys", loss.Where{File: name},
			"%d key states without a rule type the US English character, as Keyman does; written as bindings", im.passed)
	}
	return im.l, im.r
}

func (im *importer) at(line int) loss.Where { return loss.Where{File: im.name, Line: line} }

// ordered sorts rules as Keyman tries them: longest context first, then file order.
func ordered(rules []*kmn.Rule) []*kmn.Rule {
	out := append([]*kmn.Rule(nil), rules...)
	sort.SliceStable(out, func(i, j int) bool { return ctxLen(out[i]) > ctxLen(out[j]) })
	return out
}

func ctxLen(r *kmn.Rule) int {
	n := 0
	for _, it := range r.Context {
		switch {
		case it.Kind == kmn.ItemText:
			n += len([]rune(it.Text))
		case it.Kind == kmn.ItemFunc && (it.Text == "if" || it.Text == "platform" || it.Text == "baselayout"):
		case it.Kind == kmn.ItemWord && it.Text == "nul":
		default:
			n++
		}
	}
	return n
}

// --- metadata and system stores ---

func (im *importer) metadata() {
	m := &im.l.Metadata
	m.Name, _ = im.f.SystemText("NAME")
	if m.Name == "" {
		m.Name = strings.TrimSuffix(im.name, ".kmn")
	}
	m.Version, _ = im.f.SystemText("KEYBOARDVERSION")
	m.Copyright, _ = im.f.SystemText("COPYRIGHT")
	m.Description, _ = im.f.SystemText("MESSAGE")
	m.ID = im.o.ID
	codes, _ := im.f.SystemText("ETHNOLOGUECODE")
	fields := strings.Fields(codes)
	if m.ID == "" && len(fields) > 0 {
		m.ID = strings.ToLower(fields[0])
		fields = fields[1:]
	}
	if m.ID == "" {
		m.ID = privateID(strings.TrimSuffix(im.name, ".kmn"), m.Name)
		im.r.Lost(loss.Warning, "kmn.languageUnknown", loss.Where{File: im.name},
			"the source names no language (&ETHNOLOGUECODE) and no package gives one: metadata.id is %q", m.ID)
	}
	m.Locales = append(append([]string(nil), im.o.Locales...), lower(fields)...)
	var dropped, caps []string
	for _, s := range im.f.Stores {
		if !s.System {
			continue
		}
		switch strings.ToUpper(s.Name) {
		case "NAME", "KEYBOARDVERSION", "COPYRIGHT", "MESSAGE", "ETHNOLOGUECODE", "LAYOUTFILE":
		case "SHIFTFREESCAPS":
			im.l.Settings = &model.Settings{CapsLockOffBy: "shift"}
		case "CASEDKEYS", "CAPSALWAYSOFF", "CAPSONONLY":
			caps = append(caps, "&"+s.Name)
		case "MNEMONICLAYOUT":
			if t, _ := im.f.SystemText(s.Name); t == "1" {
				im.r.Lost(loss.Warning, "kmn.mnemonicLayout", im.at(s.Line),
					"a mnemonic layout names keys by the character of the user's own layout: read as US English positions")
			}
		default:
			dropped = append(dropped, "&"+s.Name)
		}
	}
	if len(dropped) > 0 {
		im.r.Lost(loss.Accepted, "kmn.storeDropped", loss.Where{File: im.name}, "system stores without a place in the format: %s", strings.Join(dropped, ", "))
	}
	if len(caps) > 0 {
		im.r.Lost(loss.Warning, "kmn.capsRuleDropped", loss.Where{File: im.name}, "Caps Lock rules not kept: %s", strings.Join(caps, ", "))
	}
}

// privateID is the metadata.id of a source without a language (coverage/kmn.md): "und-x-" and the keyboard's id
// (its file name), else its name, as private-use subtags (letters and digits, at most 8 each); "und" when neither
// has a letter or digit.
func privateID(stem, name string) string {
	for _, s := range []string{stem, name} {
		var parts []string
		for _, p := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }) {
			if len(p) > 8 {
				p = p[:8]
			}
			parts = append(parts, p)
		}
		if len(parts) > 0 {
			return "und-x-" + strings.Join(parts, "-")
		}
	}
	return "und"
}

func lower(s []string) []string {
	var out []string
	for _, x := range s {
		out = append(out, strings.ToLower(x))
	}
	return out
}

// --- stores, constants, outs ---

// elem is one element of a store as any() and index() see it: a character, a virtual key, a deadkey, or something
// else (kind "other").
type elem struct {
	kind  string // "char", "vkey", "dk", "other"
	text  string
	key   kmn.Item
	index int // in a matched context: the element's index in its any() store
}

func (im *importer) store(name string) *kmn.Store { return im.f.Store(name, false) }

// elements expands a store into its elements (outs() and $constants inlined).
func (im *importer) elements(name string, depth int) []elem {
	if depth == 0 {
		k := strings.ToLower(name)
		if e, ok := im.elemCache[k]; ok {
			return e
		}
		e := im.elementsRaw(name, 0)
		im.elemCache[k] = e
		return e
	}
	return im.elementsRaw(name, depth)
}

func (im *importer) elementsRaw(name string, depth int) []elem {
	s := im.store(name)
	if s == nil || depth > 20 {
		return nil
	}
	var out []elem
	for _, it := range s.Items {
		out = append(out, im.itemElems(it, depth)...)
	}
	return out
}

func (im *importer) itemElems(it kmn.Item, depth int) []elem {
	switch {
	case it.Kind == kmn.ItemText:
		var out []elem
		for _, c := range it.Text {
			out = append(out, elem{kind: "char", text: string(c)})
		}
		return out
	case it.Kind == kmn.ItemConst:
		if t, ok := im.constant(it.Text); ok {
			return []elem{{kind: "char", text: t}}
		}
	case it.Kind == kmn.ItemVKey:
		return []elem{{kind: "vkey", key: it}}
	case it.Func() == "dk":
		return []elem{{kind: "dk", text: strings.ToLower(it.Arg(0))}}
	case it.Func() == "outs":
		return im.elements(it.Arg(0), depth+1)
	}
	return []elem{{kind: "other"}}
}

// constant is the character of a named constant ($name: a store of one character).
func (im *importer) constant(name string) (string, bool) {
	if strings.HasPrefix(strings.ToUpper(name), "HANGUL_SYLLABLE_") {
		return "", false
	}
	el := im.elements(name, 0)
	if len(el) == 1 && el[0].kind == "char" {
		return el[0].text, true
	}
	return "", false
}

// --- dead keys and markers ---

// classifyDeadKeys sorts Keyman's deadkeys into dead keys (used alone: `> dk(x)`, `dk(x) + key > ...`) and markers
// (any other use).
func (im *importer) classifyDeadKeys() {
	usedAlone, usedOther := map[string]bool{}, map[string]bool{}
	visit := func(items []kmn.Item, alone bool) {
		for _, it := range items {
			if it.Func() == "dk" {
				n := strings.ToLower(it.Arg(0))
				if alone {
					usedAlone[n] = true
				} else {
					usedOther[n] = true
				}
			}
		}
	}
	for _, g := range im.f.Groups {
		for _, r := range g.Rules {
			ctx := matchItems(r.Context)
			visit(ctx, g == im.main && r.Key != nil && len(ctx) == 1)
			out := 0
			for _, it := range r.Output {
				if it.Kind == kmn.ItemText || it.Kind == kmn.ItemConst || it.Func() == "dk" || it.Func() == "index" || it.Func() == "outs" || it.Func() == "context" || it.Kind == kmn.ItemWord && it.Text == "context" {
					out++
				}
			}
			visit(r.Output, g == im.main && r.Key != nil && len(ctx) == 0 && out == 1)
		}
	}
	for n := range usedAlone {
		if !usedOther[n] {
			im.deadKeys[n] = true
		}
	}
	for n := range usedOther {
		im.markers[n] = true
	}
	for n := range usedAlone {
		if usedOther[n] {
			im.markers[n] = true
		}
	}
}

// matchItems drops the condition items of a context (if, platform, baselayout).
func matchItems(ctx []kmn.Item) []kmn.Item {
	var out []kmn.Item
	for _, it := range ctx {
		if f := it.Func(); f == "if" || f == "platform" || f == "baselayout" {
			continue
		}
		out = append(out, it)
	}
	return out
}

// --- conditions ---

var hardwarePlatform = map[string]bool{"hardware": true, "desktop": true}
var touchPlatform = map[string]bool{"touch": true}

// condition evaluates the conditions of a rule's context for an event; ok is false when one cannot be decided
// (an operating system, a browser, `native`, `web`, baselayout()).
func (im *importer) condition(r *kmn.Rule, ev event) (pass, ok bool) {
	pass = true
	for _, it := range r.Context {
		switch it.Func() {
		case "baselayout":
			return false, false
		case "platform":
			for _, v := range strings.Fields(strings.Trim(it.Arg(0), `'"`)) {
				p, k := platformIs(v, ev)
				if !k {
					return false, false
				}
				pass = pass && p
			}
		case "if":
			p, k := im.ifCondition(it.Arg(0), ev, r)
			if !k {
				return false, false
			}
			pass = pass && p
		}
	}
	return pass, true
}

func platformIs(v string, ev event) (bool, bool) {
	v = strings.ToLower(v)
	switch {
	case v == "any":
		return true, true
	case hardwarePlatform[v]:
		return ev.touch == "", true
	case touchPlatform[v]:
		return ev.touch != "", true
	case v == "mobile" || v == "phone":
		return ev.touch == "phone", true
	case v == "tablet":
		return ev.touch == "tablet", true
	}
	return false, false
}

// ifCondition evaluates if(store = 'v') or if(&platform = 'v'); an option store is read at its initial value.
func (im *importer) ifCondition(arg string, ev event, r *kmn.Rule) (bool, bool) {
	op := "="
	i := strings.Index(arg, "!=")
	if i >= 0 {
		op = "!="
	} else if i = strings.IndexByte(arg, '='); i < 0 {
		return false, false
	}
	name := strings.TrimSpace(arg[:i])
	val := strings.Trim(strings.TrimSpace(arg[i+len(op):]), `'"`)
	var eq bool
	switch {
	case strings.EqualFold(name, "&platform"):
		p, ok := true, true
		for _, v := range strings.Fields(val) {
			q, k := platformIs(v, ev)
			p, ok = p && q, ok && k
		}
		if !ok {
			return false, false
		}
		eq = p
	case strings.HasPrefix(name, "&"):
		if strings.EqualFold(name, "&layer") && ev.touch != "" {
			return false, false
		}
		return false, false
	default:
		s := im.store(name)
		if s == nil {
			return false, false
		}
		init := ""
		for _, it := range s.Items {
			if it.Kind == kmn.ItemText {
				init += it.Text
			}
		}
		if !im.options[strings.ToLower(name)] {
			im.options[strings.ToLower(name)] = true
			im.r.Lost(loss.Warning, "kmn.optionFixed", im.at(r.Line),
				"option store %s is read at its initial value %q (options are not in the format)", name, init)
		}
		eq = init == val
	}
	if op == "!=" {
		return !eq, true
	}
	return eq, true
}

// --- key matching ---

// keySpec is a rule's key part, expanded: the alternatives (one, or a store's elements with any()).
func (im *importer) keyAlternatives(k *kmn.Item) []kmn.Item {
	if a, ok := im.altCache[k]; ok {
		return a
	}
	a := im.keyAlternativesRaw(k)
	im.altCache[k] = a
	return a
}

func (im *importer) keyAlternativesRaw(k *kmn.Item) []kmn.Item {
	switch {
	case k.Kind == kmn.ItemVKey:
		return []kmn.Item{*k}
	case k.Kind == kmn.ItemText && len([]rune(k.Text)) == 1:
		return []kmn.Item{{Kind: kmn.ItemVKey, KeyChar: k.Text, Key: "'"}}
	case k.Kind == kmn.ItemConst:
		if t, ok := im.constant(k.Text); ok {
			return []kmn.Item{{Kind: kmn.ItemVKey, KeyChar: t, Key: "'"}}
		}
	case k.Func() == "any":
		var out []kmn.Item
		for _, e := range im.elements(k.Arg(0), 0) {
			switch e.kind {
			case "vkey":
				out = append(out, e.key)
			case "char":
				out = append(out, kmn.Item{Kind: kmn.ItemVKey, KeyChar: e.text, Key: "'"})
			default:
				out = append(out, kmn.Item{Kind: kmn.ItemVKey}) // keeps indexes; never matches
			}
		}
		return out
	}
	return nil
}

// matchKey reports whether a virtual key (or a character key, Key "'") matches an event.
func (im *importer) matchKey(k kmn.Item, ev event) bool {
	if k.Key == "" && k.KeyChar == "" {
		return false
	}
	if k.Key == "'" || k.KeyChar != "" && len(k.Mods) == 0 && k.Key == "" {
		// a character key: the key that types this character on the US layout in this state
		if ev.row == nil || len(ev.comps) > 1 || len(ev.comps) == 1 && ev.comps[0] != "shift" {
			return false
		}
		return usChar(ev.row, len(ev.comps) == 1, ev.caps) == k.KeyChar
	}
	var comps []string
	caps := ""
	for _, m := range k.Mods {
		switch m {
		case "CAPS":
			caps = "on"
		case "NCAPS":
			caps = "off"
		default:
			comps = append(comps, modComp(m))
		}
	}
	if caps == "on" && !ev.caps || caps == "off" && ev.caps {
		return false
	}
	if !im.sameMods(comps, ev.comps) {
		return false
	}
	if k.KeyChar != "" {
		u, ok := byUS[k.KeyChar]
		return ok && ev.row == u.row
	}
	if r := lookupKey(k.Key); r != nil {
		return ev.row == r && (ev.touch == "" || strings.EqualFold(ev.code, r.k))
	}
	return ev.touch != "" && strings.EqualFold(k.Key, ev.code)
}

func modComp(m string) string {
	for c, n := range kmnMods {
		if n == m {
			return c
		}
	}
	return strings.ToLower(m)
}

// sameMods compares a rule's components with an event's, where `ctrl` / `alt` match either side.
func (im *importer) sameMods(rule, ev []string) bool {
	if len(rule) != len(ev) {
		return false
	}
	have := map[string]bool{}
	for _, c := range ev {
		have[c] = true
	}
	for _, c := range rule {
		switch {
		case have[c]:
		case c == "ctrl" && (have["ctrlL"] || have["ctrlR"]), c == "alt" && (have["altL"] || have["altR"]):
		default:
			return false
		}
	}
	return true
}

// usChar is the US English character of a key in a state, Caps Lock applied to letters.
func usChar(r *keyRow, shift, caps bool) string {
	if r.base == "" {
		return ""
	}
	if caps && len(r.base) == 1 && unicode.IsLetter(rune(r.base[0])) {
		shift = !shift
	}
	if shift {
		return r.shift
	}
	return r.base
}

// --- evaluation ---

// evalKey finds what an event does with no context (and with dead key dk pending when dk != ""): the first rule
// that matches, its result; else Keyman's fallback.
type evalOut struct {
	res  result
	rule *kmn.Rule
}

func (im *importer) evalKey(ev event, dk string) (result, *kmn.Rule) {
	k := fmt.Sprintf("%p|%s|%v|%v|%s|%s", ev.row, ev.code, ev.comps, ev.caps, ev.touch, dk)
	if o, ok := im.evalCache[k]; ok {
		return o.res, o.rule
	}
	res, r := im.evalKeyRaw(ev, dk)
	im.evalCache[k] = evalOut{res, r}
	return res, r
}

func (im *importer) evalKeyRaw(ev event, dk string) (result, *kmn.Rule) {
	for _, r := range im.rulesFor(ev.code) {
		if r.Kind != kmn.RuleNormal || r.Key == nil {
			continue
		}
		ctx := matchItems(r.Context)
		switch {
		case dk == "" && len(ctx) != 0:
			continue
		case dk != "" && (len(ctx) != 1 || ctx[0].Func() != "dk" || !strings.EqualFold(ctx[0].Arg(0), dk)):
			continue
		}
		idx := -1
		for i, k := range im.keyAlternatives(r.Key) {
			if im.matchKey(k, ev) {
				idx = i
				break
			}
		}
		if idx < 0 {
			continue
		}
		pass, ok := im.condition(r, ev)
		if !ok {
			im.lose(r, "a condition that depends on the operating system, browser or base layout")
			continue
		}
		if !pass {
			continue
		}
		var celems []elem
		if dk != "" {
			celems = []elem{{kind: "dk", text: dk}}
		}
		res := im.output(r, celems, idx)
		if !res.ok {
			continue
		}
		return res, r
	}
	if dk != "" {
		return result{}, nil
	}
	return im.fallback(ev), nil
}

// fallback is what Keyman does for a key without a rule: a K_ key types its US character (Caps Lock on letters) in
// the states without Control and Alt; a U_ key its code points; anything else nothing.
func (im *importer) fallback(ev event) result {
	if strings.HasPrefix(strings.ToUpper(ev.code), "U_") {
		var s strings.Builder
		for _, h := range strings.Split(ev.code[2:], "_") {
			v, err := strconv.ParseUint(h, 16, 32)
			if err != nil || v > 0x10FFFF || v >= 0xD800 && v <= 0xDFFF {
				return result{ok: true, none: true}
			}
			s.WriteRune(rune(v))
		}
		return result{ok: true, items: []model.MarkedItem{{Text: s.String()}}, passed: true}
	}
	if ev.row == nil || !ev.row.charKey() {
		return result{ok: true, none: true}
	}
	shift := false
	for _, c := range ev.comps {
		if c != "shift" {
			return result{ok: true, none: true}
		}
		shift = true
	}
	return result{ok: true, items: []model.MarkedItem{{Text: usChar(ev.row, shift, ev.caps)}}, passed: true}
}

func (im *importer) lose(r *kmn.Rule, why string) {
	if !im.lostRule[r] {
		im.lostRule[r] = true
		im.r.Lost(loss.Warning, "kmn.ruleNotExpressible", im.at(r.Line), "%s: %s", kmn.RuleString(r), why)
	}
}

// output evaluates a rule's output. ctx are the context's matched elements (for index() and context), keyIdx the
// key's index in its any() store.
func (im *importer) output(r *kmn.Rule, ctx []elem, keyIdx int) result {
	res := result{ok: true}
	add := func(t string) {
		if n := len(res.items); n > 0 && res.items[n-1].Marker == "" {
			res.items[n-1].Text += t
			return
		}
		res.items = append(res.items, model.MarkedItem{Text: t})
	}
	nItems := 0
	for _, it := range r.Output {
		switch {
		case it.Kind == kmn.ItemText:
			add(it.Text)
			nItems++
		case it.Kind == kmn.ItemConst:
			t, ok := im.constant(it.Text)
			if !ok {
				im.lose(r, "unknown constant $"+it.Text)
				return result{}
			}
			add(t)
			nItems++
		case it.Kind == kmn.ItemWord && it.Text == "nul":
		case it.Kind == kmn.ItemWord && it.Text == "return":
		case it.Kind == kmn.ItemWord && it.Text == "context":
			for _, e := range ctx {
				if e.kind == "char" {
					add(e.text)
				} else if e.kind == "dk" {
					res.items = append(res.items, model.MarkedItem{Marker: e.text})
				}
			}
			nItems++
		case it.Func() == "context":
			n, err := strconv.Atoi(it.Arg(0))
			if err != nil || n < 1 || n > len(ctx) || ctx[n-1].kind != "char" {
				im.lose(r, "context() of a position that is not a character")
				return result{}
			}
			add(ctx[n-1].text)
			nItems++
		case it.Func() == "outs":
			for _, e := range im.elements(it.Arg(0), 0) {
				if e.kind != "char" {
					im.lose(r, "outs() of a store that is not text")
					return result{}
				}
				add(e.text)
			}
			nItems++
		case it.Func() == "dk":
			n := strings.ToLower(it.Arg(0))
			if im.deadKeys[n] {
				res.dk = n
			} else {
				res.items = append(res.items, model.MarkedItem{Marker: n})
			}
			nItems++
		case it.Func() == "index":
			pos, err := strconv.Atoi(strings.TrimSpace(it.Arg(1)))
			el := im.elements(it.Arg(0), 0)
			var i int
			switch {
			case err != nil:
				i = -1
			case pos == len(ctx)+1:
				i = keyIdx
			case pos >= 1 && pos <= len(ctx):
				i = ctx[pos-1].index
			default:
				i = -1
			}
			if i < 0 || i >= len(el) {
				im.lose(r, "index() of a position without any()")
				return result{}
			}
			switch el[i].kind {
			case "char":
				add(el[i].text)
			case "dk":
				if im.deadKeys[el[i].text] {
					res.dk = el[i].text
				} else {
					res.items = append(res.items, model.MarkedItem{Marker: el[i].text})
				}
			default:
				im.lose(r, "index() of a store element that is not a character")
				return result{}
			}
			nItems++
		case it.Func() == "layer":
			res.layer = strings.Trim(it.Arg(0), `'"`)
		case it.Func() == "set" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(it.Arg(0))), "&layer"):
			a := it.Arg(0)
			res.layer = strings.Trim(strings.TrimSpace(a[strings.IndexByte(a, '=')+1:]), `'"`)
		default:
			im.lose(r, it.String()+" has no place in the format")
			return result{}
		}
	}
	if res.dk != "" && nItems > 1 {
		im.lose(r, "a dead key together with text")
		return result{}
	}
	if res.dk == "" && res.plain() && res.text() == "" {
		res.items, res.none = nil, true
	}
	return res
}

// --- hardware ---

// findChiral notes whether the file uses left/right Control or Alt, so that rules with either side are written for
// both sides (a layer ["alt"] next to ["altR"] would overlap).
func (im *importer) findChiral() {
	for _, r := range im.rules {
		if r.Key == nil {
			continue
		}
		for _, k := range im.keyAlternatives(r.Key) {
			for _, m := range k.Mods {
				switch m {
				case "LCTRL", "RCTRL":
					im.chiral["ctrl"] = true
				case "LALT", "RALT":
					im.chiral["alt"] = true
				}
			}
		}
	}
}

// modStates are the modifier states (without Caps Lock) the rules name, plus none and Shift.
func (im *importer) modStates() [][]string {
	seen := map[string][]string{"": nil, "shift": {"shift"}}
	for _, r := range im.rules {
		if r.Key == nil {
			continue
		}
		for _, k := range im.keyAlternatives(r.Key) {
			var variants [][]string
			variants = append(variants, nil)
			for _, m := range k.Mods {
				if m == "CAPS" || m == "NCAPS" {
					continue
				}
				c := modComp(m)
				var alts []string
				switch {
				case c == "ctrl" && im.chiral["ctrl"]:
					alts = []string{"ctrlL", "ctrlR"}
				case c == "alt" && im.chiral["alt"]:
					alts = []string{"altL", "altR"}
				default:
					alts = []string{c}
				}
				var next [][]string
				for _, v := range variants {
					for _, a := range alts {
						next = append(next, append(append([]string(nil), v...), a))
					}
				}
				variants = next
			}
			for _, v := range variants {
				v = sortComps(v)
				seen[strings.Join(v, "+")] = v
			}
		}
	}
	var keys []string
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(seen[keys[i]]) != len(seen[keys[j]]) {
			return len(seen[keys[i]]) < len(seen[keys[j]])
		}
		return keys[i] < keys[j]
	})
	var out [][]string
	for _, k := range keys {
		out = append(out, seen[k])
	}
	return out
}

func layerID(comps []string, caps bool) string {
	parts := append([]string(nil), comps...)
	if caps {
		parts = append(parts, "caps")
	}
	if len(parts) == 0 {
		return "base"
	}
	return strings.Join(parts, "-")
}

// toBinding turns a result into a binding; nil for nothing.
func (im *importer) toBinding(res result) *model.Binding {
	switch {
	case res.dk != "":
		return &model.Binding{Kind: model.BindDeadKey, DeadKey: res.dk}
	case res.none:
		return nil
	case res.plain():
		return model.TextBinding(res.text())
	}
	return &model.Binding{Kind: model.BindOutput, Output: model.MarkedText{Items: res.items, Array: true}}
}

func sameBinding(a, b *model.Binding) bool {
	if a == nil || b == nil {
		return a == b
	}
	x, _ := a.MarshalJSON()
	y, _ := b.MarshalJSON()
	return string(x) == string(y)
}

func (im *importer) hardware() {
	layers := map[string]*model.HardwareLayer{}
	var order []string
	layer := func(comps []string, caps bool) *model.HardwareLayer {
		id := layerID(comps, caps)
		if l, ok := layers[id]; ok {
			return l
		}
		set := model.ModifierSet(append([]string{}, comps...))
		if caps {
			set = append(set, "caps")
		}
		l := &model.HardwareLayer{ID: id, Modifiers: []model.ModifierSet{set}, Bindings: map[string]*model.Binding{}}
		layers[id] = l
		order = append(order, id)
		return l
	}
	used := map[string]bool{}
	for _, comps := range im.modStates() {
		for i := range keyTable {
			row := &keyTable[i]
			off, _ := im.evalKey(event{row: row, code: row.k, comps: comps}, "")
			on, _ := im.evalKey(event{row: row, code: row.k, comps: comps, caps: true}, "")
			b0, b1 := im.toBinding(off), im.toBinding(on)
			if b0 != nil {
				layer(comps, false).Bindings[row.pos] = b0
				used[row.pos] = true
				if off.passed {
					im.passed++
				}
			}
			if !sameBinding(b0, b1) {
				if b1 == nil {
					b1 = &model.Binding{Kind: model.BindOutput, Output: model.NewText("")}
				} else if on.passed {
					im.passed++
				}
				layer(comps, true).Bindings[row.pos] = b1
				used[row.pos] = true
			}
		}
	}
	if len(order) == 0 {
		return
	}
	h := &model.Hardware{}
	for _, id := range order {
		if len(layers[id].Bindings) > 0 {
			h.Layers = append(h.Layers, layers[id])
		}
	}
	im.l.Hardware = h
	im.l.Positions = map[string]*model.Position{}
	for p := range used {
		pos := &model.Position{ScanCode: model.ScanCodeOf(p)}
		if numpad(p) {
			t := true
			pos.NumLock = &t
		}
		im.l.Positions[p] = pos
	}
}

// --- dead keys ---

func (im *importer) deadKeyTables() {
	if len(im.deadKeys) == 0 {
		return
	}
	var names []string
	for n := range im.deadKeys {
		names = append(names, n)
	}
	sort.Strings(names)
	events := im.allEvents()
	for _, n := range names {
		d := &model.DeadKey{NoMatch: "emitText"}
		bases := map[string]string{}
		for _, ev := range events {
			res, r := im.evalKey(ev, n)
			if r == nil {
				continue
			}
			own, _ := im.evalKey(ev, "")
			var base model.Value
			switch {
			case ev.row != nil && ev.row.k == "K_BKSP" && own.none:
				base = model.Value{Kind: model.ValueText, Text: "\b"}
			case own.dk != "":
				base = model.Value{Kind: model.ValueDeadKey, DeadKey: own.dk}
			case !own.none && own.plain():
				base = model.Value{Kind: model.ValueText, Text: own.text()}
			default:
				im.r.Lost(loss.Warning, "kmn.deadKeyNotExpressible", im.at(r.Line),
					"%s: the key types nothing (or a marker) without the dead key, so it is no entry's base", kmn.RuleString(r))
				continue
			}
			var result model.Value
			switch {
			case res.dk != "":
				result = model.Value{Kind: model.ValueDeadKey, DeadKey: res.dk}
			case res.plain():
				result = model.Value{Kind: model.ValueText, Text: res.text()}
			default:
				im.lose(r, "a dead key whose result has a marker")
				continue
			}
			bk, _ := base.MarshalJSON()
			rk, _ := result.MarshalJSON()
			if prev, ok := bases[string(bk)]; ok {
				if prev != string(rk) {
					im.r.Lost(loss.Warning, "kmn.deadKeyNotExpressible", im.at(r.Line),
						"%s: another key with the same text has another result after dk(%s)", kmn.RuleString(r), n)
				}
				continue
			}
			bases[string(bk)] = string(rk)
			d.Entries = append(d.Entries, model.DeadKeyEntry{Base: base, Result: result})
			if base.Kind == model.ValueText && base.Text == " " && result.Kind == model.ValueText {
				d.Spacing = model.TextOrUnits{Text: result.Text}
			}
		}
		if d.Entries == nil {
			d.Entries = []model.DeadKeyEntry{}
		}
		if im.l.DeadKeys == nil {
			im.l.DeadKeys = map[string]*model.DeadKey{}
		}
		im.l.DeadKeys[n] = d
	}
}

// allEvents lists every hardware event and every touch event of the layout.
func (im *importer) allEvents() []event {
	var out []event
	for _, comps := range im.modStates() {
		for i := range keyTable {
			row := &keyTable[i]
			out = append(out, event{row: row, code: row.k, comps: comps}, event{row: row, code: row.k, comps: comps, caps: true})
		}
	}
	out = append(out, im.touchEvents...)
	return out
}

// FromTouch imports a touch layout alone (coverage/keymantouch.md §4 item 1): outputs are what the keys type
// without rules.
func FromTouch(t *keymantouch.Layout, name string) (*model.Layout, *loss.Report) {
	f := &kmn.File{Begins: []*kmn.Begin{{Mode: "unicode", Group: "main"}}, Groups: []*kmn.Group{{Name: "main", UsingKeys: true}},
		Stores: []*kmn.Store{textStore("NAME", strings.TrimSuffix(name, ".keyman-touch-layout"))}}
	l, r := FromKMN(f, name, ImportOptions{Touch: t, TouchOnly: true})
	if l != nil {
		l.Metadata.Provenance.Format = "keymantouch"
	}
	return l, r
}

// keyCode is the code a key alternative can match, upper case: the K_ name of a table key (ISO codes and
// character keys resolved), else the code as written (T_, U_).
func keyCode(k kmn.Item) string {
	if k.KeyChar != "" {
		if u, ok := byUS[k.KeyChar]; ok {
			return strings.ToUpper(u.row.k)
		}
		return ""
	}
	if r := lookupKey(k.Key); r != nil {
		return strings.ToUpper(r.k)
	}
	return strings.ToUpper(k.Key)
}

// rulesFor returns, in Keyman's order, the rules whose key part can match a key code.
func (im *importer) rulesFor(code string) []*kmn.Rule {
	if im.byCode == nil {
		im.byCode = map[string][]*kmn.Rule{}
		for _, r := range im.rules {
			if r.Key == nil {
				continue
			}
			seen := map[string]bool{}
			for _, k := range im.keyAlternatives(r.Key) {
				c := keyCode(k)
				if c != "" && !seen[c] {
					seen[c] = true
					im.byCode[c] = append(im.byCode[c], r)
				}
			}
		}
	}
	return im.byCode[strings.ToUpper(code)]
}
