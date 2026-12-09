// Package android is the Android physical-keyboard target behind the command line's target interface (package
// target): compile (one folder with the layout for a developer to build into their own app: the key character map,
// its keyboard-layouts resource, a receiver class and the manifest entry to paste), pin and validate's build check
// (kbl-spec targets/android.md). The .kcm itself is target/android/build.
package android

import (
	"flag"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/format/kcm"
	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/android/build"
	mbuild "github.com/yakbd/yakbd-cli/target/macos/build"
)

// Target is the Android physical-keyboard target.
type Target struct{}

// Name is "android".
func (Target) Name() string { return "android" }

// DefaultsKind is "androidDefault".
func (Target) DefaultsKind() string { return "androidDefault" }

// Command returns compile, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", "", "output folder (default <slug of metadata.id>-android)")
		c.pkg = fs.String("package", "", "the Java package of the layout's receiver class (default targets.android.packageName, else org.yakbd.keyboard.<id>.kcm)")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

type compileCmd struct {
	out, pkg *string
}

func (c *compileCmd) Check() error {
	if *c.pkg != "" {
		if err := build.SourcePackage(*c.pkg); err != nil {
			return fmt.Errorf("-package: %v", err)
		}
	}
	return nil
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy, Package: *c.pkg})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	dir := *c.out
	if dir == "" {
		dir = mbuild.Slug(j.Layout.Metadata.ID) + "-android"
	}
	out := &target.Result{}
	for _, f := range Files(res) {
		out.Files = append(out.Files, target.File{Path: filepath.Join(dir, filepath.FromSlash(f.Path)), Data: f.Data, MkDir: true})
	}
	out.Lines = append(out.Lines, fmt.Sprintf("android\t%s\tlayout %q, descriptor <your applicationId>/%s/%s", dir,
		res.Pins.Label, Receiver(res.Pins.PackageName), res.Pins.LayoutName))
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

// Receiver is the receiver class of the layout: pkg.Layouts. The system never calls it; it only reads the
// receiver's meta-data.
func Receiver(pkg string) string { return pkg + ".Layouts" }

// File is one file of the layout folder, Path relative to it (slashes).
type File struct {
	Path string
	Data []byte
}

// LayoutsResource is the name of the keyboard-layouts resource under res/xml/: yakbd_layouts_<layoutName>.
func LayoutsResource(res *build.Result) string { return "yakbd_layouts_" + res.Pins.LayoutName }

// Files returns the layout folder of a build (targets/android.md): res/raw/<layoutName>.kcm, the keyboard-layouts
// resource that names it, the receiver class, receiver.xml (the manifest entry to paste) and a README.
func Files(res *build.Result) []File {
	p := res.Pins
	var kl strings.Builder
	kl.WriteString("<?xml version=\"1.0\" encoding=\"utf-8\"?>\n" +
		"<keyboard-layouts xmlns:android=\"http://schemas.android.com/apk/res/android\">\n")
	fmt.Fprintf(&kl, "    <keyboard-layout android:name=\"%s\" android:label=\"%s\"\n        android:keyboardLayout=\"@raw/%s\"",
		p.LayoutName, resString(p.Label), p.LayoutName)
	if len(p.KeyboardLocale) > 0 {
		fmt.Fprintf(&kl, "\n        android:keyboardLocale=\"%s\"", resString(strings.Join(p.KeyboardLocale, "|")))
	}
	if p.KeyboardLayoutType != "" {
		fmt.Fprintf(&kl, "\n        android:keyboardLayoutType=\"%s\"", p.KeyboardLayoutType)
	}
	kl.WriteString(" />\n</keyboard-layouts>\n")
	pkgDir := strings.ReplaceAll(p.PackageName, ".", "/")
	java := "package " + p.PackageName + ";\n\n" +
		"import android.content.BroadcastReceiver;\nimport android.content.Context;\nimport android.content.Intent;\n\n" +
		"/** The receiver whose meta-data lists the YAKBD keyboard layout " + p.LayoutName + ". The system only reads the meta-data. */\n" +
		"public final class Layouts extends BroadcastReceiver {\n" +
		"    @Override\n    public void onReceive(Context context, Intent intent) {\n    }\n}\n"
	return []File{
		{Path: "src/main/java/" + pkgDir + "/Layouts.java", Data: []byte(java)},
		{Path: "src/main/res/raw/" + p.LayoutName + ".kcm", Data: kcm.Write(res.KCM)},
		{Path: "src/main/res/xml/" + LayoutsResource(res) + ".xml", Data: []byte(kl.String())},
		{Path: "receiver.xml", Data: []byte(ReceiverEntry(res))},
		{Path: "README.md", Data: []byte(readme(res))},
	}
}

