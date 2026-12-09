package kmnkbl

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// --- transforms ---

type transformSet struct {
	group *model.TransformGroup
	seen  map[string]bool
}

func (t *transformSet) add(from, to string) {
	if t.seen[from] {
		return
	}
	t.seen[from] = true
	tr := model.Transform{From: from}
	if to != "" {
		tr.To = &to
	}
	t.group.Transforms = append(t.group.Transforms, tr)
}

// transforms: rules of the main group with a context become transforms on the key's own output; groups reached by
// `match > use(g)` become further transform groups (coverage/kmn.md §3).
func (im *importer) transforms() {
	var groups []*model.TransformGroup
	first := &transformSet{group: &model.TransformGroup{}, seen: map[string]bool{}}
	events := im.allEvents()
	contextRules := 0
	for _, r := range im.rules {
		ctx := matchItems(r.Context)
		if r.Kind != kmn.RuleNormal || r.Key == nil || len(ctx) == 0 {
			continue
		}
		if len(ctx) == 1 && ctx[0].Func() == "dk" && im.deadKeys[strings.ToLower(ctx[0].Arg(0))] {
			continue // a dead-key entry (deadKeyTables)
		}
		prefix, celems, ok := im.contextPattern(r, ctx)
		if !ok {
			continue
		}
		alts := im.keyAlternatives(r.Key)
		any := false
		codes := map[string]bool{}
		for _, k := range alts {
			codes[keyCode(k)] = true
		}
		for _, ev := range events {
			if !codes[strings.ToUpper(ev.code)] {
				continue
			}
			idx := -1
			for i, k := range alts {
				if im.matchKey(k, ev) {
					idx = i
					break
				}
			}
			if idx < 0 {
				continue
			}
			if pass, ok := im.condition(r, ev); !ok {
				im.lose(r, "a condition that depends on the operating system, browser or base layout")
				break
			} else if !pass {
				continue
			}
			own, _ := im.evalKey(ev, "")
			if own.none || own.dk != "" || own.text() == "" {
				continue
			}
			to, ok := im.toPattern(r, celems, idx)
			if !ok {
				break
			}
			first.add(prefix+markedPattern(own.items), to)
			any = true
		}
		if any {
			contextRules++
		}
	}
	if contextRules > 0 {
		im.r.Lost(loss.Accepted, "kmn.contextRuleAsTransform", loss.Where{File: im.name},
			"%d rules with a context became transforms on their key's own output: they now also apply when another key types the same text after that context", contextRules)
	}
	if len(first.group.Transforms) > 0 {
		groups = append(groups, first.group)
	}
	// the chain of context-only groups
	seen := map[*kmn.Group]bool{im.main: true}
	g := im.next(im.main)
	for g != nil && !seen[g] {
		seen[g] = true
		if g.UsingKeys {
			im.r.Lost(loss.Warning, "kmn.ruleNotExpressible", im.at(g.Line), "group %s uses keys but is reached by use(): not kept", g.Name)
			break
		}
		set := &transformSet{group: &model.TransformGroup{}, seen: map[string]bool{}}
		for _, r := range ordered(g.Rules) {
			if r.Kind != kmn.RuleNormal {
				continue
			}
			ctx := matchItems(r.Context)
			if len(ctx) == 0 {
				im.lose(r, "a rule without context in a context group")
				continue
			}
			if pass, ok := im.condition(r, event{}); !ok || !pass {
				if !ok {
					im.lose(r, "a condition that depends on the operating system, browser or base layout")
				}
				continue
			}
			prefix, celems, ok := im.contextPattern(r, ctx)
			if !ok {
				continue
			}
			to, ok := im.toPattern(r, celems, -1)
			if !ok {
				continue
			}
			set.add(prefix, to)
		}
		if len(set.group.Transforms) > 0 {
			groups = append(groups, set.group)
		}
		g = im.next(g)
	}
	for _, r := range im.main.Rules {
		if r.Kind == kmn.RuleNoMatch {
			im.lose(r, "nomatch in the key group (Keyman's fallback for keys without a rule)")
		}
	}
	if len(groups) > 0 {
		im.l.Transforms = &model.Transforms{Simple: groups}
	}
}

