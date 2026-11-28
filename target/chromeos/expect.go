package chromeos

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/chromeos/build"
)

// Expectation is one case of the ChromeOS check (tools/chromeos-check/README.md): the key events and the text the
// field must show (committed text and composition).
type Expectation struct {
	Name string
	// Keys are tokens: CODE taps a key, +CODE holds it down, -CODE lets it go.
	Keys string
	Want string
}

// PassMark is how the check's fake shows a key the runtime passed through to the system: ⟨code⟩.
func PassMark(code string) string { return "⟨" + code + "⟩" }

// Expectations derives what the layout must type from the model, not from the built data: model.Resolve (SPEC
// §9.3) for every built key in every reachable state without right Control, the dead keys' entries and noMatch
// (SPEC §14.2), the simple transforms as CLDR runs them on an unbounded context (SPEC §13.2; the literal rules of
// the build), a shortcut passed through and a Backspace. Outputs with white space or control characters and empty
// ones are left out. At most max lines (0: all).
func Expectations(l *model.Layout, res *build.Result, max int) []Expectation {
	norm := l.Normalizes()
	customs := res.Data.Customs
	var names []string
	for _, c := range customs {
		names = append(names, c.Name)
	}
	keys := func(m int, c string) string {
		var pre, post, around []string
		hold := func(code string) {
			pre = append(pre, "+"+code)
			post = append([]string{"-" + code}, post...)
		}
		if m&build.Shift != 0 {
			hold("ShiftLeft")
		}
		if m&build.CtrlL != 0 {
			hold("ControlLeft")
		}
		if m&build.AltL != 0 {
			hold("AltLeft")
		}
		if m&build.AltR != 0 {
			hold("AltRight")
		}
		for _, cu := range customs {
			if m&cu.Bit != 0 && len(cu.Codes) > 0 {
				if cu.Kind == "lock" {
					around = append(around, cu.Codes[0])
				} else {
					hold(cu.Codes[0])
				}
			}
		}
		if m&build.Caps != 0 {
			around = append(around, "CapsLock")
		}
		k := strings.Join(append(append(pre, c), post...), " ")
		if len(around) > 0 {
			a := strings.Join(around, " ")
			k = a + " " + k + " " + a
		}
		return k
	}
	reachable := func(m int) bool {
		if m&build.CtrlR != 0 {
			return false
		}
		for _, cu := range customs {
			if m&cu.Bit != 0 && len(cu.Codes) == 0 {
				return false
			}
		}
		return true
	}
	text := func(o model.Output) (string, bool) {
		if o.DeadKey != "" || len(o.Units) == 0 {
			return "", false
		}
		if norm && !o.Exact {
			o = o.NFC()
		}
		r := utf16.Decode(o.Units)
		if len(utf16.Encode(r)) != len(o.Units) || strings.ContainsRune(string(r), unicode.ReplacementChar) {
			return "", false // not text (a lone surrogate)
		}
		t := string(r)
		return t, printable(t)
	}
	numLock := map[string]bool{}
	for _, c := range res.Data.NumLock {
		numLock[c] = true
	}
	typer := map[string]string{}
	deadKeys := map[string]string{}
	var singles []Expectation
	for _, p := range res.Positions {
		c := res.Codes[p]
		if numLock[c] {
			continue
		}
		for _, m := range res.Masks {
			if !reachable(m) {
				continue
			}
			s := build.StateOf(m, names)
			if m&(build.CtrlL|build.AltL|build.AltR) != 0 && !build.Named(l, s) {
				continue // a shortcut (targets/chromeos.md §3)
			}
			o := l.Effective(l.Resolve(p, s))
			if o.DeadKey != "" {
				if _, ok := deadKeys[o.DeadKey]; !ok && l.DeadKeys[o.DeadKey] != nil {
					deadKeys[o.DeadKey] = keys(m, c)
				}
				continue
			}
			t, ok := text(o)
			if !ok {
				continue
			}
			ks := keys(m, c)
			if _, ok := typer[t]; !ok && m&build.Caps == 0 {
				typer[t] = ks
			}
			singles = append(singles, Expectation{Name: fmt.Sprintf("%s-m%d", p, m), Keys: ks, Want: t})
		}
	}
	nfc := func(v model.Value) string {
		if norm && v.Kind == model.ValueText {
			v = v.NFC()
		}
		return string(utf16.Decode(v.UTF16()))
	}
	var deads []Expectation
	for _, id := range sortedIDs(deadKeys) {
		dk := l.DeadKeys[id]
		seen := map[string]bool{}
		for i, e := range dk.Entries {
			if e.Base.Kind == model.ValueDeadKey || e.Result.Kind == model.ValueDeadKey {
				continue
			}
			b := nfc(e.Base)
			if seen[b] {
				continue
			}
			seen[b] = true
			bk, ok := typer[b]
			r := nfc(e.Result)
			if !ok || !printable(r) {
				continue
			}
			deads = append(deads, Expectation{Name: fmt.Sprintf("dead-%s-%d", id, i), Keys: deadKeys[id] + " " + bk, Want: r})
		}
		// noMatch with the first typed text that has no entry
		for _, t := range sortedIDs(typer) {
			if seen[t] || utf16Len(t) == 0 {
				continue
			}
			sp := dk.Spacing.Text
			if dk.Spacing.Units != nil {
				sp = string(utf16.Decode(dk.Spacing.Units))
			}
			if norm {
				sp = dk.Spacing.NFC().Text
			}
			want := ""
			switch dk.NoMatch {
			case "emitText":
				want = t
			case "emitSpacing":
				want = sp
			case "emitNothing":
			default:
				want = sp + t
			}
			if printable(want) {
				deads = append(deads, Expectation{Name: "dead-" + id + "-nomatch", Keys: deadKeys[id] + " " + typer[t], Want: want})
			}
			break
		}
	}
	var trans []Expectation
	for gi, g := range res.Data.Simple {
		for ti, t := range g {
			for ri, r := range t {
				var ks []string
				var texts []string
				ok := true
				for _, ch := range r.From {
					k, have := typer[string(ch)]
					if !have {
						ok = false
						break
					}
					ks = append(ks, k)
					texts = append(texts, string(ch))
				}
				want := cldrRun(res.Data.Simple, texts)
				if ok && printable(want) {
					trans = append(trans, Expectation{Name: fmt.Sprintf("transform-%d-%d-%d", gi, ti, ri), Keys: strings.Join(ks, " "), Want: want})
				}
				if ri >= 3 {
					break
				}
			}
		}
	}
	var extra []Expectation
	if c, ok := res.Codes["KeyC"]; ok && (!build.Named(l, build.StateOf(build.CtrlL, names)) || l.Effective(l.Resolve("KeyC", build.StateOf(build.CtrlL, names))).None()) {
		extra = append(extra, Expectation{Name: "shortcut-ctrl", Keys: "+ControlLeft " + c + " -ControlLeft", Want: PassMark(c)})
	}
	texts := sortedIDs(typer)
	if len(texts) >= 2 {
		_, owned := res.Codes["Backspace"]
		bs := false
		for _, c := range res.Data.BackspaceCodes {
			bs = bs || c == "Backspace"
		}
		a, b := texts[0], texts[1]
		if (bs || !owned) && cldrRun(res.Data.Simple, []string{a, b}) == a+b {
			extra = append(extra, Expectation{Name: "backspace", Keys: typer[a] + " " + typer[b] + " Backspace", Want: cldrRun(res.Data.Simple, []string{a})})
		}
	}
	all := append(append(append(deads, trans...), extra...), singles...)
	if max > 0 && len(all) > max {
		all = all[:max]
	}
	return all
}

