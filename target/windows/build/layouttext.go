package build

import (
	"fmt"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
)

// KindLayoutTextNotShown is the tool diagnostic (warning) of a Layout Text that differs from the name Windows shows:
// Windows shows the DLL's string 1000 (strings.layoutName, by rule metadata.name) in the input switcher and in
// Settings, and reads the Layout Text registry value only when the Layout Display Name is missing (measured in a
// Windows 11 guest, 2026-12-08). Not a loss kind: onLoss and -accept do not reach it.
const KindLayoutTextNotShown = "installer.layoutTextNotShown"

// LayoutTextCheck reports, for an installer build (validate judges a file as one), a Layout Text that differs from
// the name Windows shows. Both sides are the values the build writes: registration.layoutText (rule registration:
// metadata.name) and strings.layoutName (rule strings: metadata.name), so a file that sets neither never warns, and
// pin does not change the outcome. The shown name is strings.layoutName's entry for registration.langId (or for
// 0000, LANG_NEUTRAL, without one), else its first entry; a Layout Text equal to any entry is not reported.
func LayoutTextCheck(l *model.Layout) *loss.Report {
	r := &loss.Report{}
	var w *model.WindowsTarget
	if l.Targets != nil {
		w = l.Targets.Windows
	}
	text, textFrom := l.Metadata.Name, "rule registration: metadata.name"
	langID := ""
	if w != nil && w.Registration != nil {
		langID = strings.ToUpper(w.Registration.LangID)
		if w.Registration.LayoutText != "" {
			text, textFrom = w.Registration.LayoutText, ""
		}
	}
	names := map[string]string(nil)
	if w != nil && w.Strings != nil {
		names = w.Strings.LayoutName
	}
	shown, shownFrom := l.Metadata.Name, "metadata.name, by rule strings"
	if len(names) > 0 {
		for _, n := range names {
			if n == text {
				return r
			}
		}
		key := langID
		if key == "" {
			key = "0000"
		}
		if _, ok := names[key]; !ok {
			key = sortedKeys(names)[0]
		}
		shown, shownFrom = names[key], "strings.layoutName "+key
	}
	if text == shown {
		return r
	}
	which := fmt.Sprintf("targets.windows.registration.layoutText %q", text)
	at := "/targets/windows/registration/layoutText"
	if textFrom != "" {
		which = fmt.Sprintf("the Layout Text %q (%s)", text, textFrom)
	}
	r.Append(loss.Entry{Class: loss.Diagnostic, Severity: loss.Warning, Code: KindLayoutTextNotShown, Where: loss.Where{Path: at},
		Message: fmt.Sprintf("%s differs from the name Windows shows, %q (%s, the DLL's string 1000): the input switcher and Settings show %q; Windows reads the Layout Text only when that string is missing. To show another name, set targets.windows.strings.layoutName (or metadata.name), and layoutText to the same",
			which, shown, shownFrom, shown),
		Detail: map[string]any{"shown": shown}})
	return r
}
