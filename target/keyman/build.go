// Package keyman is the Keyman target (kbl-spec targets/keyman.md): one .kbl.json file becomes one Keyman package
// (.kmp) with this one keyboard. The build writes the sources, a CLDR keyboard 3.0 file (format/cldr, for a Keyman
// copy of the layout) and a package source (.kps), and Keyman's compiler kmc, an outside tool, compiles them when
// the builder has it (kmc.go). The package runs on desktop Keyman (Windows, macOS, Linux).
package keyman

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// DefaultKMCVersion is the kmc version targets/keyman.md was measured with (rule kmcVersion).
const DefaultKMCVersion = "18.0.255"

// Pins are the values of the rules (targets/keyman.md §1), whether pinned by the file or defaulted.
type Pins struct {
	KeyboardID string
	PackageID  string
	Name       string
	Version    string
	Copyright  string
	Languages  []string
	Form       string
	KMCVersion string
}

// Result is a build: the two sources, by their paths inside the package folder <KeyboardID>/.
type Result struct {
	Pins Pins
	// XML is source/<KeyboardID>.xml, KPS source/<PackageID>.kps.
	XML, KPS []byte
}

// Folder is the package folder's name: the keyboard id.
func (r *Result) Folder() string { return r.Pins.KeyboardID }

// XMLPath, KPSPath and the build paths are relative to the package folder, with forward slashes.
func (r *Result) XMLPath() string { return "source/" + r.Pins.KeyboardID + ".xml" }
func (r *Result) KPSPath() string { return "source/" + r.Pins.PackageID + ".kps" }
func (r *Result) KMXPath() string { return "build/" + r.Pins.KeyboardID + ".kmx" }
func (r *Result) KVKPath() string { return "build/" + r.Pins.KeyboardID + ".kvk" }
func (r *Result) KMPPath() string { return "build/" + r.Pins.PackageID + ".kmp" }

// Options are the command line's choices.
type Options struct {
	// Policy is the command line's policy, applied after the file's.
	Policy *model.OnLoss
}

// Build writes the sources of the package. The report holds the CLDR writer's losses and the target's own, resolved
// under the file's policies for the target keyman; the result is nil when the report has errors.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	r := &loss.Report{}
	if l.Hardware == nil || len(l.Hardware.Layers) == 0 {
		r.Lost(loss.Error, "keyman.noHardwareLayers", loss.Where{Path: "/hardware"},
			"the file has no hardware layers: the Keyman package types a physical keyboard")
		policy.Resolve(r, l, "keyman", opt.Policy)
		return nil, r
	}
	b := &builder{l: l, r: r}
	b.pins()
	cp, err := b.keymanCopy()
	if err != nil {
		r.Errorf("keyman.copy", loss.Where{}, "%v", err)
		return nil, r
	}
	xml, cr := cldr.Write(cp)
	r.Merge(cr)
	r.Lost(loss.Accepted, "keyman.desktopOnly", loss.Where{},
		"the package holds a keyboard compiled from a CLDR keyboard source: Keyman for Windows, macOS and Linux run it, Keyman for Android, iOS and the web cannot load it")
	policy.Resolve(r, l, "keyman", opt.Policy)
	if r.HasErrors() {
		return nil, r
	}
	res := &Result{Pins: b.p, XML: xml}
	res.KPS = KPS(packageOf(l, res))
	return res, r
}

type builder struct {
	l *model.Layout
	r *loss.Report
	p Pins
}

func (b *builder) defaulted(rule, field string, value any, format string, args ...any) {
	b.r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keymanDefault." + rule,
		Where: loss.Where{Path: field}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
}

// pins applies the rules of targets/keyman.md §1 (kmcVersion is applied when kmc runs).
func (b *builder) pins() {
	l := b.l
	t := &model.KeymanTarget{}
	if l.Targets != nil && l.Targets.Keyman != nil {
		t = l.Targets.Keyman
	}
	const tp = "/targets/keyman/"
	b.p.KeyboardID = t.KeyboardID
	if b.p.KeyboardID == "" {
		b.p.KeyboardID = "yakbd_" + Slug(l.Metadata.ID)
		b.defaulted("keyboardId", tp+"keyboardId", b.p.KeyboardID, "keyboard id %s (yakbd_ and a slug of metadata.id)", b.p.KeyboardID)
	}
	b.p.PackageID = t.PackageID
	if b.p.PackageID == "" {
		b.p.PackageID = b.p.KeyboardID
		b.defaulted("packageId", tp+"packageId", b.p.PackageID, "package id %s (the keyboard id)", b.p.PackageID)
	}
	b.p.Name = t.Name
	if b.p.Name == "" {
		b.p.Name = l.Metadata.Name
		b.defaulted("name", tp+"name", b.p.Name, "name %q (metadata.name)", b.p.Name)
	}
	b.p.Version = t.Version
	if b.p.Version == "" {
		b.p.Version = Version(l.Metadata.Version)
		b.defaulted("version", tp+"version", b.p.Version, "version %s (from metadata.version %q)", b.p.Version, l.Metadata.Version)
	}
	b.p.Copyright = t.Copyright
	if b.p.Copyright == "" {
		b.p.Copyright = l.Metadata.Copyright
		b.defaulted("copyright", tp+"copyright", b.p.Copyright, "copyright %q (metadata.copyright)", b.p.Copyright)
	}
	b.p.Languages = t.Languages
	if len(b.p.Languages) == 0 {
		b.p.Languages = Languages(l.Metadata.ID, l.Metadata.Locales)
		b.defaulted("languages", tp+"languages", b.p.Languages, "languages %s (metadata.id and metadata.locales)", strings.Join(b.p.Languages, " "))
	}
	b.p.KMCVersion = t.KMCVersion
}

