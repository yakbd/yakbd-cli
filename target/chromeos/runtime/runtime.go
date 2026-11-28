// Package runtime holds the fixed ChromeOS input-method runtime, background.js (kbl-spec targets/chromeos.md §5):
// a Manifest V3 service worker for chrome.input.ime, the same for every layout, that reads the layout's data from
// layout.js.
package runtime

import _ "embed"

// Background is background.js.
//
//go:embed background.js
var Background []byte
