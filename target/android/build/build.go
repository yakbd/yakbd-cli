// Package build turns a format-neutral layout (model.Layout) into an Android key character map (format/kcm) by the
// pins of targets.android and, where the file is silent, the default rules of the kbl specification's
// targets/android.md. Every value a default rule decides is reported as an `androidDefault.<rule>` entry and kept in
// Result.Pins, so that `pin` can write it into the file. Everything a .kcm cannot express is reported with the loss
// kinds of SPEC §17.3. The key blocks are made with the platform's own lookup (kcm.Key.Lookup) as the oracle: each
// of the 64 states of Shift, Caps Lock and the two sides of Control and Alt types what SPEC §9.3 resolves.
package build

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/android/keycode"
)

// Options of a build.
type Options struct {
	// Policy, if set, is applied after the file's onLoss policies (for example the command line's -strict-defaults).
	Policy *model.OnLoss
	// Package, if set, is the Java package of the receiver class (compile -package), before targets.android.packageName.
	Package string
}

// States is the number of build states: Shift 1, Caps Lock 2, left Control 4, right Control 8, left Alt 16, right
// Alt 32 (targets/android.md §3).
const States = 64

// The bits of a build state.
const (
	StShift = 1 << iota
	StCaps
	StCtrlL
	StCtrlR
	StAltL
	StAltR
)

// stateTokens are the .kcm modifier names of the state bits, in bit order.
var stateTokens = []string{"shift", "capslock", "lctrl", "rctrl", "lalt", "ralt"}

// Meta is the event meta state of a build state (left Shift for Shift).
func Meta(s int) int32 {
	bits := []int32{kcm.MetaShiftLeftOn, kcm.MetaCapsLockOn, kcm.MetaCtrlLeftOn, kcm.MetaCtrlRightOn, kcm.MetaAltLeftOn, kcm.MetaAltRightOn}
	var m int32
	for i, b := range bits {
		if s&(1<<i) != 0 {
			m |= b
		}
	}
	return kcm.Normalize(m)
}

// StateName is the .kcm property name of a build state ("base", "shift+ralt").
func StateName(s int) string {
	var parts []string
	for i, t := range stateTokens {
		if s&(1<<i) != 0 {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return "base"
	}
	return strings.Join(parts, "+")
}

// ModelState is the kbl modifier state (SPEC §7.3) of a build state.
func ModelState(s int) model.State {
	return model.State{Shift: s&StShift != 0, Caps: s&StCaps != 0, CtrlL: s&StCtrlL != 0, CtrlR: s&StCtrlR != 0,
		AltL: s&StAltL != 0, AltR: s&StAltR != 0}
}

// Result is a built layout.
type Result struct {
	KCM *kcm.File
	// Pins holds every value of targets.android, pinned by the file or decided by a rule.
	Pins *model.AndroidTarget
	// Codes maps each position the build uses to its key code (KEYCODE_ name).
	Codes map[string]string
	// Cells are the characters each written key code types in each state (0 for nothing).
	Cells map[string]*[States]uint16
	// Accents maps each dead key used to its combining character.
	Accents map[string]uint16
}

// Build builds l. The result is nil when the report has errors after the file's onLoss policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	b := &builder{l: l, r: &loss.Report{}, file: &model.AndroidTarget{}, pin: &model.AndroidTarget{}, opt: opt}
	if l.Targets != nil && l.Targets.Android != nil {
		b.file = l.Targets.Android
	}
	res := b.run()
	policy.Resolve(b.r, l, "android", opt.Policy)
	if b.r.HasErrors() || res == nil {
		return nil, b.r
	}
	return res, b.r
}

type builder struct {
	l    *model.Layout
	r    *loss.Report
	file *model.AndroidTarget
	pin  *model.AndroidTarget
	opt  Options

	pos     []string          // positions written or mapped, sorted
	codes   map[string]string // position -> KEYCODE_ name
	scans   map[string]int    // position -> scan code (absent: none)
	system  map[string]bool   // position kept by the system
	accents map[string]uint16 // dead key -> combining character
	noOther *model.Layout     // l without its ["other"] layer
	seen    map[string]bool
}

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

