package kbdgenkbl

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/format/kbdgen"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// FromBundle imports the layout tag (its file layouts/<tag>.yaml) of a bundle as one layout, with its report:
// bundle-level data is copied where it has a home and reported (kbdgen.bundleDataDropped) where it has none, in
// the report of every layout (coverage/kbdgen.md §2, §4). name is the bundle's name for provenance.
func FromBundle(b *kbdgen.Bundle, tag, name string) (*model.Layout, *loss.Report) {
	r := &loss.Report{}
	var lf *kbdgen.LayoutFile
	for _, f := range b.Layouts {
		if f.Tag == tag {
			lf = f
		}
	}
	if lf == nil {
		lost(r, "kbdgen.malformed", loss.Where{File: "layouts"}, nil, "the bundle has no layout %q", tag)
		return nil, r
	}
	im := &importer{r: r, file: "layouts/" + tag + ".yaml", tag: tag, keys: map[string]*model.Key{},
		dead: map[string]*model.DeadKey{}}
	l := &model.Layout{Kbl: model.FormatVersion, Positions: map[string]*model.Position{}}
	im.l = l
	l.Metadata.Provenance = &model.Provenance{Format: "kbdgen", Source: name + "/" + im.file}
	im.metadata(lf.Node)
	im.bundleData(b)
	im.layout(lf.Node)
	if len(im.keys) > 0 {
		l.Keys = im.keys
	}
	if len(im.dead) > 0 {
		l.DeadKeys = im.dead
	}
	if len(l.Positions) == 0 {
		l.Positions = nil
	}
	return l, r
}

type importer struct {
	r    *loss.Report
	l    *model.Layout
	file string
	tag  string
	keys map[string]*model.Key
	dead map[string]*model.DeadKey
	// transformRoots are the texts of the first level of transforms: dead keys on touch (coverage §3.3)
	transformRoots map[string]bool
}

func (im *importer) at(n *kbdgen.Node, path string) loss.Where {
	w := loss.Where{File: im.file, Path: path}
	if n != nil {
		w.Line = n.Line
	}
	return w
}

func (im *importer) lost(kind string, n *kbdgen.Node, path string, detail map[string]any, format string, args ...any) {
	lost(im.r, kind, im.at(n, path), detail, format, args...)
}

// metadata: id, names (coverage §3).
func (im *importer) metadata(n *kbdgen.Node) {
	m := &im.l.Metadata
	id := im.tag
	if !strings.Contains(id, "-t-") {
		if i := strings.Index(id, "-x-"); i >= 0 {
			id = id[:i] + "-t-k0-kbdgen" + id[i:]
		} else {
			id += "-t-k0-kbdgen"
		}
	}
	m.ID = id
	primary, _, _ := strings.Cut(im.tag, "-")
	dn := n.Get("displayNames")
	if dn != nil && dn.Kind == kbdgen.Map {
		chosen := ""
		for _, k := range []string{primary, im.tag, "en"} {
			if v, ok := dn.Get(k).Str(); ok && v != "" {
				chosen, m.Name = k, v
				break
			}
		}
		for _, p := range dn.Pairs {
			v, ok := p.Value.Str()
			if p.Key == chosen || !ok || v == "" {
				continue
			}
			if m.Name == "" {
				chosen, m.Name = p.Key, v
				continue
			}
			if m.LocalizedNames == nil {
				m.LocalizedNames = map[string]string{}
			}
			m.LocalizedNames[p.Key] = v
		}
	}
	if m.Name == "" {
		m.Name = im.tag
	}
}

