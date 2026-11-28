package androidime

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/android/keycode"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// Options of a build.
type Options struct {
	// Policy, if set, is applied after the file's onLoss policies.
	Policy *model.OnLoss
}

// Result is a built layout: the touch runtime file and every value of targets.androidime.
type Result struct {
	Touch *touchrt.Result
	// JSON is the touch runtime file as the APK carries it.
	JSON []byte
	// Pins holds every value of targets.androidime, pinned by the file or decided by a rule.
	Pins *model.AndroidIMETarget
}

// ReturnKeyOrder are the actions of rule returnKeyLabels (targets/androidime.md §1), ReturnKeyDefaults their labels.
var (
	ReturnKeyOrder    = []string{"default", "go", "search", "send", "next", "done", "previous"}
	ReturnKeyDefaults = map[string]string{"default": "⏎", "go": "Go", "search": "Search", "send": "Send",
		"next": "Next", "done": "Done", "previous": "Previous"}
)

const tp = "/targets/androidime/"

// Build builds l. The result is nil when the report has errors after the policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	r := &loss.Report{}
	f := &model.AndroidIMETarget{}
	if l.Targets != nil && l.Targets.AndroidIME != nil {
		f = l.Targets.AndroidIME
	}
	p := &model.AndroidIMETarget{}
	def := func(rule string, field string, value any, format string, args ...any) {
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "androidimeDefault." + rule,
			Where: loss.Where{Path: tp + field}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
	}
	m := l.Metadata
	if p.PackageName = f.PackageName; p.PackageName == "" {
		p.PackageName = "org.yakbd.keyboard." + PackageSlug(m.ID) + ".ime"
		def("packageName", "packageName", p.PackageName, "package name %s (register it with your key's fingerprint to distribute the APK)", p.PackageName)
	}
	if p.AppName = f.AppName; p.AppName == "" {
		p.AppName = m.Name
		def("appName", "appName", p.AppName, "app name %q from metadata.name", p.AppName)
	}
	if p.Language = f.Language; p.Language == "" {
		p.Language = LanguageOf(m.ID)
		def("language", "language", p.Language, "subtype language %s from metadata.id", p.Language)
	}
	if p.VersionCode = f.VersionCode; p.VersionCode == 0 {
		p.VersionCode = VersionCode(m.Version)
		def("versionCode", "versionCode", p.VersionCode, "versionCode %d from metadata.version", p.VersionCode)
	}
	if p.VersionName = f.VersionName; p.VersionName == "" {
		p.VersionName = VersionName(m.Version)
		def("versionName", "versionName", p.VersionName, "versionName %q", p.VersionName)
	}
	physical := l.Hardware != nil && len(l.Hardware.Layers) > 0
	if f.PhysicalKeys != nil {
		physical = *f.PhysicalKeys
		p.PhysicalKeys = f.PhysicalKeys
	} else {
		p.PhysicalKeys = &physical
		def("physicalKeys", "physicalKeys", physical, "physical keys typed by the hardware layers: %v", physical)
	}
	opt2 := touchrt.Options{Target: "androidime", AppName: p.AppName, Language: p.Language, Version: m.Version,
		SystemRow: f.SystemRow, ReturnKeyLabels: f.ReturnKeyLabels, ReturnKeyDefaults: ReturnKeyDefaults,
		ReturnKeyOrder: ReturnKeyOrder, PopupColumns: f.PopupColumns}
	if physical {
		opt2.Hardware = &touchrt.HardwareOptions{KeyCode: func(pos string) (string, bool, bool) { return KeyCode(l, pos) }}
	}
	tr, tr2 := touchrt.Compile(l, opt2)
	r.Merge(tr2)
	policy.Resolve(r, l, "androidime", opt.Policy)
	if tr == nil || r.HasErrors() {
		return nil, r
	}
	p.SystemRow, p.ReturnKeyLabels, p.PopupColumns = tr.SystemRow, tr.ReturnKeyLabels, tr.PopupColumns
	data, err := touchrt.Marshal(tr.File)
	if err != nil {
		r.Errorf("androidime.outputUnencodable", loss.Where{}, "the touch runtime file: %v", err)
		return nil, r
	}
	return &Result{Touch: tr, JSON: data, Pins: p}, r
}

