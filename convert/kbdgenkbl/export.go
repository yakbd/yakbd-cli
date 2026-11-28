package kbdgenkbl

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/format/kbdgen"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// ToBundle writes a layout as a bundle holding exactly that one layout (coverage/kbdgen.md §5), with the report of
// what the bundle format cannot hold, its severities resolved under the layout's policies and extra.
func ToBundle(l *model.Layout, extra ...*model.OnLoss) (*kbdgen.Bundle, *loss.Report) {
	ex := &exporter{l: l, r: &loss.Report{}, deadText: map[string]string{}}
	b := &kbdgen.Bundle{Targets: map[string]*kbdgen.Node{}}
	ex.tag = Tag(l.Metadata.ID)
	b.Project = ex.project()
	ex.targets(b)
	b.Layouts = []*kbdgen.LayoutFile{{Tag: ex.tag, Node: ex.layout()}}
	var x *model.OnLoss
	if len(extra) > 0 {
		x = extra[0]
	}
	policy.Resolve(ex.r, l, "", x)
	return b, ex.r
}

// Tag is the layout file's tag of a layout id: the id without its -t- extension (kbdgen names a layout by a
// language tag, coverage/kbdgen.md §3).
func Tag(id string) string {
	tag := id
	if i := strings.Index(tag, "-t-"); i >= 0 {
		rest := tag[i+3:]
		tag = tag[:i]
		if j := strings.Index(rest, "-x-"); j >= 0 {
			tag += rest[j:]
		}
	}
	if tag == "" {
		tag = "und"
	}
	return tag
}

type exporter struct {
	l        *model.Layout
	r        *loss.Report
	tag      string
	deadText map[string]string // dead key id -> its text in the bundle
	lp       *kbdgen.Node      // the longpress map being written
	lpOf     map[string]string // text -> its longpress choices as written
	said     map[string]bool   // entries made: a key reported in every layer is reported once
}

func (ex *exporter) lost(kind, path string, detail map[string]any, format string, args ...any) {
	if ex.said == nil {
		ex.said = map[string]bool{}
	}
	if s := kind + fmt.Sprintf(format, args...); ex.said[s] {
		return
	} else {
		ex.said[s] = true
	}
	ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf(kind), Code: kind, Where: loss.Where{Path: path},
		Message: fmt.Sprintf(format, args...), Detail: detail})
}

func (ex *exporter) project() *kbdgen.Node {
	m := ex.l.Metadata
	primary, _, _ := strings.Cut(ex.tag, "-")
	desc := m.Description
	if desc == "" {
		desc = m.Name
	}
	author, email := "", ""
	if len(m.Authors) > 0 {
		author, email = m.Authors[0].Name, m.Authors[0].Email
	}
	return kbdgen.M("locales", kbdgen.M(primary, kbdgen.M("name", m.Name, "description", desc)),
		"author", author, "copyright", m.Copyright, "email", email, "organisation", m.Organization)
}

// targets writes targets/android.yaml, ios.yaml and macos.yaml from the targets that have their fields; kbdgen
// requires its members, so a missing version is "1.0.0" and a missing build 1.
func (ex *exporter) targets(b *kbdgen.Bundle) {
	t := ex.l.Targets
	if t == nil {
		return
	}
	or := func(s, d string) string {
		if s == "" {
			return d
		}
		return s
	}
	if a := t.AndroidIME; a != nil && (a.PackageName != "" || a.VersionName != "" || a.VersionCode != 0) {
		code := a.VersionCode
		if code == 0 {
			code = 1
		}
		b.Targets["android"] = kbdgen.M("packageId", a.PackageName, "version", or(a.VersionName, "1.0.0"),
			"build", kbdgen.I(code))
	}
	if i := t.IOS; i != nil && (i.BundleID != "" || i.AppName != "" || i.BundleVersion != "") {
		b.Targets["ios"] = kbdgen.M("packageId", i.BundleID, "bundleName", or(i.AppName, ex.l.Metadata.Name),
			"version", or(i.BundleVersion, "1.0.0"), "build", kbdgen.I(1))
	}
	if m := t.MacOS; m != nil && (m.BundleID != "" || m.BundleName != "" || m.BundleVersion != "") {
		b.Targets["macos"] = kbdgen.M("packageId", m.BundleID, "bundleName", or(m.BundleName, ex.l.Metadata.Name),
			"version", or(m.BundleVersion, "1.0.0"), "build", "1", "codeSignId", "")
	}
}

