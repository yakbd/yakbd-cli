package androidime

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"

	"strings"

	"github.com/yakbd/yakbd-cli/runtime/android"
	"github.com/yakbd/yakbd-cli/target/android/build"
)

// File is one file of the keyboard folder, Path relative to it (slashes).
type File struct {
	Path string
	Data []byte
}

// The embedded sources' own names, rewritten for each keyboard.
const (
	srcPackage = "org.yakbd.runtime"
	srcAsset   = "yakbd/layout.json"
	srcService = "YakbdIme"
)

// CheckPackage reports whether p can be the package of the keyboard's sources (no segment a keyword).
func CheckPackage(p string) error { return build.SourcePackage(p) }

// Names are the names a keyboard's files give it inside the developer's app.
type Names struct {
	// Package is the Kotlin package of the service; the engine is Package + ".engine".
	Package string
	// Service is the service class, Package + ".YakbdIme".
	Service string
	// Asset is the touch runtime file under assets/: yakbd/<Package>.json.
	Asset string
	// Method is the input method's declaration resource under res/xml/: yakbd_<Package with '_' for '.'>.
	Method string
}

// NamesOf returns the names of the keyboard with the source package pkg.
func NamesOf(pkg string) Names {
	return Names{Package: pkg, Service: pkg + "." + srcService, Asset: "yakbd/" + pkg + ".json",
		Method: "yakbd_" + strings.ToLower(strings.ReplaceAll(pkg, ".", "_"))}
}

// Keyboard returns the files of the keyboard folder for res (targets/androidime.md): the service's Kotlin sources
// in res's package, the input method's declaration with the layout's language, the touch runtime file as an asset,
// the manifest entry to paste (service.xml) and a README for the developer whose app carries it.
func Keyboard(res *Result) ([]File, error) {
	n := NamesOf(res.Pins.PackageName)
	if err := CheckPackage(n.Package); err != nil {
		return nil, err
	}
	var out []File
	err := fs.WalkDir(android.Main, "main/kotlin", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := android.Main.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, "main/kotlin/"+strings.ReplaceAll(srcPackage, ".", "/")+"/")
		if rel == p {
			return fmt.Errorf("embedded source %s is outside %s", p, srcPackage)
		}
		data = rewritePackage(data, n.Package)
		if path.Base(p) == srcService+".kt" {
			if !bytes.Contains(data, []byte(`"`+srcAsset+`"`)) {
				return fmt.Errorf("embedded %s does not name its asset %s", p, srcAsset)
			}
			data = bytes.ReplaceAll(data, []byte(srcAsset), []byte(n.Asset))
		}
		out = append(out, File{Path: "src/main/kotlin/" + strings.ReplaceAll(n.Package, ".", "/") + "/" + rel, Data: data})
		return nil
	})
	if err != nil {
		return nil, err
	}
	method, err := android.Main.ReadFile("main/res/xml/method.xml")
	if err != nil {
		return nil, err
	}
	lang := res.Pins.Language
	for _, r := range [][2]string{{`android:languageTag="und"`, `android:languageTag="` + xmlAttr(lang) + `"`},
		{`android:imeSubtypeLocale="und"`, `android:imeSubtypeLocale="` + xmlAttr(strings.ReplaceAll(lang, "-", "_")) + `"`}} {
		if !bytes.Contains(method, []byte(r[0])) {
			return nil, fmt.Errorf("embedded method.xml has no %s", r[0])
		}
		method = bytes.Replace(method, []byte(r[0]), []byte(r[1]), 1)
	}
	out = append(out,
		File{Path: "src/main/res/xml/" + n.Method + ".xml", Data: method},
		File{Path: "src/main/assets/" + n.Asset, Data: res.JSON},
		File{Path: "service.xml", Data: []byte(ServiceEntry(n))},
		File{Path: "README.md", Data: []byte(readme(res, n))})
	return out, nil
}

// rewritePackage moves the package and import lines of a source from srcPackage to pkg.
func rewritePackage(src []byte, pkg string) []byte {
	lines := strings.SplitAfter(string(src), "\n")
	for i, l := range lines {
		for _, kw := range []string{"package ", "import "} {
			if rest, ok := strings.CutPrefix(l, kw+srcPackage); ok && (rest == "" || rest[0] == '.' || rest[0] == '\n') {
				lines[i] = kw + pkg + rest
			}
		}
	}
	return []byte(strings.Join(lines, ""))
}

func xmlAttr(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch c {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// ServiceEntry is the <service> element the developer pastes into <application> of the app's manifest.
func ServiceEntry(n Names) string {
	return `<service android:name="` + n.Service + `" android:exported="true"
    android:permission="android.permission.BIND_INPUT_METHOD">
    <intent-filter>
        <action android:name="android.view.InputMethod" />
    </intent-filter>
    <meta-data android:name="android.view.im" android:resource="@xml/` + n.Method + `" />
</service>
`
}

func readme(res *Result, n Names) string {
	var b strings.Builder
	name := res.Touch.File.Layout.Name
	fmt.Fprintf(&b, "# %s: Android on-screen keyboard\n\n", name)
	fmt.Fprintf(&b, "The YAKBD on-screen keyboard for the layout `%s`, as sources to build into your own Android app. "+
		"Written by `yakbd compile -target androidime`; the layout's keys are in the touch runtime file "+
		"`src/main/assets/%s`.\n\n", res.Touch.File.Layout.ID, n.Asset)
	b.WriteString("## Add it to your app\n\n")
	b.WriteString("1. Copy `src/main/` into your app module's `src/main/` (it adds Kotlin sources, one XML resource " +
		"and one asset; nothing of yours is replaced).\n")
	b.WriteString("2. Paste the `<service>` element of `service.xml` into the `<application>` element of your " +
		"`AndroidManifest.xml`:\n\n```xml\n")
	b.WriteString(ServiceEntry(n))
	b.WriteString("```\n\n")
	fmt.Fprintf(&b, "3. Build your app. After installing it, the user enables the keyboard in the system settings "+
		"(Languages & input, On-screen keyboard); its subtype language is `%s`. For a test without the settings: "+
		"`adb shell ime enable <your applicationId>/%s` and `adb shell ime set <your applicationId>/%s` "+
		"(`adb shell ime list -a -s` prints the exact id: Android shortens it when the package starts with "+
		"your applicationId).\n\n",
		res.Pins.Language, n.Service, n.Service)
	b.WriteString("## What it needs\n\n")
	fmt.Fprintf(&b, "- Kotlin (the Kotlin Android Gradle plugin) and nothing else: no libraries, no permissions, no "+
		"network. The sources are in the package `%s` (`yakbd compile -package` chooses another); "+
		"your app's applicationId, name, version and signing are yours.\n", n.Package)
	b.WriteString("- minSdk 35 (Android 15); built and tested with compileSdk and targetSdk 35.\n")
	b.WriteString("- Each keyboard has its own package, resource and asset names, so an app can carry several.\n\n")
	b.WriteString("## Debug report\n\n")
	b.WriteString("With `adb shell setprop log.tag.YakbdKeys DEBUG` the keyboard logs (tag `YakbdKeys`) the screen " +
		"rectangle of every key after each layout or layer change (also written to `files/yakbd-keys.txt` in your " +
		"app's data folder), the subtype, and one line per press. Typed text is never logged. Without the property " +
		"nothing is logged.\n")
	return b.String()
}
