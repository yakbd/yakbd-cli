package ios

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
	"github.com/yakbd/yakbd-cli/target/macos/build"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// Options of a build.
type Options struct {
	// Policy, if set, is applied after the file's onLoss policies.
	Policy *model.OnLoss
}

// Result is a built layout: the touch runtime file and every value of targets.ios.
type Result struct {
	Touch *touchrt.Result
	// JSON is the touch runtime file as the keyboard extension carries it.
	JSON []byte
	// Pins holds every value of targets.ios, pinned by the file or decided by a rule.
	Pins *model.IOSTarget
}

// ReturnKeyOrder are the actions of rule returnKeyLabels (targets/ios.md §1, UIKit's return key types), and
// ReturnKeyDefaults their labels.
var (
	ReturnKeyOrder = []string{"default", "go", "google", "join", "next", "route", "search", "send", "yahoo", "done",
		"emergencyCall", "continue"}
	ReturnKeyDefaults = map[string]string{"default": "⏎", "go": "Go", "google": "Google", "join": "Join",
		"next": "Next", "route": "Route", "search": "Search", "send": "Send", "yahoo": "Yahoo", "done": "Done",
		"emergencyCall": "Emergency", "continue": "Continue"}
)

const tp = "/targets/ios/"

// Build builds l. The result is nil when the report has errors after the policies are applied.
func Build(l *model.Layout, opt Options) (*Result, *loss.Report) {
	r := &loss.Report{}
	f := &model.IOSTarget{}
	if l.Targets != nil && l.Targets.IOS != nil {
		f = l.Targets.IOS
	}
	p := &model.IOSTarget{}
	def := func(rule string, field string, value any, format string, args ...any) {
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "iosDefault." + rule,
			Where: loss.Where{Path: tp + field}, Message: fmt.Sprintf(format, args...), Detail: map[string]any{"value": value}})
	}
	m := l.Metadata
	if p.AppName = f.AppName; p.AppName == "" {
		p.AppName = m.Name
		def("appName", "appName", p.AppName, "app name %q from metadata.name", p.AppName)
	}
	if p.BundleID = f.BundleID; p.BundleID == "" {
		p.BundleID = "org.yakbd.keyboard." + build.Slug(m.ID)
		def("bundleId", "bundleId", p.BundleID, "bundle id %s (an Apple team registers the ids of the apps it signs: set your own to publish)", p.BundleID)
	}
	if p.ExtensionBundleID = f.ExtensionBundleID; p.ExtensionBundleID == "" {
		p.ExtensionBundleID = p.BundleID + ".extension"
		def("extensionBundleId", "extensionBundleId", p.ExtensionBundleID, "keyboard extension bundle id %s", p.ExtensionBundleID)
	} else if !strings.HasPrefix(p.ExtensionBundleID, p.BundleID+".") {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "ios.extensionBundleIdNotPrefixed",
			Where:   loss.Where{Path: tp + "extensionBundleId"},
			Message: fmt.Sprintf("the extension bundle id %s does not begin with the app's bundle id %s and a dot", p.ExtensionBundleID, p.BundleID)})
	}
	if p.Language = f.Language; p.Language == "" {
		p.Language, _, _ = strings.Cut(m.ID, "-")
		p.Language = strings.ToLower(p.Language)
		def("language", "language", p.Language, "primary language %s from metadata.id", p.Language)
	}
	if p.BundleVersion = f.BundleVersion; p.BundleVersion == "" {
		p.BundleVersion = BundleVersion(m.Version)
		def("bundleVersion", "bundleVersion", p.BundleVersion, "bundle version %s", p.BundleVersion)
	}
	if len(l.Touch) > 0 && l.Hardware != nil && len(l.Hardware.Layers) > 0 {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Accepted, Code: "ios.hardwareDropped", Where: loss.Where{Path: "/hardware"},
			Message: "an iOS keyboard extension serves only the screen: the hardware layers are not built"})
	}
	tr, tr2 := touchrt.Compile(l, touchrt.Options{Target: "ios", AppName: p.AppName, Language: p.Language, Version: m.Version,
		SystemRow: f.SystemRow, ReturnKeyLabels: f.ReturnKeyLabels, ReturnKeyDefaults: ReturnKeyDefaults,
		ReturnKeyOrder: ReturnKeyOrder, PopupColumns: f.PopupColumns, NextKeyboardKey: true})
	r.Merge(tr2)
	if tr != nil {
		escapes(tr.File, r)
	}
	policy.Resolve(r, l, "ios", opt.Policy)
	if tr == nil || r.HasErrors() {
		return nil, r
	}
	p.SystemRow, p.ReturnKeyLabels, p.PopupColumns = tr.SystemRow, tr.ReturnKeyLabels, tr.PopupColumns
	data, err := touchrt.Marshal(tr.File)
	if err != nil {
		r.Errorf("ios.outputUnencodable", loss.Where{}, "the touch runtime file: %v", err)
		return nil, r
	}
	return &Result{Touch: tr, JSON: data, Pins: p}, r
}