func (ex *exporter) layout() *kbdgen.Node {
	l := ex.l
	n := &kbdgen.Node{Kind: kbdgen.Map}
	primary, _, _ := strings.Cut(ex.tag, "-")
	dn := kbdgen.M(primary, l.Metadata.Name)
	var langs []string
	for k := range l.Metadata.LocalizedNames {
		if k != primary {
			langs = append(langs, k)
		}
	}
	sort.Strings(langs)
	for _, k := range langs {
		dn.Add(k, kbdgen.S(l.Metadata.LocalizedNames[k]))
	}
	// kbdgen's Android build needs an English display name: the layout's name when it has none
	if len(l.Touch) > 0 && dn.Get("en") == nil {
		dn.Add("en", kbdgen.S(l.Metadata.Name))
	}
	n.Add("displayNames", dn)
	ex.deadKeyTexts()
	if hw := ex.hardware(); hw != nil {
		for _, s := range hwSections {
			if sec := hw(s.name, s.layers); sec != nil {
				n.Add(s.name, sec)
			}
		}
	}
	ios, android, lp := ex.touch()
	if ios != nil {
		n.Add("iOS", ios)
	}
	if android != nil {
		n.Add("android", android)
	}
	if lp != nil {
		n.Add("longpress", lp)
	}
	if tr := ex.transforms(); tr != nil {
		n.Add("transforms", tr)
	}
	if kn := ex.keyNames(); kn != nil {
		n.Add("keyNames", kn)
	}
	if l.Transforms != nil && (len(l.Transforms.Simple) > 0 || len(l.Transforms.Backspace) > 0) {
		ex.lost("kbdgen.transformNotExpressible", "/transforms", nil,
			"transforms: kbdgen's transforms are dead-key trees only; the file's transforms are left out")
	}
	ex.generalLosses()
	return n
}

