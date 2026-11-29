package touchrt

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/internal/unicode/norm"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/transform"
)

// Options are a target's rules for the touch runtime file. The target resolves its own names and versions; the
// rules of targets/touch-runtime.md and the shared rules systemRow, returnKeyLabels, popupColumns and
// touchFromHardware are applied here and reported as <Target>Default.<rule>.
type Options struct {
	// Target is "androidime" or "ios": the file's target and the prefix of every kind reported.
	Target string
	// AppName, Language and Version are the file's layout member (Version "" for none).
	AppName, Language, Version string
	// SystemRow is the target's systemRow field; nil: the default row, reported when a set uses it.
	SystemRow []model.SystemRowItem
	// ReturnKeyLabels is the target's returnKeyLabels field (may be partial or nil); ReturnKeyDefaults is the
	// complete default map of the target's actions, ReturnKeyOrder its actions in order.
	ReturnKeyLabels   map[string]string
	ReturnKeyDefaults map[string]string
	ReturnKeyOrder    []string
	// PopupColumns is the target's popupColumns field; 0: the default 8, reported.
	PopupColumns int
	// NextKeyboardKey is the ios rule nextKeyboardKey: a layer of a set without systemRow and without a
	// next-keyboard key gets one at the start of its last row.
	NextKeyboardKey bool
	// Hardware, when set, adds the physical-key map (androidime, §6).
	Hardware *HardwareOptions
}

// DefaultSystemRow is the default of rule systemRow.
var DefaultSystemRow = []model.SystemRowItem{{Name: "layerSwitch"}, {Name: "nextKeyboard"}, {Name: "space"}, {Name: "enter"}}

// DefaultPopupColumns is the default of rule popupColumns.
const DefaultPopupColumns = 8

// Result is a compiled file with the values the shared rules decided (for pin).
type Result struct {
	File            *File
	SystemRow       []model.SystemRowItem
	ReturnKeyLabels map[string]string
	PopupColumns    int
	// Derived is the set rule touchFromHardware made, with its keys (pin writes them into touch and keys); nil when
	// the file has touch sets.
	Derived     *model.TouchLayerSet
	DerivedKeys map[string]*model.Key
	// KeyCodes are the key codes the physical-key map used, by position, with whether a rule decided each.
	KeyCodes map[string]string
}

// Compile compiles l. The report holds the losses and defaulted choices (before any policy; the target applies
// policy.Resolve). The result is nil when the file cannot be compiled.
func Compile(l *model.Layout, opt Options) (*Result, *loss.Report) {
	c := &compiler{l: l, opt: opt, r: &loss.Report{}, keys: map[string]*Key{}, markers: map[string]rune{}, seen: map[string]bool{}}
	res := c.run()
	return res, c.r
}

type compiler struct {
	l       *model.Layout
	opt     Options
	r       *loss.Report
	derived map[string]*model.Key // touchFromHardware keys by pin id; nil for a file with touch sets
	keys    map[string]*Key       // compiled keys by runtime id
	queue   []string              // model ids still to compile
	queued  map[string]bool
	markers map[string]rune
	nMarker int
	seen    map[string]bool
	failed  bool
}

func (c *compiler) kind(k string) string { return c.opt.Target + "." + k }

func (c *compiler) lost(kind, path, format string, args ...any) *loss.Entry {
	sev := loss.Warning
	switch policy.Default(kind) {
	case "error", "fatal":
		sev = loss.Error
	case "accept":
		sev = loss.Accepted
	}
	c.r.Append(loss.Entry{Class: loss.Loss, Severity: sev, Code: kind, Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...)})
	return &c.r.Entries[len(c.r.Entries)-1]
}

func (c *compiler) once(key string) bool {
	if c.seen[key] {
		return false
	}
	c.seen[key] = true
	return true
}

