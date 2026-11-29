// Package android holds the sources of the YAKBD Android on-screen keyboard (an InputMethodService in Kotlin, no
// libraries) that compile -target androidime writes out for one layout (target/androidime). The engine's JVM tests
// are under test/; tools/androidime-check builds and runs them.
package android

import "embed"

// Main is main/: kotlin/org/yakbd/runtime/... and res/xml/method.xml.
//
//go:embed main
var Main embed.FS