// deadKeyTexts gives every dead key its text in the bundle: its spacing; a second dead key with the same text
// cannot be told apart (kbdgen names dead keys by their text).
func (ex *exporter) deadKeyTexts() {
	ids := make([]string, 0, len(ex.l.DeadKeys))
	for id := range ex.l.DeadKeys {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	byText := map[string]string{}
	for _, id := range ids {
		t := textOf(ex.l.DeadKeys[id].Spacing)
		if t == "" {
			ex.lost("kbdgen.deadKeyNotExpressible", "/deadKeys/"+id, nil, "dead key %s: no spacing text to name it by", id)
			continue
		}
		if other, ok := byText[t]; ok {
			ex.lost("kbdgen.deadKeyNotExpressible", "/deadKeys/"+id, map[string]any{"same": other},
				"dead key %s has the spacing text of %s; kbdgen names dead keys by their text, so it is left out", id, other)
			continue
		}
		byText[t] = id
		ex.deadText[id] = t
	}
}

func textOf(t model.TextOrUnits) string {
	if t.Units != nil {
		return string(utf16.Decode(t.Units))
	}
	return t.Text
}

func valueText(v model.Value) string {
	if v.Units != nil {
		return string(utf16.Decode(v.Units))
	}
	return v.Text
}

// effective is what a binding or key types, for a bundle: text, or the text of a dead key (dead true); ok false
// for nothing.
func (ex *exporter) bindingText(b *model.Binding) (text string, dead, ok bool) {
	if b == nil {
		return "", false, false
	}
	if b.Kind == model.BindDeadKey {
		t, ok := ex.deadText[b.DeadKey]
		return t, true, ok
	}
	if b.Kind == model.BindKey {
		k := ex.l.Keys[b.Key]
		if k == nil {
			k, _ = model.ImpliedKey(b.Key)
		}
		if k != nil && k.DeadKey != "" {
			t, ok := ex.deadText[k.DeadKey]
			return t, true, ok
		}
	}
	o := ex.l.Effective(b)
	if o.DeadKey != "" {
		t, ok := ex.deadText[o.DeadKey]
		return t, true, ok
	}
	if len(o.Units) == 0 {
		return "", false, false
	}
	return string(utf16.Decode(o.Units)), false, true
}

// hardware returns a function writing one hardware section with the layers it has.
func (ex *exporter) hardware() func(section string, has []string) *kbdgen.Node {
	hw := ex.l.Hardware
	if hw == nil || len(hw.Layers) == 0 {
		return nil
	}
	type named struct {
		name  string
		layer *model.HardwareLayer
	}
	var layers []named
	inISO := map[string]bool{}
	for _, p := range iso {
		inISO[p] = true
	}
	for i, hl := range hw.Layers {
		path := fmt.Sprintf("/hardware/layers/%d", i)
		for _, ms := range hl.Modifiers {
			name := ""
			for _, h := range hwLayers {
				if sameSet(h.mods, ms) {
					name = h.name
				}
			}
			if name == "" {
				ex.lost("kbdgen.layerNotExpressible", path, map[string]any{"modifiers": ms},
					"hardware layer %d: the modifier set %v has no kbdgen layer name", i, []string(ms))
				continue
			}
			layers = append(layers, named{name, hl})
		}
		var outside []string
		for p := range hl.Bindings {
			if !inISO[p] && p != "Space" {
				outside = append(outside, p)
			}
		}
		if len(outside) > 0 {
			sort.Strings(outside)
			ex.lost("kbdgen.layerNotExpressible", path, map[string]any{"positions": outside},
				"hardware layer %d: positions outside kbdgen's ISO order are left out: %s", i, strings.Join(outside, " "))
		}
	}
	sort.SliceStable(layers, func(i, j int) bool { return hwIndex(layers[i].name) < hwIndex(layers[j].name) })
	return func(section string, has []string) *kbdgen.Node {
		ok := map[string]bool{}
		for _, h := range has {
			ok[h] = true
		}
		ls := &kbdgen.Node{Kind: kbdgen.Map}
		dead := &kbdgen.Node{Kind: kbdgen.Map}
		space := &kbdgen.Node{Kind: kbdgen.Map}
		seen := map[string]bool{}
		for _, nl := range layers {
			if seen[nl.name] {
				continue
			}
			seen[nl.name] = true
			if !ok[nl.name] {
				ex.lost("kbdgen.layerNotExpressible", "/hardware", map[string]any{"section": section, "layer": nl.name},
					"the %s section has no layer %s; left out there", section, nl.name)
				continue
			}
			var rows []string
			var deadList []string
			var row []string
			bounds := map[int]bool{12: true, 24: true, 36: true}
			var nonBMP []string
			for i, p := range iso {
				text, isDead, has := ex.bindingText(nl.layer.Bindings[p])
				tok := `\u{0}`
				if has {
					if section == "windows" && (strings.ContainsFunc(text, func(r rune) bool { return r > 0xffff }) ||
						len(utf16.Encode([]rune(text))) > 4) {
						nonBMP = append(nonBMP, p)
					} else {
						tok = encode(text)
						if isDead && !contains(deadList, text) {
							deadList = append(deadList, text)
						}
					}
				}
				row = append(row, tok)
				if bounds[i] {
					rows = append(rows, strings.Join(row, " "))
					row = nil
				}
			}
			rows = append(rows, strings.Join(row, " "))
			if len(nonBMP) > 0 {
				ex.lost("kbdgen.layerNotExpressible", "/hardware", map[string]any{"section": section, "layer": nl.name,
					"positions": nonBMP}, "windows layer %s: outputs beyond the BMP or longer than four UTF-16 units "+
					"(kbdgen's .klc writer refuses them) are left out: %s", nl.name, strings.Join(nonBMP, " "))
			}
			ls.Add(nl.name, kbdgen.S(strings.Join(rows, "\n")+"\n"))
			if len(deadList) > 0 {
				seq := &kbdgen.Node{Kind: kbdgen.Seq}
				for _, d := range deadList {
					seq.Items = append(seq.Items, kbdgen.S(d))
				}
				dead.Add(nl.name, seq)
			}
			if b := nl.layer.Bindings["Space"]; b != nil {
				if t, _, ok := ex.bindingText(b); ok && section == "macOS" {
					space.Add(nl.name, kbdgen.S(encode(t)))
				} else if section != "macOS" {
					ex.lost("kbdgen.layerNotExpressible", "/hardware", map[string]any{"section": section, "layer": nl.name,
						"positions": []string{"Space"}}, "the %s section has no Space key; its binding in layer %s is left out",
						section, nl.name)
				}
			}
		}
		if len(ls.Pairs) == 0 {
			return nil
		}
		sec := kbdgen.M("primary", kbdgen.M("layers", ls))
		if len(dead.Pairs) > 0 {
			sec.Add("deadKeys", dead)
		}
		if len(space.Pairs) > 0 {
			sec.Add("space", space)
		}
		return sec
	}
}

func hwIndex(name string) int {
	for i, h := range hwLayers {
		if h.name == name {
			return i
		}
	}
	return len(hwLayers)
}

func sameSet(a []string, b model.ModifierSet) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !b.Has(x) {
			return false
		}
	}
	return true
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// key returns a key of the file or an implied key.
func (ex *exporter) key(id string) *model.Key {
	if k := ex.l.Keys[id]; k != nil {
		return k
	}
	k, _ := model.ImpliedKey(id)
	return k
}

