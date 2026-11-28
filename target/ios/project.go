package ios

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// ManifestName is the runtime source folder's manifest (targets/touch-runtime.md §7).
const ManifestName = "yakbd-runtime.json"

// The runtime source folder's convention (docs/ios.md): App/ holds the host app's Swift sources, Keyboard/ and
// Engine/ the keyboard extension's; the touch runtime file goes to the manifest's layoutPath under Keyboard/.
// Fixed names of the generated project: the layout's names go only into the Info.plists.
const (
	ProjectName    = "Yakbd"
	AppTarget      = "YakbdApp"
	KeyboardTarget = "YakbdKeyboard"
)

// sourceDirs are the runtime's folders the build copies, with the target their Swift files belong to.
var sourceDirs = []struct{ dir, target string }{{"App", AppTarget}, {"Keyboard", KeyboardTarget}, {"Engine", KeyboardTarget}}

// rootFiles are the runtime's files at its root that the build copies when they exist.
var rootFiles = []string{ManifestName, "LICENSE", "NOTICE"}

// RuntimeManifest is a runtime's manifest.
type RuntimeManifest struct {
	TouchRuntime []int  `json:"touchRuntime"`
	Target       string `json:"target"`
	Version      string `json:"version"`
	LayoutPath   string `json:"layoutPath"`
}

// ReadManifest reads and checks the manifest of a runtime source folder: target ios, the version this tool
// writes, and a layout path inside Keyboard/.
func ReadManifest(dir string) (*RuntimeManifest, error) {
	data, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return nil, fmt.Errorf("not a YAKBD runtime: %v", err)
	}
	var m RuntimeManifest
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %v", ManifestName, err)
	}
	if m.Target != "ios" {
		return nil, fmt.Errorf("the runtime is for the target %q, not ios", m.Target)
	}
	if !slices.Contains(m.TouchRuntime, touchrt.Version) {
		return nil, fmt.Errorf("the runtime %s reads touch runtime files %v; this tool writes version %d", m.Version, m.TouchRuntime, touchrt.Version)
	}
	if !strings.HasPrefix(m.LayoutPath, "Keyboard/") || strings.Contains(m.LayoutPath, "..") || strings.Contains(m.LayoutPath, "\\") {
		return nil, fmt.Errorf("%s: layoutPath %q is not inside Keyboard/", ManifestName, m.LayoutPath)
	}
	return &m, nil
}

// ProjectOptions are the builder's choices for the project.
type ProjectOptions struct {
	// Team is the builder's Apple team id, written into the targets' signing settings; "" for none.
	Team string
}

// OutFile is one file of the generated folder, its path relative to the folder.
type OutFile struct {
	Path string
	Data []byte
}

