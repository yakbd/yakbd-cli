package policy

import "github.com/yakbd/yakbd-cli/loss"

// Way gives the entry e of a kind that is not fatal its producer's way through (SPEC §17.3, kbl D316): member, what
// to change in the file, and accepted, what a build makes when the kind is accepted. They are kept in
// Detail["inFileMember"] and Detail["accepted"]; when the entry is an error, Resolve writes member and the onLoss
// member that lowers the kind into Detail["inFile"] and after "; in the file: " in the message, followed by
// " (accepted: …)". target is the producer's target; Resolve's own target wins.
func Way(e *loss.Entry, target, member, accepted string) {
	if e.Detail == nil {
		e.Detail = map[string]any{}
	}
	e.Detail["inFileMember"] = member
	e.Detail["accepted"] = accepted
	if e.Severity == loss.Error {
		wayThrough(e, target)
	}
}
