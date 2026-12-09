package dllkbl

import (
	"fmt"
	"sort"
	"strings"
)

// KeyboardLayout is one key of HKLM\SYSTEM\CurrentControlSet\Control\Keyboard Layouts (inst §3.2): its KLID and the
// values the import takes.
type KeyboardLayout struct {
	KLID               string // the key name, 8 hex digits
	LayoutFile         string // value Layout File
	LayoutText         string // value Layout Text
	LocaleName         string // value Layout Locale Name
	CustomLanguageName string // value Custom Language Name
}

// Registry lists the keyboard layouts registered on the machine. SystemRegistry is the machine's own (Windows
// builds only); tests pass a fake.
type Registry func() ([]KeyboardLayout, error)

// registryMatch is what the registry says about a DLL (kbl D286, coverage/windows.md §11 item 14).
type registryMatch struct {
	err        error            // the list could not be read: nothing taken
	candidates []KeyboardLayout // the KLIDs whose Layout File is the DLL's file name, lowest KLID first
	chosen     *KeyboardLayout  // the KLID the values come from; nil unless every candidate has one LANGID (or auto picked one)
	auto       bool             // chosen by -langid auto among candidates of several LANGIDs
}

// pickPlain is -langid auto (kbl D309) for candidates of several LANGIDs: the lowest KLID whose Layout Text is a
// plain layout name, without the " - " of the "<language> - <layout>" texts by which Windows names a layout under
// another language (kbdus.dll: "US" for 00000409, "Chinese (Traditional) - US Keyboard" for 00000404; measured on
// Windows 11). Nothing when every candidate's text has one.
func (m *registryMatch) pickPlain() {
	if m.chosen != nil || len(m.candidates) == 0 {
		return
	}
	for i, k := range m.candidates {
		if t := strings.TrimSpace(k.LayoutText); t != "" && !strings.Contains(t, " - ") {
			m.chosen, m.auto = &m.candidates[i], true
			return
		}
	}
}

// lookUp finds the KLIDs whose Layout File names the file name (case-insensitive; folder and bytes are not
// compared: a copy of an installed layout is that layout). Values are taken only when every candidate has the same
// LANGID (the KLID's low word); they then come from the KLID with high word 0000, else the lowest.
func lookUp(reg Registry, name string) registryMatch {
	list, err := reg()
	if err != nil {
		return registryMatch{err: err}
	}
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	var m registryMatch
	for _, k := range list {
		if len(k.KLID) == 8 && isHex(k.KLID) && strings.EqualFold(k.LayoutFile, name) {
			k.KLID = strings.ToUpper(k.KLID)
			m.candidates = append(m.candidates, k)
		}
	}
	if len(m.candidates) == 0 {
		return m
	}
	sort.Slice(m.candidates, func(i, j int) bool { return m.candidates[i].KLID < m.candidates[j].KLID })
	for _, k := range m.candidates[1:] {
		if k.KLID[4:] != m.candidates[0].KLID[4:] {
			return m
		}
	}
	// The lowest KLID: the one with high word 0000 when there is one.
	m.chosen = &m.candidates[0]
	return m
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// detail is the report's detail.registry of dll.registrationMissing.
func (m registryMatch) detail() map[string]any {
	d := map[string]any{}
	if m.chosen != nil {
		d["klid"] = m.chosen.KLID
		d["langId"] = m.chosen.KLID[4:]
		d["layoutText"] = m.chosen.LayoutText
		if m.auto {
			d["auto"] = true
		}
	}
	var c []map[string]any
	for _, k := range m.candidates {
		c = append(c, map[string]any{"klid": k.KLID, "langId": k.KLID[4:], "layoutText": k.LayoutText})
	}
	d["candidates"] = c
	return d
}

// candidateList is "00000406 (Danish), 00010406 (Danish 2)".
func (m registryMatch) candidateList() string {
	var s []string
	for _, k := range m.candidates {
		s = append(s, fmt.Sprintf("%s (%s)", k.KLID, k.LayoutText))
	}
	return strings.Join(s, ", ")
}

// otherList is candidateList without the chosen KLID.
func (m registryMatch) otherList() string {
	var s []string
	for _, k := range m.candidates {
		if m.chosen == nil || k.KLID != m.chosen.KLID {
			s = append(s, fmt.Sprintf("%s (%s)", k.KLID, k.LayoutText))
		}
	}
	return strings.Join(s, ", ")
}