// next is the group a group's match rule hands over to (`match > use(g)`), or nil.
func (im *importer) next(g *kmn.Group) *kmn.Group {
	var match, nomatch string
	for _, r := range g.Rules {
		if r.Kind == kmn.RuleNormal {
			continue
		}
		for _, it := range r.Output {
			if it.Func() == "use" {
				if r.Kind == kmn.RuleMatch {
					match = it.Arg(0)
				} else {
					nomatch = it.Arg(0)
				}
			}
		}
	}
	if g != im.main && match != nomatch && match != "" {
		im.r.Lost(loss.Warning, "kmn.ruleNotExpressible", im.at(g.Line),
			"group %s hands over to %s only after a match: written as always (transform groups run in order)", g.Name, match)
	}
	if match == "" {
		match = nomatch
	}
	if match == "" {
		return nil
	}
	return im.f.Group(match)
}

// celem is one context position: a character, a set (any(), with its capture group), a marker.
type celem struct {
	text   string
	set    string // the variable id
	store  string // the store name
	group  int
	marker string
}

// contextPattern writes a rule's context as a transform pattern.
func (im *importer) contextPattern(r *kmn.Rule, ctx []kmn.Item) (string, []celem, bool) {
	var b strings.Builder
	var els []celem
	groups := 0
	for _, it := range ctx {
		switch {
		case it.Kind == kmn.ItemText:
			for _, c := range it.Text {
				b.WriteString(escapePattern(string(c)))
				els = append(els, celem{text: string(c)})
			}
		case it.Kind == kmn.ItemConst:
			t, ok := im.constant(it.Text)
			if !ok {
				im.lose(r, "unknown constant $"+it.Text)
				return "", nil, false
			}
			b.WriteString(escapePattern(t))
			els = append(els, celem{text: t})
		case it.Func() == "any":
			v, ok := im.setVariable(it.Arg(0))
			if !ok {
				im.lose(r, "any() of a store that is not characters")
				return "", nil, false
			}
			groups++
			b.WriteString("($[" + v + "])")
			els = append(els, celem{set: v, store: it.Arg(0), group: groups})
		case it.Func() == "dk":
			n := strings.ToLower(it.Arg(0))
			if !im.markers[n] {
				im.lose(r, "a dead key inside a longer context")
				return "", nil, false
			}
			b.WriteString(`\m{` + n + `}`)
			els = append(els, celem{marker: n})
		default:
			im.lose(r, it.String()+" in a context has no place in the format")
			return "", nil, false
		}
	}
	return b.String(), els, true
}

// setVariable makes (once) the set variable of a store of characters.
func (im *importer) setVariable(store string) (string, bool) {
	key := strings.ToLower(store)
	if v, ok := im.vars[key]; ok {
		return v, v != ""
	}
	el := im.elements(store, 0)
	var vals []string
	for _, e := range el {
		if e.kind != "char" {
			im.vars[key] = ""
			return "", false
		}
		vals = append(vals, setValue(e.text))
	}
	if len(vals) == 0 {
		im.vars[key] = ""
		return "", false
	}
	var id strings.Builder
	for _, c := range store {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
			id.WriteRune(c)
		}
	}
	v := id.String()
	if len(v) > 28 {
		v = v[:28]
	}
	if v == "" {
		v = "s"
	}
	for i := 2; im.varTaken(v); i++ {
		v = fmt.Sprintf("%s%d", strings.TrimRight(v, "0123456789"), i)
	}
	im.vars[key] = v
	im.l.Variables = append(im.l.Variables, &model.Variable{ID: v, Type: "set", Value: strings.Join(vals, " ")})
	return v, true
}

func (im *importer) varTaken(v string) bool {
	for _, x := range im.l.Variables {
		if x.ID == v {
			return true
		}
	}
	return false
}