// defaulted reports a use of the shared rule rule.
func (c *compiler) defaulted(rule, path string, value any, format string, args ...any) {
	c.r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: c.opt.Target + "Default." + rule,
		Where: loss.Where{Path: path}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

func (c *compiler) unresolved(path, format string, args ...any) {
	c.lost("general.unresolvedReference", path, format, args...)
	c.failed = true
}

func (c *compiler) tp() string { return "/targets/" + c.opt.Target + "/" }

func (c *compiler) run() *Result {
	l := c.l
	res := &Result{}
	sets := l.Touch
	if len(sets) == 0 {
		if l.Hardware == nil || len(l.Hardware.Layers) == 0 {
			c.lost(c.kind("noTouchLayout"), "/touch", "the file has neither touch layer sets nor hardware layers to derive one from")
			return nil
		}
		set, keys := c.derive()
		if set == nil {
			c.lost(c.kind("noTouchLayout"), "/hardware", "no hardware layer has a binding on the positions of rule touchFromHardware")
			return nil
		}
		c.derived = keys
		sets = []*model.TouchLayerSet{set}
		res.Derived, res.DerivedKeys = set, keys
		c.defaulted("touchFromHardware", "/touch", "base+shift", "the file has no touch layer sets: one is derived from the hardware layers without modifiers and with Shift")
	}
	c.drops()

	// System row (rule systemRow).
	row := c.opt.SystemRow
	usesRow := false
	for _, s := range sets {
		if s.SystemRow != nil && *s.SystemRow {
			usesRow = true
		}
	}
	if row == nil {
		row = DefaultSystemRow
		if usesRow {
			c.defaulted("systemRow", c.tp()+"systemRow", []string{"layerSwitch", "nextKeyboard", "space", "enter"},
				"the system row is layer switch, next keyboard, space, enter")
		}
	}
	res.SystemRow = row
	for i, it := range row {
		if it.KeyID != "" && c.modelKey(it.KeyID) == nil {
			c.unresolved(fmt.Sprintf("%ssystemRow/%d/keyId", c.tp(), i), "the system row names the key %q, which does not exist", it.KeyID)
		}
	}

	f := &File{TouchRuntime: Version, Target: c.opt.Target, Keys: c.keys, DeadKeys: map[string]*DeadKey{},
		Layout:     LayoutInfo{ID: l.Metadata.ID, Name: c.opt.AppName, Language: c.opt.Language, Version: c.opt.Version},
		Transforms: Transforms{Simple: [][]Rule{}, Backspace: [][]Rule{}}}
	c.queued = map[string]bool{}
	for si, s := range sets {
		f.Sets = append(f.Sets, c.set(si, s, row))
	}
	for len(c.queue) > 0 {
		id := c.queue[0]
		c.queue = c.queue[1:]
		c.compileKey(id)
	}
	c.deadKeys(f)
	c.transforms(f)
	if c.opt.Hardware != nil {
		f.Hardware, res.KeyCodes = c.hardware()
	}
	f.UI = c.ui(res)
	if c.failed {
		return nil
	}
	res.File = f
	return res
}

// drops reports the general data a touch runtime file has no place for (targets/androidime.md §7, targets/ios.md).
func (c *compiler) drops() {
	l := c.l
	if len(l.Tests) > 0 {
		c.lost("general.testsDropped", "/tests", "tests are not part of the keyboard")
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		c.lost("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of the keyboard")
	}
	if l.Normalizes() {
		c.lost("general.normalizationNotApplied", "/settings/normalization", "each text is NFC-normalised at build time; text that several key presses make together is not")
	}
}

// rid is the runtime id of a model key id (§3.1): keys the compiler makes begin with @, so a file id beginning with
// @ gets one more.
func (c *compiler) rid(id string) string {
	if c.derived != nil || strings.HasPrefix(id, "@") {
		return "@" + id
	}
	return id
}

// modelKey returns the key of a model id: a derived key, a key of the file, or an implied key; nil for none.
func (c *compiler) modelKey(id string) *model.Key {
	if c.derived != nil {
		if k := c.derived[id]; k != nil {
			return k
		}
	}
	if k := c.l.Keys[id]; k != nil {
		return k
	}
	if k, ok := model.ImpliedKey(id); ok {
		return k
	}
	return nil
}

func (c *compiler) need(id string) {
	if !c.queued[id] {
		c.queued[id] = true
		c.queue = append(c.queue, id)
	}
}

// slot is one item of a row before geometry: a key the compiler makes (rid set, key nil) or a model key.
type slot struct {
	rid     string
	modelID string
	width   float64
	stretch bool
	gap     bool
}

func (c *compiler) set(si int, s *model.TouchLayerSet, row []model.SystemRowItem) *Set {
	out := &Set{MinDeviceWidth: s.MinDeviceWidth, Orientation: s.Orientation}
	if out.Orientation == "" {
		out.Orientation = "any"
	}
	inSet := map[string]bool{}
	for _, ly := range s.Layers {
		inSet[ly.ID] = true
	}
	letters := c.letterLayers(s)
	firstSymbol := ""
	for _, ly := range s.Layers {
		if !letters[ly.ID] {
			firstSymbol = ly.ID
			break
		}
	}
	sysRow := s.SystemRow != nil && *s.SystemRow
	for li, ly := range s.Layers {
		lp := fmt.Sprintf("/touch/%d/layers/%d", si, li)
		if c.derived != nil {
			lp = "/touch"
		}
		var rows [][]slot
		var heights []float64
		for ri, r := range ly.Rows {
			var sl []slot
			for ki, id := range r {
				k := c.modelKey(id)
				if k == nil {
					c.unresolved(fmt.Sprintf("%s/rows/%d/%d", lp, ri, ki), "the key %q does not exist", id)
					continue
				}
				if k.LayerID != "" && !inSet[k.LayerID] {
					c.unresolved(fmt.Sprintf("%s/rows/%d/%d", lp, ri, ki), "the key %q switches to the layer %q, which is not in this touch set", id, k.LayerID)
				}
				w := 1.0
				if k.Width != nil {
					w = *k.Width
				}
				sl = append(sl, slot{rid: c.rid(id), modelID: id, width: w, stretch: k.Stretch, gap: k.Gap})
			}
			rows = append(rows, sl)
			h := 1.0
			if ri < len(ly.RowHeights) {
				h = ly.RowHeights[ri]
			}
			heights = append(heights, h)
		}
		if sysRow {
			var sl []slot
			for _, it := range row {
				switch it.Name {
				case "layerSwitch":
					if firstSymbol == "" {
						continue
					}
					to := firstSymbol
					if !letters[ly.ID] {
						to = "base"
					}
					id := "@layerSwitch." + to
					label := "123"
					if to == "base" {
						label = "ABC"
					}
					c.keys[id] = &Key{Label: label, Layer: to}
					sl = append(sl, slot{rid: id, width: 1.5})
				case "nextKeyboard":
					c.keys["@nextKeyboard"] = &Key{Function: "nextKeyboard", Input: &Input{Action: "nextKeyboard"}}
					sl = append(sl, slot{rid: "@nextKeyboard", width: 1})
				case "space":
					c.keys["@space"] = &Key{Function: "space", Input: TextInput(" ")}
					sl = append(sl, slot{rid: "@space", width: 5, stretch: true})
				case "enter":
					c.keys["@enter"] = &Key{Function: "enter", Input: &Input{Action: "enter"}}
					sl = append(sl, slot{rid: "@enter", width: 1.5})
				default:
					k := c.modelKey(it.KeyID)
					if k == nil {
						continue
					}
					w := 1.0
					if k.Width != nil {
						w = *k.Width
					}
					sl = append(sl, slot{rid: c.rid(it.KeyID), modelID: it.KeyID, width: w, stretch: k.Stretch, gap: k.Gap})
				}
			}
			rows = append(rows, sl)
			heights = append(heights, 1)
		} else if c.opt.NextKeyboardKey && len(rows) > 0 && !c.hasNextKeyboard(rows) {
			c.keys["@nextKeyboard"] = &Key{Function: "nextKeyboard", Input: &Input{Action: "nextKeyboard"}}
			last := len(rows) - 1
			rows[last] = append([]slot{{rid: "@nextKeyboard", width: 1}}, rows[last]...)
			if c.once("nextKeyboardKey") {
				c.defaulted("nextKeyboardKey", lp, "@nextKeyboard", "a next-keyboard key is put at the start of the last row of each layer without one")
			}
		}
		layer := &Layer{ID: ly.ID, ReturnLayer: ly.ReturnLayerID}
		layer.Rows = c.geometry(rows, heights)
		out.Layers = append(out.Layers, layer)
	}
	return out
}

func (c *compiler) hasNextKeyboard(rows [][]slot) bool {
	for _, r := range rows {
		for _, s := range r {
			if s.modelID != "" {
				if k := c.modelKey(s.modelID); k != nil && k.Function == "nextKeyboard" {
					return true
				}
			}
		}
	}
	return false
}

// letterLayers are base and every layer a key with function shift or capsLock switches to (the keys of the set's
// rows, with their long-press and multi-tap keys).
func (c *compiler) letterLayers(s *model.TouchLayerSet) map[string]bool {
	out := map[string]bool{"base": true}
	var visit func(id string, depth int)
	visit = func(id string, depth int) {
		k := c.modelKey(id)
		if k == nil {
			return
		}
		if (k.Function == "shift" || k.Function == "capsLock") && k.LayerID != "" {
			out[k.LayerID] = true
		}
		if depth == 0 {
			for _, g := range append(append([]string{}, k.MultiTapKeyIDs...), k.LongPressKeyIDs...) {
				visit(g, 1)
			}
		}
	}
	for _, ly := range s.Layers {
		for _, r := range ly.Rows {
			for _, id := range r {
				visit(id, 0)
			}
		}
	}
	return out
}

// geometry places the rows of one layer (§3.1): the widest row fills the width; a shorter row gives what is left
// to its stretch keys, else half before and half after it.
func (c *compiler) geometry(rows [][]slot, heights []float64) []*Row {
	u := 0.0
	for _, r := range rows {
		t := 0.0
		for _, s := range r {
			t += s.width
		}
		if t > u {
			u = t
		}
	}
	h := 0.0
	for _, x := range heights {
		h += x
	}
	var out []*Row
	y := 0.0
	for ri, r := range rows {
		t, st := 0.0, 0.0
		for _, s := range r {
			t += s.width
			if s.stretch {
				st += s.width
			}
		}
		left := u - t
		x := 0.0
		if st == 0 {
			x = left / 2
		}
		row := &Row{Y: Frac(y / h), H: Frac(heights[ri] / h), Keys: []*Placement{}}
		y += heights[ri]
		for _, s := range r {
			w := s.width
			if s.stretch && st > 0 {
				w += left * s.width / st
			}
			if !s.gap && u > 0 {
				row.Keys = append(row.Keys, &Placement{Key: s.rid, X: Frac(x / u), W: Frac(w / u)})
				if s.modelID != "" {
					c.need(s.modelID)
				}
			}
			x += w
		}
		out = append(out, row)
	}
	// placement ids: the key id, its n-th place in the layer id#n
	count := map[string]int{}
	for _, r := range out {
		for _, p := range r.Keys {
			count[p.Key]++
			p.ID = p.Key
			if n := count[p.Key]; n > 1 {
				p.ID = fmt.Sprintf("%s#%d", p.Key, n)
			}
		}
	}
	return out
}

// compileKey compiles the model key id into c.keys and queues the keys its gestures name.
func (c *compiler) compileKey(id string) {
	rid := c.rid(id)
	if c.keys[rid] != nil {
		return
	}
	k := c.modelKey(id)
	if k == nil {
		return
	}
	path := "/keys/" + model.Escape(id)
	if c.derived != nil {
		path = "/hardware"
	}
	out := &Key{Function: k.Function, Hint: c.plain(k.Hint, path+"/hint"), Layer: k.LayerID}
	c.keys[rid] = out
	out.Input = c.keyInput(k, path)
	for _, g := range k.LongPressKeyIDs {
		if c.modelKey(g) == nil {
			c.unresolved(path+"/longPressKeyIds", "the long-press key %q does not exist", g)
			continue
		}
		out.LongPress = append(out.LongPress, c.rid(g))
		c.need(g)
	}
	if k.LongPressDefaultKeyID != "" {
		for i, g := range k.LongPressKeyIDs {
			if g == k.LongPressDefaultKeyID {
				i := i
				out.LongPressDefault = &i
				break
			}
		}
	}
	for _, g := range k.MultiTapKeyIDs {
		if c.modelKey(g) == nil {
			c.unresolved(path+"/multiTapKeyIds", "the multi-tap key %q does not exist", g)
			continue
		}
		out.MultiTap = append(out.MultiTap, c.rid(g))
		c.need(g)
	}
	if k.FlickID != "" {
		fl := c.l.Flicks[k.FlickID]
		if fl == nil {
			c.unresolved(path+"/flickId", "the flick %q does not exist", k.FlickID)
		} else {
			for i, s := range fl.Segments {
				if len(s.Directions) != 1 {
					c.lost(c.kind("flickPathDropped"), fmt.Sprintf("/flicks/%s/segments/%d", model.Escape(k.FlickID), i),
						"a flick path of %d directions is left out: only one-direction flicks are compiled", len(s.Directions))
					continue
				}
				if c.modelKey(s.KeyID) == nil {
					c.unresolved(fmt.Sprintf("/flicks/%s/segments/%d/keyId", model.Escape(k.FlickID), i), "the key %q does not exist", s.KeyID)
					continue
				}
				out.Flicks = append(out.Flicks, Flick{Direction: s.Directions[0], Key: c.rid(s.KeyID)})
				c.need(s.KeyID)
			}
		}
	}
	out.Label = c.label(id, k, out)
}

// label is the key-cap text (§3.1).
func (c *compiler) label(id string, k *model.Key, out *Key) string {
	l := c.l
	if l.Displays != nil && c.derived == nil {
		for _, d := range l.Displays.Entries {
			if d.KeyID == id {
				return c.onBase(c.text(markerless(d.Display), "/displays"))
			}
		}
	}
	if l.Displays != nil && out.Input != nil && out.Input.HasText {
		for _, d := range l.Displays.Entries {
			if d.Output != nil && d.KeyID == "" && c.textQuiet(*d.Output) == out.Input.Text {
				return c.onBase(c.text(markerless(d.Display), "/displays"))
			}
		}
	}
	if k.DeadKey != "" {
		if dk := l.DeadKeys[k.DeadKey]; dk != nil {
			if dk.Display != nil {
				return c.onBase(c.text(markerless(*dk.Display), "/deadKeys"))
			}
			s, _ := wellFormed(dk.Spacing.UTF16())
			return c.onBase(s)
		}
		return ""
	}
	if out.Input != nil && out.Input.HasText {
		t := stripMarkers(out.Input.Text)
		if strings.TrimSpace(t) != "" {
			return c.onBase(t)
		}
	}
	if k.LayerID != "" && k.Output == nil && k.Function == "" {
		return k.LayerID
	}
	return ""
}

// onBase puts a label of combining marks only on displays.baseCharacter, else on U+25CC.
func (c *compiler) onBase(s string) string {
	if s == "" {
		return s
	}
	for _, r := range s {
		if !unicode.In(r, unicode.Mn, unicode.Me) {
			return s
		}
	}
	base := "◌"
	if c.l.Displays != nil && c.l.Displays.BaseCharacter != "" {
		base = c.l.Displays.BaseCharacter
	}
	return base + s
}

func markerless(m model.MarkedText) model.MarkedText {
	var out model.MarkedText
	for _, it := range m.Items {
		if it.Marker == "" {
			out.Items = append(out.Items, it)
		}
	}
	return out
}

// text is a MarkedText as runtime text: markers as noncharacters U+FDD0..U+FDEF (§5), string variables inserted,
// NFC when the file normalises.
func (c *compiler) text(m model.MarkedText, path string) string {
	var b strings.Builder
	for _, it := range m.Items {
		switch {
		case it.Marker != "":
			if r, ok := c.marker(it.Marker, path); ok {
				b.WriteRune(r)
			}
		case it.Variable != "":
			b.WriteString(c.variable(it.Variable, path))
		default:
			b.WriteString(it.Text)
		}
	}
	return c.nfc(b.String(), path)
}

// textQuiet is text without numbering new markers or reporting (for comparisons).
func (c *compiler) textQuiet(m model.MarkedText) string {
	var b strings.Builder
	for _, it := range m.Items {
		switch {
		case it.Marker != "":
			if r, ok := c.markers[it.Marker]; ok {
				b.WriteRune(r)
			}
		case it.Variable != "":
			for _, v := range c.l.Variables {
				if v.ID == it.Variable && v.Type == "string" {
					b.WriteString(model.DecodeEscapes(v.Value))
				}
			}
		default:
			b.WriteString(it.Text)
		}
	}
	if c.l.Normalizes() {
		return norm.NFC(b.String())
	}
	return b.String()
}

// plain is a text of the file (hint, display) with NFC when the file normalises.
func (c *compiler) plain(s, path string) string {
	if s == "" {
		return s
	}
	return c.nfc(s, path)
}

func (c *compiler) nfc(s, path string) string {
	if !c.l.Normalizes() {
		return s
	}
	n := norm.NFC(s)
	if n != s && c.once("nfc "+path+" "+s) {
		e := c.lost("general.outputNormalized", path, "NFC changes the text %q to %q", s, n)
		e.Detail = map[string]any{"before": s, "after": n}
	}
	return n
}

func (c *compiler) variable(id, path string) string {
	for _, v := range c.l.Variables {
		if v.ID == id && v.Type == "string" {
			return model.DecodeEscapes(v.Value)
		}
	}
	c.unresolved(path, "the string variable %q does not exist", id)
	return ""
}

// MaxMarkers is the number of markers the file can hold (U+FDD0..U+FDEF).
const MaxMarkers = 32

func (c *compiler) marker(id, path string) (rune, bool) {
	if r, ok := c.markers[id]; ok {
		return r, true
	}
	if c.nMarker >= MaxMarkers {
		if c.once("markers") {
			c.lost(c.kind("tooManyMarkers"), path, "the layout uses more than %d markers: the marker %q and those after it are left out", MaxMarkers, id)
		}
		return 0, false
	}
	r := rune(0xFDD0 + c.nMarker)
	c.nMarker++
	c.markers[id] = r
	return r, true
}

func stripMarkers(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 0xFDD0 && r <= 0xFDEF {
			return -1
		}
		return r
	}, s)
}