var (
	androidPackageRE = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$`)
	reverseDNSRE     = regexp.MustCompile(`^[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	bundleVersionRE  = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,9}){0,2}$`)
	versionNameRE    = regexp.MustCompile(`^[^\x00-\x1f\x7f]{1,64}$`)
	macFileNameRE    = regexp.MustCompile(`^[^/:\x00-\x1f\x7f]{1,128}$`)
)

// bundleData copies project.yaml and targets/*.yaml into the layout and reports what has no home.
func (im *importer) bundleData(b *kbdgen.Bundle) {
	m := &im.l.Metadata
	p := b.Project
	var dropped []string
	primary, _, _ := strings.Cut(im.tag, "-")
	for _, pr := range p.Pairs {
		v, _ := pr.Value.Str()
		switch pr.Key {
		case "locales":
			im.locales(pr.Value, primary)
		case "author":
			if v != "" {
				m.Authors = []model.Author{{Name: v}}
			}
		case "email":
		case "copyright":
			m.Copyright = v
		case "organisation":
			m.Organization = v
		default:
			dropped = append(dropped, pr.Key)
		}
	}
	if e, ok := p.Get("email").Str(); ok && e != "" {
		if len(m.Authors) == 0 {
			m.Authors = []model.Author{{Name: e}}
		}
		m.Authors[0].Email = e
	}
	if len(dropped) > 0 {
		lost(im.r, "kbdgen.bundleDataDropped", loss.Where{File: "project.yaml"},
			map[string]any{"file": "project.yaml", "members": dropped}, "project.yaml: %s: no home in .kbl.json",
			strings.Join(dropped, ", "))
	}
	names := make([]string, 0, len(b.Targets))
	for n := range b.Targets {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		im.target(n, b.Targets[n])
	}
	if len(b.Resources) > 0 {
		lost(im.r, "kbdgen.bundleDataDropped", loss.Where{File: "resources"},
			map[string]any{"file": "resources", "files": len(b.Resources)},
			"resources/: %d file(s) (icons, readme, background) have no home in .kbl.json", len(b.Resources))
	}
}

func (im *importer) locales(n *kbdgen.Node, primary string) {
	if n == nil || n.Kind != kbdgen.Map || len(n.Pairs) == 0 {
		return
	}
	pick := n.Get(primary)
	key := primary
	if pick == nil {
		pick, key = n.Get(im.tag), im.tag
	}
	if pick == nil {
		pick, key = n.Get("en"), "en"
	}
	if pick == nil {
		pick, key = n.Pairs[0].Value, n.Pairs[0].Key
	}
	d, _ := pick.Get("description").Str()
	if d == "" {
		d, _ = pick.Get("name").Str()
	}
	im.l.Metadata.Description = strings.TrimSpace(d)
	var dropped []string
	if s, _ := pick.Get("name").Str(); s != "" && s != d {
		dropped = append(dropped, "locales."+key+".name")
	}
	for _, p := range n.Pairs {
		if p.Key != key {
			dropped = append(dropped, "locales."+p.Key)
		}
	}
	if len(dropped) > 0 {
		lost(im.r, "general.metadataDropped", loss.Where{File: "project.yaml", Line: n.Line},
			map[string]any{"members": dropped}, "project.yaml: the project's name and its descriptions in other languages "+
				"have no field (metadata.description holds the %s description)", key)
	}
}

// target copies one targets/<name>.yaml.
func (im *importer) target(name string, n *kbdgen.Node) {
	file := "targets/" + name + ".yaml"
	t := im.l.Targets
	if t == nil {
		t = &model.Targets{}
	}
	var dropped []string
	str := func(k string) string { s, _ := n.Get(k).Str(); return s }
	for _, p := range n.Pairs {
		v, _ := p.Value.Str()
		kept := false
		switch name + "." + p.Key {
		case "android.packageId":
			if androidPackageRE.MatchString(v) && len(v) <= 255 {
				t.AndroidIME = orNew(t.AndroidIME)
				t.AndroidIME.PackageName, kept = v, true
			}
		case "android.version":
			if versionNameRE.MatchString(v) {
				t.AndroidIME = orNew(t.AndroidIME)
				t.AndroidIME.VersionName, kept = v, true
			}
		case "android.build":
			if c, err := strconv.Atoi(v); err == nil && c >= 1 && c <= 2100000000 {
				t.AndroidIME = orNew(t.AndroidIME)
				t.AndroidIME.VersionCode, kept = c, true
			}
		case "ios.packageId":
			if reverseDNSRE.MatchString(v) && len(v) <= 155 {
				t.IOS = orNew(t.IOS)
				t.IOS.BundleID, kept = v, true
			}
		case "ios.bundleName":
			if v != "" {
				t.IOS = orNew(t.IOS)
				t.IOS.AppName, kept = v, true
			}
		case "ios.version":
			if bundleVersionRE.MatchString(v) {
				t.IOS = orNew(t.IOS)
				t.IOS.BundleVersion, kept = v, true
			}
		case "macos.packageId":
			if reverseDNSRE.MatchString(v) && len(v) <= 255 {
				t.MacOS = orNew(t.MacOS)
				t.MacOS.BundleID, kept = v, true
			}
		case "macos.bundleName":
			if macFileNameRE.MatchString(v) {
				t.MacOS = orNew(t.MacOS)
				t.MacOS.BundleName, kept = v, true
			}
		case "macos.version":
			if bundleVersionRE.MatchString(v) {
				t.MacOS = orNew(t.MacOS)
				t.MacOS.BundleVersion, kept = v, true
			}
		}
		if !kept && !(v == "" && p.Value.Kind == kbdgen.Scalar) {
			dropped = append(dropped, p.Key)
		}
	}
	_ = str
	if t.Windows != nil || t.MacOS != nil || t.AndroidIME != nil || t.IOS != nil {
		im.l.Targets = t
	}
	if len(dropped) > 0 {
		lost(im.r, "kbdgen.bundleDataDropped", loss.Where{File: file, Line: n.Line},
			map[string]any{"file": file, "members": dropped},
			"%s: %s: no home in .kbl.json (store, signing and installer data of kbdgen's own builds, or a value the "+
				"member's .kbl.json field does not accept)", file, strings.Join(dropped, ", "))
	}
}

func orNew[T any](p *T) *T {
	if p == nil {
		return new(T)
	}
	return p
}

// layout imports the members of the layout file.
func (im *importer) layout(n *kbdgen.Node) {
	var dropped []string
	for _, p := range n.Pairs {
		switch p.Key {
		case "displayNames", "windows", "macOS", "chromeOS", "iOS", "android", "longpress", "transforms", "keyNames":
		case "decimal":
			im.lost("kbdgen.layoutDataDropped", p.Value, "decimal", nil, "decimal: the number pad's decimal "+
				"separator of kbdgen's builds has no home")
		default:
			dropped = append(dropped, p.Key)
		}
	}
	if len(dropped) > 0 {
		im.lost("kbdgen.layoutDataDropped", n, "", map[string]any{"members": dropped},
			"members kbdgen does not read: %s", strings.Join(dropped, ", "))
	}
	im.transforms(n.Get("transforms"))
	im.hardware(n)
	im.touch(n)
	im.keyNames(n.Get("keyNames"))
}

// deadKeyID is the dead key of a text: "dk" + its code points.
func deadKeyID(text string) string { return "dk" + strings.ReplaceAll(hexID(text), "u", "") }

// deadKey returns the dead key of a text, made (without entries) when transforms has none.
func (im *importer) deadKey(text string) string {
	id := deadKeyID(text)
	if _, ok := im.dead[id]; !ok {
		im.dead[id] = &model.DeadKey{Spacing: model.TextOrUnits{Text: text}, Entries: []model.DeadKeyEntry{}}
	}
	return id
}

// transforms: each first-level entry a dead key, deeper maps chained dead keys (coverage §3.3).
func (im *importer) transforms(n *kbdgen.Node) {
	im.transformRoots = map[string]bool{}
	if n == nil {
		return
	}
	if n.Kind != kbdgen.Map {
		im.lost("kbdgen.malformed", n, "transforms", nil, "transforms is not a mapping")
		return
	}
	var walk func(n *kbdgen.Node, path, spacing, id string) bool
	walk = func(n *kbdgen.Node, path, spacing, id string) bool {
		dk := &model.DeadKey{Spacing: model.TextOrUnits{Text: spacing}, Entries: []model.DeadKeyEntry{}}
		im.dead[id] = dk
		for _, p := range n.Pairs {
			base := decode(p.Key)
			e := model.DeadKeyEntry{Base: model.Value{Text: base}}
			switch p.Value.Kind {
			case kbdgen.Scalar:
				e.Result = model.Value{Text: decode(p.Value.Text)}
			case kbdgen.Map:
				cid := id + "_" + strings.ReplaceAll(hexID(base), "u", "")
				if len(cid) > 64 {
					im.lost("kbdgen.layoutDataDropped", p.Value, path+"/"+p.Key, nil, "a chain of dead keys too deep for an id")
					continue
				}
				if !walk(p.Value, path+"/"+p.Key, spacing+base, cid) {
					return false
				}
				e.Result = model.Value{DeadKey: cid}
			default:
				im.lost("kbdgen.malformed", p.Value, path+"/"+p.Key, nil, "a transform is a text or a mapping")
				return false
			}
			dk.Entries = append(dk.Entries, e)
		}
		return true
	}
	for _, p := range n.Pairs {
		text := decode(p.Key)
		if p.Value.Kind != kbdgen.Map {
			im.lost("kbdgen.malformed", p.Value, "transforms/"+p.Key, nil, "a first-level transform is a mapping")
			return
		}
		im.transformRoots[text] = true
		if !walk(p.Value, "transforms/"+p.Key, text, deadKeyID(text)) {
			return
		}
	}
}

// layerTokens returns the tokens of a layer string, and its rows (lines) of tokens.
func layerRows(s string) [][]string {
	var rows [][]string
	for _, line := range strings.Split(s, "\n") {
		if f := strings.Fields(line); len(f) > 0 {
			rows = append(rows, f)
		}
	}
	return rows
}

// hwSection is one hardware section, read.
type hwSection struct {
	name   string
	node   *kbdgen.Node
	layers []hwLayer
	dead   map[string]map[string]bool // layer -> texts that are dead keys
	space  map[string]string          // macOS: layer -> text of Space
}

type hwLayer struct {
	name string
	node *kbdgen.Node
	keys []string // tokens in ISO order
}

func (im *importer) readHW(name string, n *kbdgen.Node) *hwSection {
	if n.Kind != kbdgen.Map {
		im.lost("kbdgen.malformed", n, name, nil, "%s is not a mapping", name)
		return nil
	}
	s := &hwSection{name: name, node: n, dead: map[string]map[string]bool{}, space: map[string]string{}}
	var dropped []string
	for _, p := range n.Pairs {
		switch p.Key {
		case "primary":
			ls := p.Value.Get("layers")
			if ls == nil || ls.Kind != kbdgen.Map {
				im.lost("kbdgen.malformed", p.Value, name+"/primary", nil, "%s.primary has no layers", name)
				return nil
			}
			for _, lp := range ls.Pairs {
				text, ok := lp.Value.Str()
				if !ok {
					im.lost("kbdgen.malformed", lp.Value, name+"/primary/layers/"+lp.Key, nil, "a layer is a text")
					return nil
				}
				var toks []string
				for _, row := range layerRows(text) {
					toks = append(toks, row...)
				}
				s.layers = append(s.layers, hwLayer{name: lp.Key, node: lp.Value, keys: toks})
			}
		case "deadKeys":
			for _, dp := range p.Value.Pairs {
				m := map[string]bool{}
				for _, it := range dp.Value.Items {
					m[decode(it.Text)] = true
				}
				s.dead[dp.Key] = m
			}
		case "space":
			if name != "macOS" {
				dropped = append(dropped, p.Key)
				continue
			}
			for _, sp := range p.Value.Pairs {
				v, _ := sp.Value.Str()
				s.space[sp.Key] = decode(v)
			}
		case "config":
			var ms []string
			for _, c := range p.Value.Pairs {
				ms = append(ms, c.Key)
			}
			im.lost("kbdgen.layoutDataDropped", p.Value, name+"/config", map[string]any{"members": ms},
				"%s.config (%s) has no home", name, strings.Join(ms, ", "))
		default:
			dropped = append(dropped, p.Key)
		}
	}
	if len(dropped) > 0 {
		im.lost("kbdgen.layoutDataDropped", n, name, map[string]any{"members": dropped},
			"%s: members kbdgen does not read: %s", name, strings.Join(dropped, ", "))
	}
	return s
}

// cell is what one key of a hardware layer types: "" nothing, else the text, dead or not.
type cell struct {
	text string
	dead bool
}

func (s *hwSection) cells(layer hwLayer) []cell {
	out := make([]cell, len(layer.keys))
	for i, k := range layer.keys {
		if k == `\u{0}` {
			continue
		}
		t := decode(k)
		if t == "" || t[0] == 0 {
			continue
		}
		out[i] = cell{text: t, dead: s.dead[layer.name][t]}
	}
	return out
}

func modsOf(layer string) ([]string, bool) {
	for _, h := range hwLayers {
		if h.name == layer {
			return h.mods, true
		}
	}
	return nil, false
}

func validLayer(section, layer string) bool {
	for _, s := range hwSections {
		if s.name == section {
			for _, l := range s.layers {
				if l == layer {
					return true
				}
			}
		}
	}
	return false
}

// hardware: one hardware layer set from windows, else macOS, else chromeOS (coverage §3.1).
func (im *importer) hardware(n *kbdgen.Node) {
	var secs []*hwSection
	for _, hs := range hwSections {
		if sn := n.Get(hs.name); sn != nil {
			if s := im.readHW(hs.name, sn); s != nil {
				secs = append(secs, s)
			}
		}
	}
	for _, s := range secs {
		for _, ly := range s.layers {
			if !validLayer(s.name, ly.name) {
				what := "has no modifier set in .kbl.json"
				if s.name == "macOS" && macCommandLayers[ly.name] {
					what = "is a Command layer, which has no home (SPEC §16.4 offers Command only as a custom modifier)"
				}
				im.lost("kbdgen.layerUnmapped", ly.node, s.name+"/primary/layers/"+ly.name, nil, "the %s layer %q %s", s.name, ly.name, what)
			}
		}
	}
	if len(secs) == 0 {
		return
	}
	ch := secs[0]
	hw := &model.Hardware{}
	// the Space key is only in the macOS section: its texts apply whichever section gives the layers
	macSpace := map[string]string{}
	for _, s := range secs {
		if s.name == "macOS" {
			macSpace = s.space
		}
	}
	ordered := append([]hwLayer(nil), ch.layers...)
	sort.SliceStable(ordered, func(i, j int) bool { return hwIndex(ordered[i].name) < hwIndex(ordered[j].name) })
	for _, ly := range ordered {
		mods, ok := modsOf(ly.name)
		if !ok || !validLayer(ch.name, ly.name) {
			continue
		}
		hl := &model.HardwareLayer{Modifiers: []model.ModifierSet{mods}, Bindings: map[string]*model.Binding{}}
		cells := ch.cells(ly)
		for i, c := range cells {
			if i >= len(iso) {
				break
			}
			if c.text == "" {
				continue
			}
			pos := iso[i]
			im.l.Positions[pos] = &model.Position{ScanCode: model.ScanCodeOf(pos)}
			if c.dead {
				hl.Bindings[pos] = &model.Binding{Kind: model.BindDeadKey, DeadKey: im.deadKey(c.text)}
			} else {
				hl.Bindings[pos] = model.TextBinding(c.text)
			}
		}
		if len(ly.keys) > len(iso) {
			im.lost("kbdgen.layoutDataDropped", ly.node, ch.name+"/primary/layers/"+ly.name,
				map[string]any{"keys": len(ly.keys), "positions": len(iso)},
				"%d key(s) beyond kbdgen's ISO order (E00 to B10) are left out", len(ly.keys)-len(iso))
		}
		if t, ok := macSpace[ly.name]; ok && t != "" {
			im.l.Positions["Space"] = &model.Position{ScanCode: model.ScanCodeOf("Space")}
			hl.Bindings["Space"] = model.TextBinding(t)
		}
		hw.Layers = append(hw.Layers, hl)
	}
	if len(hw.Layers) > 0 {
		im.l.Hardware = hw
	}
	// the other sections: what they type differently
	for _, s := range secs[1:] {
		var diffs []string
		chosen := map[string][]cell{}
		for _, ly := range ch.layers {
			chosen[ly.name] = ch.cells(ly)
		}
		seen := map[string]bool{}
		for _, ly := range s.layers {
			if !validLayer(s.name, ly.name) {
				continue
			}
			seen[ly.name] = true
			a, ok := chosen[ly.name]
			if !ok {
				diffs = append(diffs, ly.name+": only in "+s.name)
				continue
			}
			b := s.cells(ly)
			for i := 0; i < len(iso) && (i < len(a) || i < len(b)); i++ {
				var ca, cb cell
				if i < len(a) {
					ca = a[i]
				}
				if i < len(b) {
					cb = b[i]
				}
				if ca != cb {
					diffs = append(diffs, ly.name+"/"+iso[i])
				}
			}
			if s.name == "macOS" || ch.name == "macOS" {
				if ch.space[ly.name] != s.space[ly.name] {
					diffs = append(diffs, ly.name+"/Space")
				}
			}
		}
		for _, ly := range ch.layers {
			if !seen[ly.name] && validLayer(s.name, ly.name) {
				diffs = append(diffs, ly.name+": not in "+s.name)
			}
		}
		if len(diffs) > 0 {
			im.lost("kbdgen.hardwareSectionsDiffer", s.node, s.name, map[string]any{"section": s.name, "kept": ch.name,
				"differences": diffs}, "the %s section types differently from the %s section the file holds (%d key(s) or layer(s))",
				s.name, ch.name, len(diffs))
		}
	}
}

// touch sets from iOS, else android (coverage §3.2).
func (im *importer) touch(n *kbdgen.Node) {
	ios, android := n.Get("iOS"), n.Get("android")
	type set struct {
		dev    string
		node   *kbdgen.Node
		layers map[string]*kbdgen.Node
	}
	read := func(sec string, sn *kbdgen.Node) []set {
		if sn.Kind != kbdgen.Map {
			im.lost("kbdgen.malformed", sn, sec, nil, "%s is not a mapping", sec)
			return nil
		}
		var out []set
		var dropped []string
		known := map[string]bool{}
		for _, d := range touchDevices[sec] {
			known[d.name] = true
		}
		for _, p := range sn.Pairs {
			switch {
			case known[p.Key]:
				ls := p.Value.Get("layers")
				if ls == nil || ls.Kind != kbdgen.Map {
					im.lost("kbdgen.malformed", p.Value, sec+"/"+p.Key, nil, "%s.%s has no layers", sec, p.Key)
					continue
				}
				s := set{dev: p.Key, node: p.Value, layers: map[string]*kbdgen.Node{}}
				for _, lp := range ls.Pairs {
					s.layers[lp.Key] = lp.Value
				}
				out = append(out, s)
			case p.Key == "config":
				var ms []string
				for _, c := range p.Value.Pairs {
					ms = append(ms, c.Key)
				}
				im.lost("kbdgen.layoutDataDropped", p.Value, sec+"/config", map[string]any{"members": ms},
					"%s.config (%s) has no home", sec, strings.Join(ms, ", "))
			case p.Key == "deadKeys" && sec == "iOS":
			default:
				dropped = append(dropped, p.Key)
			}
		}
		if len(dropped) > 0 {
			im.lost("kbdgen.layoutDataDropped", sn, sec, map[string]any{"members": dropped},
				"%s: members kbdgen does not read: %s", sec, strings.Join(dropped, ", "))
		}
		return out
	}
	var chosen []set
	sec := ""
	var deadLists *kbdgen.Node
	if ios != nil {
		chosen, sec, deadLists = read("iOS", ios), "iOS", ios.Get("deadKeys")
	}
	if android != nil {
		as := read("android", android)
		if sec == "" {
			chosen, sec = as, "android"
		} else {
			// android sets that type differently from their iOS counterparts are dropped
			counter := map[string]string{"primary": "primary", "tablet-600": "iPad-9in"}
			for _, a := range as {
				var ia *set
				for i := range chosen {
					if chosen[i].dev == counter[a.dev] {
						ia = &chosen[i]
					}
				}
				same := ia != nil
				if same {
					for name, ln := range a.layers {
						in := ia.layers[name]
						if in == nil || !equalTexts(ln, in) {
							same = false
						}
					}
				}
				if !same {
					im.lost("kbdgen.touchSectionDropped", a.node, "android/"+a.dev, nil,
						"android.%s types differently from the iOS sections the file holds; left out", a.dev)
				}
			}
		}
	}
	dead := map[string]map[string]bool{}
	if deadLists != nil {
		for _, p := range deadLists.Pairs {
			m := map[string]bool{}
			for _, it := range p.Value.Items {
				m[decode(it.Text)] = true
			}
			dead[p.Key] = m
		}
	}
	for _, s := range chosen {
		var dev struct {
			name     string
			class    string
			minWidth int
		}
		for _, d := range touchDevices[sec] {
			if d.name == s.dev {
				dev = d
			}
		}
		t := true
		ts := &model.TouchLayerSet{DeviceClass: dev.class, MinDeviceWidth: dev.minWidth, SystemRow: &t}
		has := map[string]bool{}
		for _, tl := range touchLayers {
			if s.layers[tl.kbdgen] != nil {
				has[tl.id] = true
			}
		}
		var unknown []string
		for name := range s.layers {
			ok := false
			for _, tl := range touchLayers {
				ok = ok || tl.kbdgen == name
			}
			if !ok || (sec == "android" && name != "default" && name != "shift") {
				unknown = append(unknown, name)
			}
		}
		sort.Strings(unknown)
		if len(unknown) > 0 {
			im.lost("kbdgen.layoutDataDropped", s.node, sec+"/"+s.dev, map[string]any{"layers": unknown},
				"layer(s) kbdgen does not have in %s.%s: %s", sec, s.dev, strings.Join(unknown, ", "))
		}
		for _, tl := range touchLayers {
			ln := s.layers[tl.kbdgen]
			if ln == nil || (sec == "android" && tl.kbdgen != "default" && tl.kbdgen != "shift") {
				continue
			}
			text, ok := ln.Str()
			if !ok {
				im.lost("kbdgen.malformed", ln, sec+"/"+s.dev+"/layers/"+tl.kbdgen, nil, "a layer is a text")
				continue
			}
			layer := &model.TouchLayer{ID: tl.id}
			if tl.id == "shift" {
				layer.ReturnLayerID = "base"
			}
			path := sec + "/" + s.dev + "/layers/" + tl.kbdgen
			for _, row := range layerRows(text) {
				var ids []string
				for _, tok := range row {
					if id := im.touchKey(tok, tl.id, has, dead[tl.kbdgen], ln, path); id != "" {
						ids = append(ids, id)
					}
				}
				if len(ids) > 0 {
					layer.Rows = append(layer.Rows, ids)
				}
			}
			if layer.Rows == nil {
				im.lost("kbdgen.layoutDataDropped", ln, path, nil, "the layer has no keys; left out")
				continue
			}
			ts.Layers = append(ts.Layers, layer)
		}
		if len(ts.Layers) == 0 {
			continue
		}
		im.reach(ts, sec+"/"+s.dev, s.node)
		im.l.Touch = append(im.l.Touch, ts)
	}
	im.longPress(n.Get("longpress"))
}

// equalTexts compares what two touch layers type (their text keys, in order).
func equalTexts(a, b *kbdgen.Node) bool {
	ta, _ := a.Str()
	tb, _ := b.Str()
	var xa, xb []string
	for _, f := range strings.Fields(ta) {
		if !strings.HasPrefix(f, `\s{`) {
			xa = append(xa, decode(f))
		}
	}
	for _, f := range strings.Fields(tb) {
		if !strings.HasPrefix(f, `\s{`) {
			xb = append(xb, decode(f))
		}
	}
	return strings.Join(xa, "\x00") == strings.Join(xb, "\x00")
}

var specialRE = regexp.MustCompile(`^\\s\{([A-Za-z0-9_-]+)(?::([0-9]*\.?[0-9]+))?\}$`)

// touchKey returns the key id of a token in touch layer layer ("" when the key is left out), defining the key.
func (im *importer) touchKey(tok, layer string, has map[string]bool, dead map[string]bool, n *kbdgen.Node, path string) string {
	m := specialRE.FindStringSubmatch(tok)
	if m == nil {
		t := decode(tok)
		if dead[t] || im.transformRoots[t] {
			id := im.deadKey(t)
			if _, ok := im.keys[id]; !ok {
				im.keys[id] = &model.Key{DeadKey: id}
			}
			return id
		}
		return im.textKey(t)
	}
	name := m[1]
	var width *float64
	if m[2] != "" {
		w, err := strconv.ParseFloat(m[2], 64)
		if err == nil && w >= 0.01 && w <= 100 && w != 1 {
			width = &w
		}
	}
	var k model.Key
	id := name
	to := ""
	switch name {
	case "shift":
		k.Function = "shift"
		switch layer {
		case "base":
			to = "shift"
		case "alt":
			to = "altShift"
		case "altShift":
			to = "alt"
		default:
			to = "base"
		}
		if layer == "base" && has["caps"] {
			k.MultiTapKeyIDs = []string{im.capsKey()}
		}
	case "caps":
		k.Function, to = "capsLock", "caps"
		if layer == "caps" {
			to = "base"
		}
	case "shiftSymbols":
		to = "symbols2"
		if layer == "symbols2" {
			to = "symbols1"
		}
	case "symbols":
		to = "symbols1"
		if layer == "symbols1" || layer == "symbols2" {
			to = "base"
		}
	case "keyboard":
		k.Function = "nextKeyboard"
	case "spacebar":
		id = "space"
		t := model.NewText(" ")
		k.Output, k.Stretch = &t, true
	case "comma", "fullstop":
		s := map[string]string{"comma": ",", "fullstop": "."}[name]
		if width == nil {
			return im.textKey(s)
		}
		id = hexID(s)
		t := model.NewText(s)
		k.Output = &t
	case "backspace":
		k.Function = "backspace"
	case "return":
		id, k.Function = "enter", "enter"
	case "tab":
		k.Function = "tab"
	case "spacer":
		id, k.Gap = "gap", true
	default:
		im.lost("kbdgen.specialKeyDropped", n, path, map[string]any{"key": tok}, "the special key %s has no home; left out", tok)
		return ""
	}
	if to != "" && !has[to] {
		if k.Function == "" {
			im.lost("kbdgen.specialKeyDropped", n, path, map[string]any{"key": tok, "layer": to},
				"the special key %s switches to the layer %s, which this set does not have; left out", tok, to)
			return ""
		}
		to = ""
	}
	if to != "" {
		k.LayerID = to
		id += "-" + to
	}
	if width != nil {
		k.Width = width
		id += "-w" + fmtWidth(*width)
	}
	if id == "space" || id == "gap" {
		return id // implied keys
	}
	if _, ok := im.keys[id]; !ok {
		im.keys[id] = &k
	}
	return id
}

func (im *importer) capsKey() string {
	id := "caps-caps"
	if _, ok := im.keys[id]; !ok {
		im.keys[id] = &model.Key{Function: "capsLock", LayerID: "caps"}
	}
	return id
}

// textKey returns the key that types a text: an implied key, or one defined with that output.
func (im *importer) textKey(t string) string {
	if _, ok := model.ImpliedKey(t); ok && t != "space" && t != "gap" {
		return t
	}
	id := hexID(t)
	if len(id) > 64 {
		id = fmt.Sprintf("t%d", len(im.keys))
		for {
			if k, ok := im.keys[id]; !ok || (k.Output != nil && k.Output.TextOf() == t) {
				break
			}
			id += "x"
		}
	}
	if _, ok := im.keys[id]; !ok {
		o := model.NewText(t)
		im.keys[id] = &model.Key{Output: &o}
	}
	return id
}

// reach reports the layers of a set that no key and no system-row key switches to.
func (im *importer) reach(ts *model.TouchLayerSet, path string, n *kbdgen.Node) {
	ids := map[string]*model.TouchLayer{}
	for _, l := range ts.Layers {
		ids[l.ID] = l
	}
	seen := map[string]bool{"base": true}
	queue := []string{"base"}
	if ids["symbols1"] != nil {
		seen["symbols1"] = true // the system row's layer-switch key
		queue = append(queue, "symbols1")
	}
	for len(queue) > 0 {
		cur := ids[queue[0]]
		queue = queue[1:]
		if cur == nil {
			continue
		}
		var to []string
		for _, row := range cur.Rows {
			for _, id := range row {
				if k := im.keys[id]; k != nil {
					to = append(to, k.LayerID)
					for _, mt := range k.MultiTapKeyIDs {
						if mk := im.keys[mt]; mk != nil {
							to = append(to, mk.LayerID)
						}
					}
				}
			}
		}
		for _, t := range to {
			if t != "" && !seen[t] {
				seen[t] = true
				queue = append(queue, t)
			}
		}
	}
	for _, l := range ts.Layers {
		if !seen[l.ID] {
			im.lost("kbdgen.layerUnreachable", n, path, map[string]any{"layer": l.ID},
				"no key of %s and no system-row key switches to the layer %s (kbdgen's app reaches it with a key of its own template); kept",
				path, l.ID)
		}
	}
}

// longPress gives every touch key whose output is a longpress text its choices (coverage §3).
func (im *importer) longPress(n *kbdgen.Node) {
	if n == nil {
		return
	}
	byText := map[string][]string{}
	for id, k := range im.keys {
		if k.Output != nil && k.LayerID == "" && k.Function == "" {
			byText[k.Output.TextOf()] = append(byText[k.Output.TextOf()], id)
		}
	}
	used := map[string]bool{}
	for _, set := range im.l.Touch {
		for _, l := range set.Layers {
			for _, row := range l.Rows {
				for _, id := range row {
					if _, ok := model.ImpliedKey(id); ok && id != "space" && id != "gap" {
						if _, def := im.keys[id]; !def {
							byText[id] = append(byText[id], id)
						}
					}
					used[id] = true
				}
			}
		}
	}
	var unused []string
	for _, p := range n.Pairs {
		text := decode(p.Key)
		v, _ := p.Value.Str()
		ids := byText[text]
		usedAny := false
		for _, id := range ids {
			usedAny = usedAny || used[id]
		}
		if !usedAny {
			unused = append(unused, p.Key)
			continue
		}
		var choices []string
		for _, c := range strings.Fields(v) {
			choices = append(choices, im.textKey(decode(c)))
		}
		if len(choices) == 0 {
			continue
		}
		for _, id := range ids {
			k := im.keys[id]
			if k == nil { // an implied key gets a definition to carry its choices
				o := model.NewText(id)
				k = &model.Key{Output: &o}
				im.keys[id] = k
			}
			k.LongPressKeyIDs = choices
		}
	}
	if len(unused) > 0 {
		im.lost("kbdgen.layoutDataDropped", n, "longpress", map[string]any{"texts": unused},
			"longpress: %d text(s) that no touch key types: %s", len(unused), strings.Join(unused, " "))
	}
}

// keyNames: the display of the space and the enter keys.
func (im *importer) keyNames(n *kbdgen.Node) {
	if n == nil {
		return
	}
	if len(im.l.Touch) == 0 {
		im.lost("kbdgen.layoutDataDropped", n, "keyNames", nil, "keyNames: the layout has no touch keys to name")
		return
	}
	d := &model.Displays{}
	var dropped []string
	for _, p := range n.Pairs {
		v, _ := p.Value.Str()
		v = decode(v)
		if v == "" {
			continue
		}
		var ids []string
		switch p.Key {
		case "space":
			ids = []string{"space"}
			for id, k := range im.keys {
				if k.Output != nil && k.Output.TextOf() == " " && id != "space" {
					ids = append(ids, id)
				}
			}
		case "return":
			for id, k := range im.keys {
				if k.Function == "enter" {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				im.keys["enter"] = &model.Key{Function: "enter"}
				ids = []string{"enter"}
			}
		default:
			dropped = append(dropped, p.Key)
			continue
		}
		sort.Strings(ids)
		for _, id := range ids {
			d.Entries = append(d.Entries, model.DisplayEntry{KeyID: id, Display: model.NewText(v)})
		}
	}
	if len(dropped) > 0 {
		im.lost("kbdgen.layoutDataDropped", n, "keyNames", map[string]any{"members": dropped},
			"keyNames: names kbdgen does not read: %s", strings.Join(dropped, ", "))
	}
	if len(d.Entries) > 0 {
		im.l.Displays = d
	}
}
