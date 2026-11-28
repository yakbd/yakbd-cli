package androidime

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yakbd/yakbd-cli/apk"
	"github.com/yakbd/yakbd-cli/target/touchrt"
)

// ManifestPath is where a runtime APK declares itself (targets/touch-runtime.md §7).
const ManifestPath = "assets/yakbd/runtime.json"

// RuntimeManifest is a runtime's manifest.
type RuntimeManifest struct {
	TouchRuntime []int  `json:"touchRuntime"`
	Target       string `json:"target"`
	Version      string `json:"version"`
	LayoutPath   string `json:"layoutPath"`
}

// ReadManifest reads and checks the manifest of a runtime APK: target androidime, the version this tool writes,
// and a layout path under assets/.
func ReadManifest(a *apk.Archive) (*RuntimeManifest, error) {
	e := a.Get(ManifestPath)
	if e == nil {
		return nil, fmt.Errorf("not a YAKBD runtime: no %s", ManifestPath)
	}
	var m RuntimeManifest
	d := json.NewDecoder(bytes.NewReader(e.Data))
	d.DisallowUnknownFields()
	if err := d.Decode(&m); err != nil {
		return nil, fmt.Errorf("%s: %v", ManifestPath, err)
	}
	if m.Target != "androidime" {
		return nil, fmt.Errorf("the runtime is for the target %q, not androidime", m.Target)
	}
	if !slices.Contains(m.TouchRuntime, touchrt.Version) {
		return nil, fmt.Errorf("the runtime %s reads touch runtime files %v; this tool writes version %d", m.Version, m.TouchRuntime, touchrt.Version)
	}
	if !strings.HasPrefix(m.LayoutPath, "assets/") || strings.Contains(m.LayoutPath, "..") {
		return nil, fmt.Errorf("%s: layoutPath %q is not under assets/", ManifestPath, m.LayoutPath)
	}
	return &m, nil
}

// Package repackages a runtime APK for one layout (targets/androidime.md §5): the touch runtime file at the
// runtime's layoutPath; package name (and the names derived from it), application label, versionCode and
// versionName in the manifest; the input method's one subtype given the layout's language; signed by s. It
// returns the APK, the runtime's manifest and its old package name.
func Package(runtime []byte, res *Result, s *apk.Signer) ([]byte, *RuntimeManifest, error) {
	a, err := apk.Read(runtime)
	if err != nil {
		return nil, nil, err
	}
	m, err := ReadManifest(a)
	if err != nil {
		return nil, nil, err
	}
	me := a.Get("AndroidManifest.xml")
	if me == nil {
		return nil, nil, errors.New("the runtime has no AndroidManifest.xml")
	}
	root, err := apk.ParseXML(me.Data)
	if err != nil {
		return nil, nil, fmt.Errorf("AndroidManifest.xml: %v", err)
	}
	p := res.Pins
	if _, err := apk.RenamePackage(root, p.PackageName); err != nil {
		return nil, nil, err
	}
	if err := apk.SetLabel(root, p.AppName); err != nil {
		return nil, nil, err
	}
	root.SetAttr(apk.AndroidNS, "versionCode", apk.AndroidAttr("versionCode"), apk.Int(int32(p.VersionCode)))
	root.SetAttr(apk.AndroidNS, "versionName", apk.AndroidAttr("versionName"), apk.String(p.VersionName))
	if me.Data, err = apk.EncodeXML(root); err != nil {
		return nil, nil, err
	}
	if err := setSubtype(a, p.Language); err != nil {
		return nil, nil, err
	}
	a.Put(m.LayoutPath, res.JSON, false)
	out, err := a.Sign(s)
	if err != nil {
		return nil, nil, err
	}
	return out, m, nil
}

// setSubtype gives the one subtype of the input method's declaration (the binary XML file under res/ whose root
// is <input-method>, found by content: a release build may shorten resource paths) the language tag lang.
func setSubtype(a *apk.Archive, lang string) error {
	var found []*apk.Entry
	for _, e := range a.Entries {
		if !strings.HasPrefix(e.Name, "res/") {
			continue
		}
		if len(e.Data) < 8 || e.Data[0] != 0x03 || e.Data[1] != 0x00 {
			continue
		}
		n, err := apk.ParseXML(e.Data)
		if err != nil || n.Name != "input-method" {
			continue
		}
		subs := n.Elements("subtype")
		if len(subs) != 1 {
			return fmt.Errorf("%s: the input method declares %d subtypes; the runtime must declare one", e.Name, len(subs))
		}
		subs[0].SetAttr(apk.AndroidNS, "languageTag", apk.AndroidAttr("languageTag"), apk.String(lang))
		subs[0].SetAttr(apk.AndroidNS, "imeSubtypeLocale", apk.AndroidAttr("imeSubtypeLocale"), apk.String(strings.ReplaceAll(lang, "-", "_")))
		if e.Data, err = apk.EncodeXML(n); err != nil {
			return err
		}
		found = append(found, e)
	}
	if len(found) != 1 {
		return fmt.Errorf("the runtime has %d input-method declarations under res/; it must have one", len(found))
	}
	return nil
}
