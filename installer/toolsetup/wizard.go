package toolsetup

import (
	"fmt"
	"strings"

	"github.com/yakbd/yakbd-cli/internal/semver"
)

// The wizard's model (docs/installer-cli.md §12.5): which boxes it shows, ticked and locked, from what is installed
// and what this installer carries, and the request its choices make. The Windows window (installer/toolstub) only
// draws this model; every rule is here and tested on any OS. The wizard sets nothing but the properties of
// Request: with its boxes as they start, its request gives the same plan as the command line without properties.

// Box is one check box.
type Box struct {
	Label   string
	Visible bool
	Checked bool
	Enabled bool
	// Note is shown under the box (why it is greyed or locked, what it does).
	Note string
}

// Wizard is the state of one wizard window.
type Wizard struct {
	Uninstall bool
	// Change: the install wizard on a machine where YAKBD is installed (Settings' Modify).
	Change                                  bool
	Editor, CLI, Path, Settings, PathRemove Box
	// Update is the note of a newer release on the choose page (Note) and its Download button (Label), SetLatest.
	Update Box

	s           *Setup
	st          *State
	build       string
	hasUserData bool
}

// Box ids.
const (
	BoxCLI        = "cli"
	BoxEditor     = "editor"
	BoxPath       = "path"
	BoxSettings   = "settings"
	BoxPathRemove = "pathremove"
)

// Row is one box of the choose page and its indent, in steps of about a check box's width.
type Row struct {
	Box    string
	Indent int
}

// Rows is the order of the boxes on the choose page, top to bottom, and so the order of Tab: YAKBD CLI first, YAKBD
// Editor below it indented one step, a passive sign that the editor needs the CLI, then the PATH and settings boxes.
var Rows = []Row{{BoxCLI, 0}, {BoxEditor, 1}, {BoxPath, 0}, {BoxSettings, 0}, {BoxPathRemove, 0}}

// NewWizard makes the wizard for a machine: the install (or change) wizard, or the uninstall wizard. hasUserData
// tells whether the starting user has the editor's settings (HasUserData).
func NewWizard(s *Setup, st *State, build string, uninstall, hasUserData bool) (*Wizard, error) {
	w := &Wizard{Uninstall: uninstall, s: s, st: st, build: build, hasUserData: hasUserData}
	w.Editor.Label, w.CLI.Label = ComponentName[Editor], ComponentName[CLI]
	w.Path.Label = "Add YAKBD CLI to PATH"
	w.Settings.Label = "Remove my settings"
	w.PathRemove.Label = "Remove YAKBD CLI from PATH"
	if uninstall {
		if !st.Has(CLI) && !st.Has(Editor) {
			return nil, fail(1605, "YAKBD is not installed; nothing was changed.")
		}
		w.CLI = Box{Label: w.CLI.Label, Visible: st.Has(CLI), Checked: st.Has(CLI)}
		w.Editor = Box{Label: w.Editor.Label, Visible: st.Has(Editor), Checked: st.Has(Editor)}
		w.relock()
		return w, nil
	}
	w.Change = st.Has(CLI) || st.Has(Editor)
	def, err := s.Decide(st, build, Request{})
	if err != nil {
		return nil, err
	}
	editorCarried := s.P.Manifest.Component(Editor) != nil
	w.Editor.Visible = editorCarried || st.Has(Editor)
	w.Editor.Checked = def.Final(Editor)
	w.CLI.Visible, w.CLI.Checked = true, def.Final(CLI)
	w.Path.Checked = def.Path
	switch {
	case editorCarried && !s.P.Supports(Editor, build) && build == BuildX86:
		w.Editor.Note = "The editor needs 64-bit Windows."
	case editorCarried && !s.P.Supports(Editor, build):
		w.Editor.Note = "This installer has no editor for this computer."
	case !editorCarried && st.Has(Editor):
		w.Editor.Note = "Installed; this installer does not carry the editor (untick to remove it)."
	}
	w.relock()
	return w, nil
}

