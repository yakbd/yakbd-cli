package cldr

import (
	"embed"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/model"
)

// positionFor returns the position id of a CLDR scan code (two hex digits, or four with a prefix): the Appendix A
// name, else "sc" + the code in upper case (coverage §2.1, `scanCodes`).
func positionFor(code string) (id, scan string, err error) {
	c := strings.ToUpper(code)
	if _, e := strconv.ParseUint(c, 16, 16); e != nil || !(len(c) == 2 || (len(c) == 4 && (c[:2] == "E0" || c[:2] == "E1"))) {
		return "", "", fmt.Errorf("scan code %q", code)
	}
	if n, ok := model.AppendixA[c]; ok {
		return n, c, nil
	}
	return "sc" + c, c, nil
}

// impliedForms are CLDR's implied form ids.
var impliedForms = []string{"us", "iso", "abnt2", "jis", "ks"}

func isImpliedForm(id string) bool {
	for _, f := range impliedForms {
		if f == id {
			return true
		}
	}
	return false
}

//go:embed import/*.xml
var imports embed.FS

// importFile returns the embedded CLDR import file of an import path ("45/keys-Zyyy-punctuation.xml"); the
// version prefix is ignored because the files are those of release 49, which every earlier path names unchanged.
func importFile(p string) ([]byte, error) {
	return imports.ReadFile("import/" + path.Base(p))
}

// impliedFormRows returns the scan-code rows of an implied form from the embedded scanCodes-implied.xml.
func impliedFormRows(id string) ([][]string, bool) {
	data, err := importFile("scanCodes-implied.xml")
	if err != nil {
		return nil, false
	}
	root, err := parseTree(data)
	if err != nil {
		return nil, false
	}
	for _, f := range root.kids("form") {
		if f.get("id") != id {
			continue
		}
		var rows [][]string
		for _, sc := range f.kids("scanCodes") {
			rows = append(rows, strings.Fields(sc.get("codes")))
		}
		return rows, true
	}
	return nil, false
}

// ImpliedFormPositions returns the positions of an implied form (us, iso, abnt2, jis, ks), row by row, as the
// writer places them; false for any other id.
func ImpliedFormPositions(id string) ([][]string, bool) {
	rows, ok := impliedFormRows(id)
	if !ok {
		return nil, false
	}
	var out [][]string
	for _, r := range rows {
		var row []string
		for _, c := range r {
			p, _, _ := positionFor(c)
			row = append(row, p)
		}
		out = append(out, row)
	}
	return out, true
}

// InlineImpliedForm adds an implied form to a layout as SPEC §6.2 asks of a file that names one: the form's rows in
// forms, and each of its positions not yet defined in positions with its scan code. False for any other id.
func InlineImpliedForm(l *model.Layout, id string) bool {
	rows, ok := impliedFormRows(id)
	if !ok {
		return false
	}
	positions := map[string]*model.Position{}
	for p, v := range l.Positions {
		positions[p] = v
	}
	f := &model.Form{}
	for _, r := range rows {
		var row []string
		for _, c := range r {
			p, scan, _ := positionFor(c)
			if _, ok := positions[p]; !ok {
				positions[p] = &model.Position{ScanCode: scan}
			}
			row = append(row, p)
		}
		f.Rows = append(f.Rows, row)
	}
	forms := map[string]*model.Form{id: f}
	for k, v := range l.Forms {
		if k != id {
			forms[k] = v
		}
	}
	l.Positions, l.Forms = positions, forms
	return true
}

// FormFor is the form of a layout with no hardware.formId and not exactly one form: the smallest implied form
// holding the ISO, JIS and ABNT2 keys the hardware layers bind (the CLDR XML export and the Keyman LDML build).
func FormFor(h *model.Hardware) string {
	bound := map[string]bool{}
	if h != nil {
		for _, ly := range h.Layers {
			for p := range ly.Bindings {
				bound[p] = true
			}
		}
	}
	switch {
	case bound["IntlBackslash"] && bound["IntlRo"]:
		return "abnt2"
	case bound["IntlRo"] || bound["IntlYen"]:
		return "jis"
	case bound["IntlBackslash"]:
		return "iso"
	}
	return "us"
}