// wellFormed decodes UTF-16 units; ok is false when they hold a lone surrogate.
func wellFormed(u []uint16) (string, bool) {
	for i := 0; i < len(u); i++ {
		switch {
		case utf16.IsSurrogate(rune(u[i])) && u[i] < 0xDC00 && i+1 < len(u) && u[i+1] >= 0xDC00 && u[i+1] <= 0xDFFF:
			i++
		case utf16.IsSurrogate(rune(u[i])):
			return "", false
		}
	}
	return string(utf16.Decode(u)), true
}

// unitsText is the text of CodeUnits, reported as outputUnencodable when they are not well-formed UTF-16.
func (c *compiler) unitsText(u []uint16, path string) (string, bool) {
	s, ok := wellFormed(u)
	if !ok {
		c.lost(c.kind("outputUnencodable"), path, "the code units are not well-formed UTF-16 (a lone surrogate): left out")
		return "", false
	}
	return c.nfc(s, path), true
}

func (c *compiler) deadKeys(f *File) {
	for _, id := range sortedKeys(c.l.DeadKeys) {
		dk := c.l.DeadKeys[id]
		path := "/deadKeys/" + model.Escape(id)
		sp, _ := c.unitsText(dk.Spacing.UTF16(), path+"/spacing")
		out := &DeadKey{Spacing: sp, NoMatch: dk.NoMatch, Entries: []DeadKeyEntry{}}
		if out.NoMatch == "" {
			out.NoMatch = "emitBoth"
		}
		for i, e := range dk.Entries {
			ep := fmt.Sprintf("%s/entries/%d", path, i)
			base, ok1 := c.deadIn(e.Base, ep+"/base")
			res, ok2 := c.deadIn(e.Result, ep+"/result")
			if ok1 && ok2 {
				out.Entries = append(out.Entries, DeadKeyEntry{Base: base, Result: res})
			}
		}
		f.DeadKeys[id] = out
	}
}