// relock applies the locks after a change: in the install wizard the CLI box is locked on while the editor box is
// ticked (the editor needs the CLI), and the editor box can be clicked both ways when this installer carries the
// editor for the machine or the editor is installed (ticked keeps it, unticked removes it); in the uninstall wizard
// the editor box is locked on while the CLI box is ticked (removing the CLI removes the editor). The PATH boxes
// follow.
func (w *Wizard) relock() {
	if w.Uninstall {
		w.CLI.Enabled = w.CLI.Visible
		w.Editor.Enabled = w.Editor.Visible && !w.CLI.Checked
		if w.CLI.Checked && w.Editor.Visible {
			w.Editor.Checked, w.Editor.Note = true, "Removed with YAKBD CLI, which it needs."
		} else {
			w.Editor.Note = ""
		}
		removingEditor := w.Editor.Visible && w.Editor.Checked
		w.Settings.Visible = removingEditor && w.hasUserData
		if !w.Settings.Visible {
			w.Settings.Checked = false
		}
		w.Settings.Enabled = w.Settings.Visible
		w.PathRemove.Visible = w.CLI.Visible && !w.CLI.Checked && w.st.PathPresent
		w.PathRemove.Enabled = w.PathRemove.Visible
		if !w.PathRemove.Visible {
			w.PathRemove.Checked = false
		}
		if w.CLI.Checked && w.st.PathPresent {
			w.CLI.Note = "Its PATH entry is removed with it."
		} else {
			w.CLI.Note = ""
		}
		return
	}
	carried := w.s.P.Supports(Editor, w.build)
	w.Editor.Enabled = w.Editor.Visible && (carried || w.st.Has(Editor))
	if w.Editor.Checked {
		w.CLI.Checked, w.CLI.Enabled = true, false
		w.CLI.Note = "Needed by YAKBD Editor."
	} else {
		w.CLI.Enabled, w.CLI.Note = true, ""
	}
	w.Path.Visible, w.Path.Enabled = w.CLI.Checked, w.CLI.Checked
}

// Toggle flips a box as a click does, when it is enabled.
func (w *Wizard) Toggle(id string) {
	b := w.box(id)
	if b == nil || !b.Visible || !b.Enabled {
		return
	}
	b.Checked = !b.Checked
	w.relock()
}

func (w *Wizard) box(id string) *Box {
	return map[string]*Box{BoxEditor: &w.Editor, BoxCLI: &w.CLI, BoxPath: &w.Path, BoxSettings: &w.Settings, BoxPathRemove: &w.PathRemove}[id]
}

// Request is what the boxes ask for, as the command line's properties.
func (w *Wizard) Request() Request {
	if w.Uninstall {
		if w.CLI.Checked || !w.CLI.Visible && w.Editor.Checked {
			return Request{Uninstall: true, RemoveUserData: w.Settings.Checked}
		}
		req := Request{RemoveUserData: w.Settings.Checked, AddLocal: []string{}}
		if w.Editor.Checked {
			req.Remove = []string{Editor}
		}
		if w.PathRemove.Visible {
			on := !w.PathRemove.Checked
			req.AddToPath = &on
		}
		return req
	}
	req := Request{AddLocal: []string{}}
	for _, b := range []struct {
		id  string
		box *Box
	}{{CLI, &w.CLI}, {Editor, &w.Editor}} {
		switch {
		case b.box.Checked && (w.s.P.Supports(b.id, w.build)):
			req.AddLocal = append(req.AddLocal, b.id)
		case !b.box.Checked && w.st.Has(b.id):
			req.Remove = append(req.Remove, b.id)
		}
	}
	if w.CLI.Checked {
		on := w.Path.Checked
		req.AddToPath = &on
	}
	return req
}

// CanGo reports whether the choose page's Next leads to the ready page (Words tells whether the ready page's main
// button goes).
func (w *Wizard) CanGo() bool {
	if w.Uninstall {
		return w.CLI.Checked || w.Editor.Checked
	}
	return w.CLI.Checked || w.Change
}

// Plan is the plan of the boxes as they are.
func (w *Wizard) Plan() (*Plan, error) { return w.s.Decide(w.st, w.build, w.Request()) }