// ReceiverEntry is the <receiver> element the developer pastes into <application> of the app's manifest.
func ReceiverEntry(res *build.Result) string {
	return `<receiver android:name="` + Receiver(res.Pins.PackageName) + `" android:exported="true"
    android:label="` + resString(res.Pins.Label) + `">
    <intent-filter>
        <action android:name="android.hardware.input.action.QUERY_KEYBOARD_LAYOUTS" />
    </intent-filter>
    <meta-data android:name="android.hardware.input.metadata.KEYBOARD_LAYOUTS"
        android:resource="@xml/` + LayoutsResource(res) + `" />
</receiver>
`
}

// resString is s as an XML attribute of a resource file: XML escapes, then the resource compiler's own (a
// backslash before \, ' and ", and before a leading @ or ?, which would make it a reference).
func resString(s string) string {
	var b strings.Builder
	for i, c := range s {
		switch {
		case c == '\\' || c == '\'':
			b.WriteRune('\\')
			b.WriteRune(c)
		case c == '"':
			b.WriteString(`\&quot;`)
		case c == '&':
			b.WriteString("&amp;")
		case c == '<':
			b.WriteString("&lt;")
		case i == 0 && (c == '@' || c == '?'):
			b.WriteRune('\\')
			b.WriteRune(c)
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

func readme(res *build.Result) string {
	p := res.Pins
	var b strings.Builder
	fmt.Fprintf(&b, "# %s: Android physical-keyboard layout\n\n", p.Label)
	fmt.Fprintf(&b, "The YAKBD layout as an Android key character map (`src/main/res/raw/%s.kcm`), to build "+
		"into your own Android app. Written by `yakbd compile -target android`. With your app installed, the layout "+
		"is offered for physical keyboards in the system settings (Physical keyboard).\n\n", p.LayoutName)
	b.WriteString("## Add it to your app\n\n")
	b.WriteString("1. Copy `src/main/` into your app module's `src/main/` (it adds one Java class, one raw and one " +
		"XML resource; nothing of yours is replaced).\n")
	b.WriteString("2. Paste the `<receiver>` element of `receiver.xml` into the `<application>` element of your " +
		"`AndroidManifest.xml`:\n\n```xml\n")
	b.WriteString(ReceiverEntry(res))
	b.WriteString("```\n\n")
	fmt.Fprintf(&b, "3. Build your app. The layout's descriptor on the device is `<your applicationId>/%s/%s`.\n\n",
		Receiver(p.PackageName), p.LayoutName)
	b.WriteString("## What it needs\n\n")
	fmt.Fprintf(&b, "- Nothing beyond the Android framework: no libraries, no permissions. The receiver class is in "+
		"the package `%s` (`yakbd compile -package` chooses another); your app's applicationId, name, version and "+
		"signing are yours.\n", p.PackageName)
	b.WriteString("- `android:keyboardLocale` and `android:keyboardLayoutType` need Android 14 (API 34); older " +
		"systems ignore them.\n")
	b.WriteString("- Each layout has its own resource and class names, so an app can carry several.\n")
	return b.String()
}

// Output: compile writes the layout folder.
func (Target) Output(command string) target.Output {
	if command == "compile" {
		return target.Output{Kind: "folder", Default: "<slug of metadata.id>-android"}
	}
	return target.Output{}
}
