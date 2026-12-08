package build

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// TestLayoutTextCheck: a Layout Text other than the name Windows shows (strings.layoutName for the LANGID, by rule
// metadata.name) is one warning that names the shown name; equal names, or a file that sets neither, are not.
func TestLayoutTextCheck(t *testing.T) {
	lay := func(text, langID string, names map[string]string) *model.Layout {
		w := &model.WindowsTarget{}
		if text != "" || langID != "" {
			w.Registration = &model.Registration{LayoutText: text, LangID: langID}
		}
		if names != nil {
			w.Strings = &model.WindowsStrings{LayoutName: names}
		}
		return &model.Layout{Metadata: model.Metadata{ID: "en-US-t-k0-usfo", Name: "US English (Faroe Islands)"},
			Targets: &model.Targets{Windows: w}}
	}
	for _, c := range []struct {
		name  string
		l     *model.Layout
		shown string // "" = no warning
		from  string
	}{
		{"neither set", lay("", "", nil), "", ""},
		{"layoutText = metadata.name", lay("US English (Faroe Islands)", "0409", nil), "", ""},
		{"layoutText differs, no strings", lay("Faroese", "0409", nil), "US English (Faroe Islands)", "metadata.name"},
		{"layoutText = layoutName", lay("Faroese", "0409", map[string]string{"0409": "Faroese"}), "", ""},
		{"layoutName for the LANGID", lay("Faroese", "0409", map[string]string{"0406": "Faroese", "0409": "US-FO"}), "", ""},
		{"layoutName differs", lay("Faroese", "0409", map[string]string{"0409": "US-FO", "0406": "US-FO da"}), "US-FO", "strings.layoutName 0409"},
		{"no langId: 0000", lay("Faroese", "", map[string]string{"0000": "US-FO"}), "US-FO", "strings.layoutName 0000"},
		{"no entry for the LANGID: the first", lay("Faroese", "0409", map[string]string{"0406": "US-FO"}), "US-FO", "strings.layoutName 0406"},
		{"layoutText by rule, layoutName pinned", lay("", "0409", map[string]string{"0409": "Faroese"}), "Faroese", "strings.layoutName 0409"},
		{"no targets", &model.Layout{Metadata: model.Metadata{Name: "X"}}, "", ""},
	} {
		r := LayoutTextCheck(c.l)
		if c.shown == "" {
			if len(r.Entries) != 0 {
				t.Errorf("%s: %v", c.name, r.Entries)
			}
			continue
		}
		if len(r.Entries) != 1 {
			t.Errorf("%s: %d entries, want 1", c.name, len(r.Entries))
			continue
		}
		e := r.Entries[0]
		if e.Code != KindLayoutTextNotShown || e.Severity != loss.Warning || e.Class != loss.Diagnostic ||
			e.Where.Path != "/targets/windows/registration/layoutText" || e.Detail["shown"] != c.shown ||
			!strings.Contains(e.Message, `"`+c.shown+`"`) || !strings.Contains(e.Message, c.from) {
			t.Errorf("%s: %+v", c.name, e)
		}
	}
}