// Words are the texts that name what the wizard's main button does, from the plan of the boxes as they are
// (docs/installer-cli.md §12.5): the ready page's title, the main button on the ready and progress pages, the
// progress page's title and the finish page's title after a success. Go is false when the plan does nothing (only
// components that stay as they are, no PATH change): the ready page then says so and its main button is disabled.
type Words struct {
	Verb     string // Install, Change, Upgrade, Repair, Remove
	Ready    string // "Ready to upgrade"
	Progress string // "Upgrading YAKBD"
	Finish   string // "YAKBD was upgraded"
	Go       bool
}

var verbWords = map[string]Words{
	"Install": {"Install", "Ready to install", "Installing YAKBD", "YAKBD is installed", true},
	"Change":  {"Change", "Ready to change", "Changing YAKBD", "YAKBD was changed", true},
	"Upgrade": {"Upgrade", "Ready to upgrade", "Upgrading YAKBD", "YAKBD was upgraded", true},
	"Repair":  {"Repair", "Ready to repair", "Repairing YAKBD", "YAKBD was repaired", true},
	"Remove":  {"Remove", "Ready to remove", "Removing YAKBD", "YAKBD was removed", true},
}

// Mode is the wizard's kind, the choose page's title: "Install YAKBD", "Change YAKBD" (YAKBD is installed) or
// "Remove YAKBD" (the uninstall wizard). It does not follow the boxes.
func (w *Wizard) Mode() string {
	switch {
	case w.Uninstall:
		return "Remove YAKBD"
	case w.Change:
		return "Change YAKBD"
	}
	return "Install YAKBD"
}

// changes reports whether the plan changes what is installed beyond versions: a component installed or removed,
// the PATH entry added or removed, settings removed. Summary says each of these in a line of its own.
func (w *Wizard) changes(p *Plan) bool {
	for _, id := range ComponentIDs {
		if a := p.Comp[id]; a == Install || a == Remove {
			return true
		}
	}
	return w.pathChange(p) != "" || p.RemoveUserData
}

// pathChange is the summary's PATH line, "" when the PATH entry stays as it is.
func (w *Wizard) pathChange(p *Plan) string {
	switch {
	case p.Path && !w.st.PathPresent:
		return "YAKBD CLI will be added to PATH."
	case !p.Path && w.st.PathPresent:
		return "YAKBD CLI will be removed from PATH."
	}
	return ""
}

// Words names what the main button does with the boxes as they are: in the uninstall wizard Remove (the finish
// title names the editor alone when the CLI stays); when nothing is installed Install; else a plan that installs or
// removes a component, or changes the PATH entry, is Change (Remove when nothing is left), one that only upgrades
// (and repairs or keeps) is Upgrade, one that only repairs is Repair, and one that changes nothing does not go.
func (w *Wizard) Words() Words {
	p, err := w.Plan()
	switch {
	case w.Uninstall:
		ws := verbWords["Remove"]
		if err == nil && !p.Empty() && p.Comp[Editor] == Remove {
			ws.Finish = ComponentName[Editor] + " was removed"
		}
		return ws
	case !w.Change:
		return verbWords["Install"]
	case err != nil:
		return verbWords["Change"]
	case p.Empty():
		return verbWords["Remove"]
	case w.changes(p):
		return verbWords["Change"]
	}
	for _, a := range []Action{Upgrade, Repair} {
		for _, id := range ComponentIDs {
			if p.Comp[id] == a {
				return verbWords[a.verb()]
			}
		}
	}
	ws := verbWords["Change"]
	ws.Ready, ws.Go = "Nothing to change", false
	return ws
}

func (a Action) verb() string { return map[Action]string{Upgrade: "Upgrade", Repair: "Repair"}[a] }

// Installed lists what is installed, for the wizard's first lines ("YAKBD CLI 0.4.0 is installed").
func (w *Wizard) Installed() []string {
	var out []string
	for _, id := range ComponentIDs {
		if w.st.Has(id) {
			out = append(out, upper(fmt.Sprintf("%s is installed.", w.st.NameOf(id))))
		}
	}
	if len(out) == 0 {
		out = append(out, "YAKBD is not installed on this computer.")
	}
	return out
}