// escapes reports every key whose input is the escape action: a keyboard extension cannot send Escape, so the
// key does nothing (targets/ios.md §2).
func escapes(f *touchrt.File, r *loss.Report) {
	for _, id := range sortedKeys(f.Keys) {
		if k := f.Keys[id]; k.Input != nil && k.Input.Action == "escape" {
			r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "ios.functionNotSupported",
				Where:   loss.Where{Path: "/keys/" + model.Escape(strings.TrimPrefix(id, "@"))},
				Message: fmt.Sprintf("the key %s sends Escape, which an iOS keyboard extension cannot: it does nothing", id)})
		}
	}
}

var versionRE = regexp.MustCompile(`^[0-9]{1,9}(\.[0-9]{1,9}){0,2}`)

// BundleVersion is rule bundleVersion: the leading a, a.b or a.b.c digits of metadata.version, "1.0" without.
func BundleVersion(v string) string {
	if m := versionRE.FindString(v); m != "" {
		return m
	}
	return "1.0"
}

// Pin returns a copy of l whose targets.ios holds every value the rules decided; a derived touch layout (rule
// touchFromHardware) is written into touch and keys, and rule nextKeyboardKey's keys into the layers
// (targets/ios.md §5).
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
	if l.Targets != nil && l.Targets.IOS != nil {
		pins.OnLoss = l.Targets.IOS.OnLoss
	}
	t.IOS = &pins
	out.Targets = &t
	keys := map[string]*model.Key{}
	for k, v := range l.Keys {
		keys[k] = v
	}
	sets := l.Touch
	if d := res.Touch.Derived; d != nil {
		sets = []*model.TouchLayerSet{d}
		for k, v := range res.Touch.DerivedKeys {
			keys[k] = v
		}
	}
	out.Touch = pinNextKeyboard(sets, keys)
	out.Keys = keys
	return &out, r
}

// NextKeyboardPin is the id of the key that pinning rule nextKeyboardKey writes.
const NextKeyboardPin = "hw.nextKeyboard"

// pinNextKeyboard copies sets, putting the key hw.nextKeyboard at the start of the last row of every layer of a
// set without systemRow that has no next-keyboard key (rule nextKeyboardKey); keys gets that key when used.
func pinNextKeyboard(sets []*model.TouchLayerSet, keys map[string]*model.Key) []*model.TouchLayerSet {
	isNext := func(id string) bool {
		if k := keys[id]; k != nil {
			return k.Function == "nextKeyboard"
		}
		return false
	}
	var out []*model.TouchLayerSet
	for _, s := range sets {
		if s.SystemRow != nil && *s.SystemRow {
			out = append(out, s)
			continue
		}
		s2 := *s
		s2.Layers = nil
		for _, ly := range s.Layers {
			has := false
			for _, row := range ly.Rows {
				for _, id := range row {
					has = has || isNext(id)
				}
			}
			if has || len(ly.Rows) == 0 {
				s2.Layers = append(s2.Layers, ly)
				continue
			}
			ly2 := *ly
			ly2.Rows = append([][]string{}, ly.Rows...)
			last := len(ly2.Rows) - 1
			ly2.Rows[last] = append([]string{NextKeyboardPin}, ly.Rows[last]...)
			s2.Layers = append(s2.Layers, &ly2)
			keys[NextKeyboardPin] = &model.Key{Function: "nextKeyboard"}
		}
		out = append(out, &s2)
	}
	return out
}
