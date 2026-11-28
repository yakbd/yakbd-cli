// Package android is the Android physical-keyboard target behind the command line's target interface (package
// target): compile (a code-free APK holding one key character map), installer (the same APK: it is its own
// installer), pin and validate's build check (kbl-spec targets/android.md). The .kcm itself is target/android/build.
package android

import (
	"flag"
	"fmt"
	"strings"

	"github.com/yakbd/yakbd-cli/apk"
	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/android/build"
)

// Target is the Android physical-keyboard target.
type Target struct{}

// Name is "android".
func (Target) Name() string { return "android" }

// DefaultsKind is "androidDefault".
func (Target) DefaultsKind() string { return "androidDefault" }

// Command returns compile, installer, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile", "installer":
		c := &compileCmd{installer: name == "installer"}
		c.out = fs.String("o", "", "output file (default <packageName>.apk)")
		c.key = apk.KeyFlag(fs)
		c.kcm = fs.Bool("kcm", false, "also write the key character map next to the APK (<layoutName>.kcm)")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	installer bool
	out, key  *string
	kcm       *bool
}

func (c *compileCmd) Check() error { return nil }

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	s, err := apk.SignerFor(*c.key)
	if err != nil {
		return &target.Result{Fail: "-key: " + err.Error()}
	}
	data, err := APK(res, s)
	if err != nil {
		return &target.Result{Fail: err.Error()}
	}
	p := *c.out
	if p == "" {
		p = res.Pins.PackageName + ".apk"
	}
	apk.ReportSigned(j.Report, p, res.Pins.PackageName, s)
	what := "install with adb install, or open it on the device"
	if c.installer {
		what = "the APK is its own installer: " + what
	}
	out := &target.Result{Files: []target.File{{Path: p, Data: data,
		Line: fmt.Sprintf("android\t%s\tpackage %s\tlayout %q (%s)\t%s", p, res.Pins.PackageName, res.Pins.Label, Descriptor(res), what)}}}
	if *c.kcm {
		kp := strings.TrimSuffix(p, ".apk") + ".kcm"
		if kp == p {
			kp = p + ".kcm"
		}
		out.Files = append(out.Files, target.File{Path: kp, Data: kcm.Write(res.KCM), Line: "kcm\t" + kp})
	}
	return out
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every Android default into the layout. The command line's policy is not applied: a pin records
// choices, it does not judge them.
func (pinCmd) Run(j *target.Job) *target.Result {
	pinned, pr := build.Pin(j.Layout, build.Options{})
	j.Report.Merge(pr)
	if pinned == nil {
		return nil
	}
	return &target.Result{Layout: pinned}
}

type validateCmd struct{}

func (validateCmd) Check() error { return nil }

// Run builds the layout for Android without writing anything: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	_, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// Receiver is the class name of the APK's receiver. The class does not exist: the APK has no code, and the system
// only reads the receiver's meta-data.
func Receiver(pkg string) string { return pkg + ".Layouts" }

// Descriptor is the layout's descriptor on the device: package/receiver class/layout name.
func Descriptor(res *build.Result) string {
	return res.Pins.PackageName + "/" + Receiver(res.Pins.PackageName) + "/" + res.Pins.LayoutName
}

// layoutTypes are the values of android:keyboardLayoutType (AOSP core/res attrs.xml).
var layoutTypes = map[string]int32{"qwerty": 1, "qwertz": 2, "azerty": 3, "dvorak": 4, "colemak": 5, "workman": 6,
	"turkish_q": 7, "turkish_f": 8, "extended": 9}

// MinSdk and TargetSdk are the APK's uses-sdk values (targets/android.md §5).
const (
	MinSdk    = 34
	TargetSdk = 35
)

// APK writes the code-free APK of a build, signed by s: a manifest with android:hasCode="false" and one receiver of
// android.hardware.input.action.QUERY_KEYBOARD_LAYOUTS whose meta-data names res/xml/keyboard_layouts.xml, which
// names the key character map res/raw/<layoutName>.kcm (targets/android.md §5).
func APK(res *build.Result, s *apk.Signer) ([]byte, error) {
	p := res.Pins
	pkg := p.PackageName
	table, ids, err := apk.ResourceTable(pkg, []apk.Resource{
		{Type: "xml", Name: "keyboard_layouts", File: "res/xml/keyboard_layouts.xml"},
		{Type: "raw", Name: p.LayoutName, File: "res/raw/" + p.LayoutName + ".kcm"},
	})
	if err != nil {
		return nil, err
	}
	ns := []apk.Namespace{{Prefix: "android", URI: apk.AndroidNS}}
	man := apk.E("manifest", []*apk.Attr{
		{Name: "package", Value: apk.String(pkg)},
		apk.A("versionCode", apk.Int(int32(*p.VersionCode))),
		apk.A("versionName", apk.String(p.VersionName)),
	},
		apk.E("uses-sdk", []*apk.Attr{apk.A("minSdkVersion", apk.Int(MinSdk)), apk.A("targetSdkVersion", apk.Int(TargetSdk))}),
		apk.E("application", []*apk.Attr{apk.A("label", apk.String(p.Label)), apk.A("hasCode", apk.Bool(false))},
			apk.E("receiver", []*apk.Attr{apk.A("name", apk.String(Receiver(pkg))), apk.A("label", apk.String(p.Label)), apk.A("exported", apk.Bool(true))},
				apk.E("intent-filter", nil,
					apk.E("action", []*apk.Attr{apk.A("name", apk.String("android.hardware.input.action.QUERY_KEYBOARD_LAYOUTS"))})),
				apk.E("meta-data", []*apk.Attr{
					apk.A("name", apk.String("android.hardware.input.metadata.KEYBOARD_LAYOUTS")),
					apk.A("resource", apk.Ref(ids["xml/keyboard_layouts"])),
				}))))
	man.Namespaces = ns
	mb, err := apk.EncodeXML(man)
	if err != nil {
		return nil, err
	}
	attrs := []*apk.Attr{
		apk.A("name", apk.String(p.LayoutName)),
		apk.A("label", apk.String(p.Label)),
		apk.A("keyboardLayout", apk.Ref(ids["raw/"+p.LayoutName])),
	}
	if len(p.KeyboardLocale) > 0 {
		attrs = append(attrs, apk.A("keyboardLocale", apk.String(strings.Join(p.KeyboardLocale, "|"))))
	}
	if v, ok := layoutTypes[p.KeyboardLayoutType]; ok {
		attrs = append(attrs, apk.A("keyboardLayoutType", apk.Int(v)))
	}
	kl := apk.E("keyboard-layouts", nil, apk.E("keyboard-layout", attrs))
	kl.Namespaces = ns
	kb, err := apk.EncodeXML(kl)
	if err != nil {
		return nil, err
	}
	a := &apk.Archive{Entries: []*apk.Entry{
		{Name: "AndroidManifest.xml", Data: mb},
		{Name: "resources.arsc", Data: table, Store: true},
		{Name: "res/xml/keyboard_layouts.xml", Data: kb},
		{Name: "res/raw/" + p.LayoutName + ".kcm", Data: kcm.Write(res.KCM)},
	}}
	return a.Sign(s)
}

// Output: compile and installer write the same APK.
func (Target) Output(command string) target.Output {
	switch command {
	case "compile", "installer":
		return target.FileOutput("<packageName>.apk", ".apk")
	}
	return target.Output{}
}
