package model

// KeydTarget is targets.keyd (SPEC §16.20, kbl-spec targets/keyd.md, format 0.13): one keyd configuration file and
// the compose lines its characters need.
type KeydTarget struct {
	IDs      []string            `json:"ids,omitempty"`
	Name     string              `json:"name,omitempty"`
	Keys     map[string]*KeydKey `json:"keys,omitempty"`
	CapsLock string              `json:"capsLock,omitempty"`
	DeadKeys []string            `json:"deadKeys,omitempty"`
	OnLoss   *OnLoss             `json:"onLoss,omitempty"`
}

// KeydKey is targets.keyd.keys.<p>: the keyd key name of the position.
type KeydKey struct {
	Name string `json:"name"`
}

// OldestFormatVersion is the oldest `kbl` value this package reads: 0.12. Format 0.13 is 0.12 with targets.keyd, its
// loss kinds and the provenance format keyd (kbl D340); a 0.12 file stays 0.12 when it is written back, unless it
// gains one of those (NeedsFormat013).
const OldestFormatVersion = "0.12"

// KindsAddedIn013 are the loss kinds and families format 0.13 added (kbl D341): an onLoss that names one needs 0.13.
var KindsAddedIn013 = []string{"keyd.*", "keyd.capsLockFromHost", "keyd.characterNotTypable", "keyd.deadKeyCapsLock",
	"keyd.deadKeyFallback", "keyd.deadKeyNotBuilt", "keyd.entryDropped", "keyd.fileTooLarge", "keyd.includeDropped",
	"keyd.keyNameDuplicate", "keyd.keyNameMissing", "keyd.layerNotBuilt", "keyd.malformed", "keyd.markerNotCompiled",
	"keyd.memberDropped", "keyd.noHardwareLayers", "keyd.numLockKeyNotBuilt", "keyd.outputTooLong",
	"keyd.sectionDropped", "keyd.settingNotCompiled", "keyd.syntaxDetailsIgnored", "keyd.tooManyLayers",
	"keyd.tooManyMacros", "keyd.transformNotCompiled", "keyd.unicodeNeedsCompose", "keydDefault.*",
	"keydDefault.capsLock", "keydDefault.deadKeys", "keydDefault.ids", "keydDefault.keyName", "keydDefault.name"}

// NeedsFormat013 reports whether the layout uses something new in format 0.13 (SPEC §1.1): targets.keyd, the
// provenance format keyd, or an onLoss kind of KindsAddedIn013. Such a layout is written as 0.13.
func (l *Layout) NeedsFormat013() bool {
	if l.Targets != nil && l.Targets.Keyd != nil {
		return true
	}
	if p := l.Metadata.Provenance; p != nil && p.Format == "keyd" {
		return true
	}
	for _, p := range l.onLosses() {
		if p == nil {
			continue
		}
		for _, k := range KindsAddedIn013 {
			if _, ok := p.Kinds[k]; ok {
				return true
			}
		}
	}
	return false
}

// onLosses are every onLoss of the layout: the file's and each output's.
func (l *Layout) onLosses() []*OnLoss {
	out := []*OnLoss{l.OnLoss}
	for _, m := range OutputMembers {
		out = append(out, l.OnLossOf(m))
	}
	return out
}
