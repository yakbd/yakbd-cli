package build

import (
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/internal/wincheck"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// unencLayout: dead key on Backquote (dead character ^) with two results longer than one unit; NOMATCH is replaced.
const unencLayout = `{"kbl":"0.12","metadata":{"id":"en","name":"T"},
 "positions":{"KeyA":{"scanCode":"1E"},"KeyB":{"scanCode":"30"},"KeyE":{"scanCode":"12"},"Backquote":{"scanCode":"29"}},
 "hardware":{"layers":[{"modifiers":[[]],"bindings":{"KeyA":"a","KeyB":"b","KeyE":"e","Backquote":{"deadKey":"hat"}}}]},
 "deadKeys":{"hat":{"spacing":"^","entries":[{"base":"e","result":"ê"},{"base":"a","result":"a1"},{"base":"b","result":"b22"}]NOMATCH}},
 "targets":{"windows":{"registration":{"langId":"0409"}}}}`

// TestDeadKeyResultUnencodable: one entry per dead key at the dead key, listing the dropped results with what
// Windows types instead, and that is what the built tables type (the ToUnicodeEx emulator).
func TestDeadKeyResultUnencodable(t *testing.T) {
	for _, c := range []struct{ noMatch, a, b string }{{"", "^a", "^b"}, {`,"noMatch":"emitText"`, "a", "b"}} {
		l, r := kbljson.Read([]byte(strings.Replace(unencLayout, "NOMATCH", c.noMatch, 1)), "t")
		if l == nil {
			t.Fatal(r.Summary())
		}
		l.OnLoss = nil
		_, r = Lower(l, Options{})
		var n int
		for _, e := range r.Entries {
			if e.Code != "windows.deadKeyResultUnencodable" {
				continue
			}
			n++
			if e.Where.Path != "/deadKeys/hat" || e.Severity.String() != "error" {
				t.Errorf("%s at %s", e.Severity, e.Where.Path)
			}
			es := e.Detail["entries"].([]map[string]any)
			if len(es) != 2 || es[0]["windowsTypes"] != c.a || es[1]["windowsTypes"] != c.b || es[1]["result"] != "b22" {
				t.Errorf("detail %v", es)
			}
			if !strings.Contains(e.Message, `"a" gives "`+c.a+`", not "a1"`) {
				t.Errorf("message %q", e.Message)
			}
		}
		if n != 1 {
			t.Fatalf("%d entries, want 1:\n%s", n, r.Summary())
		}
		// What the DLL types (the dropped entries are left out of the build, so build with them accepted).
		l.OnLoss = nil
		res, r := Lower(l, Options{Policy: &model.OnLoss{Kinds: map[string]string{"windows.deadKeyResultUnencodable": "accept"}}})
		if res == nil {
			t.Fatal(r.Summary())
		}
		for vk, want := range map[byte]string{'A': c.a, 'B': c.b} {
			e := &wincheck.Emulator{T: &res.DLL.Tables}
			var got []uint16
			for _, p := range []wincheck.Press{{VK: 0xC0}, {VK: vk}} {
				if n, u := e.ToUnicode(p, 0); n > 0 {
					got = append(got, u...)
				}
			}
			if string(utf16.Decode(got)) != want {
				t.Errorf("noMatch %q: ^ then %c types %q, the report says %q", c.noMatch, vk, string(utf16.Decode(got)), want)
			}
		}
	}
}

// altGrCaps: Caps Lock swaps the case with and without AltGr (CAPLOK and CAPLOKALTGR); PINS is replaced.
const altGrCaps = `{"kbl":"0.12","metadata":{"id":"en","name":"T"},
 "positions":{"KeyA":{"scanCode":"1E"}},
 "hardware":{"layers":[
  {"modifiers":[[]],"bindings":{"KeyA":"a"}},{"modifiers":[["shift"]],"bindings":{"KeyA":"A"}},
  {"modifiers":[["caps"]],"bindings":{"KeyA":"A"}},{"modifiers":[["caps","shift"]],"bindings":{"KeyA":"a"}},
  {"modifiers":[["altR"],["ctrl","alt"]],"bindings":{"KeyA":"á"}},{"modifiers":[["shift","altR"],["shift","ctrl","alt"]],"bindings":{"KeyA":"Á"}},
  {"modifiers":[["caps","altR"],["caps","ctrl","alt"]],"bindings":{"KeyA":"Á"}},{"modifiers":[["caps","shift","altR"],["caps","shift","ctrl","alt"]],"bindings":{"KeyA":"á"}}]},
 "targets":{"windows":{"registration":{"langId":"0409"}PINS}}}`

// TestStalePinMessages: the messages of a missing pinned Shift+AltGr column and of stale pinned attributes name
// the fix, and the fix builds.
func TestStalePinMessages(t *testing.T) {
	lower := func(pins string) *loss.Entry {
		t.Helper()
		l, r := kbljson.Read([]byte(strings.Replace(altGrCaps, "PINS", pins, 1)), "t")
		if l == nil {
			t.Fatal(r.Summary())
		}
		_, r = Lower(l, Options{})
		for _, k := range []string{"windows.capsNotExpressible", "windows.pinOverridesModel"} {
			if e := entry(r, k); e != nil {
				return e
			}
		}
		return nil
	}
	// A pinned modNumber without state 7 gets a column for it after the pinned ones (D299).
	if e := lower(`,"modifiers":{"modNumber":[0,1,null,null,null,null,2]}`); e != nil {
		t.Errorf("no column 7: %v", e)
	}
	var e *loss.Entry
	if e := lower(`,"modifiers":{"modNumber":[0,1,null,null,null,null,2,3]}`); e != nil {
		t.Errorf("with column 7: %v", e)
	}
	e = lower(`,"keys":{"KeyA":{"attributes":["CAPLOK"]}}`)
	if e == nil || e.Code != "windows.pinOverridesModel" || !strings.Contains(e.Message, "delete the pin targets.windows.keys.KeyA.attributes or set it to [CAPLOK CAPLOKALTGR]") {
		t.Errorf("stale attributes: %v", e)
	}
	if e := lower(`,"keys":{"KeyA":{"attributes":["CAPLOK","CAPLOKALTGR"]}}`); e != nil {
		t.Errorf("attributes as the layers: %v", e)
	}
}

// TestPinsTakeNewLayers: a pinned modNumber without Shift+AltGr and a pinned table too narrow for it build the new
// cells: state 7 gets the next column, the wider row moves to a table after the pinned one (D299).
func TestPinsTakeNewLayers(t *testing.T) {
	const pins = `,"modifiers":{"modNumber":[0,1,null,null,null,null,2]},"tables":[{"width":3,"rows":["KeyA","KeyB"]}]`
	src := strings.Replace(altGrCaps, "PINS", pins, 1)
	src = strings.Replace(src, `"KeyA":{"scanCode":"1E"}`, `"KeyA":{"scanCode":"1E"},"KeyB":{"scanCode":"30"}`, 1)
	src = strings.Replace(src, `"bindings":{"KeyA":"a"}`, `"bindings":{"KeyA":"a","KeyB":"b"}`, 1)
	l, r := kbljson.Read([]byte(src), "t")
	if l == nil {
		t.Fatal(r.Summary())
	}
	res, r := Lower(l, Options{})
	if res == nil {
		t.Fatal(r.Summary())
	}
	for _, e := range r.Entries {
		if e.Code == "windows.pinOverridesModel" || e.Code == "windows.capsNotExpressible" || e.Code == "windows.unreachableState" {
			t.Errorf("%s", e)
		}
	}
	tb := res.DLL.Tables
	if mn := tb.Modifiers.ModNumber; len(mn) != 8 || mn[6] != 2 || mn[7] != 3 {
		t.Errorf("modNumber %v", mn)
	}
	if ct := tb.CharTables; len(ct) != 2 || ct[0].Width != 3 || ct[0].Rows[0].VK != 'B' || ct[1].Width != 4 || ct[1].Rows[0].VK != 'A' {
		t.Errorf("tables %+v", ct)
	}
	e := &wincheck.Emulator{T: &tb}
	for _, c := range []struct {
		mods []byte
		want string
	}{{nil, "a"}, {[]byte{0x10}, "A"}, {[]byte{0x11, 0x12}, "á"}, {[]byte{0x10, 0x11, 0x12}, "Á"}} {
		if _, u := e.ToUnicode(wincheck.Press{VK: 'A', Mods: c.mods}, 0); string(utf16.Decode(u)) != c.want {
			t.Errorf("%v: %q, want %q", c.mods, string(utf16.Decode(u)), c.want)
		}
	}
}