var reNotSlug = regexp.MustCompile(`[^a-z0-9]+`)

// Slug is rule keyboardId's slug: lower case, each run of characters other than a-z and 0-9 one "_", none at
// the ends.
func Slug(id string) string {
	return strings.Trim(reNotSlug.ReplaceAllString(strings.ToLower(id), "_"), "_")
}

var reVersion = regexp.MustCompile(`^([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?`)

// Version is rule version: the leading one to three integers of v, padded with .0 to three; 1.0.0 without any.
func Version(v string) string {
	m := reVersion.FindStringSubmatch(v)
	if m == nil {
		return "1.0.0"
	}
	parts := []string{"0", "0", "0"}
	for i := 1; i <= 3; i++ {
		if m[i] != "" {
			p := strings.TrimLeft(m[i], "0")
			if p == "" {
				p = "0"
			}
			parts[i-1] = p
		}
	}
	return strings.Join(parts, ".")
}

// Languages is rule languages: each tag up to its first singleton subtag, without repeats.
func Languages(id string, locales []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range append([]string{id}, locales...) {
		var keep []string
		for _, s := range strings.Split(t, "-") {
			if len(s) == 1 {
				break
			}
			keep = append(keep, s)
		}
		lt := strings.Join(keep, "-")
		if lt != "" && !seen[strings.ToLower(lt)] {
			seen[strings.ToLower(lt)] = true
			out = append(out, lt)
		}
	}
	return out
}

// FormFor is rule form: the smallest implied form holding the ISO, JIS and ABNT2 keys the hardware layers bind.
func FormFor(h *model.Hardware) string {
	bound := map[string]bool{}
	for _, ly := range h.Layers {
		for p := range ly.Bindings {
			bound[p] = true
		}
	}
	switch {
	case bound["IntlBackslash"] && bound["IntlRo"]:
		return "abnt2"
	case bound["IntlRo"] || bound["IntlYen"]:
		return "jis"
	case bound["IntlBackslash"]:
		return "iso"
	}
	return "us"
}

// keymanCopy is the Keyman copy of the layout (targets/keyman.md §3); the layout itself is not changed.
func (b *builder) keymanCopy() (*model.Layout, error) {
	l := b.l
	data, err := json.Marshal(l)
	if err != nil {
		return nil, err
	}
	var tree any
	if err := json.Unmarshal(data, &tree); err != nil {
		return nil, err
	}
	if n := dropSpecials(tree); n > 0 {
		b.r.Lost(loss.Accepted, "general.extensionDropped", loss.Where{Path: "/"},
			"%d CLDR <special> element(s) (cldrSpecial) left out: kmc refuses every <special> element", n)
	}
	data, err = json.Marshal(tree)
	if err != nil {
		return nil, err
	}
	cp := &model.Layout{}
	if err := json.Unmarshal(data, cp); err != nil {
		return nil, err
	}

	md := &cp.Metadata
	var dropped []string
	if md.Draft != "" {
		dropped = append(dropped, "draft")
	}
	if md.Attribution != "" {
		dropped = append(dropped, "attribution")
	}
	if len(dropped) > 0 {
		b.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Accepted, Code: "general.metadataDropped",
			Where: loss.Where{Path: "/metadata"}, Detail: map[string]any{"fields": dropped},
			Message: "metadata kmc refuses in a CLDR keyboard: " + strings.Join(dropped, ", ")})
	}
	md.Draft, md.Attribution = "", ""
	md.Description, md.Copyright = "", "" // in the package source
	md.Name, md.Version = b.p.Name, b.p.Version

	off := false
	ct := &model.CLDRTarget{CarryInSpecial: &off}
	if l.Targets != nil && l.Targets.CLDR != nil {
		ct.ConformsTo, ct.Locale = l.Targets.CLDR.ConformsTo, l.Targets.CLDR.Locale
	}
	cp.Targets = &model.Targets{CLDR: ct}
	cp.OnLoss = nil

	b.dropTouch(cp)

	h := cp.Hardware
	var rows [][]string
	switch {
	case h.FormID != "":
		b.p.Form = h.FormID
	case len(cp.Forms) == 1:
		for id := range cp.Forms {
			b.p.Form = id
		}
	default:
		b.p.Form = FormFor(h)
		h.FormID = b.p.Form
		b.defaulted("form", "/hardware/formId", b.p.Form, "form %s (the ISO, JIS and ABNT2 keys the layout binds)", b.p.Form)
	}
	if f, ok := cp.Forms[b.p.Form]; ok {
		rows = f.Rows
	} else {
		rows, _ = cldr.ImpliedFormPositions(b.p.Form)
	}
	b.leaveOut(cp, rows)
	return cp, nil
}