// cldrRun is SPEC §13.2 on an unbounded context: each text is appended, then the groups run in order, each
// replacing the longest rule end of its first matching transform.
func cldrRun(groups [][][]build.Rule, texts []string) string {
	ctx := ""
	for _, t := range texts {
		ctx += t
		for _, g := range groups {
			for _, tr := range g {
				best := -1
				for i, r := range tr {
					if strings.HasSuffix(ctx, r.From) && (best < 0 || len(r.From) > len(tr[best].From)) {
						best = i
					}
				}
				if best >= 0 {
					ctx = ctx[:len(ctx)-len(tr[best].From)] + tr[best].To
					break
				}
			}
		}
	}
	return ctx
}

func utf16Len(s string) int { return len(utf16.Encode([]rune(s))) }

func printable(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func sortedIDs[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// FormatExpectations writes the expectations as the check's cases.tsv.
func FormatExpectations(es []Expectation) []byte {
	var b strings.Builder
	b.WriteString("# case\tkeys\texpected\n# Generated by yakbd compile -target chromeos -emit-expectations from the .kbl.json (the model).\n")
	for _, e := range es {
		fmt.Fprintf(&b, "%s\t%s\t%s\n", e.Name, e.Keys, e.Want)
	}
	return []byte(b.String())
}
