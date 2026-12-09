package build

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// KindDLLNameTaken is the tool diagnostic (kbl D300, SPEC §17.1) of a DLL name that the installer cannot use: the
// name of a layout DLL that ships with Windows, or of the file the layout was imported from. Not a loss kind: onLoss
// and -accept do not reach it.
const KindDLLNameTaken = "installer.dllNameTaken"

//go:embed windows-dll-names.txt
var windowsDLLNames string

var stockDLLNames = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Split(windowsDLLNames, "\n") {
		if s = strings.TrimSpace(s); s != "" && !strings.HasPrefix(s, "#") {
			m[s] = true
		}
	}
	return m
}()

// StockDLLName reports whether name (without ".dll", any case) is the name of a layout DLL that ships with Windows
// (windows-dll-names.txt, measured). A name not in the list may still be taken on some machine.
func StockDLLName(name string) bool {
	return stockDLLNames[strings.TrimSuffix(strings.ToLower(name), ".dll")]
}

// sourceDLLName is metadata.provenance.source's file name in lower case without its extension, for a file imported
// from a Windows layout DLL or a .klc file (KBDDA.DLL, kbdmine.klc), whose file name is usually the DLL's; else "".
// Other sources are named after a language (fr.xml), which says nothing about a DLL.
func sourceDLLName(l *model.Layout) string {
	p := l.Metadata.Provenance
	if p == nil || p.Source == "" || p.Format != "windowsDll" && p.Format != "klc" {
		return ""
	}
	s := p.Source
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.LastIndexByte(s, '.'); i > 0 {
		s = s[:i]
	}
	return strings.ToLower(s)
}

// SuggestDLLName is a DLL name for l that is neither a stock Windows name nor in avoid. In order: "kbd" and the
// layout name of a metadata.id with a -t-k0- part ("en-US-t-k0-usfo" gives "kbdusfo"); for a file imported from a
// DLL or .klc file, that file's name (KBDUS.DLL gives "kbdus", taken, so "kbdus1": the id such a file keeps names
// the layout it came from, not the new one); rule dllName on metadata.id (unless "und"); on metadata.name;
// "kbdnew". When a name is taken, its first 7 characters and a digit.
func SuggestDLLName(l *model.Layout, avoid ...string) string {
	taken := func(s string) bool {
		if StockDLLName(s) {
			return true
		}
		for _, a := range avoid {
			if strings.EqualFold(s, a) {
				return true
			}
		}
		return false
	}
	var bases []string
	if k := k0Name(l.Metadata.ID); k != "" {
		bases = append(bases, DefaultDLLName("kbd"+k))
	}
	if src := sourceDLLName(l); src != "" {
		bases = append(bases, DefaultDLLName(src))
	}
	if id := l.Metadata.ID; id != "" && !strings.EqualFold(id, "und") {
		bases = append(bases, DefaultDLLName(id))
	}
	if l.Metadata.Name != "" {
		bases = append(bases, DefaultDLLName(l.Metadata.Name))
	}
	bases = append(bases, "kbdnew")
	for _, b := range bases {
		if b == "k" { // an id or name with no letter or digit
			continue
		}
		if !taken(b) {
			return b
		}
		stem := b
		if len(stem) > 7 {
			stem = stem[:7]
		}
		for d := '1'; d <= '9'; d++ {
			if s := stem + string(d); !taken(s) {
				return s
			}
		}
	}
	return "kbdnew0"
}

// DLLNameCheck reports a DLL name the installer cannot use (kbl D300): the file's dllName, or rule dllName's when it
// has none. A name of a layout DLL that ships with Windows is an error for an installer build (and validate, which
// judges a file as one) and a warning for a bare DLL build (compile), which may still be wanted, for example to
// compare it with Windows' own file: the installer never overwrites a file it does not own (targets/windows.md §2).
// A dllName in the file equal to the DLL or .klc file the layout was imported from (metadata.provenance.source
// without its extension) is a warning: the installer refuses it on a machine where that layout is installed. Empty
// when the name is free.
func DLLNameCheck(l *model.Layout, installer bool) *loss.Report {
	r := &loss.Report{}
	name, rule := "", false
	if t := l.Targets; t != nil && t.Windows != nil {
		name = t.Windows.DLLName
	}
	if name == "" {
		name, rule = DefaultDLLName(l.Metadata.ID), true
	}
	lower := strings.ToLower(name)
	stock := StockDLLName(lower)
	src := sourceDLLName(l)
	fromSource := !rule && src != "" && src == lower
	if !stock && !fromSource {
		return r
	}
	sugg := SuggestDLLName(l, lower, src)
	which := "targets.windows.dllName " + name
	if rule {
		which = "the DLL name " + name + " (rule dllName, from metadata.id)"
	}
	var why string
	sev := loss.Warning
	switch {
	case stock:
		why = fmt.Sprintf("%s is the name of a layout DLL that ships with Windows (System32\\%s.dll)", which, lower)
		if fromSource {
			why += ", kept from the file this layout was imported from"
		}
		why += ": the installer never overwrites it, so it refuses to install the layout"
		if installer {
			sev = loss.Error
		} else {
			why += " (this DLL can still be built and compared, but not installed under that name)"
		}
	default:
		why = fmt.Sprintf("%s is the name of the file this layout was imported from (metadata.provenance.source %s): on a machine where that layout is installed, its DLL has this name and the installer refuses to replace it", which, l.Metadata.Provenance.Source)
	}
	at := "/targets/windows/dllName"
	if rule {
		at = "/metadata/id" // the name comes from there; the file has no dllName to point at
	}
	e := loss.Entry{Class: loss.Diagnostic, Severity: sev, Code: KindDLLNameTaken,
		Where:   loss.Where{Path: at},
		Message: fmt.Sprintf("%s. Pick a new name for targets.windows.dllName, 1-8 characters (a letter, then letters, digits or _), e.g. %q", why, sugg)}
	e.Detail = map[string]any{"suggestion": sugg}
	if !rule {
		e.Detail["fix"] = []map[string]any{{"op": "replace", "path": "/targets/windows/dllName", "value": sugg}}
	}
	r.Append(e)
	return r
}

// k0Name is the value of the -t-k0- part of a BCP 47 tag (its subtags up to the next singleton, without hyphens):
// "usfo" for "en-US-t-k0-usfo"; else "".
func k0Name(id string) string {
	parts := strings.Split(strings.ToLower(id), "-")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] != "t" || parts[i+1] != "k0" {
			continue
		}
		var s string
		for _, p := range parts[i+2:] {
			if len(p) == 1 {
				break
			}
			s += p
		}
		return s
	}
	return ""
}
