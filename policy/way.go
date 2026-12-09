package policy

import "github.com/yakbd/yakbd-cli/loss"

// Way gives the entry e of a kind that is not fatal its producer's way through (SPEC §17.3, kbl D316): member, what
// to change in the file, then the onLoss member that lowers the kind, both in Detail["inFile"] and after
// "; in the file: " in the message, followed by what a build makes when the kind is accepted. Resolve keeps it.
func Way(e *loss.Entry, target, member, accepted string) {
	w := member + ", or " + InFile(e.Code, target, false)
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	e.Detail["inFile"] = w
	e.Message += inFileMark + w + " (accepted: " + accepted + ")"
}
