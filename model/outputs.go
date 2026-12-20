package model

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
)

// Outputs (SPEC §16, kbl D335): each member of `targets` is one output, a translation of the core into one format.
// An output is built or written only when the file adds it, that is when its member is present (`{}` adds it with
// its default rules).

// OutputMembers are the members of `targets` in schema order, one per output (kbl D336).
var OutputMembers = func() []string {
	var out []string
	t := reflect.TypeOf(Targets{})
	for i := 0; i < t.NumField(); i++ {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		out = append(out, name)
	}
	return out
}()

// BuildTargets are the members whose output is a build target (`yakbd -target`); the others are formats written by
// a conversion only (SPEC §16, column "kind").
var BuildTargets = []string{"windows", "macos", "xkb", "android", "androidime", "ios", "chromeos", "keyman", "qmk", "kanata", "keyd"}

// Adds reports whether the file adds the output whose member is named (SPEC §16): its member of `targets` is present.
func (l *Layout) Adds(member string) bool {
	if l == nil || l.Targets == nil {
		return false
	}
	v := reflect.ValueOf(l.Targets).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name == member {
			return !v.Field(i).IsNil()
		}
	}
	return false
}

// Added lists the members the file adds, in schema order.
func (l *Layout) Added() []string {
	var out []string
	for _, m := range OutputMembers {
		if l.Adds(m) {
			out = append(out, m)
		}
	}
	return out
}

// AddedBuildTargets lists the build targets the file adds, in schema order.
func (l *Layout) AddedBuildTargets() []string {
	var out []string
	for _, m := range BuildTargets {
		if l.Adds(m) {
			out = append(out, m)
		}
	}
	return out
}

// NotAdded reports the fatal kind target.notAdded (SPEC §16, §17.3): an operation for the output whose member the
// file lacks. what names the operation ("a macos build", "a .keylayout output"); the message says the way through,
// adding the member, and detail.member holds it. An empty member means a build that names no target in a file
// that adds no build target.
func NotAdded(r *loss.Report, member, what string) {
	e := loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "target.notAdded"}
	if member == "" {
		e.Message = fmt.Sprintf("the file adds no build target, so %s has nothing to build; add one to the file, such as "+
			"\"targets\": {\"windows\": {}} (one of %s)", what, strings.Join(BuildTargets, ", "))
		e.Detail = map[string]any{"members": BuildTargets}
	} else {
		e.Message = fmt.Sprintf("%s needs the output %s, which the file does not add; add it to the file: \"targets\": {%q: {}}",
			what, member, member)
		e.Detail = map[string]any{"member": member}
	}
	r.Append(e)
}

// OnLossOf returns targets.<member>.onLoss, nil when the file does not add the member or it has no onLoss.
func (l *Layout) OnLossOf(member string) *OnLoss {
	if !l.Adds(member) {
		return nil
	}
	v := reflect.ValueOf(l.Targets).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name == member {
			if f := v.Field(i).Elem().FieldByName("OnLoss"); f.IsValid() {
				p, _ := f.Interface().(*OnLoss)
				return p
			}
		}
	}
	return nil
}

// Add adds the output whose member is named, with no settings (`{}`), unless the file adds it already. An importer
// adds the member of its source format (SPEC §16, kbl D338).
func (l *Layout) Add(member string) {
	if l.Targets == nil {
		l.Targets = &Targets{}
	}
	v := reflect.ValueOf(l.Targets).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name == member {
			if v.Field(i).IsNil() {
				v.Field(i).Set(reflect.New(t.Field(i).Type.Elem()))
			}
			return
		}
	}
	panic("model: no output member " + member)
}