// touch writes the iOS and android sections and the longpress map.
func (ex *exporter) touch() (ios, android, longpress *kbdgen.Node) {
	sets := ex.l.Touch
	if len(sets) == 0 {
		return nil, nil, nil
	}
	type cand struct {
		i     int
		set   *model.TouchLayerSet
		class string
	}
	var phones, tablets []cand
	for i, s := range sets {
		path := fmt.Sprintf("/touch/%d", i)
		if s.Orientation != "" {
			ex.lost("kbdgen.setNotExpressible", path, nil, "touch set %d is for one orientation; kbdgen has no orientations", i)
			continue
		}
		class := s.DeviceClass
		if class == "" {
			class = "phone"
			if s.MinDeviceWidth >= 90 {
				class = "tablet"
			}
			ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf("general.deviceClassDerived"),
				Code: "general.deviceClassDerived", Where: loss.Where{Path: path}, Message: fmt.Sprintf(
					"touch set %d: device class %s from minDeviceWidth %d", i, class, s.MinDeviceWidth)})
		}
		if s.SystemRow == nil || !*s.SystemRow {
			ex.lost("kbdgen.geometryDropped", path, nil, "touch set %d has its own bottom row; kbdgen's templates add "+
				"theirs below it", i)
		}
		if class == "tablet" {
			tablets = append(tablets, cand{i, s, class})
		} else {
			phones = append(phones, cand{i, s, class})
		}
	}
	sort.SliceStable(phones, func(a, b int) bool { return phones[a].set.MinDeviceWidth > phones[b].set.MinDeviceWidth })
	sort.SliceStable(tablets, func(a, b int) bool { return tablets[a].set.MinDeviceWidth < tablets[b].set.MinDeviceWidth })
	for _, c := range phones[min(1, len(phones)):] {
		ex.lost("kbdgen.setNotExpressible", fmt.Sprintf("/touch/%d", c.i), nil, "touch set %d: kbdgen has one phone block (primary)", c.i)
	}
	for _, c := range tablets[min(2, len(tablets)):] {
		ex.lost("kbdgen.setNotExpressible", fmt.Sprintf("/touch/%d", c.i), nil, "touch set %d: kbdgen has two tablet blocks", c.i)
	}
	ex.lp = &kbdgen.Node{Kind: kbdgen.Map}
	ex.lpOf = map[string]string{}
	ios = &kbdgen.Node{Kind: kbdgen.Map}
	iosDead := map[string][]string{}
	android = &kbdgen.Node{Kind: kbdgen.Map}
	if len(phones) > 0 {
		ios.Add("primary", ex.block(phones[0].i, phones[0].set, true, iosDead))
	}
	if len(tablets) > 0 {
		ios.Add("iPad-9in", ex.block(tablets[0].i, tablets[0].set, true, iosDead))
	}
	if len(tablets) > 1 {
		ios.Add("iPad-12in", ex.block(tablets[1].i, tablets[1].set, true, iosDead))
	}
	if len(ios.Pairs) == 0 {
		return nil, nil, nil
	}
	ph, tb := phones, tablets
	if len(ph) == 0 {
		ph = tb
	}
	if len(tb) == 0 {
		tb = ph
	}
	android.Add("primary", ex.block(ph[0].i, ph[0].set, false, nil))
	android.Add("tablet-600", ex.block(tb[0].i, tb[0].set, false, nil))
	if len(iosDead) > 0 {
		dk := &kbdgen.Node{Kind: kbdgen.Map}
		for _, tl := range touchLayers {
			if l := iosDead[tl.kbdgen]; len(l) > 0 {
				seq := &kbdgen.Node{Kind: kbdgen.Seq}
				for _, t := range l {
					seq.Items = append(seq.Items, kbdgen.S(t))
				}
				dk.Add(tl.kbdgen, seq)
			}
		}
		ios.Add("deadKeys", dk)
	}
	if len(ex.lp.Pairs) == 0 {
		ex.lp = nil
	}
	return ios, android, ex.lp
}

