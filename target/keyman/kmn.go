package keyman

import (
	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// Route returns the source kind of a build (rule route, targets/keyman.md §1, §9): the command line's -route, else
// targets.keyman.route, else "kmn" when the file has touch sets and "ldml" otherwise (reported as
// keymanDefault.route).
func Route(l *model.Layout, flag string, r *loss.Report) string {
	if flag != "" {
		return flag
	}
	if l.Targets != nil && l.Targets.Keyman != nil && l.Targets.Keyman.Route != "" {
		return l.Targets.Keyman.Route
	}
	v := "ldml"
	if len(l.Touch) > 0 {
		v = "kmn"
	}
	r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keymanDefault.route",
		Where: loss.Where{Path: "/targets/keyman/route"}, Detail: map[string]any{"value": v},
		Message: "route " + v + " (kmn when the file has touch layer sets, else ldml)"})
	return v
}

// NoHardware is the check of route ldml on a file without hardware layers: it reports keyman.noHardwareLayers
// (error) in r and returns true; resolved and accepted, the build takes route kmn (D312).
func NoHardware(l *model.Layout, route string, r *loss.Report) bool {
	if route != "ldml" || l.Hardware != nil && len(l.Hardware.Layers) > 0 {
		return false
	}
	r.Lost(loss.Error, "keyman.noHardwareLayers", loss.Where{Path: "/hardware"},
		"the file has no hardware layers, and route ldml (a CLDR keyboard source) types a physical keyboard")
	policy.Way(&r.Entries[len(r.Entries)-1], "keyman", "targets.keyman.route kmn, or hardware layers", "the build takes route kmn")
	return true
}

// KMNResult is a route B build: the keyboard source, its touch layout (nil without touch sets) and the package
// source, by their paths inside the package folder <KeyboardID>/.
type KMNResult struct {
	Pins       Pins
	KMN, Touch []byte
	KPS        []byte
}

func (r *KMNResult) KMNPath() string   { return "source/" + r.Pins.KeyboardID + ".kmn" }
func (r *KMNResult) TouchPath() string { return "source/" + r.Pins.KeyboardID + ".keyman-touch-layout" }
func (r *KMNResult) KPSPath() string   { return "source/" + r.Pins.PackageID + ".kps" }
func (r *KMNResult) KMXPath() string   { return "build/" + r.Pins.KeyboardID + ".kmx" }
func (r *KMNResult) JSPath() string    { return "build/" + r.Pins.KeyboardID + ".js" }
func (r *KMNResult) KMPPath() string   { return "build/" + r.Pins.PackageID + ".kmp" }

// Sources are the files kmc reads.
func (r *KMNResult) Sources() map[string][]byte {
	s := map[string][]byte{r.KMNPath(): r.KMN, r.KPSPath(): r.KPS}
	if r.Touch != nil {
		s[r.TouchPath()] = r.Touch
	}
	return s
}

// Steps: the .kmx (desktop Keyman), the KeymanWeb .js with a touch layout (Keyman for Android, iOS and the web),
// then the package.
func (r *KMNResult) Steps() []Step {
	s := []Step{{r.KMNPath(), []string{r.KMXPath()}}}
	if r.Touch != nil {
		s = append(s, Step{r.KMNPath(), []string{r.JSPath()}})
	}
	return append(s, Step{r.KPSPath(), []string{r.KMPPath()}})
}

// BuildKMN writes the sources of a route B package: the .kmn and touch layout of convert/kmnkbl (their kmn.* and
// keymantouch.* losses are this build's) and a .kps with this one keyboard.
func BuildKMN(l *model.Layout, opt Options) (*KMNResult, *loss.Report) {
	r := &loss.Report{}
	b := &builder{l: l, r: r}
	b.pins()
	res := &KMNResult{Pins: b.p}
	f, touch, kr := kmnkbl.ToKMN(l, kmnkbl.Options{ID: res.Pins.KeyboardID})
	r.Merge(kr)
	policy.Resolve(r, l, "keyman", opt.Policy)
	if r.HasErrors() {
		return nil, r
	}
	res.KMN = kmn.Write(f, "Written by yakbd from "+l.Metadata.Name+" (kbl-spec targets/keyman.md §9).")
	files := []string{"../" + res.KMXPath()}
	if touch != nil {
		res.Touch = keymantouch.Write(touch)
		files = append(files, "../"+res.JSPath())
	}
	kv := res.Pins.KMCVersion
	if kv == "" {
		kv = DefaultKMCVersion
	}
	var authors string
	for i, a := range l.Metadata.Authors {
		if i > 0 {
			authors += ", "
		}
		authors += a.Name
	}
	res.KPS = KPS(Package{Name: res.Pins.Name, Version: res.Pins.Version, Copyright: res.Pins.Copyright,
		Author: authors, Description: l.Metadata.Description, KMCVersion: kv, KeyboardID: res.Pins.KeyboardID,
		Languages: res.Pins.Languages, Files: files})
	return res, r
}
