// Package touchrt compiles a layout into the touch runtime file of kbl-spec targets/touch-runtime.md: the one JSON
// file the on-screen keyboard runtimes of YAKBD read (an Android input method, target androidime; an iOS keyboard
// extension, target ios). The compiler resolves everything the layout file decides (default rules, implied keys,
// labels, geometry, the system row, variables, transform expansion, the hardware resolution of SPEC §9.3); a
// runtime only chooses a set, draws, and runs the dead keys and literal transforms. The targets give their own
// rules through Options.
package touchrt

import (
	"bytes"
	"encoding/json"
	"math"
	"strconv"
)

// Version is the touch runtime file version this package writes (targets/touch-runtime.md §1).
const Version = 1

// File is one touch runtime file (targets/touch-runtime.md §2).
type File struct {
	TouchRuntime int                 `json:"touchRuntime"`
	Target       string              `json:"target"`
	Layout       LayoutInfo          `json:"layout"`
	UI           UI                  `json:"ui"`
	Keys         map[string]*Key     `json:"keys"`
	Sets         []*Set              `json:"sets"`
	DeadKeys     map[string]*DeadKey `json:"deadKeys"`
	Transforms   Transforms          `json:"transforms"`
	Hardware     *Hardware           `json:"hardware,omitempty"`
}

// LayoutInfo is the file's layout member.
type LayoutInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"`
	Version  string `json:"version,omitempty"`
}

// UI is the file's ui member.
type UI struct {
	ReturnKeyLabels map[string]string `json:"returnKeyLabels"`
	PopupColumns    int               `json:"popupColumns"`
}

// Key is one resolved key (§3).
type Key struct {
	Label            string   `json:"label,omitempty"`
	Hint             string   `json:"hint,omitempty"`
	Function         string   `json:"function,omitempty"`
	Input            *Input   `json:"input,omitempty"`
	Layer            string   `json:"layer,omitempty"`
	LongPress        []string `json:"longPress,omitempty"`
	LongPressDefault *int     `json:"longPressDefault,omitempty"`
	MultiTap         []string `json:"multiTap,omitempty"`
	Flicks           []Flick  `json:"flicks,omitempty"`
}

// Flick is one one-direction flick of a key.
type Flick struct {
	Direction string `json:"direction"`
	Key       string `json:"key"`
}

// Input is what a press feeds into the dead-key machine: exactly one of Text (Set true), DeadKey and Action.
type Input struct {
	Text    string
	HasText bool
	DeadKey string
	Action  string
}

// TextInput returns the input that emits s ("" is an explicit nothing).
func TextInput(s string) *Input { return &Input{Text: s, HasText: true} }

// MarshalJSON writes {"text"}, {"deadKey"} or {"action"}.
func (in Input) MarshalJSON() ([]byte, error) {
	switch {
	case in.DeadKey != "":
		return json.Marshal(map[string]string{"deadKey": in.DeadKey})
	case in.Action != "":
		return json.Marshal(map[string]string{"action": in.Action})
	}
	return json.Marshal(map[string]string{"text": in.Text})
}

// Set is one touch layer set (§2.1).
type Set struct {
	MinDeviceWidth int      `json:"minDeviceWidth"`
	Orientation    string   `json:"orientation"`
	Layers         []*Layer `json:"layers"`
}

// Layer is one layer of a set.
type Layer struct {
	ID          string `json:"id"`
	ReturnLayer string `json:"returnLayer,omitempty"`
	Rows        []*Row `json:"rows"`
}

// Row is one row: top edge and height as fractions of the keyboard height.
type Row struct {
	Y    Frac         `json:"y"`
	H    Frac         `json:"h"`
	Keys []*Placement `json:"keys"`
}

// Placement is one placed key: left edge and width as fractions of the keyboard width.
type Placement struct {
	ID  string `json:"id"`
	Key string `json:"key"`
	X   Frac   `json:"x"`
	W   Frac   `json:"w"`
}

// Frac is a fraction written with at most 6 decimals (§3.1).
type Frac float64

// MarshalJSON writes f rounded to 6 decimals.
func (f Frac) MarshalJSON() ([]byte, error) {
	v := math.Round(float64(f)*1e6) / 1e6
	if v == 0 {
		v = 0 // no -0
	}
	return []byte(strconv.FormatFloat(v, 'f', -1, 64)), nil
}

// DeadKey is one dead key with every value resolved (§2).
type DeadKey struct {
	Spacing string         `json:"spacing"`
	Entries []DeadKeyEntry `json:"entries"`
	NoMatch string         `json:"noMatch"`
}

// DeadKeyEntry is one composition: base and result each a text or a dead key.
type DeadKeyEntry struct {
	Base   DeadIn `json:"base"`
	Result DeadIn `json:"result"`
}

// DeadIn is {"text"} or {"deadKey"}.
type DeadIn struct {
	Text    string
	DeadKey string
}

// MarshalJSON writes {"text"} or {"deadKey"}.
func (d DeadIn) MarshalJSON() ([]byte, error) {
	if d.DeadKey != "" {
		return json.Marshal(map[string]string{"deadKey": d.DeadKey})
	}
	return json.Marshal(map[string]string{"text": d.Text})
}

// Transforms are the literal transform groups (§5).
type Transforms struct {
	Simple    [][]Rule `json:"simple"`
	Backspace [][]Rule `json:"backspace"`
}

// Rule is one literal rule.
type Rule struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Hardware is the physical-key map (§6).
type Hardware struct {
	States []*HardwareState `json:"states"`
}

// HardwareState is one modifier state of the map.
type HardwareState struct {
	Mods    []string          `json:"mods"`
	Keys    map[string]*Input `json:"keys"`
	NumLock []string          `json:"numLock,omitempty"`
}

// Marshal writes f as indented JSON with a final newline; text is written as UTF-8, not escaped (markers and
// other noncharacters included).
func Marshal(f *File) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", " ")
	if err := e.Encode(f); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