// block writes one device block of a touch set. widths: the iOS section, which keeps special keys' widths.
func (ex *exporter) block(i int, s *model.TouchLayerSet, iosSec bool, dead map[string][]string) *kbdgen.Node {
	sec := "android"
	if iosSec {
		sec = "iOS"
	}
	ls := &kbdgen.Node{Kind: kbdgen.Map}
	for li, layer := range s.Layers {
		path := fmt.Sprintf("/touch/%d/layers/%d", i, li)
		name := ""
		for _, tl := range touchLayers {
			if tl.id == layer.ID {
				name = tl.kbdgen
			}
		}
		if name == "" || (!iosSec && name != "default" && name != "shift") {
			ex.lost("kbdgen.layerNotExpressible", path, map[string]any{"section": sec, "layer": layer.ID},
				"touch layer %s has no kbdgen layer name in the %s section", layer.ID, sec)
			continue
		}
		if iosSec && layer.RowHeights != nil {
			ex.lost("kbdgen.geometryDropped", path+"/rowHeights", nil, "touch layer %s: kbdgen has no row heights", layer.ID)
		}
		var rows []string
		for _, row := range layer.Rows {
			var toks []string
			for _, id := range row {
				tok, isDead, text := ex.touchToken(id, layer.ID, iosSec, path)
				if tok == "" {
					continue
				}
				toks = append(toks, tok)
				if isDead && iosSec && !contains(dead[name], text) {
					dead[name] = append(dead[name], text)
				}
			}
			if len(toks) > 0 {
				rows = append(rows, strings.Join(toks, " "))
			}
		}
		ls.Add(name, kbdgen.S(strings.Join(rows, "\n")+"\n"))
	}
	return kbdgen.M("layers", ls)
}

// touchToken returns the bundle token of a touch key in layer, "" for a key the row strings cannot place.
func (ex *exporter) touchToken(id, layer string, iosSec bool, path string) (tok string, dead bool, text string) {
	k := ex.key(id)
	if k == nil {
		return "", false, ""
	}
	once := iosSec // report key properties once, from the iOS section
	if once {
		if k.Stretch && id != "space" && !(k.Output != nil && k.Output.TextOf() == " ") {
			ex.lost("kbdgen.geometryDropped", path, map[string]any{"key": id}, "key %s: stretch", id)
		}
		if k.Hint != "" {
			ex.lost("kbdgen.geometryDropped", path, map[string]any{"key": id}, "key %s: hint", id)
		}
		if k.FlickID != "" {
			ex.lost("kbdgen.gestureDropped", path, map[string]any{"key": id}, "key %s: flicks", id)
		}
		if len(k.MultiTapKeyIDs) > 0 && !(k.Function == "shift" && ex.capsMultiTap(k)) {
			ex.lost("kbdgen.gestureDropped", path, map[string]any{"key": id}, "key %s: multi-tap", id)
		}
	}
	name := ""
	switch {
	case k.Gap:
		name = "spacer"
	case k.Function == "shift":
		name = "shift"
	case k.Function == "capsLock":
		name = "caps"
	case k.Function == "nextKeyboard":
		name = "keyboard"
	case k.Function == "backspace" && k.Output == nil:
		name = "backspace"
	case k.Function == "enter" && k.Output == nil:
		name = "return"
	case k.Function == "tab" && k.Output == nil:
		name = "tab"
	case k.LayerID != "" && k.Output == nil && k.DeadKey == "":
		switch {
		case k.LayerID == "symbols2", k.LayerID == "symbols1" && layer == "symbols2":
			name = "shiftSymbols"
		case k.LayerID == "symbols1", k.LayerID == "base" && (layer == "symbols1" || layer == "symbols2"):
			name = "symbols"
		}
	case k.DeadKey != "":
		t, ok := ex.deadText[k.DeadKey]
		if !ok {
			return "", false, ""
		}
		tok, dead, text = encode(t), true, t
	case k.Output != nil:
		o := ex.l.Effective(&model.Binding{Kind: model.BindKey, Key: id})
		t := string(utf16.Decode(o.Units))
		if t == " " {
			name = "spacebar"
		} else if t != "" {
			tok, text = encode(t), t
			if k.LayerID != "" && once {
				ex.lost("kbdgen.geometryDropped", path, map[string]any{"key": id}, "key %s: kbdgen keys that type text do not switch layers", id)
			}
			ex.longPress(id, k, t, path, once)
		}
	}
	if tok == "" && name == "" {
		if once {
			ex.lost("kbdgen.geometryDropped", path, map[string]any{"key": id}, "key %s cannot be written as a kbdgen key; left out", id)
		}
		return "", false, ""
	}
	w := 1.0
	if k.Width != nil {
		w = *k.Width
	}
	if name != "" {
		tok = `\s{` + name
		if w != 1 && iosSec {
			tok += ":" + fmtWidth(w)
		}
		tok += "}"
	}
	if w != 1 && !(iosSec && name != "") {
		ex.lost("kbdgen.geometryDropped", path, map[string]any{"key": id, "section": sec(iosSec)},
			"key %s: width %s (kbdgen keeps the widths of special keys, on iOS only)", id, fmtWidth(w))
	}
	return tok, dead, text
}

