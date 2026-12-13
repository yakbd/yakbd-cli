package model

import (
	"bytes"
	"encoding/json"
)

// DofTarget is targets.dof (SPEC §16.15): the .dof layout file of libdof.
type DofTarget struct {
	Board     *DofBoard           `json:"board,omitempty"`
	BoardKeys [][]string          `json:"boardKeys,omitempty"`
	Anchor    []int               `json:"anchor,omitempty"`
	Fingering string              `json:"fingering,omitempty"`
	Languages map[string]int64    `json:"languages,omitempty"`
	Keys      map[string]*DofCell `json:"keys,omitempty"`
	Year      *int                `json:"year,omitempty"`
	Link      string              `json:"link,omitempty"`
	OnLoss    *OnLoss             `json:"onLoss,omitempty"`
}

// DofBoard is targets.dof.board: a board name, or a relative board (one string per row).
type DofBoard struct {
	Name string
	Rows []string // non-nil: the relative form
}

// MarshalJSON writes the name or the rows.
func (b DofBoard) MarshalJSON() ([]byte, error) {
	if b.Rows != nil {
		return json.Marshal(b.Rows)
	}
	return marshalString(b.Name)
}

// UnmarshalJSON reads either form.
func (b *DofBoard) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '[' {
		b.Name = ""
		b.Rows = []string{}
		return json.Unmarshal(data, &b.Rows)
	}
	b.Rows = nil
	return json.Unmarshal(data, &b.Name)
}

// DofCell is a pinned layer cell of targets.dof.keys.
type DofCell struct {
	Row    int `json:"row"`
	Column int `json:"column"`
}

// AklTarget is targets.akl (SPEC §16.16, format 0.8): the layout .jsonc file of akl.gg.
type AklTarget struct {
	Board  *AklBoard           `json:"board,omitempty"`
	Keys   map[string]*AklCell `json:"keys,omitempty"`
	OnLoss *OnLoss             `json:"onLoss,omitempty"`
}

// AklBoard is targets.akl.board.
type AklBoard struct {
	AlphaTopRow          *float64  `json:"alphaTopRow,omitempty"`
	IsRowStaggered       *bool     `json:"isRowStaggered,omitempty"`
	MirrorLeftRowStagger *bool     `json:"mirrorLeftRowStagger,omitempty"`
	RowOrColumnStagger   []float64 `json:"rowOrColumnStagger,omitempty"`
	SplitAngle           *float64  `json:"splitAngle,omitempty"`
}

// AklCell is a pinned cell of targets.akl.keys: row number, top, home, bottom, leftThumb or rightThumb.
type AklCell struct {
	Row    string `json:"row"`
	Column int    `json:"column"`
}

// KbdgenTarget is targets.kbdgen (SPEC §16.19): the bundle data of a kbdgen bundle that the core does not hold.
type KbdgenTarget struct {
	Android *KbdgenAndroid `json:"android,omitempty"`
	MacOS   *KbdgenMacOS   `json:"macos,omitempty"`
	OnLoss  *OnLoss        `json:"onLoss,omitempty"`
}

// KbdgenAndroid is targets.kbdgen.android: the packageId of the bundle's targets/android.yaml.
type KbdgenAndroid struct {
	PackageID string `json:"packageId,omitempty"`
}

// KbdgenMacOS is targets.kbdgen.macos: packageId, bundleName and version of the bundle's targets/macos.yaml.
type KbdgenMacOS struct {
	PackageID  string `json:"packageId,omitempty"`
	BundleName string `json:"bundleName,omitempty"`
	Version    string `json:"version,omitempty"`
}
