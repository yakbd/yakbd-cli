package kmn

import (
	"os"
	"strings"
	"testing"
)

func TestReadFeatures(t *testing.T) {
	b, err := os.ReadFile("testdata/features.kmn")
	if err != nil {
		t.Fatal(err)
	}
	f, r := Read(b, "features.kmn")
	if f == nil {
		t.Fatalf("not read: %s", r.Summary())
	}
	if name, _ := f.SystemText("NAME"); name != "It's a test" {
		t.Errorf("NAME = %q", name)
	}
	if f.Store("other", false) != nil {
		t.Errorf("a $kmfl: line was read")
	}
	if f.Store("only", false) == nil {
		t.Errorf("a $keymanonly: line was skipped")
	}
	v := f.Store("vowels", false)
	var s strings.Builder
	for _, it := range v.Items {
		s.WriteString(it.Text)
	}
	if s.String() != "aeiouéAB\x41" {
		t.Errorf("vowels = %q", s.String())
	}
	rg := f.Store("range", false)
	if len(rg.Items) != 8 || rg.Items[4].Text != "e" || rg.Items[7].Key != "K_C" {
		t.Errorf("range = %v", rg.Items)
	}
	main := f.Group("main")
	if main == nil || !main.UsingKeys || len(main.Rules) != 9 {
		t.Fatalf("group main: %+v", main)
	}
	r1 := main.Rules[1]
	if r1.Key.String() != "[SHIFT RALT K_B]" || len(r1.Output) != 2 || r1.Output[1].Text != "continued" {
		t.Errorf("continued rule: %s", RuleString(r1))
	}
	if main.Rules[2].Key.KeyChar != "a" {
		t.Errorf("character key: %s", RuleString(main.Rules[2]))
	}
	if main.Rules[7].Kind != RuleMatch || main.Rules[8].Kind != RuleNoMatch {
		t.Errorf("match/nomatch not read")
	}
	if g := f.Group("post"); g == nil || !g.ReadOnly || g.UsingKeys {
		t.Errorf("group post: %+v", g)
	}
	if f.Begin("postkeystroke") == nil {
		t.Errorf("begin PostKeystroke not read")
	}
}

func TestWriteStable(t *testing.T) {
	b, _ := os.ReadFile("testdata/features.kmn")
	f, _ := Read(b, "x")
	w1 := Write(f, "header")
	f2, r := Read(w1, "y")
	if f2 == nil {
		t.Fatalf("written file does not read: %s\n%s", r.Summary(), w1)
	}
	if w2 := Write(f2, "header"); string(w1) != string(w2) {
		t.Errorf("not stable:\n%s\n---\n%s", w1, w2)
	}
}

func TestMalformed(t *testing.T) {
	for _, src := range []string{
		"group(main) using keys\n+ 'a > 'b'\n",
		"+ [K_A] > 'x'\n",
		"group(main) using keys\n+ [K_A] 'x'\n",
		"store(x) 'a' > 'b'\n",
		"begin Unicode use(main)\n",
		"store(r) 'z' .. 'a'\n",
	} {
		if f, r := Read([]byte(src), "bad.kmn"); f != nil || !r.HasErrors() {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestUTF16(t *testing.T) {
	src := "store(&NAME) 'ü'\r\n"
	b := []byte{0xFF, 0xFE}
	for _, c := range src {
		b = append(b, byte(c), byte(c>>8))
	}
	f, r := Read(b, "u16.kmn")
	if f == nil {
		t.Fatal(r.Summary())
	}
	if n, _ := f.SystemText("NAME"); n != "ü" {
		t.Errorf("NAME = %q", n)
	}
}