func (c *compiler) deadIn(v model.Value, path string) (DeadIn, bool) {
	if v.DeadKey != "" {
		if c.l.DeadKeys[v.DeadKey] == nil {
			c.unresolved(path, "the dead key %q does not exist", v.DeadKey)
			return DeadIn{}, false
		}
		return DeadIn{DeadKey: v.DeadKey}, true
	}
	s, ok := c.unitsText(v.UTF16(), path)
	return DeadIn{Text: s}, ok
}

func (c *compiler) transforms(f *File) {
	t := c.l.Transforms
	if t == nil {
		return
	}
	// every marker the transforms name is numbered first, so that \m{.} in either list stands for all of them
	c.numberTransformMarkers(t.Simple, "/transforms/simple")
	c.numberTransformMarkers(t.Backspace, "/transforms/backspace")
	f.Transforms.Simple = c.groups(t.Simple, "/transforms/simple")
	f.Transforms.Backspace = c.groups(t.Backspace, "/transforms/backspace")
}

func (c *compiler) groups(gs []*model.TransformGroup, path string) [][]Rule {
	out := [][]Rule{}
	for gi, g := range gs {
		gp := fmt.Sprintf("%s/%d", path, gi)
		if len(g.Reorders) > 0 {
			c.lost(c.kind("transformNotCompiled"), gp, "a reorders group is not compiled")
			continue
		}
		var rules []Rule
		for ti, tr := range g.Transforms {
			// from as written, to in NFC (targets/touch-runtime.md §5, D209); markers as the outputs'
			rs, err := transform.ExpandMarked(c.l, tr, false, transformMarkers{c})
			if err != nil {
				c.lost(c.kind("transformNotCompiled"), fmt.Sprintf("%s/transforms/%d", gp, ti), "the transform is not compiled: %v", err)
				continue
			}
			for _, r := range rs {
				rules = append(rules, Rule{From: r.From, To: c.nfc(r.To, fmt.Sprintf("%s/transforms/%d/to", gp, ti))})
			}
		}
		if len(rules) > 0 {
			out = append(out, rules)
		}
	}
	return out
}