// setValue writes one element of a set variable: blanks and characters with a meaning escaped.
func setValue(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c == ' ' || c == '\t' || c < 0x20 || strings.ContainsRune(`\[](){}.*+?|^$`, c) {
			b.WriteString(`\u{` + strconv.FormatInt(int64(c), 16) + `}`)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

func markedPattern(items []model.MarkedItem) string {
	var b strings.Builder
	for _, it := range items {
		if it.Marker != "" {
			b.WriteString(`\m{` + it.Marker + `}`)
		} else {
			b.WriteString(escapePattern(it.Text))
		}
	}
	return b.String()
}

// toPattern writes a rule's output as a transform's to. keyIdx is the key's index in its any() store (-1: none).
func (im *importer) toPattern(r *kmn.Rule, ctx []celem, keyIdx int) (string, bool) {
	var b strings.Builder
	elem := func(e celem) {
		switch {
		case e.set != "":
			b.WriteString("$" + strconv.Itoa(e.group))
		case e.marker != "":
			b.WriteString(`\m{` + e.marker + `}`)
		default:
			b.WriteString(escapePattern(e.text))
		}
	}
	for _, it := range r.Output {
		switch {
		case it.Kind == kmn.ItemText:
			b.WriteString(escapePattern(it.Text))
		case it.Kind == kmn.ItemConst:
			t, ok := im.constant(it.Text)
			if !ok {
				im.lose(r, "unknown constant $"+it.Text)
				return "", false
			}
			b.WriteString(escapePattern(t))
		case it.Kind == kmn.ItemWord && (it.Text == "nul" || it.Text == "return"):
		case it.Kind == kmn.ItemWord && it.Text == "context":
			for _, e := range ctx {
				elem(e)
			}
		case it.Func() == "context":
			n, err := strconv.Atoi(it.Arg(0))
			if err != nil || n < 1 || n > len(ctx) {
				im.lose(r, "context() of a position outside the context")
				return "", false
			}
			elem(ctx[n-1])
		case it.Func() == "outs":
			for _, e := range im.elements(it.Arg(0), 0) {
				if e.kind != "char" {
					im.lose(r, "outs() of a store that is not text")
					return "", false
				}
				b.WriteString(escapePattern(e.text))
			}
		case it.Func() == "dk":
			n := strings.ToLower(it.Arg(0))
			if !im.markers[n] {
				im.lose(r, "a dead key in the output of a rule with a context")
				return "", false
			}
			b.WriteString(`\m{` + n + `}`)
		case it.Func() == "index":
			pos, err := strconv.Atoi(strings.TrimSpace(it.Arg(1)))
			switch {
			case err != nil:
				im.lose(r, "index() without a position")
				return "", false
			case pos == len(ctx)+1 && keyIdx >= 0:
				el := im.elements(it.Arg(0), 0)
				if keyIdx >= len(el) || el[keyIdx].kind != "char" {
					im.lose(r, "index() of a store element that is not a character")
					return "", false
				}
				b.WriteString(escapePattern(el[keyIdx].text))
			case pos >= 1 && pos <= len(ctx) && ctx[pos-1].set != "":
				v, ok := im.setVariable(it.Arg(0))
				if !ok || len(im.elements(it.Arg(0), 0)) != len(im.elements(ctx[pos-1].store, 0)) {
					im.lose(r, "index() of a store that does not match its any() element for element")
					return "", false
				}
				b.WriteString("$[" + strconv.Itoa(ctx[pos-1].group) + ":" + v + "]")
			default:
				im.lose(r, "index() of a position without any()")
				return "", false
			}
		case it.Func() == "layer" || it.Func() == "set" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(it.Arg(0))), "&layer"):
		default:
			im.lose(r, it.String()+" has no place in the format")
			return "", false
		}
	}
	return b.String(), true
}

// reportRules reports the rules no part of the import used: rules of groups that are never reached, and key
// rules with a context the import could not read (already reported where it failed).
func (im *importer) reportRules() {
	reached := map[*kmn.Group]bool{im.main: true}
	for g := im.next(im.main); g != nil && !reached[g]; g = im.next(g) {
		reached[g] = true
	}
	for _, g := range im.f.Groups {
		if !reached[g] && len(g.Rules) > 0 {
			im.r.Lost(loss.Warning, "kmn.ruleNotExpressible", im.at(g.Line),
				"group %s (%d rules) is reached only through use() in a rule or not at all: not kept", g.Name, len(g.Rules))
		}
	}
	for _, r := range im.main.Rules {
		for _, it := range r.Output {
			if it.Func() == "use" && r.Kind == kmn.RuleNormal {
				im.lose(r, "use() in a key rule (the group it calls runs for this key only)")
			}
		}
	}
}

// --- touch ---

