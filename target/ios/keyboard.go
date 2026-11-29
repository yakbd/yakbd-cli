package ios

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	iosruntime "github.com/yakbd/yakbd-cli/runtime/ios"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// The folder compile writes (docs/ios.md): Keyboard/ holds everything a developer drops into a Keyboard Extension
// target of their own app: the runtime's Swift sources, the touch runtime file and the extension's Info.plist.
const (
	// LayoutPath is the touch runtime file, a resource of the extension (the runtime loads layout.json from its
	// bundle).
	LayoutPath = "Keyboard/layout.json"
	// PlistPath is the extension's Info.plist.
	PlistPath = "Keyboard/Info.plist"
	// ClassName is the extension's principal class, the runtime's UIInputViewController.
	ClassName = "KeyboardViewController"
)

// OutFile is one file of the generated folder, its path relative to the folder.
type OutFile struct {
	Path string
	Data []byte
}

// Files is the folder for one layout: the runtime's Engine/ under Keyboard/Engine/, its Keyboard/ sources, the
// touch runtime file, the extension's Info.plist and a README for the developer.
func Files(res *Result) []OutFile {
	var files []OutFile
	err := fs.WalkDir(iosruntime.Files, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := iosruntime.Files.ReadFile(p)
		if err != nil {
			return err
		}
		out := p
		if strings.HasPrefix(p, "Engine/") {
			out = "Keyboard/" + p
		}
		files = append(files, OutFile{out, data})
		return nil
	})
	if err != nil {
		panic(err) // the embedded files are always readable
	}
	files = append(files,
		OutFile{LayoutPath, res.JSON},
		OutFile{PlistPath, keyboardPlist(res)},
		OutFile{"README.md", readme(res)},
	)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

func xmlText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// keyboardPlist is the extension's Info.plist: the keyboard's name and language, no full access. Identity and
// version come from the developer's target ($(PRODUCT_BUNDLE_IDENTIFIER), $(MARKETING_VERSION),
// $(CURRENT_PROJECT_VERSION)), as in Xcode's own Keyboard Extension template.
func keyboardPlist(res *Result) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`)
	kv := func(ind, k, v string) {
		fmt.Fprintf(&b, "%s<key>%s</key>\n%s<string>%s</string>\n", ind, k, ind, xmlText(v))
	}
	kv("\t", "CFBundleDevelopmentRegion", "$(DEVELOPMENT_LANGUAGE)")
	kv("\t", "CFBundleDisplayName", res.Touch.File.Layout.Name)
	kv("\t", "CFBundleExecutable", "$(EXECUTABLE_NAME)")
	kv("\t", "CFBundleIdentifier", "$(PRODUCT_BUNDLE_IDENTIFIER)")
	kv("\t", "CFBundleInfoDictionaryVersion", "6.0")
	kv("\t", "CFBundleName", "$(PRODUCT_NAME)")
	kv("\t", "CFBundlePackageType", "$(PRODUCT_BUNDLE_PACKAGE_TYPE)")
	kv("\t", "CFBundleShortVersionString", "$(MARKETING_VERSION)")
	kv("\t", "CFBundleVersion", "$(CURRENT_PROJECT_VERSION)")
	b.WriteString("\t<key>NSExtension</key>\n\t<dict>\n\t\t<key>NSExtensionAttributes</key>\n\t\t<dict>\n")
	b.WriteString("\t\t\t<key>IsASCIICapable</key>\n\t\t\t<false/>\n")
	b.WriteString("\t\t\t<key>PrefersRightToLeft</key>\n\t\t\t<false/>\n")
	kv("\t\t\t", "PrimaryLanguage", res.Pins.Language)
	b.WriteString("\t\t\t<key>RequestsOpenAccess</key>\n\t\t\t<false/>\n")
	b.WriteString("\t\t</dict>\n")
	kv("\t\t", "NSExtensionPointIdentifier", "com.apple.keyboard-service")
	kv("\t\t", "NSExtensionPrincipalClass", "$(PRODUCT_MODULE_NAME)."+ClassName)
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return []byte(b.String())
}

func readme(res *Result) []byte {
	return []byte(fmt.Sprintf(`# %s: an iOS keyboard

Made by `+"`yakbd compile -target ios`"+` (https://github.com/yakbd/yakbd-cli, docs/ios.md): the keyboard only, for
you to put into your own iOS app as a keyboard extension. Language %s; it never asks for full access.

## Add it to your app (Xcode 16 or later)

1. File > New > Target > Custom Keyboard Extension; give it any name. Xcode makes a folder for it with its own
   `+"`KeyboardViewController.swift`"+` and `+"`Info.plist`"+`.
2. Delete those two files and copy everything in `+"`Keyboard/`"+` here into that folder: `+"`Info.plist`"+` takes
   the place of Xcode's (the target's Info.plist File setting stays the same), the Swift files and `+"`Engine/`"+`
   are compiled into the extension, and `+"`layout.json`"+` must be one of its resources (Build Phases, Copy Bundle
   Resources; Xcode 16's folders add it by themselves).
3. Build and run your app; then Settings > General > Keyboard > Keyboards > Add New Keyboard > %s.

The bundle id, version and signing are your target's, as for any extension: its bundle id begins with your app's
and a dot. The keyboard's name in the list is CFBundleDisplayName in `+"`Info.plist`"+`.

## Files

- `+"`Keyboard/layout.json`"+`: the layout as a touch runtime file, version %d (written by yakbd, read by the engine; not for editing).
- `+"`Keyboard/Info.plist`"+`: the extension's plist (principal class `+"`$(PRODUCT_MODULE_NAME).%s`"+`).
- `+"`Keyboard/%s.swift`"+`, `+"`Keyboard/Engine/`"+`: the YAKBD iOS keyboard %s, Swift, UIKit and Foundation only.

MIT-0 (https://github.com/yakbd/yakbd-cli). Not affiliated with or endorsed by Apple.
`, res.Touch.File.Layout.Name, res.Pins.Language, res.Touch.File.Layout.Name, touchrt.Version, ClassName,
		ClassName, iosruntime.Version))
}
