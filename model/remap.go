package model

// The members of format 0.8 (SPEC §16.12 to §16.14, kbl D323 to D326): the host table and the two targets that send
// keys instead of characters.

// HostLayout is targets.hostLayout (SPEC §16.12): per character, the key press that types it under a named host
// keyboard layout.
type HostLayout struct {
	Name       string                 `json:"name,omitempty"`
	Characters map[string]*HostStroke `json:"characters"`
}

// HostStroke is one key press of the host layout: the host key by its W3C code value (a key of the host, not a
// position of the file) and the host modifiers held with it ("shift", "ctrl", "alt", "altR", "gui").
type HostStroke struct {
	Position  string   `json:"position"`
	Modifiers []string `json:"modifiers,omitempty"`
}

// HostModifiers are the host modifiers of a HostStroke in the schema's order.
var HostModifiers = []string{"shift", "ctrl", "alt", "altR", "gui"}

// QMKTarget is targets.qmk (SPEC §16.13, kbl-spec targets/qmk.md). Layers is a pointer so that a pinned empty list
// (`[]`, rule layers decided) differs from an absent one.
type QMKTarget struct {
	Keyboard   string         `json:"keyboard,omitempty"`
	Layout     string         `json:"layout,omitempty"`
	Keymap     string         `json:"keymap,omitempty"`
	Keys       []*QMKKey      `json:"keys,omitempty"`
	Matrix     *QMKMatrix     `json:"matrix,omitempty"`
	Layers     *[]*RemapLayer `json:"layers,omitempty"`
	LayerCount int            `json:"layerCount,omitempty"`
	VIA        *QMKVIA        `json:"via,omitempty"`
	Vial       *QMKVial       `json:"vial,omitempty"`
	OnLoss     *OnLoss        `json:"onLoss,omitempty"`
}

// QMKKey is one key of the board's layout macro: the file's position it is, its matrix place [row, column] and a
// keycode pinned for the base layer.
type QMKKey struct {
	Position string  `json:"position,omitempty"`
	Matrix   *[2]int `json:"matrix,omitempty"`
	Keycode  string  `json:"keycode,omitempty"`
}

// QMKMatrix is targets.qmk.matrix, the size of the switch matrix.
type QMKMatrix struct {
	Rows int `json:"rows"`
	Cols int `json:"cols"`
}

// QMKVIA is targets.qmk.via.
type QMKVIA struct {
	Name      string `json:"name,omitempty"`
	VendorID  string `json:"vendorId"`
	ProductID string `json:"productId"`
}

// QMKVial is targets.qmk.vial. UID is the decimal string of an unsigned 64-bit number.
type QMKVial struct {
	UID           string  `json:"uid,omitempty"`
	LayoutOptions *uint32 `json:"layoutOptions,omitempty"`
}

// RemapLayer is one layer of targets.qmk.layers or targets.kanata.layers: the modifier state whose bindings it types
// and the positions whose keys turn it on while held.
type RemapLayer struct {
	Modifiers ModifierSet `json:"modifiers"`
	Keys      []string    `json:"keys"`
}

// KanataTarget is targets.kanata (SPEC §16.14, kbl-spec targets/kanata.md).
type KanataTarget struct {
	Keys   map[string]*KanataKey `json:"keys,omitempty"`
	Layers *[]*RemapLayer        `json:"layers,omitempty"`
	OnLoss *OnLoss               `json:"onLoss,omitempty"`
}

// KanataKey is targets.kanata.keys.<p>.
type KanataKey struct {
	Name string `json:"name"`
}

// KindsAddedIn08 are the loss kinds and default rules format 0.8 added (kbl D324, D325, D327): an onLoss that names one
// needs 0.8.
var KindsAddedIn08 = []string{
	"qmk.boardMissing", "qmk.characterNotTypable", "qmk.deadKeyNotCompiled", "qmk.hostLayoutMissing",
	"qmk.keycodeMissing", "qmk.keycodeNotImported", "qmk.layerKeyBound", "qmk.layerNotImported", "qmk.malformed",
	"qmk.matrixMissing", "qmk.noHardwareLayers", "qmk.outputNotOneCharacter", "qmk.positionWithoutBoardKey",
	"qmk.stateFromHost", "qmk.tooManyLayers", "qmk.transformNotCompiled", "qmk.viaIdMissing",
	"qmkDefault.keycode", "qmkDefault.keymap", "qmkDefault.layerCount", "qmkDefault.layers", "qmkDefault.matrix",
	"qmkDefault.positions", "qmkDefault.viaName", "qmkDefault.vialLayoutOptions", "qmkDefault.vialUid",
	"kanata.characterNotTypable", "kanata.deadKeyNotCompiled", "kanata.hostLayoutMissing", "kanata.keyNameDuplicate",
	"kanata.keyNameMissing", "kanata.layerKeyBound", "kanata.noHardwareLayers", "kanata.outputNotOneCharacter",
	"kanata.stateFromHost", "kanata.transformNotCompiled", "kanataDefault.keyName", "kanataDefault.layers",
	"dof.malformed", "dof.memberDropped", "dof.comboDropped", "dof.specialKeyDropped", "dof.layerKeyDropped", "dof.layerDropped",
	"dof.positionNotExpressible", "dof.layerNotExpressible", "dof.outputNotExpressible", "dof.deadKeyDropped",
	"dof.transformNotExpressible", "dofDefault.board", "dofDefault.cells", "dofDefault.finger", "dofDefault.layerNames",
	"akl.malformed", "akl.memberDropped", "akl.tokenDropped", "akl.layersDropped", "akl.comboDropped", "akl.ruleDropped",
	"akl.positionNotExpressible", "akl.layerDropped", "akl.outputNotExpressible", "akl.deadKeyDropped", "akl.duplicateOutput",
	"akl.transformNotExpressible", "aklDefault.board", "aklDefault.cells", "aklDefault.finger",
}

// FamiliesAddedIn08 are the kind families format 0.8 added: naming one ("qmk.*") needs 0.8 too.
var FamiliesAddedIn08 = []string{"qmk.*", "qmkDefault.*", "kanata.*", "kanataDefault.*", "dof.*", "dofDefault.*", "akl.*", "aklDefault.*"}

// FormatsAddedIn08 are the metadata.provenance.format values format 0.8 added (kbl D326).
var FormatsAddedIn08 = []string{"qmk", "dof", "akl"}

// needs08 reports whether the layout has a member, a provenance format or an onLoss kind of format 0.8.
func (l *Layout) needs08() bool {
	if t := l.Targets; t != nil && (t.HostLayout != nil || t.QMK != nil || t.Kanata != nil || t.Dof != nil || t.Akl != nil) {
		return true
	}
	if l.Metadata.Year != nil || l.Metadata.URL != "" {
		return true
	}
	for _, p := range l.Positions {
		if p != nil && p.Finger != "" {
			return true
		}
	}
	if p := l.Metadata.Provenance; p != nil {
		for _, f := range FormatsAddedIn08 {
			if p.Format == f {
				return true
			}
		}
	}
	for _, p := range l.onLosses() {
		for _, list := range [][]string{KindsAddedIn08, FamiliesAddedIn08} {
			for _, k := range list {
				if _, ok := p.Kinds[k]; ok {
					return true
				}
			}
		}
	}
	return false
}
