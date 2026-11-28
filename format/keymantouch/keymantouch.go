// Package keymantouch reads and writes Keyman touch layouts (`.keyman-touch-layout`, JSON): platforms, layers,
// rows and keys with their gestures, as Keyman's schema describes them (kbl-spec coverage/keymantouch.md §1). It
// accepts the legacy spellings the schema allows (numbers written as strings, row ids as strings). What a key
// means is convert/kmnkbl's business.
package keymantouch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/yakbd/yakbd-cli/loss"
)

// Layout is one touch layout file: its platforms by name ("phone", "tablet", "desktop"), in that order.
type Layout struct {
	Phone   *Platform `json:"phone,omitempty"`
	Tablet  *Platform `json:"tablet,omitempty"`
	Desktop *Platform `json:"desktop,omitempty"`
}

// Platform is one platform's keyboard.
type Platform struct {
	Font              string   `json:"font,omitempty"`
	FontSize          string   `json:"fontsize,omitempty"`
	Layers            []*Layer `json:"layer"`
	DisplayUnderlying *bool    `json:"displayUnderlying,omitempty"`
	DefaultHint       string   `json:"defaultHint,omitempty"`
}

// Layer is one layer.
type Layer struct {
	ID   string `json:"id"`
	Rows []*Row `json:"row"`
}

// Row is one row; ID is kept as a number.
type Row struct {
	ID   Number `json:"id"`
	Keys []*Key `json:"key"`
}

// Key is a key or a subkey (subkeys have Default and no gestures of their own).
type Key struct {
	ID        string          `json:"id,omitempty"`
	Text      *string         `json:"text,omitempty"`
	Hint      string          `json:"hint,omitempty"`
	Layer     string          `json:"layer,omitempty"`
	NextLayer string          `json:"nextlayer,omitempty"`
	FontSize  string          `json:"fontsize,omitempty"`
	Font      string          `json:"font,omitempty"`
	DK        string          `json:"dk,omitempty"`
	Sp        *Number         `json:"sp,omitempty"`
	Pad       *Number         `json:"pad,omitempty"`
	Width     *Number         `json:"width,omitempty"`
	Sk        []*Key          `json:"sk,omitempty"`
	Flick     map[string]*Key `json:"flick,omitempty"`
	Multitap  []*Key          `json:"multitap,omitempty"`
	Default   bool            `json:"default,omitempty"`
}

// Number is a JSON number that the file may also write as a string ("100"; "" means absent).
type Number float64

// UnmarshalJSON reads a number or a numeric string.
func (n *Number) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*n = 0
			return nil
		}
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return fmt.Errorf("%q is not a number", s)
		}
		*n = Number(v)
		return nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	*n = Number(v)
	return nil
}

// MarshalJSON writes the number as a JSON number.
func (n Number) MarshalJSON() ([]byte, error) {
	return []byte(strconv.FormatFloat(float64(n), 'f', -1, 64)), nil
}

// FlickDirections are the flick directions, clockwise from north (the order Write uses).
var FlickDirections = []string{"n", "ne", "e", "se", "s", "sw", "w", "nw"}

// Platforms returns the platforms present, in the order phone, tablet, desktop, with their names.
func (l *Layout) Platforms() ([]string, []*Platform) {
	var names []string
	var ps []*Platform
	for _, x := range []struct {
		n string
		p *Platform
	}{{"phone", l.Phone}, {"tablet", l.Tablet}, {"desktop", l.Desktop}} {
		if x.p != nil {
			names = append(names, x.n)
			ps = append(ps, x.p)
		}
	}
	return names, ps
}

const maxSize = 16 << 20

// Read parses a touch layout. Invalid JSON and members outside Keyman's schema are kind keymantouch.malformed.
func Read(b []byte, name string) (*Layout, *loss.Report) {
	r := &loss.Report{}
	if len(b) > maxSize {
		r.Errorf("keymantouch.malformed", loss.Where{File: name}, "the file is larger than %d bytes", maxSize)
		return nil, r
	}
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	var l Layout
	if err := d.Decode(&l); err != nil {
		r.Errorf("keymantouch.malformed", loss.Where{File: name}, "%v", err)
		return nil, r
	}
	if d.More() {
		r.Errorf("keymantouch.malformed", loss.Where{File: name}, "data after the JSON object")
		return nil, r
	}
	_, ps := l.Platforms()
	for _, p := range ps {
		if p.Layers == nil {
			r.Errorf("keymantouch.malformed", loss.Where{File: name}, "a platform without layers")
			return nil, r
		}
		for _, ly := range p.Layers {
			if ly == nil || strings.TrimSpace(ly.ID) == "" || strings.ContainsAny(ly.ID, " \t\r\n") {
				r.Errorf("keymantouch.malformed", loss.Where{File: name}, "a layer without a valid id")
				return nil, r
			}
			for _, row := range ly.Rows {
				if row == nil {
					r.Errorf("keymantouch.malformed", loss.Where{File: name}, "an empty row in layer %s", ly.ID)
					return nil, r
				}
				for _, k := range row.Keys {
					if err := checkKey(k, false); err != nil {
						r.Errorf("keymantouch.malformed", loss.Where{File: name}, "layer %s: %v", ly.ID, err)
						return nil, r
					}
				}
			}
		}
	}
	return &l, r
}

func checkKey(k *Key, sub bool) error {
	if k == nil {
		return fmt.Errorf("a null key")
	}
	if k.ID != "" && !validID(k.ID) {
		return fmt.Errorf("key id %q is not K_, T_ or U_ followed by letters, digits and _", k.ID)
	}
	if sub && k.ID == "" {
		return fmt.Errorf("a subkey without id")
	}
	if sub && (len(k.Sk) > 0 || len(k.Multitap) > 0 || len(k.Flick) > 0 || k.Hint != "") {
		return fmt.Errorf("subkey %s has members of a key", k.ID)
	}
	if !sub && k.Default {
		return fmt.Errorf("key %s: default is a subkey member", k.ID)
	}
	for _, s := range k.Sk {
		if err := checkKey(s, true); err != nil {
			return err
		}
	}
	for _, s := range k.Multitap {
		if err := checkKey(s, true); err != nil {
			return err
		}
	}
	for d, s := range k.Flick {
		if !validDir(d) {
			return fmt.Errorf("key %s: flick direction %q", k.ID, d)
		}
		if err := checkKey(s, true); err != nil {
			return err
		}
	}
	return nil
}

func validDir(d string) bool {
	for _, x := range FlickDirections {
		if x == d {
			return true
		}
	}
	return false
}

func validID(id string) bool {
	if len(id) < 3 || id[1] != '_' || !strings.ContainsRune("TKUtku", rune(id[0])) {
		return false
	}
	for _, c := range id[2:] {
		if !(unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.Is(unicode.Mn, c) || unicode.Is(unicode.Mc, c) || c == '_') {
			return false
		}
	}
	return true
}

// Write writes a touch layout as indented JSON, members in schema order (flick directions sorted by name).
func Write(l *Layout) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(l) // the types encode without error
	return b.Bytes()
}

// SortedFlicks returns a key's flick directions, clockwise from north.
func SortedFlicks(k *Key) []string {
	var ds []string
	for d := range k.Flick {
		ds = append(ds, d)
	}
	order := map[string]int{}
	for i, d := range FlickDirections {
		order[d] = i
	}
	sort.Slice(ds, func(i, j int) bool { return order[ds[i]] < order[ds[j]] })
	return ds
}
