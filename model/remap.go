package model

// The host table (SPEC §16.12) and the outputs that send keys instead of characters: qmk, via, vial and kanata (SPEC
// §16.13, §16.14, §16.17, §16.18).

// HostLayout is the top-level hostLayout (SPEC §16.12): per character, the key press that types it under a named host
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

// VIATarget is targets.via (SPEC §16.17): the VIA .layout.json output; the board comes from targets.qmk.
type VIATarget struct {
	Name      string  `json:"name,omitempty"`
	VendorID  string  `json:"vendorId,omitempty"`
	ProductID string  `json:"productId,omitempty"`
	OnLoss    *OnLoss `json:"onLoss,omitempty"`
}

// VialTarget is targets.vial (SPEC §16.18): the Vial .vil output; the board comes from targets.qmk. UID is the
// decimal string of an unsigned 64-bit number.
type VialTarget struct {
	UID           string  `json:"uid,omitempty"`
	LayoutOptions *uint32 `json:"layoutOptions,omitempty"`
	OnLoss        *OnLoss `json:"onLoss,omitempty"`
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