func (b *builder) defaulted(rule string, field string, value any, format string, args ...any) {
	b.r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "androidDefault." + rule,
		Where: loss.Where{Path: field}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

const tp = "/targets/android/"

func (b *builder) run() *Result {
	b.drops()
	if b.l.Hardware == nil || len(b.l.Hardware.Layers) == 0 {
		policy.Way(b.lost("android.noHardwareLayers", "/hardware", "the file has no hardware layers (a touch-only keyboard)"),
			"android", "hardware layers", "the key character map is an overlay with no keys, so the system's map types every key")
		l := *b.l
		l.Hardware = &model.Hardware{}
		b.l = &l
	}
	b.names()
	b.layers()
	b.positions()
	b.deadKeys()
	f := &kcm.File{Type: "OVERLAY"}
	res := &Result{Pins: b.pin, Codes: b.codes, Cells: map[string]*[States]uint16{}, Accents: b.accents}
	for _, p := range b.pos {
		sc, hasScan := b.scans[p]
		kc := b.codes[p]
		if hasScan && keycode.GenericKeyCode(sc) != kc {
			f.Maps = append(f.Maps, kcm.Map{Code: sc, KeyCode: strings.TrimPrefix(kc, "KEYCODE_")})
		}
		if b.system[p] || !b.bound(p) {
			continue
		}
		cells := b.cells(p)
		res.Cells[kc] = cells
		f.Keys = append(f.Keys, b.key(p, kc, cells))
	}
	f.Maps = kcm.SortedMaps(f.Maps)
	order := map[string]int{}
	for i, n := range kcm.KeyCodeLabels() {
		order[n] = i
	}
	sort.SliceStable(f.Keys, func(i, j int) bool { return order[f.Keys[i].KeyCode] < order[f.Keys[j].KeyCode] })
	res.KCM = f
	return res
}

// drops reports the general data a .kcm has no place for (targets/android.md §7).
func (b *builder) drops() {
	l := b.l
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		b.lost("general.touchDropped", "/touch", "touch layouts and gestures are not part of a key character map (target androidime builds them)")
	}
	if l.Displays != nil {
		b.lost("general.displayDropped", "/displays", "displays are not part of a key character map")
	}
	if len(l.Tests) > 0 {
		b.lost("general.testsDropped", "/tests", "tests are not part of a key character map")
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		b.lost("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of a key character map")
	}
	m := l.Metadata
	if m.Description != "" || len(m.Authors) > 0 || m.Attribution != "" || m.LayoutPattern != "" ||
		m.Indicator != "" || m.License != "" || m.Copyright != "" || m.Organization != "" || m.Draft != "" || m.Provenance != nil {
		b.lost("general.metadataDropped", "/metadata", "metadata beyond the names and locales is not part of an Android layout")
	}
	if t := l.Transforms; t != nil {
		for i := range t.Simple {
			b.lost("android.transformNotCompiled", fmt.Sprintf("/transforms/simple/%d", i), "a key character map has no transforms")
		}
		for i := range t.Backspace {
			b.lost("android.transformNotCompiled", fmt.Sprintf("/transforms/backspace/%d", i), "a key character map has no transforms")
		}
	}
	if s := l.Settings; s != nil {
		if s.CapsLockOffBy == "shift" {
			b.lost("android.settingNotCompiled", "/settings/capsLockOffBy", "Android keeps its own Caps Lock: Shift does not turn it off")
		}
		if s.BidiMarksOnShiftBackspace != nil && *s.BidiMarksOnShiftBackspace {
			b.lost("android.settingNotCompiled", "/settings/bidiMarksOnShiftBackspace", "Android keeps its own Backspace")
		}
	}
	if l.Normalizes() {
		b.lost("general.normalizationNotApplied", "/settings/normalization", "each output is NFC-normalised at build time; Android does not normalise while typing")
	}
}

var layoutNameRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,99}$`)

// names decides the package, names, locales and version (targets/android.md §1, §5).
func (b *builder) names() {
	f, p, m := b.file, b.pin, b.l.Metadata
	p.PackageName = f.PackageName
	if b.opt.Package != "" {
		p.PackageName = b.opt.Package
	}
	defPackage := "org.yakbd.keyboard." + PackageSegment(m.ID) + ".kcm"
	if p.PackageName == "" {
		p.PackageName = defPackage
		b.defaulted("packageName", tp+"packageName", p.PackageName, "Java package %s of the layout's receiver class (-package sets another)", p.PackageName)
	} else if err := SourcePackage(p.PackageName); err != nil {
		policy.Way(b.lost("android.nameInvalid", tp+"packageName", "%v", err),
			"android", "change targets.android.packageName", "the package "+defPackage+" of rule packageName")
		p.PackageName = defPackage
	}
	p.Label = f.Label
	if p.Label == "" {
		p.Label = m.Name
		if p.Label == "" {
			p.Label = m.ID
		}
		b.defaulted("label", tp+"label", p.Label, "label %q from metadata.name", p.Label)
	}
	p.LayoutName = f.LayoutName
	if p.LayoutName == "" {
		p.LayoutName = PackageSlug(m.ID)
		b.defaulted("layoutName", tp+"layoutName", p.LayoutName, "layout name %s from metadata.id", p.LayoutName)
	} else if !layoutNameRE.MatchString(p.LayoutName) {
		policy.Way(b.lost("android.nameInvalid", tp+"layoutName", "%q is not a resource name (a-z, 0-9, _; a letter first)", p.LayoutName),
			"android", "change targets.android.layoutName", PackageSlug(m.ID)+" of rule layoutName")
		p.LayoutName = PackageSlug(m.ID)
	}
	p.KeyboardLocale = f.KeyboardLocale
	if p.KeyboardLocale == nil {
		seen := map[string]bool{}
		add := func(t string) {
			if t != "" && !seen[strings.ToLower(t)] {
				seen[strings.ToLower(t)] = true
				p.KeyboardLocale = append(p.KeyboardLocale, t)
			}
		}
		add(Language(m.ID))
		for _, loc := range m.Locales {
			add(loc)
		}
		b.defaulted("keyboardLocale", tp+"keyboardLocale", p.KeyboardLocale, "keyboard locales %v from metadata.id and metadata.locales", p.KeyboardLocale)
	}
	p.KeyboardLayoutType = f.KeyboardLayoutType
}

// PackageSlug is the slug of rules packageName and layoutName: metadata.id in lower case, every run of characters
// outside a–z and 0–9 one '_', no leading or trailing '_', "layout" when empty, "l" in front of a leading digit.
func PackageSlug(s string) string {
	var out []byte
	us := false
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			if us && len(out) > 0 {
				out = append(out, '_')
			}
			us = false
			out = append(out, byte(r))
		} else {
			us = true
		}
	}
	if len(out) == 0 {
		return "layout"
	}
	if out[0] >= '0' && out[0] <= '9' {
		return "l" + string(out)
	}
	return string(out)
}

// Language is the language subtag of a BCP 47 tag ("fo-t-k0-windows" → "fo"), "" when it has none.
func Language(id string) string {
	lang := strings.SplitN(id, "-", 2)[0]
	if len(lang) < 2 || len(lang) > 8 {
		return ""
	}
	for _, r := range lang {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return ""
		}
	}
	return strings.ToLower(lang)
}

// layers reports the layers that need a custom component, and prepares the layout without its ["other"] layer.
func (b *builder) layers() {
	l := b.l
	cp := *l
	h := *l.Hardware
	h.Layers = nil
	for i, layer := range l.Hardware.Layers {
		other := false
		custom := false
		for _, set := range layer.Modifiers {
			if set.IsOther() {
				other = true
				continue
			}
			for _, c := range set {
				if !model.Builtin[c] {
					custom = true
				}
			}
		}
		if custom {
			b.lost("android.modifierUnmapped", fmt.Sprintf("/hardware/layers/%d", i),
				"a modifier set of this layer needs a custom component: Android key events have Shift, Caps Lock, Control and Alt only; those sets are not compiled")
		}
		if !other {
			h.Layers = append(h.Layers, layer)
		}
	}
	cp.Hardware = &h
	b.noOther = &cp
}

// bound reports whether a position has a binding in some layer.
func (b *builder) bound(p string) bool {
	for _, layer := range b.l.Hardware.Layers {
		if _, ok := layer.Bindings[p]; ok {
			return true
		}
	}
	return false
}

// positions decides each position's key code and scan code (rules keyCode, scanCode; targets/android.md §2).
func (b *builder) positions() {
	b.codes, b.scans, b.system = map[string]string{}, map[string]int{}, map[string]bool{}
	pins := b.file.Keys
	set := map[string]bool{}
	for _, layer := range b.l.Hardware.Layers {
		for p := range layer.Bindings {
			set[p] = true
		}
	}
	for p := range pins {
		set[p] = true
	}
	var all []string
	for p := range set {
		all = append(all, p)
	}
	sort.Strings(all)
	defCodes, defScans := map[string]string{}, map[string]int{}
	for _, p := range all {
		row, inTable := keycode.ForPosition(p)
		pin := pins[p]
		kc := ""
		if pin != nil && pin.KeyCode != "" {
			kc = pin.KeyCode
			if !kcm.KnownKeyCode(strings.TrimPrefix(kc, "KEYCODE_")) || !strings.HasPrefix(kc, "KEYCODE_") {
				policy.Way(b.lost("android.keyCodeUnknown", tp+"keys/"+model.Escape(p)+"/keyCode",
					"%s is not a key code Android 15 knows: the system would refuse the whole key character map", kc),
					"android", "change or remove the pin targets.android.keys."+p+".keyCode", p+" is left out")
				b.keepPin(p, pin)
				continue
			}
		} else if inTable {
			kc = row.KeyCode
			if b.bound(p) {
				defCodes[p] = kc
			}
		} else {
			if b.bound(p) {
				b.lost("android.keyCodeMissing", "/positions/"+model.Escape(p),
					"position %s has bindings but no Android key code (no pin, no row of the position table): left out", p)
			}
			continue
		}
		b.codes[p] = kc
		if pin != nil && pin.ScanCode != nil {
			b.scans[p] = *pin.ScanCode
		} else if inTable {
			b.scans[p] = row.ScanCode
			if b.bound(p) || pin != nil {
				defScans[p] = row.ScanCode
			}
		}
		if r, known := keycode.ForKeyCode(kc); known && r.System {
			b.system[p] = true
			if b.bound(p) && b.typesOwnText(p) {
				b.lost("android.systemKeyKept", "/positions/"+model.Escape(p),
					"position %s is a system key (%s): Android keeps its own behaviour; its bindings are not compiled", p, kc)
			}
		}
		b.pos = append(b.pos, p)
		if b.pin.Keys == nil {
			b.pin.Keys = map[string]*model.AndroidKey{}
		}
		k := &model.AndroidKey{KeyCode: kc}
		if sc, has := b.scans[p]; has {
			v := sc
			k.ScanCode = &v
		}
		b.pin.Keys[p] = k
	}
	if len(defCodes) > 0 {
		b.defaulted("keyCode", tp+"keys", defCodes, "key codes of %d positions from the position table", len(defCodes))
	}
	if len(defScans) > 0 {
		b.defaulted("scanCode", tp+"keys", defScans, "scan codes of %d positions from the position table", len(defScans))
	}
	// D316: of two positions with one key code or scan code, the second is left out.
	byCode, byScan := map[string]string{}, map[int]string{}
	var kept []string
	for _, p := range b.pos {
		if q, dup := byCode[b.codes[p]]; dup {
			policy.Way(b.lost("android.keyCodeDuplicate", tp+"keys/"+model.Escape(p),
				"positions %s and %s both get the key code %s", q, p, b.codes[p]),
				"android", "pin another targets.android.keys."+p+".keyCode", p+" is left out")
			b.drop(p)
			continue
		}
		if sc, has := b.scans[p]; has {
			if q, dup := byScan[sc]; dup {
				policy.Way(b.lost("android.scanCodeDuplicate", tp+"keys/"+model.Escape(p),
					"positions %s and %s both get the scan code %d", q, p, sc),
					"android", "pin another targets.android.keys."+p+".scanCode", p+" is left out")
				b.drop(p)
				continue
			}
			byScan[sc] = p
		}
		byCode[b.codes[p]] = p
		kept = append(kept, p)
	}
	b.pos = kept
}

// drop leaves the position p out of the build.
func (b *builder) drop(p string) {
	delete(b.codes, p)
	delete(b.scans, p)
	delete(b.system, p)
}

// keepPin keeps the file's pin of a position the build leaves out, so that pin writes the file's value back.
func (b *builder) keepPin(p string, k *model.AndroidKey) {
	if b.pin.Keys == nil {
		b.pin.Keys = map[string]*model.AndroidKey{}
	}
	b.pin.Keys[p] = k
}

// typesOwnText reports whether a system position binds anything other than the control character the system key
// itself types (Backspace U+0008, Enter U+000D or U+000A, Tab U+0009, Escape U+001B, Delete U+007F).
func (b *builder) typesOwnText(p string) bool {
	for _, layer := range b.l.Hardware.Layers {
		bd, ok := layer.Bindings[p]
		if !ok {
			continue
		}
		o := b.l.Effective(bd)
		if o.DeadKey != "" || len(o.Units) > 1 {
			return true
		}
		if len(o.Units) == 1 {
			switch o.Units[0] {
			case 0x08, 0x0d, 0x0a, 0x09, 0x1b, 0x7f:
			default:
				return true
			}
		}
	}
	return false
}

// resolve is SPEC §9.3 for a build state, except that the ["other"] layer does not apply with Control or left Alt
// held (shortcuts reach the application; targets/android.md §3).
func (b *builder) resolve(p string, s int) model.Output {
	l := b.l
	if s&(StCtrlL|StCtrlR|StAltL) != 0 {
		l = b.noOther
	}
	return b.l.Effective(l.Resolve(p, ModelState(s)))
}

// deadKeys decides the combining character of every dead key a written key reaches (rule deadKeyAccent, §4).
func (b *builder) deadKeys() {
	b.accents = map[string]uint16{}
	used := map[string]bool{}
	for _, p := range b.pos {
		if b.system[p] || !b.bound(p) {
			continue
		}
		for s := 0; s < States; s++ {
			if o := b.resolve(p, s); o.DeadKey != "" {
				used[o.DeadKey] = true
			}
		}
	}
	var ids []string
	for id := range used {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	chosen := map[string]string{}
	for _, id := range ids {
		dk := b.l.DeadKeys[id]
		if dk == nil {
			continue
		}
		var comb uint16
		if pin := b.file.DeadKeys[id]; pin != nil && pin.Accent != "" {
			u := utf16.Encode([]rune(pin.Accent))
			if len(u) == 1 && kcm.IsCombining(u[0]) {
				comb = u[0]
			} else {
				b.lost("android.deadKeyNoAccent", tp+"deadKeys/"+model.Escape(id)+"/accent",
					"%q is not a combining character Android makes a dead key of", pin.Accent)
				continue
			}
		} else {
			comb = b.chooseAccent(dk)
			if comb == 0 {
				b.lost("android.deadKeyNoAccent", "/deadKeys/"+model.Escape(id),
					"dead key %s: no Android accent composes any of its entries; its keys type its spacing text when that is one character, else nothing", id)
				continue
			}
			chosen[id] = fmt.Sprintf("U+%04X", comb)
		}
		b.accents[id] = comb
		if b.pin.DeadKeys == nil {
			b.pin.DeadKeys = map[string]*model.AndroidDeadKey{}
		}
		b.pin.DeadKeys[id] = &model.AndroidDeadKey{Accent: string(rune(comb))}
		b.compareEntries(id, dk, comb)
	}
	if len(chosen) > 0 {
		b.defaulted("deadKeyAccent", tp+"deadKeys", chosen, "the Android accent of %d dead keys", len(chosen))
	}
}

// single returns the one UTF-16 unit of a text, or false.
func single(u []uint16) (uint16, bool) {
	if len(u) != 1 {
		return 0, false
	}
	return u[0], true
}

func valueUnit(_ *model.Layout, v model.Value) (uint16, bool) {
	if v.Kind == model.ValueDeadKey {
		return 0, false
	}
	return single(v.UTF16())
}

// chooseAccent is rule deadKeyAccent: the combining character whose spacing accent is the dead key's spacing text;
// else the one that composes the most entries to their results (the lowest on a tie); 0 when none composes any.
func (b *builder) chooseAccent(dk *model.DeadKey) uint16 {
	if sp, ok := single(dk.Spacing.UTF16()); ok {
		if c := kcm.CombiningOfAccent(sp); c != 0 {
			return c
		}
	}
	best, bestN := uint16(0), 0
	for _, c := range kcm.Combinings() {
		n := 0
		for _, e := range dk.Entries {
			base, ok1 := valueUnit(b.l, e.Base)
			res, ok2 := valueUnit(b.l, e.Result)
			if ok1 && ok2 && kcm.DeadChar(c, base) == res && base != ' ' {
				n++
			}
		}
		if n > bestN {
			best, bestN = c, n
		}
	}
	return best
}

// compareEntries reports the entries Android composes differently (android.deadKeyEntryDiffers).
func (b *builder) compareEntries(id string, dk *model.DeadKey, comb uint16) {
	var diff []string
	for _, e := range dk.Entries {
		base, ok1 := valueUnit(b.l, e.Base)
		res, ok2 := valueUnit(b.l, e.Result)
		if !ok1 || !ok2 {
			diff = append(diff, "an entry whose base or result is not one character")
			continue
		}
		if got := kcm.DeadChar(comb, base); got != res {
			if got == 0 {
				diff = append(diff, fmt.Sprintf("U+%04X: Android types the accent and U+%04X, the file U+%04X", base, base, res))
			} else {
				diff = append(diff, fmt.Sprintf("U+%04X: Android U+%04X, the file U+%04X", base, got, res))
			}
		}
	}
	if len(diff) > 0 {
		e := b.lost("android.deadKeyEntryDiffers", "/deadKeys/"+model.Escape(id),
			"dead key %s: Android composes %d entries differently with U+%04X", id, len(diff), comb)
		e.Detail = map[string]any{"entries": diff}
	}
}

// cell is what a position types in a build state: one UTF-16 unit, or 0.
func (b *builder) cell(p string, s int) uint16 {
	o := b.resolve(p, s)
	path := "/positions/" + model.Escape(p)
	if o.DeadKey != "" {
		if c, ok := b.accents[o.DeadKey]; ok {
			return c
		}
		if dk := b.l.DeadKeys[o.DeadKey]; dk != nil {
			if u, ok := single(dk.Spacing.UTF16()); ok && u != 0 {
				return u
			}
		}
		return 0
	}
	u := o.Units
	switch {
	case len(u) == 0:
		return 0
	case len(u) == 2 && utf16.IsSurrogate(rune(u[0])) && utf16.DecodeRune(rune(u[0]), rune(u[1])) != unicode.ReplacementChar:
		if b.once("bmp " + p) {
			b.lost("android.outputOutsideBmp", path, "position %s types a character outside the BMP in %s: a key character map holds one UTF-16 unit; left out", p, StateName(s))
		}
		return 0
	case len(u) > 1:
		if b.once("multi " + p) {
			b.lost("android.outputMultiCharacter", path, "position %s types several characters in %s: a key character map holds one; left out", p, StateName(s))
		}
		return 0
	case u[0] == 0 || utf16.IsSurrogate(rune(u[0])):
		if b.once("unenc " + p) {
			b.lost("android.outputUnencodable", path, "position %s types U+%04X in %s, which a key character map cannot hold; left out", p, u[0], StateName(s))
		}
		return 0
	}
	if kcm.IsCombining(u[0]) && b.once("comb "+p) {
		b.lost("android.combiningIsDeadKey", path, "position %s types the combining character U+%04X in %s: Android makes it a dead key", p, u[0], StateName(s))
	}
	return u[0]
}

// numLockFallback are the navigation key codes the generic map gives the number-pad keys without Num Lock.
var numLockFallback = map[string]string{
	"KEYCODE_NUMPAD_0": "INSERT", "KEYCODE_NUMPAD_1": "MOVE_END", "KEYCODE_NUMPAD_2": "DPAD_DOWN",
	"KEYCODE_NUMPAD_3": "PAGE_DOWN", "KEYCODE_NUMPAD_4": "DPAD_LEFT", "KEYCODE_NUMPAD_5": "DPAD_CENTER",
	"KEYCODE_NUMPAD_6": "DPAD_RIGHT", "KEYCODE_NUMPAD_7": "MOVE_HOME", "KEYCODE_NUMPAD_8": "DPAD_UP",
	"KEYCODE_NUMPAD_9": "PAGE_UP", "KEYCODE_NUMPAD_DOT": "FORWARD_DEL",
}

func (b *builder) cells(p string) *[States]uint16 {
	var c [States]uint16
	if pos := b.l.Positions[p]; pos != nil && pos.NumLock != nil && *pos.NumLock {
		c[0] = b.cell(p, 0)
		for s := 1; s < States; s++ {
			if x := b.cell(p, s); x != 0 && x != c[0] && b.once("numlock "+p) {
				b.lost("android.numLockKeyReduced", "/positions/"+model.Escape(p),
					"number-pad position %s is built with Num Lock only: its base binding with Num Lock on (with Shift too), navigation without; its other layers are left out", p)
			}
		}
		return &c
	}
	for s := 0; s < States; s++ {
		c[s] = b.cell(p, s)
	}
	return &c
}

// key writes the block of one key code from its cells: the label, the generic map's fallbacks the key would lose,
// then one behaviour per state, in order of the number of modifiers, wherever the platform's lookup of the lines so
// far does not already give the state's character (targets/android.md §3).
func (b *builder) key(p, kc string, cells *[States]uint16) *kcm.Key {
	k := &kcm.Key{KeyCode: strings.TrimPrefix(kc, "KEYCODE_")}
	if lb := Label(cells[0]); lb != 0 {
		k.Lines = append(k.Lines, kcm.Line{Names: []string{"label"}, Behavior: kcm.Behavior{Char: lb}})
	}
	if pos := b.l.Positions[p]; pos != nil && pos.NumLock != nil && *pos.NumLock {
		if fb, ok := numLockFallback[kc]; ok {
			k.Lines = append(k.Lines, kcm.Line{Names: []string{"base"}, Behavior: kcm.Behavior{Fallback: fb}})
		}
		if cells[0] != 0 {
			k.Lines = append(k.Lines, kcm.Line{Names: []string{"numlock"}, Behavior: kcm.Behavior{Char: cells[0]}})
		}
		return k
	}
	switch kc {
	case "KEYCODE_SPACE":
		k.Lines = append(k.Lines,
			kcm.Line{Names: []string{"alt", "meta"}, Behavior: kcm.Behavior{Fallback: "SEARCH"}},
			kcm.Line{Names: []string{"ctrl"}, Behavior: kcm.Behavior{Fallback: "LANGUAGE_SWITCH"}})
	}
	order := make([]int, States)
	for i := range order {
		order[i] = i
	}
	pop := func(s int) int {
		n := 0
		for ; s != 0; s &= s - 1 {
			n++
		}
		return n
	}
	sort.SliceStable(order, func(i, j int) bool { return pop(order[i]) < pop(order[j]) })
	for _, s := range order {
		if k.Char(Meta(s)) == cells[s] {
			continue
		}
		bh := kcm.Behavior{Char: cells[s], None: cells[s] == 0}
		if n := len(k.Lines); n > 0 && k.Lines[n-1].Behavior == bh && !hasLabel(k.Lines[n-1]) && isState(k.Lines[n-1]) {
			k.Lines[n-1].Names = append(k.Lines[n-1].Names, StateName(s))
		} else {
			k.Lines = append(k.Lines, kcm.Line{Names: []string{StateName(s)}, Behavior: bh})
		}
	}
	for s := 0; s < States; s++ {
		if k.Char(Meta(s)) != cells[s] {
			panic(fmt.Sprintf("android build: key %s state %s types %#x, not %#x", kc, StateName(s), k.Char(Meta(s)), cells[s]))
		}
	}
	return k
}

func hasLabel(l kcm.Line) bool {
	for _, n := range l.Names {
		if n == "label" || n == "number" {
			return true
		}
	}
	return false
}

// isState reports a line written for build states (not a fallback line of the generic map).
func isState(l kcm.Line) bool { return l.Behavior.Fallback == "" && l.Behavior.Replace == "" }

// Label is the key's label: the spacing accent of a dead key's combining character, else the upper case of the base
// character (when that is one UTF-16 unit), 0 without a base character.
func Label(c uint16) uint16 {
	if c == 0 {
		return 0
	}
	if a := kcm.AccentOf(c); a != 0 {
		return a
	}
	u := unicode.ToUpper(rune(c))
	if u > 0xFFFF || utf16.IsSurrogate(u) {
		return c
	}
	return uint16(u)
}

// keywords are the Java and Kotlin keywords no package segment may be (a Kotlin hard keyword or a Java reserved
// word there does not compile).
var keywords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`abstract as assert boolean break byte case catch char class const continue
		default do double else enum extends false final finally float for fun goto if implements import in instanceof
		int interface is long native new null object package private protected public return short static strictfp
		super switch synchronized this throw throws transient true try typealias typeof val var void volatile when
		while _`) {
		keywords[w] = true
	}
}

// Keyword reports whether s is a Java or Kotlin keyword, which no package segment may be.
func Keyword(s string) bool { return keywords[s] }

// PackageSegment is PackageSlug(s) as a package segment (rule packageName): with '_' after it when it is a keyword.
func PackageSegment(s string) string {
	if p := PackageSlug(s); !keywords[p] {
		return p
	}
	return PackageSlug(s) + "_"
}

// SourcePackage reports whether p can be the package of generated sources: dot-separated identifiers of ASCII
// letters, digits and '_', none a Java or Kotlin keyword.
func SourcePackage(p string) error {
	if !sourcePackageRE.MatchString(p) {
		return fmt.Errorf("%q is not a package name (identifiers of letters, digits and _ separated by dots)", p)
	}
	for _, s := range strings.Split(p, ".") {
		if keywords[s] {
			return fmt.Errorf("%q is not a package name: %q is a Java or Kotlin keyword", p, s)
		}
	}
	return nil
}

var sourcePackageRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)
