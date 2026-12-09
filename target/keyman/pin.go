package keyman

import (
	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// Pin writes the value of every rule of targets/keyman.md §1 that the file leaves to a default into the layout:
// targets.keyman: the ids, name, version, copyright, languages, the tested kmc version and the route. The report is
// the build's on that route; the layout is nil when the build has errors. A defaulted form (route ldml) is pinned as
// hardware.formId with the form's CLDR rows in forms (SPEC §6.2: a file names only forms it defines; kbl D270). One
// rule stays: an empty copyright (metadata.copyright empty), which targets.keyman cannot hold.
func Pin(l *model.Layout, opt Options) (*model.Layout, *loss.Report) {
	r, rr := &loss.Report{}, &loss.Report{}
	route := Route(l, "", rr)
	if NoHardware(l, route, rr) {
		policy.Resolve(rr, l, "keyman", opt.Policy)
		if rr.HasErrors() {
			return nil, rr
		}
		route = "kmn"
	}
	var p Pins
	switch route {
	case "kmn":
		res, br := BuildKMN(l, opt)
		r.Merge(br)
		if res == nil {
			return nil, r
		}
		p = res.Pins
	default:
		res, br := Build(l, opt)
		r.Merge(br)
		if res == nil {
			return nil, r
		}
		p = res.Pins
	}
	kv := p.KMCVersion
	if kv == "" {
		kv = DefaultKMCVersion
		rr.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keymanDefault.kmcVersion",
			Where: loss.Where{Path: "/targets/keyman/kmcVersion"}, Detail: map[string]any{"value": kv},
			Message: "kmc version tested: " + kv})
	}
	policy.Resolve(rr, l, "keyman", opt.Policy)
	rr.Merge(r)
	r = rr
	out := *l
	t := model.Targets{}
	if l.Targets != nil {
		t = *l.Targets
	}
	k := &model.KeymanTarget{}
	if l.Targets != nil && l.Targets.Keyman != nil {
		k.OnLoss = l.Targets.Keyman.OnLoss
	}
	k.KeyboardID, k.PackageID, k.Name, k.Version = p.KeyboardID, p.PackageID, p.Name, p.Version
	k.Copyright, k.Languages, k.KMCVersion, k.Route = p.Copyright, p.Languages, kv, route
	t.Keyman = k
	out.Targets = &t
	if route == "ldml" && l.Hardware != nil && l.Hardware.FormID == "" && len(l.Forms) != 1 {
		if _, own := l.Forms[p.Form]; own || cldr.InlineImpliedForm(&out, p.Form) {
			h := *l.Hardware
			h.FormID = p.Form
			out.Hardware = &h
		}
	}
	return &out, r
}