// touch reads the touch layout: one set per platform (coverage/keymantouch.md §2-§3), outputs from the rules.
func (im *importer) touch(t *keymantouch.Layout) {
	names, ps := t.Platforms()
	presentation := map[string]bool{}
	for pi, p := range ps {
		name := names[pi]
		if name == "desktop" {
			im.r.Lost(loss.Warning, "keymantouch.platformDropped", loss.Where{File: im.name}, "the desktop platform of the touch layout")
			continue
		}
		set := &model.TouchLayerSet{DeviceClass: name}
		if name == "tablet" {
			set.MinDeviceWidth = 90
		}
		if p.Font != "" || p.FontSize != "" || p.DisplayUnderlying != nil {
			presentation["font, fontsize, displayUnderlying"] = true
		}
		if p.DefaultHint == "dot" {
			presentation["defaultHint dot"] = true
		}
		im.start = "default"
		if len(p.Layers) > 0 && !hasLayer(p.Layers, "default") {
			// Keyman starts in layer default; a platform without one starts in its first layer, which becomes base
			im.start = p.Layers[0].ID
			im.r.Warnf("keymantouch.startLayer", loss.Where{File: im.name},
				"platform %s has no layer default: its first layer, %s, is the start layer base", name, im.start)
		}
		hasCaps := false
		for _, ly := range p.Layers {
			if ly.ID == "caps" {
				hasCaps = true
			}
		}
		for _, ly := range p.Layers {
			id := im.layerID(ly.ID)
			tl := &model.TouchLayer{ID: id}
			mods := layerModifiers(ly.ID)
			if len(mods) > 0 {
				tl.Modifiers = []model.ModifierSet{model.ModifierSet(sortComps(append([]string(nil), mods...)))}
			}
			comps, caps := []string{}, false
			for _, c := range mods {
				if c == "caps" {
					caps = true
				} else {
					comps = append(comps, c)
				}
			}
			comps = sortComps(comps)
			im.curReturn = returnLayer(ly)
			if im.curReturn != "" {
				tl.ReturnLayerID = im.layerID(im.curReturn)
			}
			for _, row := range ly.Rows {
				var keys []string
				for _, k := range row.Keys {
					keys = append(keys, im.touchKey(k, ly.ID, comps, caps, name, p.DefaultHint, hasCaps, presentation)...)
				}
				tl.Rows = append(tl.Rows, keys)
			}
			set.Layers = append(set.Layers, tl)
		}
		im.l.Touch = append(im.l.Touch, set)
	}
	var nl []string
	for k := range im.noOutput {
		nl = append(nl, k)
	}
	sortStrings(nl)
	var ol []string
	for k := range im.overrides {
		ol = append(ol, k)
	}
	sortStrings(ol)
	for _, k := range ol {
		im.r.Lost(loss.Warning, "keymantouch.modifierOverrideDropped", loss.Where{File: im.name},
			"%s: the layer member of keys (the modifier state their events carry for the rules) is not kept: %s", k, strings.Join(im.overrides[k], " "))
	}
	for _, k := range nl {
		im.r.Lost(loss.Warning, "keymantouch.noOutput", loss.Where{File: im.name},
			"%s: keys that type nothing (no rule gives them an output): %s", k, strings.Join(im.noOutput[k], " "))
	}
	if len(presentation) > 0 {
		var what []string
		for k := range presentation {
			what = append(what, k)
		}
		sortStrings(what)
		im.r.Lost(loss.Accepted, "keymantouch.presentationDropped", loss.Where{File: im.name}, "%s", strings.Join(what, "; "))
	}
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

func width(n *keymantouch.Number) *float64 {
	if n == nil || *n == 0 || *n == 100 {
		return nil
	}
	v := float64(*n) / 100
	return &v
}

// touchKey turns one Keyman key into the KeyIds of a row (a pad gap, then the key).
func (im *importer) touchKey(k *keymantouch.Key, layer string, comps []string, caps bool, platform, defaultHint string, hasCaps bool, presentation map[string]bool) []string {
	var out []string
	if k.Pad != nil && *k.Pad > 0 {
		out = append(out, im.defineKey("gap", layer, &model.Key{Gap: true, Width: width(k.Pad)}))
	}
	sp := 0
	if k.Sp != nil {
		sp = int(*k.Sp)
	}
	if k.ID == "" || sp == 9 || sp == 10 {
		return append(out, im.defineKey("gap", layer, &model.Key{Gap: true, Width: width(k.Width)}))
	}
	if sp == 1 || sp == 2 || sp == 8 || k.DK != "" {
		presentation["key styles (sp 1, 2, 8, dk)"] = true
	}
	if k.Font != "" || k.FontSize != "" {
		presentation["font, fontsize"] = true
	}
	key := im.keyOf(k, layer, comps, caps, platform, presentation)
	if key == nil {
		return append(out, im.defineKey("gap", layer, &model.Key{Gap: true, Width: width(k.Width)}))
	}
	key.Width = width(k.Width)
	if k.Hint != "" {
		key.Hint = k.Hint
	}
	for _, s := range k.Sk {
		sk := im.keyOf(s, layer, comps, caps, platform, presentation)
		if sk == nil {
			continue
		}
		id := im.defineKey(s.ID, layer, sk)
		key.LongPressKeyIDs = append(key.LongPressKeyIDs, id)
		if s.Default {
			key.LongPressDefaultKeyID = id
		}
	}
	for _, s := range k.Multitap {
		if sk := im.keyOf(s, layer, comps, caps, platform, presentation); sk != nil {
			key.MultiTapKeyIDs = append(key.MultiTapKeyIDs, im.defineKey(s.ID, layer, sk))
		}
	}
	if strings.EqualFold(k.ID, "K_SHIFT") && hasCaps && len(k.Multitap) == 0 && layer != "caps" {
		cl := &model.Key{Function: "capsLock", LayerID: "caps"}
		key.MultiTapKeyIDs = []string{im.defineKey("K_CAPS", layer, cl)}
	}
	var segs []model.FlickSegment
	for _, d := range keymantouch.SortedFlicks(k) {
		if fk := im.keyOf(k.Flick[d], layer, comps, caps, platform, presentation); fk != nil {
			segs = append(segs, model.FlickSegment{Directions: []string{d}, KeyID: im.defineKey(k.Flick[d].ID, layer, fk)})
		}
	}
	if key.Hint == "" {
		key.Hint = im.defaultHint(k, defaultHint)
	}
	if len(segs) > 0 {
		// the flick's id is set after the key's own id is known
		id := im.defineKeyFlick(k.ID, layer, key, segs)
		return append(out, id)
	}
	return append(out, im.defineKey(k.ID, layer, key))
}

func (im *importer) defaultHint(k *keymantouch.Key, mode string) string {
	text := func(s *keymantouch.Key) string {
		if s != nil && s.Text != nil {
			return *s.Text
		}
		return ""
	}
	switch {
	case mode == "longpress":
		for _, s := range k.Sk {
			if s.Default {
				return text(s)
			}
		}
		if len(k.Sk) > 0 {
			return text(k.Sk[0])
		}
	case mode == "multitap" && len(k.Multitap) > 0:
		return text(k.Multitap[0])
	case mode == "flick":
		for _, d := range keymantouch.FlickDirections {
			if s := k.Flick[d]; s != nil {
				return text(s)
			}
		}
	case strings.HasPrefix(mode, "flick-"):
		return text(k.Flick[strings.TrimPrefix(mode, "flick-")])
	}
	return ""
}

// keyOf makes the Key of a Keyman key or subkey (without gestures); nil when it can be nothing of SPEC §8.
func (im *importer) keyOf(k *keymantouch.Key, layer string, comps []string, caps bool, platform string, presentation map[string]bool) *model.Key {
	if k == nil || k.ID == "" {
		return nil
	}
	if k.Layer != "" {
		// the key's event carries the modifiers of that layer: the rules are read for them
		if mods := layerModifiers(k.Layer); mods != nil || strings.EqualFold(k.Layer, "default") {
			comps, caps = nil, false
			for _, c := range mods {
				if c == "caps" {
					caps = true
				} else {
					comps = append(comps, c)
				}
			}
			comps = sortComps(comps)
		} else {
			im.overrides[platform+" "+layer] = append(im.overrides[platform+" "+layer], k.ID+"("+k.Layer+")")
		}
	}
	key := &model.Key{}
	if k.NextLayer != "" && k.NextLayer != im.curReturn {
		key.LayerID = im.layerID(k.NextLayer)
	}
	up := strings.ToUpper(k.ID)
	row := byK[up]
	ev := event{row: row, code: k.ID, comps: comps, caps: caps, touch: platform}
	label := ""
	if k.Text != nil {
		label = *k.Text
	}
	if fn, ok := functionKey[up]; ok {
		key.Function = fn
		res, r := im.evalKey(ev, "")
		if fn == "space" {
			if r != nil && !res.none {
				im.setOutput(key, res)
			} else {
				t := model.NewText(" ")
				key.Output = &t
			}
		} else if r != nil && !res.none {
			im.setOutput(key, res)
		}
		im.touchEvents = append(im.touchEvents, ev)
		return key
	}
	if strings.HasPrefix(up, "K_") && (row == nil || !row.charKey()) {
		if up == "K_ESC" {
			key.Function = "escape"
			return key
		}
		if key.LayerID != "" {
			return key // a layer key (K_NUMLOCK, K_LCONTROL, ... with nextlayer)
		}
		im.r.Lost(loss.Warning, "keymantouch.keyNotExpressible", loss.Where{File: im.name},
			"key %s on layer %s does nothing the format can hold", k.ID, layer)
		return nil
	}
	res, _ := im.evalKey(ev, "")
	im.touchEvents = append(im.touchEvents, ev)
	if res.layer != "" && key.LayerID == "" {
		key.LayerID = im.layerID(res.layer)
	}
	if res.none && key.LayerID == "" {
		im.noOutput[platform+" "+layer] = append(im.noOutput[platform+" "+layer], k.ID)
		t := model.NewText("")
		key.Output = &t
	} else if !res.none {
		im.setOutput(key, res)
	}
	im.display(k.ID, layer, key, label, presentation)
	return key
}

func (im *importer) setOutput(key *model.Key, res result) {
	switch {
	case res.dk != "":
		key.DeadKey = res.dk
	case res.plain():
		t := model.NewText(res.text())
		key.Output = &t
	default:
		t := model.MarkedText{Items: res.items, Array: true}
		key.Output = &t
	}
}

func (im *importer) display(id, layer string, key *model.Key, label string, presentation map[string]bool) {
	if label == "" {
		return
	}
	if strings.HasPrefix(label, "*") && strings.HasSuffix(label, "*") && len(label) > 2 {
		presentation["special labels"] = true
		return
	}
	if key.Output != nil && key.Output.TextOf() == label {
		return
	}
	im.labels[key] = label
}

// defineKey gives a key its KeyId: the Keyman id, or, when that id already means something else, the layer in
// front (coverage/keymantouch.md §4 item 2); identical keys share one id.
func (im *importer) defineKey(base, layer string, k *model.Key) string {
	if im.l.Keys == nil {
		im.l.Keys = map[string]*model.Key{}
	}
	b, _ := json.Marshal(k)
	def := string(b) + "\x00" + im.labels[k]
	if base == "gap" && k.Width == nil {
		return "gap"
	}
	for i := 0; i < 1000; i++ {
		id := base
		switch {
		case i == 1:
			id = layer + "." + base
		case i > 1:
			id = fmt.Sprintf("%s.%s.%d", layer, base, i)
		}
		if prev, ok := im.keyIDs[id]; ok {
			if prev == def {
				return id
			}
			continue
		}
		if _, implied := model.ImpliedKey(id); implied && id != base {
			continue
		}
		im.keyIDs[id] = def
		im.l.Keys[id] = k
		if lbl := im.labels[k]; lbl != "" {
			if im.l.Displays == nil {
				im.l.Displays = &model.Displays{}
			}
			im.l.Displays.Entries = append(im.l.Displays.Entries, model.DisplayEntry{KeyID: id, Display: model.NewText(lbl)})
		}
		return id
	}
	return base
}

func (im *importer) defineKeyFlick(base, layer string, k *model.Key, segs []model.FlickSegment) string {
	fid := layer + "." + base
	k.FlickID = fid
	id := im.defineKey(base, layer, k)
	if im.l.Flicks == nil {
		im.l.Flicks = map[string]*model.Flick{}
	}
	if _, ok := im.l.Flicks[fid]; !ok {
		im.l.Flicks[fid] = &model.Flick{Segments: segs}
	}
	return id
}

// returnLayer finds a one-shot layer: every key of the layer goes back to the same other layer (the file's
// spelling of returnLayerId, which the writer uses too).
func returnLayer(ly *keymantouch.Layer) string {
	x := ""
	n := 0
	for _, row := range ly.Rows {
		for _, k := range row.Keys {
			if k.ID == "" {
				continue
			}
			if k.NextLayer == "" || x != "" && k.NextLayer != x {
				return ""
			}
			x = k.NextLayer
			n++
		}
	}
	if n < 2 || x == ly.ID {
		return ""
	}
	return x
}

// layerID is the model id of a Keyman touch layer: the start layer (default, or the first layer of a platform
// without default) is base, and so is a reference to default.
func (im *importer) layerID(id string) string {
	if id == im.start || id == "default" {
		return "base"
	}
	return id
}

func hasLayer(ls []*keymantouch.Layer, id string) bool {
	for _, l := range ls {
		if l.ID == id {
			return true
		}
	}
	return false
}
