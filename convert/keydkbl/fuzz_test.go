package keydkbl

import (
	"strings"
	"testing"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

// FuzzImport reads keyd .conf bytes: refused only as keyd.malformed; an accepted file imports without error,
// passes SPEC §19, writes as .kbl.json, reads again, and its export (accepting every loss) imports again.
func FuzzImport(f *testing.F) {
	for _, s := range []string{
		"[ids]\n*\n\n[global]\ndefault_layout = x\n\n[x:layout]\nshift = layer(x_shift)\na = ä\nb = oneshot(x_d1)\n\n[x_shift:S]\na = Ä\n\n[x_d1]\na = â\n",
		"[de:layout]\nshift = layer(de_shift)\naltgr = layer(de_altgr)\ny = z\n\n[de_shift:S]\ny = Z\n\n[de_altgr:G]\nq = @\n\n[de_altgr+de_shift]\nq = Ω\n",
		"[x:layout]\ncapslock = toggle(c)\na = macro(a b space)\n\n[c]\na = A\n[main]\ncapslock = overload(control, esc)\ninclude layouts/de\n",
		"[x]\na = b\n", "", "\xff", "[x:layout]\r\n= = x\r\n[x:layout]\n",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		l, r := FromKeyd(data, "in.conf")
		if l == nil {
			if !r.HasErrors() || !strings.Contains(strings.Join(r.Codes(), " "), "keyd.malformed") {
				t.Fatalf("no layout and not malformed: %s", r.Summary())
			}
			return
		}
		if r.HasErrors() {
			t.Fatalf("a layout with errors: %s", r.Summary())
		}
		if cr := l.Check(); cr.HasErrors() {
			t.Fatalf("§19: %s\n%q", cr.Summary(), data)
		}
		out, wr := kbljson.Write(l)
		if out == nil {
			t.Fatalf("not written: %s\n%q", wr.Summary(), data)
		}
		back, rr := kbljson.Read(out, "back")
		if back == nil {
			t.Fatalf("written file not read: %s", rr.Summary())
		}
		conf, _, er := ToKeyd(back, &model.OnLoss{Kinds: map[string]string{"keyd.*": "accept"}})
		if conf == nil {
			t.Fatalf("import does not export: %s\n%q", er.Summary(), data)
		}
		if l2, r2 := FromKeyd(conf, "again.conf"); l2 == nil {
			t.Fatalf("export does not import: %s\n%s", r2.Summary(), conf)
		}
	})
}