func (c *compiler) ui(res *Result) UI {
	labels := map[string]string{}
	var defaulted []string
	for _, a := range c.opt.ReturnKeyOrder {
		if v, ok := c.opt.ReturnKeyLabels[a]; ok {
			labels[a] = v
		} else {
			labels[a] = c.opt.ReturnKeyDefaults[a]
			defaulted = append(defaulted, a)
		}
	}
	if len(defaulted) > 0 {
		v := map[string]string{}
		for _, a := range defaulted {
			v[a] = labels[a]
		}
		c.defaulted("returnKeyLabels", c.tp()+"returnKeyLabels", v, "Return key labels by rule: %s", strings.Join(defaulted, ", "))
	}
	res.ReturnKeyLabels = labels
	pc := c.opt.PopupColumns
	if pc == 0 {
		pc = DefaultPopupColumns
		c.defaulted("popupColumns", c.tp()+"popupColumns", pc, "long-press popups show %d choices per row", pc)
	}
	res.PopupColumns = pc
	return UI{ReturnKeyLabels: labels, PopupColumns: pc}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var reMarker = regexp.MustCompile(`\\m\{([^}]*)\}`)

// numberTransformMarkers numbers the markers the transforms of gs name, in the order of their first use (after
// those of the outputs), before any is expanded: \m{.} stands for every marker.
func (c *compiler) numberTransformMarkers(gs []*model.TransformGroup, path string) {
	for gi, g := range gs {
		for ti, tr := range g.Transforms {
			p := fmt.Sprintf("%s/%d/transforms/%d", path, gi, ti)
			texts := []string{tr.From}
			if tr.To != nil {
				texts = append(texts, *tr.To)
			}
			for _, s := range texts {
				for _, m := range reMarker.FindAllStringSubmatch(s, -1) {
					if m[1] != "." {
						c.marker(m[1], p)
					}
				}
			}
		}
	}
}

// transformMarkers writes a transform's markers as the outputs' (package transform).
type transformMarkers struct{ c *compiler }

func (m transformMarkers) Rune(id string) (rune, bool) {
	r, ok := m.c.markers[id]
	return r, ok
}

func (m transformMarkers) All() []rune {
	var out []rune
	for _, r := range m.c.markers {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
