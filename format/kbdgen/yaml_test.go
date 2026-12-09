package kbdgen

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = `# a comment
locales:
  en:
    name: North Sami Keyboards
    description: >-
      Keyboards for North Sámi.
      For Windows and macOS.
author: 'The Groups, UiT'
'no': "linje\u00ADmålsome"
list: ['´', "x", y]
seq:
  - a
  - 'b'
layers:
  default: |
    á š e   # not a comment
      a s
    \s{shift:1.25} z
  shift: |-
    A
build: 1 # trailing comment
empty:
`

func TestParse(t *testing.T) {
	n, err := Parse([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	get := func(path ...string) string {
		c := n
		for _, p := range path {
			c = c.Get(p)
		}
		s, ok := c.Str()
		if !ok {
			t.Fatalf("%v: not a scalar", path)
		}
		return s
	}
	for _, c := range []struct {
		path []string
		want string
	}{
		{[]string{"locales", "en", "name"}, "North Sami Keyboards"},
		{[]string{"locales", "en", "description"}, "Keyboards for North Sámi. For Windows and macOS."},
		{[]string{"author"}, "The Groups, UiT"},
		{[]string{"no"}, "linje\u00admålsome"},
		{[]string{"layers", "default"}, "á š e   # not a comment\n  a s\n\\s{shift:1.25} z\n"},
		{[]string{"layers", "shift"}, "A"},
		{[]string{"build"}, "1"},
		{[]string{"empty"}, ""},
	} {
		if got := get(c.path...); got != c.want {
			t.Errorf("%v = %q, want %q", c.path, got, c.want)
		}
	}
	var items []string
	for _, it := range n.Get("list").Items {
		items = append(items, it.Text)
	}
	if !reflect.DeepEqual(items, []string{"´", "x", "y"}) {
		t.Errorf("list = %q", items)
	}
	if s := n.Get("seq"); s == nil || len(s.Items) != 2 || s.Items[1].Text != "b" {
		t.Errorf("seq = %+v", s)
	}
	if n.Get("layers").Get("default").Line != 15 {
		t.Errorf("line of layers.default = %d", n.Get("layers").Get("default").Line)
	}
}

func TestRefused(t *testing.T) {
	for _, s := range []string{
		"a: &x 1\n", "a: *x\n", "a: !tag x\n", "a: {b: 1}\n", "a: b\na: c\n", "a:\n\tb: 1\n", "a: 'x\n  y'\n",
		"---\na: 1\n---\nb: 1\n", "? a\n", "a: [b, {c: 1}]\n", " a: 1\n", "a: b: c\n",
	} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	n := M("locales", M("en", M("name", "A 'quoted' name", "description", "x")),
		"no", "y", "build", I(3), "ctrl", "\u0001\t\"", "list", &Node{Kind: Seq, Items: []*Node{S("´"), S("'")}},
		"layers", M("default", "  lead\n\\s{shift} a\n", "shift", "a b", "keep", "a\n\n"))
	data := Marshal(n)
	back, err := Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !equalNodes(n, back) {
		t.Errorf("round trip differs:\n%s", data)
	}
}

// equalNodes compares two trees by kind, text and structure (not lines or Plain).
func equalNodes(a, b *Node) bool {
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case Scalar:
		return a.Text == b.Text
	case Seq:
		if len(a.Items) != len(b.Items) {
			return false
		}
		for i := range a.Items {
			if !equalNodes(a.Items[i], b.Items[i]) {
				return false
			}
		}
	case Map:
		if len(a.Pairs) != len(b.Pairs) {
			return false
		}
		for i := range a.Pairs {
			if a.Pairs[i].Key != b.Pairs[i].Key || !equalNodes(a.Pairs[i].Value, b.Pairs[i].Value) {
				return false
			}
		}
	}
	return true
}

// TestCorpus reads every bundle under $YAKBD_KBDGEN_CORPUS (a folder of keyboard-* checkouts) and writes each file
// back: Parse(Marshal(n)) must equal n. Skipped without the variable.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("YAKBD_KBDGEN_CORPUS")
	if dir == "" {
		t.Skip("YAKBD_KBDGEN_CORPUS not set")
	}
	bundles, _ := filepath.Glob(filepath.Join(dir, "*", "*.kbdgen"))
	if len(bundles) == 0 {
		t.Fatal("no bundles")
	}
	for _, p := range bundles {
		b, err := Read(os.DirFS(p))
		if err != nil {
			if !strings.Contains(err.Error(), "duplicate key") {
				t.Errorf("%s: %v", p, err)
			} else {
				t.Logf("%s: %v (YAML refuses duplicate keys, as kbdgen's serde_yaml 0.9 does)", p, err)
			}
			continue
		}
		for name, data := range b.Files() {
			back, err := Parse(data)
			if err != nil {
				t.Errorf("%s/%s: written file does not parse: %v", p, name, err)
				continue
			}
			var orig *Node
			switch {
			case name == "project.yaml":
				orig = b.Project
			case strings.HasPrefix(name, "targets/"):
				orig = b.Targets[strings.TrimSuffix(strings.TrimPrefix(name, "targets/"), ".yaml")]
			default:
				for _, l := range b.Layouts {
					if "layouts/"+l.Tag+".yaml" == name {
						orig = l.Node
					}
				}
			}
			if !equalNodes(orig, back) {
				t.Errorf("%s/%s: written file reads back differently", p, name)
			}
		}
	}
	t.Logf("%d bundles", len(bundles))
}

// TestParseSkipping: an entry outside the subset is left out with the lines under it and listed; the rest is read
// (kbl D320). YAML that is not valid is still an error.
func TestParseSkipping(t *testing.T) {
	src := "a: 1\nanchor: &x 2\nalias: *x\nflow: {b: 1}\nquoted: 'x\n  y'\nnested:\n  tag: !t z\n  keep: k\nseq:\n  - one\n  - k: v\n    more: w\n  - two\nlist:\n- &y item\nlast: 3\n"
	n, skipped, err := ParseSkipping([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, p := range n.Pairs {
		keys = append(keys, p.Key)
	}
	if strings.Join(keys, " ") != "a nested seq list last" || len(n.Get("list").Items) != 0 {
		t.Errorf("keys %q", keys)
	}
	if s, _ := n.Get("nested").Get("keep").Str(); s != "k" || n.Get("nested").Get("tag") != nil {
		t.Errorf("nested %+v", n.Get("nested"))
	}
	if s := n.Get("seq"); len(s.Items) != 2 || s.Items[1].Text != "two" {
		t.Errorf("seq %+v", s)
	}
	var lines []int
	for _, s := range skipped {
		lines = append(lines, s.Line)
	}
	if !reflect.DeepEqual(lines, []int{2, 3, 4, 5, 8, 12, 16}) {
		t.Errorf("skipped lines %v", lines)
	}
	if _, err := Parse([]byte(src)); err == nil {
		t.Error("Parse took YAML outside the subset")
	}
	for _, s := range []string{"a: b\na: c\n", "a:\n\tb: 1\n", "---\na: 1\n---\nb: 1\n", " a: 1\n"} {
		if _, _, err := ParseSkipping([]byte(s)); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}