// PackageSlug is the package slug of rule packageName: metadata.id in lower case, every run outside a-z and 0-9
// one '_', '_' trimmed, "layout" if empty, "l" in front of a leading digit.
func PackageSlug(id string) string {
	var b strings.Builder
	under := false
	for _, c := range strings.ToLower(id) {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			b.WriteRune(c)
			under = false
		} else if !under {
			b.WriteByte('_')
			under = true
		}
	}
	s := strings.Trim(b.String(), "_")
	if s == "" {
		return "layout"
	}
	if s[0] >= '0' && s[0] <= '9' {
		s = "l" + s
	}
	return s
}

// LanguageOf is rule language: the language subtag of metadata.id.
func LanguageOf(id string) string {
	lang, _, _ := strings.Cut(id, "-")
	return strings.ToLower(lang)
}

var leadingVersion = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// VersionCode is rule versionCode: a×10000 + b×100 + c from the leading a.b.c digits (b and c at most 99); 1 when
// that gives 0 or there are none.
func VersionCode(v string) int {
	g := leadingVersion.FindStringSubmatch(v)
	if g == nil {
		return 1
	}
	n := [3]int{}
	for i := range n {
		if g[i+1] != "" {
			x, err := strconv.Atoi(g[i+1])
			if err != nil {
				x = 0
			}
			n[i] = x
		}
	}
	n[1], n[2] = min(n[1], 99), min(n[2], 99)
	code := n[0]*10000 + n[1]*100 + n[2]
	if code <= 0 || code > 2100000000 || n[0] > 210000 {
		return 1
	}
	return code
}

// VersionName is rule versionName: metadata.version cut to 64 characters, "1.0" when there is none.
func VersionName(v string) string {
	if v == "" {
		return "1.0"
	}
	r := []rune(v)
	if len(r) > 64 {
		r = r[:64]
	}
	return string(r)
}

// KeyCode is rule keyCode: the Android key code of position p, its pin targets.android.keys.<p>, else the table of
// the android target. fromRule is true when the table decided it.
func KeyCode(l *model.Layout, p string) (code string, fromRule, ok bool) {
	if l.Targets != nil && l.Targets.Android != nil {
		if k := l.Targets.Android.Keys[p]; k != nil && k.KeyCode != "" {
			return k.KeyCode, false, true
		}
	}
	code, ok = keycode.Of(p)
	return code, ok, ok
}

// Pin returns a copy of l whose targets.androidime holds every value the rules decided; a derived touch layout
// (rule touchFromHardware) is written into touch and keys (targets/androidime.md §6).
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
	pins := *res.Pins
	if l.Targets != nil && l.Targets.AndroidIME != nil {
		pins.OnLoss = l.Targets.AndroidIME.OnLoss
	}
	t.AndroidIME = &pins
	if len(res.Touch.KeyCodes) > 0 {
		// rule keyCode pins into targets.android.keys (targets/androidime.md §6)
		a := model.AndroidTarget{}
		if t.Android != nil {
			a = *t.Android
		}
		keys := map[string]*model.AndroidKey{}
		for p, k := range a.Keys {
			keys[p] = k
		}
		for p, code := range res.Touch.KeyCodes {
			if k := keys[p]; k == nil || k.KeyCode == "" {
				nk := model.AndroidKey{KeyCode: code}
				if k != nil {
					nk.ScanCode = k.ScanCode
				}
				keys[p] = &nk
			}
		}
		a.Keys = keys
		t.Android = &a
	}
	out.Targets = &t
	if d := res.Touch.Derived; d != nil {
		out.Touch = []*model.TouchLayerSet{d}
		out.Keys = map[string]*model.Key{}
		for k, v := range l.Keys {
			out.Keys[k] = v
		}
		for k, v := range res.Touch.DerivedKeys {
			out.Keys[k] = v
		}
	}
	return &out, r
}