// Project writes the folder for one layout (targets/ios.md §4): the runtime's sources, the touch runtime file at
// the manifest's layoutPath, the two Info.plists, the Xcode project and its shared scheme, and a README.
func Project(runtimeDir string, res *Result, opt ProjectOptions) ([]OutFile, *RuntimeManifest, error) {
	m, err := ReadManifest(runtimeDir)
	if err != nil {
		return nil, nil, err
	}
	var files []OutFile
	for _, name := range rootFiles {
		data, err := os.ReadFile(filepath.Join(runtimeDir, name))
		if err == nil {
			files = append(files, OutFile{name, data})
		} else if !os.IsNotExist(err) {
			return nil, nil, err
		}
	}
	sources := map[string][]string{}
	for _, sd := range sourceDirs {
		if _, err := os.Stat(filepath.Join(runtimeDir, sd.dir)); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(filepath.Join(runtimeDir, sd.dir), func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(e.Name(), ".") {
				if e.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if e.IsDir() || !e.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(runtimeDir, p)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			if rel == m.LayoutPath {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			files = append(files, OutFile{rel, data})
			if strings.HasSuffix(rel, ".swift") {
				sources[sd.target] = append(sources[sd.target], rel)
			}
			return nil
		})
		if err != nil {
			return nil, nil, fmt.Errorf("the runtime's %s/: %v", sd.dir, err)
		}
	}
	if len(sources[AppTarget]) == 0 || len(sources[KeyboardTarget]) == 0 {
		return nil, nil, fmt.Errorf("the runtime has no Swift sources in App/ or in Keyboard/ and Engine/")
	}
	files = append(files,
		OutFile{m.LayoutPath, res.JSON},
		OutFile{"Plists/App-Info.plist", appPlist(res)},
		OutFile{"Plists/Keyboard-Info.plist", keyboardPlist(res)},
		OutFile{ProjectName + ".xcodeproj/project.pbxproj", PBXProj(sources, m.LayoutPath, res, opt)},
		OutFile{ProjectName + ".xcodeproj/xcshareddata/xcschemes/" + AppTarget + ".xcscheme", Scheme()},
		OutFile{"README.txt", readme(res, m, opt)},
	)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, m, nil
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

const plistHead = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
`

func appPlist(res *Result) []byte {
	p := res.Pins
	var b strings.Builder
	b.WriteString(plistHead)
	kv := func(k, v string) { fmt.Fprintf(&b, "\t<key>%s</key>\n\t<string>%s</string>\n", k, xmlText(v)) }
	kv("CFBundleDevelopmentRegion", "en")
	kv("CFBundleDisplayName", p.AppName)
	kv("CFBundleExecutable", "$(EXECUTABLE_NAME)")
	kv("CFBundleIdentifier", "$(PRODUCT_BUNDLE_IDENTIFIER)")
	kv("CFBundleInfoDictionaryVersion", "6.0")
	kv("CFBundleName", "$(PRODUCT_NAME)")
	kv("CFBundlePackageType", "$(PRODUCT_BUNDLE_PACKAGE_TYPE)")
	kv("CFBundleShortVersionString", p.BundleVersion)
	kv("CFBundleVersion", p.BundleVersion)
	b.WriteString("\t<key>LSRequiresIPhoneOS</key>\n\t<true/>\n")
	b.WriteString("\t<key>UILaunchScreen</key>\n\t<dict/>\n")
	b.WriteString("\t<key>UISupportedInterfaceOrientations</key>\n\t<array>\n" +
		"\t\t<string>UIInterfaceOrientationPortrait</string>\n" +
		"\t\t<string>UIInterfaceOrientationLandscapeLeft</string>\n" +
		"\t\t<string>UIInterfaceOrientationLandscapeRight</string>\n\t</array>\n")
	b.WriteString("</dict>\n</plist>\n")
	return []byte(b.String())
}

func keyboardPlist(res *Result) []byte {
	p := res.Pins
	var b strings.Builder
	b.WriteString(plistHead)
	kv := func(ind, k, v string) {
		fmt.Fprintf(&b, "%s<key>%s</key>\n%s<string>%s</string>\n", ind, k, ind, xmlText(v))
	}
	kv("\t", "CFBundleDevelopmentRegion", "en")
	kv("\t", "CFBundleDisplayName", p.AppName)
	kv("\t", "CFBundleExecutable", "$(EXECUTABLE_NAME)")
	kv("\t", "CFBundleIdentifier", "$(PRODUCT_BUNDLE_IDENTIFIER)")
	kv("\t", "CFBundleInfoDictionaryVersion", "6.0")
	kv("\t", "CFBundleName", "$(PRODUCT_NAME)")
	kv("\t", "CFBundlePackageType", "$(PRODUCT_BUNDLE_PACKAGE_TYPE)")
	kv("\t", "CFBundleShortVersionString", p.BundleVersion)
	kv("\t", "CFBundleVersion", p.BundleVersion)
	b.WriteString("\t<key>NSExtension</key>\n\t<dict>\n\t\t<key>NSExtensionAttributes</key>\n\t\t<dict>\n")
	b.WriteString("\t\t\t<key>IsASCIICapable</key>\n\t\t\t<false/>\n")
	b.WriteString("\t\t\t<key>PrefersRightToLeft</key>\n\t\t\t<false/>\n")
	kv("\t\t\t", "PrimaryLanguage", p.Language)
	b.WriteString("\t\t\t<key>RequestsOpenAccess</key>\n\t\t\t<false/>\n")
	b.WriteString("\t\t</dict>\n")
	kv("\t\t", "NSExtensionPointIdentifier", "com.apple.keyboard-service")
	kv("\t\t", "NSExtensionPrincipalClass", "$(PRODUCT_MODULE_NAME).KeyboardViewController")
	b.WriteString("\t</dict>\n</dict>\n</plist>\n")
	return []byte(b.String())
}

func readme(res *Result, m *RuntimeManifest, opt ProjectOptions) []byte {
	p := res.Pins
	team := "none (choose your team in Xcode: target YakbdApp and YakbdKeyboard, Signing & Capabilities)"
	if opt.Team != "" {
		team = opt.Team
	}
	return []byte(fmt.Sprintf(`%s: an iOS app with one keyboard extension, made by yakbd compile -target ios.

App:        %s (bundle id %s)
Keyboard:   %s (bundle id %s, language %s, no full access)
Version:    %s
Runtime:    YAKBD iOS runtime %s
Apple team: %s

Build on a Mac with Xcode: open %s.xcodeproj, choose the scheme %s and a simulator or your device, and run.
Without an Apple account it runs in the simulator; with a free Apple ID on your own devices for 7 days; with a
paid Apple Developer Program membership also through TestFlight and the App Store, signed by your own team.
From the command line, unsigned, for the simulator:
  xcodebuild build -project %s.xcodeproj -scheme %s -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO
Then: Settings > General > Keyboard > Keyboards > Add New Keyboard > %s.
`, p.AppName, p.AppName, p.BundleID, p.AppName, p.ExtensionBundleID, p.Language, p.BundleVersion, m.Version, team,
		ProjectName, AppTarget, ProjectName, AppTarget, p.AppName))
}

// objID is a project object id: 24 hex digits from the object's name, so the project is the same on every build.
func objID(name string) string {
	h := sha256.Sum256([]byte("yakbd-ios/" + name))
	return strings.ToUpper(hex.EncodeToString(h[:12]))
}

var plainPBX = regexp.MustCompile(`^[A-Za-z0-9_./]+$`)

// pbxString writes s as a project-file string: bare when it is only letters, digits and _ . /, else quoted.
func pbxString(s string) string {
	if plainPBX.MatchString(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// pbxObj is one object of the project file: its id, a comment, and its members in order.
type pbxObj struct {
	isa, id, comment string
	fields           []pbxField
}

type pbxField struct {
	key string
	// value is written as it is (already a project-file value).
	value string
}

// pbx builds the project file's object table.
type pbx struct {
	objs []*pbxObj
}

func (x *pbx) add(isa, id, comment string, fields ...pbxField) {
	x.objs = append(x.objs, &pbxObj{isa: isa, id: id, comment: comment, fields: fields})
}

func f(key, value string) pbxField { return pbxField{key, value} }

// ref is an id with its comment, as a project file writes references.
func ref(id, comment string) string { return id + " /* " + comment + " */" }

// list writes a parenthesised list, one item per line, at depth tabs.
func list(depth int, items ...string) string {
	if len(items) == 0 {
		return "(\n" + strings.Repeat("\t", depth) + ")"
	}
	var b strings.Builder
	b.WriteString("(\n")
	for _, it := range items {
		b.WriteString(strings.Repeat("\t", depth+1) + it + ",\n")
	}
	b.WriteString(strings.Repeat("\t", depth) + ")")
	return b.String()
}

// dict writes a braced dictionary, one member per line, at depth tabs; keys sorted.
func dict(depth int, m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("{\n")
	for _, k := range keys {
		b.WriteString(strings.Repeat("\t", depth+1) + pbxString(k) + " = " + m[k] + ";\n")
	}
	b.WriteString(strings.Repeat("\t", depth) + "}")
	return b.String()
}

func fileType(name string) string {
	switch path.Ext(name) {
	case ".swift":
		return "sourcecode.swift"
	case ".json":
		return "text.json"
	case ".plist":
		return "text.plist.xml"
	}
	return "text"
}

// PBXProj writes project.pbxproj: the app target (sources: App/) that embeds the keyboard extension target
// (sources: Keyboard/ and Engine/, resource: the touch runtime file); every name fixed, the layout's bundle ids in
// the build settings, its other values in the Info.plists. The shape follows the project files Xcode 16 and 26
// read (object version 77, groups with paths, one copy-files phase embedding the .appex in PlugIns).
func PBXProj(sources map[string][]string, layoutPath string, res *Result, opt ProjectOptions) []byte {
	x := &pbx{}
	p := res.Pins
	projID := objID("project")
	mainGroup := objID("group:")
	productsGroup := objID("group:Products")
	appID, extID := objID("target:"+AppTarget), objID("target:"+KeyboardTarget)
	appProd, extProd := objID("product:"+AppTarget), objID("product:"+KeyboardTarget)
	appName, extName := AppTarget+".app", KeyboardTarget+".appex"

	// Files and groups: one group per folder, the folders' files sorted.
	all := map[string]bool{"Plists/App-Info.plist": true, "Plists/Keyboard-Info.plist": true, layoutPath: true}
	for _, ss := range sources {
		for _, s := range ss {
			all[s] = true
		}
	}
	children := map[string][]string{} // folder -> child names (files and folders)
	for fp := range all {
		dir := fp
		for {
			parent, name := path.Split(dir)
			parent = strings.TrimSuffix(parent, "/")
			if !slices.Contains(children[parent], name) {
				children[parent] = append(children[parent], name)
			}
			if parent == "" {
				break
			}
			dir = parent
		}
	}
	var group func(folder string)
	group = func(folder string) {
		kids := children[folder]
		sort.Strings(kids)
		var items []string
		for _, k := range kids {
			full := strings.TrimPrefix(folder+"/"+k, "/")
			if all[full] {
				items = append(items, ref(objID("file:"+full), k))
			} else {
				items = append(items, ref(objID("group:"+full), k))
				group(full)
			}
		}
		if folder == "" {
			items = append(items, ref(productsGroup, "Products"))
			x.add("PBXGroup", mainGroup, "", f("children", list(3, items...)), f("sourceTree", `"<group>"`))
			return
		}
		x.add("PBXGroup", objID("group:"+folder), path.Base(folder), f("children", list(3, items...)),
			f("path", pbxString(path.Base(folder))), f("sourceTree", `"<group>"`))
	}
	group("")
	x.add("PBXGroup", productsGroup, "Products", f("children", list(3, ref(appProd, appName), ref(extProd, extName))),
		f("name", "Products"), f("sourceTree", `"<group>"`))
	for fp := range all {
		x.add("PBXFileReference", objID("file:"+fp), path.Base(fp), f("lastKnownFileType", fileType(fp)),
			f("path", pbxString(path.Base(fp))), f("sourceTree", `"<group>"`))
	}
	x.add("PBXFileReference", appProd, appName, f("explicitFileType", "wrapper.application"), f("includeInIndex", "0"),
		f("path", appName), f("sourceTree", "BUILT_PRODUCTS_DIR"))
	x.add("PBXFileReference", extProd, extName, f("explicitFileType", `"wrapper.app-extension"`), f("includeInIndex", "0"),
		f("path", extName), f("sourceTree", "BUILT_PRODUCTS_DIR"))

	// Build files and phases.
	phase := func(target, kind, name string, files []string) string {
		id := objID("phase:" + target + ":" + kind)
		var items []string
		for _, fp := range files {
			bf := objID("build:" + target + ":" + kind + ":" + fp)
			c := path.Base(fp) + " in " + name
			x.add("PBXBuildFile", bf, c, f("fileRef", ref(objID("file:"+fp), path.Base(fp))))
			items = append(items, ref(bf, c))
		}
		x.add(kind, id, name, f("buildActionMask", "2147483647"), f("files", list(3, items...)),
			f("runOnlyForDeploymentPostprocessing", "0"))
		return ref(id, name)
	}
	appSources := append([]string{}, sources[AppTarget]...)
	extSources := append([]string{}, sources[KeyboardTarget]...)
	sort.Strings(appSources)
	sort.Strings(extSources)
	appSrcPhase := phase(AppTarget, "PBXSourcesBuildPhase", "Sources", appSources)
	extSrcPhase := phase(KeyboardTarget, "PBXSourcesBuildPhase", "Sources", extSources)
	extResPhase := phase(KeyboardTarget, "PBXResourcesBuildPhase", "Resources", []string{layoutPath})
	embedName := "Embed Foundation Extensions"
	embedBF := objID("build:embed")
	x.add("PBXBuildFile", embedBF, extName+" in "+embedName, f("fileRef", ref(extProd, extName)),
		f("settings", "{ATTRIBUTES = (RemoveHeadersOnCopy, ); }"))
	embedPhase := objID("phase:embed")
	x.add("PBXCopyFilesBuildPhase", embedPhase, embedName, f("buildActionMask", "2147483647"), f("dstPath", `""`),
		f("dstSubfolderSpec", "13"), f("files", list(3, ref(embedBF, extName+" in "+embedName))),
		f("name", pbxString(embedName)), f("runOnlyForDeploymentPostprocessing", "0"))

	// The app depends on the extension.
	proxy := objID("proxy:" + KeyboardTarget)
	x.add("PBXContainerItemProxy", proxy, "PBXContainerItemProxy", f("containerPortal", ref(projID, "Project object")),
		f("proxyType", "1"), f("remoteGlobalIDString", extID), f("remoteInfo", KeyboardTarget))
	dep := objID("dependency:" + KeyboardTarget)
	x.add("PBXTargetDependency", dep, "PBXTargetDependency", f("target", ref(extID, KeyboardTarget)),
		f("targetProxy", ref(proxy, "PBXContainerItemProxy")))

	// Build configurations.
	configList := func(owner, comment string, settings func(release bool) map[string]string) string {
		var ids []string
		for _, c := range []string{"Debug", "Release"} {
			id := objID("config:" + owner + ":" + c)
			x.add("XCBuildConfiguration", id, c, f("buildSettings", dict(3, settings(c == "Release"))), f("name", c))
			ids = append(ids, ref(id, c))
		}
		lid := objID("configlist:" + owner)
		x.add("XCConfigurationList", lid, comment, f("buildConfigurations", list(3, ids...)),
			f("defaultConfigurationIsVisible", "0"), f("defaultConfigurationName", "Release"))
		return ref(lid, comment)
	}
	projList := configList("project", `Build configuration list for PBXProject "`+ProjectName+`"`, projectSettings)
	signing := func(s map[string]string) map[string]string {
		s["CODE_SIGN_STYLE"] = "Automatic"
		if opt.Team != "" {
			s["DEVELOPMENT_TEAM"] = pbxString(opt.Team)
		}
		return s
	}
	appList := configList(AppTarget, `Build configuration list for PBXNativeTarget "`+AppTarget+`"`, func(bool) map[string]string {
		return signing(map[string]string{
			"INFOPLIST_FILE":            pbxString("Plists/App-Info.plist"),
			"LD_RUNPATH_SEARCH_PATHS":   list(4, `"$(inherited)"`, `"@executable_path/Frameworks"`),
			"PRODUCT_BUNDLE_IDENTIFIER": pbxString(p.BundleID),
			"PRODUCT_NAME":              AppTarget,
			"TARGETED_DEVICE_FAMILY":    `"1,2"`,
		})
	})
	extList := configList(KeyboardTarget, `Build configuration list for PBXNativeTarget "`+KeyboardTarget+`"`, func(bool) map[string]string {
		return signing(map[string]string{
			"APPLICATION_EXTENSION_API_ONLY": "YES",
			"INFOPLIST_FILE":                 pbxString("Plists/Keyboard-Info.plist"),
			"LD_RUNPATH_SEARCH_PATHS":        list(4, `"$(inherited)"`, `"@executable_path/Frameworks"`, `"@executable_path/../../Frameworks"`),
			"PRODUCT_BUNDLE_IDENTIFIER":      pbxString(p.ExtensionBundleID),
			"PRODUCT_NAME":                   KeyboardTarget,
			"SKIP_INSTALL":                   "YES",
			"TARGETED_DEVICE_FAMILY":         `"1,2"`,
		})
	})

	x.add("PBXNativeTarget", appID, AppTarget, f("buildConfigurationList", appList),
		f("buildPhases", list(3, appSrcPhase, ref(embedPhase, embedName))), f("buildRules", list(3)),
		f("dependencies", list(3, ref(dep, "PBXTargetDependency"))), f("name", AppTarget),
		f("productName", AppTarget), f("productReference", ref(appProd, appName)),
		f("productType", `"com.apple.product-type.application"`))
	x.add("PBXNativeTarget", extID, KeyboardTarget, f("buildConfigurationList", extList),
		f("buildPhases", list(3, extSrcPhase, extResPhase)), f("buildRules", list(3)), f("dependencies", list(3)),
		f("name", KeyboardTarget), f("productName", KeyboardTarget), f("productReference", ref(extProd, extName)),
		f("productType", `"com.apple.product-type.app-extension"`))
	x.add("PBXProject", projID, "Project object",
		f("attributes", "{\n\t\t\t\tBuildIndependentTargetsInParallel = YES;\n\t\t\t\tLastUpgradeCheck = 1600;\n\t\t\t}"),
		f("buildConfigurationList", projList), f("developmentRegion", "en"), f("hasScannedForEncodings", "0"),
		f("knownRegions", list(3, "Base", "en")), f("mainGroup", mainGroup), f("minimizedProjectReferenceProxies", "1"),
		f("preferredProjectObjectVersion", "77"), f("productRefGroup", ref(productsGroup, "Products")),
		f("projectDirPath", `""`), f("projectRoot", `""`),
		f("targets", list(3, ref(appID, AppTarget), ref(extID, KeyboardTarget))))
	return x.write(projID)
}

func projectSettings(release bool) map[string]string {
	s := map[string]string{
		"ALWAYS_SEARCH_USER_PATHS":   "NO",
		"CLANG_ENABLE_MODULES":       "YES",
		"CLANG_ENABLE_OBJC_ARC":      "YES",
		"COPY_PHASE_STRIP":           "NO",
		"ENABLE_STRICT_OBJC_MSGSEND": "YES",
		"GCC_C_LANGUAGE_STANDARD":    "gnu11",
		"GENERATE_INFOPLIST_FILE":    "NO",
		"IPHONEOS_DEPLOYMENT_TARGET": "17.0",
		"PRODUCT_NAME":               `"$(TARGET_NAME)"`,
		"SDKROOT":                    "iphoneos",
		"SWIFT_VERSION":              "5.0",
		"TARGETED_DEVICE_FAMILY":     `"1,2"`,
	}
	if release {
		s["DEBUG_INFORMATION_FORMAT"] = `"dwarf-with-dsym"`
		s["ENABLE_NS_ASSERTIONS"] = "NO"
		s["SWIFT_COMPILATION_MODE"] = "wholemodule"
		s["SWIFT_OPTIMIZATION_LEVEL"] = `"-O"`
		s["VALIDATE_PRODUCT"] = "YES"
	} else {
		s["DEBUG_INFORMATION_FORMAT"] = "dwarf"
		s["ENABLE_TESTABILITY"] = "YES"
		s["GCC_OPTIMIZATION_LEVEL"] = "0"
		s["ONLY_ACTIVE_ARCH"] = "YES"
		s["SWIFT_ACTIVE_COMPILATION_CONDITIONS"] = "DEBUG"
		s["SWIFT_OPTIMIZATION_LEVEL"] = `"-Onone"`
	}
	return s
}

// write writes the project file: the objects grouped by isa in sorted order, each section sorted by id.
func (x *pbx) write(root string) []byte {
	byIsa := map[string][]*pbxObj{}
	var isas []string
	for _, o := range x.objs {
		if byIsa[o.isa] == nil {
			isas = append(isas, o.isa)
		}
		byIsa[o.isa] = append(byIsa[o.isa], o)
	}
	sort.Strings(isas)
	var b strings.Builder
	b.WriteString("// !$*UTF8*$!\n{\n\tarchiveVersion = 1;\n\tclasses = {\n\t};\n\tobjectVersion = 77;\n\tobjects = {\n")
	for _, isa := range isas {
		objs := byIsa[isa]
		sort.Slice(objs, func(i, j int) bool { return objs[i].id < objs[j].id })
		fmt.Fprintf(&b, "\n/* Begin %s section */\n", isa)
		for _, o := range objs {
			head := o.id
			if o.comment != "" {
				head += " /* " + o.comment + " */"
			}
			if isa == "PBXBuildFile" || isa == "PBXFileReference" {
				b.WriteString("\t\t" + head + " = {isa = " + isa + "; ")
				for _, fl := range o.fields {
					b.WriteString(fl.key + " = " + fl.value + "; ")
				}
				b.WriteString("};\n")
				continue
			}
			b.WriteString("\t\t" + head + " = {\n\t\t\tisa = " + isa + ";\n")
			for _, fl := range o.fields {
				b.WriteString("\t\t\t" + fl.key + " = " + fl.value + ";\n")
			}
			b.WriteString("\t\t};\n")
		}
		fmt.Fprintf(&b, "/* End %s section */\n", isa)
	}
	b.WriteString("\t};\n\trootObject = " + ref(root, "Project object") + ";\n}\n")
	return []byte(b.String())
}

// Scheme writes the shared scheme of the app: build the app (and with it the extension), run it.
func Scheme() []byte {
	appID := objID("target:" + AppTarget)
	br := fmt.Sprintf(`<BuildableReference
               BuildableIdentifier = "primary"
               BlueprintIdentifier = "%s"
               BuildableName = "%s.app"
               BlueprintName = "%s"
               ReferencedContainer = "container:%s.xcodeproj">
            </BuildableReference>`, appID, AppTarget, AppTarget, ProjectName)
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<Scheme
   LastUpgradeVersion = "1600"
   version = "1.7">
   <BuildAction
      parallelizeBuildables = "YES"
      buildImplicitDependencies = "YES">
      <BuildActionEntries>
         <BuildActionEntry
            buildForTesting = "YES"
            buildForRunning = "YES"
            buildForProfiling = "YES"
            buildForArchiving = "YES"
            buildForAnalyzing = "YES">
            ` + br + `
         </BuildActionEntry>
      </BuildActionEntries>
   </BuildAction>
   <TestAction
      buildConfiguration = "Debug"
      selectedDebuggerIdentifier = "Xcode.DebuggerFoundation.Debugger.LLDB"
      selectedLauncherIdentifier = "Xcode.DebuggerFoundation.Launcher.LLDB"
      shouldUseLaunchSchemeArgsEnv = "YES">
   </TestAction>
   <LaunchAction
      buildConfiguration = "Debug"
      selectedDebuggerIdentifier = "Xcode.DebuggerFoundation.Debugger.LLDB"
      selectedLauncherIdentifier = "Xcode.DebuggerFoundation.Launcher.LLDB"
      launchStyle = "0"
      useCustomWorkingDirectory = "NO"
      ignoresPersistentStateOnLaunch = "NO"
      debugDocumentVersioning = "YES"
      debugServiceExtension = "internal"
      allowLocationSimulation = "YES">
      <BuildableProductRunnable
         runnableDebuggingMode = "0">
         ` + strings.ReplaceAll(br, "\n   ", "\n") + `
      </BuildableProductRunnable>
   </LaunchAction>
   <ProfileAction
      buildConfiguration = "Release"
      shouldUseLaunchSchemeArgsEnv = "YES"
      savedToolIdentifier = ""
      useCustomWorkingDirectory = "NO"
      debugDocumentVersioning = "YES">
   </ProfileAction>
   <AnalyzeAction
      buildConfiguration = "Debug">
   </AnalyzeAction>
   <ArchiveAction
      buildConfiguration = "Release"
      revealArchiveInOrganizer = "YES">
   </ArchiveAction>
</Scheme>
`)
}