// upper starts a sentence with a capital letter.
func upper(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Summary says what the plan will do, one line per component and for the PATH, then the plan's notes.
func (w *Wizard) Summary() []string {
	p, err := w.Plan()
	if err != nil {
		return []string{err.Error()}
	}
	var out []string
	for _, id := range ComponentIDs {
		old, mine := w.st.VersionOf(id), ""
		if c := w.s.P.Manifest.Component(id); c != nil {
			mine = c.Version
		}
		name, was := ComponentName[id], upper(w.st.NameOf(id))
		switch p.Comp[id] {
		case Install:
			out = append(out, fmt.Sprintf("%s %s will be installed.", name, mine))
		case Upgrade:
			out = append(out, fmt.Sprintf("%s will be upgraded from %s to %s.", name, old, mine))
		case Repair:
			out = append(out, fmt.Sprintf("%s %s will be repaired (written again).", name, mine))
		case Keep:
			out = append(out, fmt.Sprintf("%s stays as it is.", was))
		case KeepNewer:
			out = append(out, fmt.Sprintf("%s stays: it is newer than this installer's %s.", was, mine))
		case Remove:
			out = append(out, fmt.Sprintf("%s will be removed.", was))
		}
	}
	if l := w.pathChange(p); l != "" {
		out = append(out, l)
	}
	if p.RemoveUserData {
		out = append(out, "Your YAKBD Editor settings will be removed.")
	}
	for _, n := range p.Notes {
		if !strings.Contains(n, "newer than this installer's") { // said above
			out = append(out, n)
		}
	}
	if !w.Words().Go {
		out = append(out, "Nothing will change.")
	}
	return out
}

// The installers' file names, as their releases publish them (docs/installer-cli.md §12).
const (
	CLISetupName = "yakbd-cli-setup.exe"
	GUISetupName = "yakbd-gui-setup.exe"
)

// The update check of the install wizard (docs/updates.md, "YAKBD setup wizard"): while the choose page shows, the
// wizard fetches its own product's release.json once in the background; a newer release shows a note and a
// Download button on that page. It never downloads or runs anything itself, and it changes nothing the wizard
// asks for (Request and Plan do not read Update).

// UpdateProduct is the product whose release.json the wizard asks for ("yakbd" or "editor", as internal/update
// names them) and the file name of its installer: the editor's when this installer carries the editor.
func (w *Wizard) UpdateProduct() (product, setupName string) {
	if w.s.P.Manifest.Component(Editor) != nil {
		return "editor", GUISetupName
	}
	return "yakbd", CLISetupName
}

// Version is this installer's version, the one an update check compares with: the editor's when it carries the
// editor, else the CLI's (the product version, docs/installer-cli.md §12.1).
func (w *Wizard) Version() string { return w.s.P.Manifest.Version() }

// ChecksUpdates says whether this wizard checks for a newer release, and why not. elevated: this process has
// administrator rights (started with Run as administrator); it then opens no browser, so it does not check either.
// getenv is os.Getenv. The wizard runs only with the full user interface and never in the elevated copy, so /q and
// the copy never get here.
func (w *Wizard) ChecksUpdates(elevated bool, getenv func(string) string) (bool, string) {
	v := w.Version()
	switch {
	case w.Uninstall:
		return false, "the uninstall wizard"
	case elevated:
		return false, "started with administrator rights"
	case getenv("YAKBD_NO_UPDATE_CHECK") != "" && getenv("YAKBD_NO_UPDATE_CHECK") != "0":
		return false, "YAKBD_NO_UPDATE_CHECK is set"
	case !semver.IsRelease(v) && getenv("YAKBD_UPDATE_URL") == "":
		return false, "a development or rehearsal installer (" + v + ")"
	}
	return true, ""
}

// SetLatest takes the version a check found: when it is a release newer than this installer's version, the choose
// page shows the note "YAKBD 0.4.1 is available. This installer has 0.4.0." with a Download button.
func (w *Wizard) SetLatest(latest string) {
	mine := w.Version()
	if w.Uninstall || !semver.IsRelease(latest) || semver.Compare(latest, mine) <= 0 {
		w.Update = Box{}
		return
	}
	w.Update = Box{Label: "Download", Visible: true, Enabled: true,
		Note: fmt.Sprintf("YAKBD %s is available. This installer has %s.", latest, mine)}
}
