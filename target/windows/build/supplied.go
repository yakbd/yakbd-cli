package build

import (
	"fmt"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// KindSupplied is the tool diagnostic (warning) of a member a DLL needs and an installer supplies on the machine
// (kbl D290, SPEC §17.1): not a loss kind, so onLoss and -accept do not reach it.
const KindSupplied = "installer.supplies"

// Supplied is a member of targets.windows that a layout DLL needs and an installer build supplies on the machine.
type Supplied struct {
	Pointer string // JSON Pointer of the member
	Kind    string // the loss kind of a DLL build without it
	Field   string // its name in messages
	// Missing reports whether l lacks the member.
	Missing func(l *model.Layout) bool
	// Need is what the DLL needs it for; Supply what the installer takes instead.
	Need, Supply string
	// How says how to set it, for the file's metadata.id.
	How func(l *model.Layout) string
}

// InstallerSupplied is the one list of the members a DLL build needs and an installer build supplies (kbl D290;
// targets/windows-install.md §2). Only registration.langId. Not in it: klid and layoutId, which the installer
// allocates but a DLL does not need (they are registry data, `targets/windows-install.md` §5); localeName,
// customLanguageName and layoutText, registry data that rule registration fills for both; productCode, an
// installer's own; keyboardType (type and subType), compiled into the DLL, so no installer can supply it.
var InstallerSupplied = []Supplied{{
	Pointer: "/targets/windows/registration/langId",
	Kind:    "windows.langIdMissing",
	Field:   "targets.windows.registration.langId",
	Missing: func(l *model.Layout) bool {
		w := l.Targets
		return w == nil || w.Windows == nil || w.Windows.Registration == nil || w.Windows.Registration.LangID == ""
	},
	Need:   "a LANGID",
	Supply: "the user's keyboard language at install time (or LANGID=XXXX on its command line)",
	How: func(l *model.Layout) string {
		return "set targets.windows.registration.langId" + langIDHint(l.Metadata.ID)
	},
}}

// SuppliedWarnings reports, for an installer build, each member of
// InstallerSupplied that l lacks: a warning that the installer supplies it and that a bare DLL (compile) needs it.
func SuppliedWarnings(l *model.Layout) *loss.Report {
	r := &loss.Report{}
	for _, s := range InstallerSupplied {
		if s.Missing(l) {
			r.Append(loss.Entry{Class: loss.Diagnostic, Severity: loss.Warning, Code: KindSupplied, Where: loss.Where{Path: s.Pointer},
				Message: fmt.Sprintf("no %s: fine if the layout should install for whatever keyboard language is active; the installer then uses %s; to fix it to one language, or for a bare DLL (yakbd compile), which needs %s: %s",
					s.Field, s.Supply, s.Need, s.How(l)+", or pass -langid")})
		}
	}
	return r
}

// missingForDLL reports each member of InstallerSupplied the file lacks, for a DLL build: its loss kind.
func (b *lowerer) missingForDLL() {
	flag := ", or pass -langid" // compile has the flag; validate has not
	if b.opt.LangIDForDLL {
		flag = ""
	}
	for _, s := range InstallerSupplied {
		if s.Missing(b.l) {
			b.lost(s.Kind, s.Pointer, "no %s: the DLL needs %s; %s%s, or build an installer (yakbd installer), which uses %s",
				s.Field, s.Need, s.How(b.l), flag, s.Supply)
		}
	}
}
