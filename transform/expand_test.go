package transform

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yakbd/yakbd-cli/model"
)

func TestExpand(t *testing.T) {
	l := &model.Layout{Variables: []*model.Variable{
		{ID: "acute", Type: "string", Value: "\\u{301}"},
		{ID: "vowels", Type: "set", Value: "a e"},
		{ID: "accented", Type: "set", Value: "á é"},
		{ID: "lower", Type: "uset", Value: "[x-z]"},
	}}
	s := func(v string) *string { return &v }
	cases := []struct {
		from string
		to   *string
		want []Rule
		err  string
	}{
		{from: "a\\u{301}", to: s("á"), want: []Rule{{"á", "á"}}},
		{from: "^e", to: s("ê"), err: "operator"},
		{from: "\\^e", to: s("ê"), want: []Rule{{"^e", "ê"}}},
		{from: "q[ab]", to: s("Q"), want: []Rule{{"qa", "Q"}, {"qb", "Q"}}},
		{from: "($[vowels])${acute}", to: s("$[1:accented]"), want: []Rule{{"á", "á"}, {"é", "é"}}},
		{from: "($[lower])-", to: s("$1$1"), want: []Rule{{"x-", "xx"}, {"y-", "yy"}, {"z-", "zz"}}},
		{from: "[a-c][12]", want: []Rule{{"a1", ""}, {"a2", ""}, {"b1", ""}, {"b2", ""}, {"c1", ""}, {"c2", ""}}},
		{from: "a+", err: "operator"},
		{from: "[^a]", err: "negated"},
		{from: "(a)", err: "group"},
		{from: "a\\m{x}", err: "marker"},
		{from: "[\\u{0}-\\u{FFFF}]", err: "range"},
	}
	for _, c := range cases {
		got, err := Expand(l, model.Transform{From: c.from, To: c.to}, true)
		if c.err != "" {
			if err == nil {
				t.Errorf("%s: no error, want %q", c.from, c.err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.from, err)
			continue
		}
		if c.want == nil {
			continue
		}
		// with nfc, á becomes á; compare against the NFC of the expectation
		if c.from == "a\\u{301}" || c.from == "($[vowels])${acute}" {
			for i := range c.want {
				c.want[i].From = map[string]string{"á": "á", "é": "é"}[c.want[i].From]
			}
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.from, got, c.want)
		}
	}
	if _, err := Expand(l, model.Transform{From: "\\m{x}"}, false); !errors.Is(err, ErrMarker) {
		t.Errorf("marker: %v", err)
	}
}

type markers map[string]rune

func (m markers) Rune(id string) (rune, bool) { r, ok := m[id]; return r, ok }
func (m markers) All() []rune                 { return []rune{0xFDD0, 0xFDD1} }

func TestExpandMarked(t *testing.T) {
	m := markers{"a": 0xFDD0, "b": 0xFDD1}
	s := func(v string) *string { return &v }
	cases := []struct {
		from string
		to   *string
		want []Rule
	}{
		{"\\m{a}e", s("ê"), []Rule{{"﷐e", "ê"}}},
		{"e", s("e\\m{b}"), []Rule{{"e", "e﷑"}}},
		{"\\m{.}x", s("y"), []Rule{{"﷐x", "y"}, {"﷑x", "y"}}},
		{"\\m{gone}x", s("\\m{gone}y"), []Rule{{"x", "y"}}}, // left out: written as nothing
	}
	for _, c := range cases {
		got, err := ExpandMarked(&model.Layout{}, model.Transform{From: c.from, To: c.to}, true, m)
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q %v, want %q", c.from, got, err, c.want)
		}
	}
	if _, err := ExpandMarked(&model.Layout{}, model.Transform{From: "x", To: s("\\m{.}")}, false, m); err == nil {
		t.Error(`\m{.} in a to expanded`)
	}
}