// dropSpecials removes every "cldrSpecial" member of a decoded JSON tree and counts the strings it held.
func dropSpecials(v any) int {
	n := 0
	switch t := v.(type) {
	case map[string]any:
		if s, ok := t["cldrSpecial"]; ok {
			switch sv := s.(type) {
			case []any:
				n += len(sv)
			case map[string]any: // transforms.cldrSpecial {simple, backspace}
				for _, x := range sv {
					if a, ok := x.([]any); ok {
						n += len(a)
					}
				}
			}
			delete(t, "cldrSpecial")
		}
		for _, x := range t {
			n += dropSpecials(x)
		}
	case []any:
		for _, x := range t {
			n += dropSpecials(x)
		}
	}
	return n
}

// dropTouch removes the touch layer sets and flicks, the keys only they use, and the touch members of the others
// (targets/keyman.md §3).
func (b *builder) dropTouch(cp *model.Layout) {
	if len(cp.Touch) == 0 && len(cp.Flicks) == 0 {
		return
	}
	b.r.Lost(loss.Warning, "keyman.touchNotCompiled", loss.Where{Path: "/touch"},
		"%d touch layer set(s) and %d flick(s) are not part of the package (desktop Keyman only)", len(cp.Touch), len(cp.Flicks))
	used := map[string]bool{}
	for _, ly := range cp.Hardware.Layers {
		for _, bd := range ly.Bindings {
			if bd != nil && bd.Kind == model.BindKey {
				used[bd.Key] = true
			}
		}
	}
	if len(cp.Touch) > 0 {
		for id := range cp.Keys {
			if !used[id] {
				delete(cp.Keys, id)
			}
		}
		if d := cp.Displays; d != nil {
			var keep []model.DisplayEntry
			for _, e := range d.Entries {
				if e.KeyID == "" || cp.Keys[e.KeyID] != nil || !b.wasKey(e.KeyID) {
					keep = append(keep, e)
				}
			}
			d.Entries = keep
		}
	}
	for _, k := range cp.Keys {
		k.FlickID, k.LongPressKeyIDs, k.LongPressDefaultKeyID, k.MultiTapKeyIDs, k.Hint = "", nil, "", nil, ""
		if k.Function == "nextKeyboard" {
			k.Function = ""
		}
	}
	cp.Touch, cp.Flicks = nil, nil
}

// wasKey reports whether the layout defines a key id (a display entry of a removed key goes with it; one of an
// implied key stays).
func (b *builder) wasKey(id string) bool { _, ok := b.l.Keys[id]; return ok }

// leaveOut removes every binding that types one control character, on any position, and the bindings of positions
// outside the form's rows (targets/keyman.md §2).
func (b *builder) leaveOut(cp *model.Layout, rows [][]string) {
	in := map[string]bool{}
	for _, r := range rows {
		for _, p := range r {
			in[p] = true
		}
	}
	control := map[string]bool{}
	other := map[string]string{} // position -> pointer of its first binding that is not one control character
	for i, ly := range cp.Hardware.Layers {
		for p, bd := range ly.Bindings {
			switch {
			case controlOnly(cp, bd):
				control[p] = true
			case in[p]:
				continue
			default:
				if _, seen := other[p]; !seen {
					other[p] = model.Pointer("hardware", "layers", fmt.Sprint(i), "bindings", p)
				}
			}
			delete(ly.Bindings, p)
		}
	}
	for _, p := range sortedKeys(other) {
		b.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "keyman.positionUnreachable",
			Where: loss.Where{Path: other[p]}, Detail: map[string]any{"position": p},
			Message: fmt.Sprintf("position %s is not in the form %s: its bindings are left out and Keyman leaves the key to the system", p, b.p.Form)})
	}
	if len(control) > 0 {
		ps := sortedKeys(control)
		b.r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Accepted, Code: "keyman.controlKeyLeftOut",
			Where: loss.Where{Path: "/hardware"}, Detail: map[string]any{"positions": ps},
			Message: "bindings that type one control character, left to the system: " + strings.Join(ps, " ")})
	}
}

// controlOnly reports whether a binding types exactly one control character (U+0000-U+001F, U+007F).
func controlOnly(l *model.Layout, bd *model.Binding) bool {
	o := l.Effective(bd)
	if o.DeadKey != "" || len(o.Units) != 1 {
		return false
	}
	u := o.Units[0]
	return u < 0x20 || u == 0x7f
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