// capsMultiTap: a shift key whose multi-tap is only a caps-lock key (the import's shape of a caps layer).
func (ex *exporter) capsMultiTap(k *model.Key) bool {
	if len(k.MultiTapKeyIDs) != 1 {
		return false
	}
	c := ex.key(k.MultiTapKeyIDs[0])
	return c != nil && c.Function == "capsLock"
}

// longPress adds a key's long-press choices to the longpress map by its text.
func (ex *exporter) longPress(id string, k *model.Key, text, path string, report bool) {
	if len(k.LongPressKeyIDs) == 0 {
		return
	}
	var choices []string
	for _, c := range k.LongPressKeyIDs {
		ck := ex.key(c)
		if ck == nil {
			continue
		}
		o := ex.l.Effective(&model.Binding{Kind: model.BindKey, Key: c})
		if t := string(utf16.Decode(o.Units)); t != "" {
			choices = append(choices, encode(t))
		}
	}
	v := strings.Join(choices, " ")
	key := encode(text)
	if prev, ok := ex.lpOf[key]; ok {
		if prev != v && report {
			ex.lost("kbdgen.gestureDropped", path, map[string]any{"key": id},
				"key %s: kbdgen's longpress is one list per text; the first list of %q is kept", id, text)
		}
		return
	}
	if report && k.LongPressDefaultKeyID != "" && k.LongPressDefaultKeyID != k.LongPressKeyIDs[0] {
		ex.lost("kbdgen.gestureDropped", path, map[string]any{"key": id}, "key %s: long-press default", id)
	}
	ex.lpOf[key] = v
	ex.lp.Add(key, kbdgen.S(v))
}

