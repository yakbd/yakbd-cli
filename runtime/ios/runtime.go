// Package iosruntime holds the YAKBD iOS keyboard: the Swift sources of a keyboard extension that draws one layout
// from its touch runtime file (kbl-spec targets/touch-runtime.md) and types it. Engine/ is plain Swift with
// Foundation only, so `swift test` (Package.swift, Tests/) runs on Linux; Keyboard/ is the extension's
// UIInputViewController. compile -target ios copies both folders as they are.
package iosruntime

import "embed"

// Files holds Engine/ and Keyboard/.
//
//go:embed Engine Keyboard
var Files embed.FS

// Version is the runtime's own version, named in a build's report (kind ios.runtime). It changes with the Swift
// sources; the touch runtime file version they read is touchrt.Version.
const Version = "0.2.0"
