package cldr

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// What kbl is stricter about than CLDR (kbl-spec coverage/cldr-keyboard3.md §1): an import writes what the format
// holds and reports the rest (kbl-spec D320).

// idAttrs are the attributes that hold ids or lists of ids.
var idAttrs = map[string]bool{"id": true, "keyId": true, "keys": true, "layerId": true, "flickId": true, "formId": true,
	"longPressKeyIds": true, "longPressDefaultKeyId": true, "multiTapKeyIds": true}

// maxIDLen is the longest id the format holds, in characters (kbl-spec SPEC §2.5).
const maxIDLen = 64

// shortID is the id a longer one becomes: its first 55 characters, "-" and 8 hex digits of its SHA-256 ("-" is
// a name character of XML, so the id stays a CLDR NMTOKEN).
func shortID(id string) string {
	h := sha256.Sum256([]byte(id))
	cut := 0
	for i := 0; i < 55; i++ {
		_, n := utf8.DecodeRuneInString(id[cut:])
		cut += n
	}
	return id[:cut] + "-" + hex.EncodeToString(h[:4])
}

// shortenIDs gives every id longer than the format holds its short form, in the element and its descendants, and
// records the change in rd.shortened.
func (rd *reader) shortenIDs(n *node) {
	for i, a := range n.attrs {
		if a.Name.Space != "" || !idAttrs[a.Name.Local] {
			continue
		}
		ids := strings.Fields(a.Value)
		changed := false
		for j, id := range ids {
			if utf8.RuneCountInString(id) > maxIDLen {
				s := shortID(id)
				if rd.shortened == nil {
					rd.shortened = map[string]string{}
				}
				rd.shortened[id] = s
				ids[j], changed = s, true
			}
		}
		if changed {
			n.attrs[i].Value = strings.Join(ids, " ")
		}
	}
	for _, c := range n.children {
		rd.shortenIDs(c)
	}
}

// reportShortened adds one cldr.idShortened entry for the ids shortenIDs changed.
func (rd *reader) reportShortened() {
	if len(rd.shortened) == 0 {
		return
	}
	olds := make([]string, 0, len(rd.shortened))
	for o := range rd.shortened {
		olds = append(olds, o)
	}
	sort.Strings(olds)
	pairs := make([]string, len(olds))
	for i, o := range olds {
		pairs[i] = o + " → " + rd.shortened[o]
	}
	lost(rd.r, "cldr.idShortened", loss.Where{File: rd.name}, map[string]any{"ids": rd.shortened},
		"%d id(s) longer than %d characters shortened: %s", len(olds), maxIDLen, strings.Join(pairs, ", "))
}

// fit leaves out of the read layout each member the format refuses (cldr.valueDropped), the deepest first, until the
// schema accepts it, and returns the layout read back. When the schema still refuses the whole file, or what is left
// refers to a part left out, the refusals are cldr.xml.invalid and the layout is nil.
func (rd *reader) fit() *model.Layout {
	b, err := json.Marshal(rd.l)
	if err != nil {
		rd.r.Errorf("cldr.xml.invalid", loss.Where{File: rd.name}, "the file gives a layout that cannot be encoded: %v", err)
		return nil
	}
	var doc any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&doc); err != nil {
		rd.r.Errorf("cldr.xml.invalid", loss.Where{File: rd.name}, "%v", err)
		return nil
	}
	var dropped []string
	for {
		b, _ = json.Marshal(doc)
		vr := kbljson.Validate(b, rd.name)
		if !vr.HasErrors() {
			break
		}
		e := deepest(vr)
		var ok bool
		if e.Where.Path != "" {
			doc, ok = removeAt(doc, splitPointer(e.Where.Path))
		}
		if !ok || len(dropped) >= 1000 {
			for _, e := range vr.Entries {
				if e.Severity == loss.Error {
					rd.r.Errorf("cldr.xml.invalid", loss.Where{File: rd.name, Path: e.Where.Path}, "the file gives a layout the format refuses: %s", e.Message)
				}
			}
			return nil
		}
		dropped = append(dropped, e.Where.Path)
		lost(rd.r, "cldr.valueDropped", loss.Where{File: rd.name, Path: e.Where.Path}, map[string]any{"reason": e.Message},
			"%s left out: the format refuses it (%s)", e.Where.Path, e.Message)
	}
	l, r := kbljson.Read(b, rd.name)
	if l == nil {
		for _, e := range r.Entries {
			if e.Severity == loss.Error {
				rd.r.Errorf("cldr.xml.invalid", loss.Where{File: rd.name, Path: e.Where.Path},
					"what is left after leaving out %s does not hold together: %s [%s]", strings.Join(dropped, ", "), e.Message, e.Code)
			}
		}
		return nil
	}
	return l
}

// deepest returns the error entry with the longest JSON Pointer.
func deepest(r *loss.Report) loss.Entry {
	var best loss.Entry
	n := -1
	for _, e := range r.Entries {
		if e.Severity == loss.Error && strings.Count(e.Where.Path, "/") > n {
			best, n = e, strings.Count(e.Where.Path, "/")
		}
	}
	return best
}

// splitPointer splits a JSON Pointer into its unescaped tokens.
func splitPointer(p string) []string {
	toks := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, t := range toks {
		toks[i] = strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
	}
	return toks
}

// removeAt returns v without the member or item at path, and whether there was one.
func removeAt(v any, path []string) (any, bool) {
	if len(path) == 0 {
		return v, false
	}
	switch t := v.(type) {
	case map[string]any:
		c, ok := t[path[0]]
		if !ok {
			return v, false
		}
		if len(path) == 1 {
			delete(t, path[0])
			return t, true
		}
		nc, ok := removeAt(c, path[1:])
		t[path[0]] = nc
		return t, ok
	case []any:
		i, err := strconv.Atoi(path[0])
		if err != nil || i < 0 || i >= len(t) {
			return v, false
		}
		if len(path) == 1 {
			return append(t[:i:i], t[i+1:]...), true
		}
		nc, ok := removeAt(t[i], path[1:])
		t[i] = nc
		return t, ok
	}
	return v, false
}