// transforms writes the dead keys as kbdgen's transform tree.
func (ex *exporter) transforms() *kbdgen.Node {
	ids := make([]string, 0, len(ex.deadText))
	for id := range ex.deadText {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	// a dead key that is only the result of another is written inside that one's tree, not at the first level
	chained := map[string]bool{}
	for _, id := range ids {
		for _, e := range ex.l.DeadKeys[id].Entries {
			if e.Result.DeadKey != "" {
				chained[e.Result.DeadKey] = true
			}
		}
	}
	bound := ex.boundDeadKeys()
	n := &kbdgen.Node{Kind: kbdgen.Map}
	for _, id := range ids {
		if chained[id] && !bound[id] {
			continue
		}
		if tree := ex.tree(id, map[string]bool{}); tree != nil {
			n.Add(encode(ex.deadText[id]), tree)
		}
	}
	if len(n.Pairs) == 0 {
		return nil
	}
	return n
}

// boundDeadKeys are the dead keys a binding or a key names.
func (ex *exporter) boundDeadKeys() map[string]bool {
	out := map[string]bool{}
	for _, k := range ex.l.Keys {
		if k.DeadKey != "" {
			out[k.DeadKey] = true
		}
	}
	if hw := ex.l.Hardware; hw != nil {
		for _, hl := range hw.Layers {
			for _, b := range hl.Bindings {
				if b.Kind == model.BindDeadKey {
					out[b.DeadKey] = true
				}
			}
		}
	}
	return out
}

func (ex *exporter) tree(id string, path map[string]bool) *kbdgen.Node {
	dk := ex.l.DeadKeys[id]
	p := "/deadKeys/" + id
	if path[id] {
		ex.lost("kbdgen.deadKeyNotExpressible", p, nil, "dead key %s: a cycle of chained dead keys is cut", id)
		return nil
	}
	path[id] = true
	defer delete(path, id)
	if dk.NoMatch != "" && dk.NoMatch != "emitBoth" {
		ex.lost("kbdgen.deadKeyNotExpressible", p, nil, "dead key %s: noMatch %s (kbdgen emits both)", id, dk.NoMatch)
	}
	if dk.Name != "" || dk.Display != nil {
		ex.lost("kbdgen.deadKeyNotExpressible", p, nil, "dead key %s: name and display", id)
	}
	n := &kbdgen.Node{Kind: kbdgen.Map}
	seen := map[string]bool{}
	for _, e := range dk.Entries {
		var base string
		if e.Base.DeadKey != "" {
			base = ex.deadText[e.Base.DeadKey]
		} else {
			base = valueText(e.Base)
		}
		if base == "" || seen[base] {
			continue
		}
		seen[base] = true
		if e.Result.DeadKey != "" {
			if _, ok := ex.deadText[e.Result.DeadKey]; !ok {
				continue
			}
			if sub := ex.tree(e.Result.DeadKey, path); sub != nil {
				n.Add(encodeKey(base), sub)
			}
			continue
		}
		n.Add(encodeKey(base), kbdgen.S(encodeKey(valueText(e.Result))))
	}
	if len(n.Pairs) == 0 {
		return nil // a dead key without entries is only in the deadKeys lists
	}
	return n
}

// encodeKey writes a transform text: kbdgen keeps white space in transform keys and values as it is (a space is
// the entry of " "), so only control characters are escaped.
func encodeKey(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < ' ' || r == 0x7f {
			fmt.Fprintf(&b, `\u{%X}`, r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// keyNames writes the displays of the space and enter keys.
func (ex *exporter) keyNames() *kbdgen.Node {
	d := ex.l.Displays
	if d == nil {
		return nil
	}
	space, ret := "", ""
	for _, e := range d.Entries {
		if e.KeyID == "" {
			continue
		}
		k := ex.key(e.KeyID)
		if k == nil {
			continue
		}
		t := e.Display.TextOf()
		switch {
		case k.Function == "enter" && ret == "":
			ret = t
		case (e.KeyID == "space" || (k.Output != nil && k.Output.TextOf() == " ")) && space == "":
			space = t
		}
	}
	if space == "" && ret == "" {
		return nil
	}
	if space == "" {
		space = "space"
	}
	if ret == "" {
		ret = "return"
	}
	return kbdgen.M("space", space, "return", ret)
}

// generalLosses reports what a bundle has no place for at all.
func (ex *exporter) generalLosses() {
	l := ex.l
	if len(l.Tests) > 0 {
		ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf("general.testsDropped"), Code: "general.testsDropped",
			Where: loss.Where{Path: "/tests"}, Message: "tests: a bundle has none"})
	}
	if len(l.Extensions) > 0 {
		ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf("general.extensionDropped"), Code: "general.extensionDropped",
			Where: loss.Where{Path: "/extensions"}, Message: "extensions: a bundle has none"})
	}
	var md []string
	m := l.Metadata
	if len(m.Authors) > 1 {
		md = append(md, "authors")
	}
	if m.License != "" {
		md = append(md, "license")
	}
	if m.Attribution != "" {
		md = append(md, "attribution")
	}
	if m.Version != "" {
		md = append(md, "version")
	}
	if len(md) > 0 {
		ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf("general.metadataDropped"), Code: "general.metadataDropped",
			Where: loss.Where{Path: "/metadata"}, Message: "metadata a bundle has no field for: " + strings.Join(md, ", "),
			Detail: map[string]any{"members": md}})
	}
	if l.Displays != nil {
		n := 0
		for _, e := range l.Displays.Entries {
			k := ex.key(e.KeyID)
			if e.KeyID == "" || k == nil || !(k.Function == "enter" || e.KeyID == "space" || (k.Output != nil && k.Output.TextOf() == " ")) {
				n++
			}
		}
		if n > 0 {
			ex.r.Append(loss.Entry{Class: loss.Loss, Severity: severityOf("general.displayDropped"), Code: "general.displayDropped",
				Where: loss.Where{Path: "/displays"}, Message: fmt.Sprintf("%d display(s) other than the space and enter keys' names", n)})
		}
	}
}

func sec(ios bool) string {
	if ios {
		return "iOS"
	}
	return "android"
}
