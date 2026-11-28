package kmnkbl

import "strings"

// keyRow is one Keyman virtual key: its K_ name, the position (kbl-spec Appendix A, W3C code values), its
// ISO 9995 code where Keyman's table gives one, and the US English characters Keyman types for it when no rule
// matches (base, Shift; empty for keys that type none). Source: help.keyman.com developer/language/guide/
// virtual-keys ("Common virtual key codes").
type keyRow struct {
	k, pos, iso, base, shift string
}

var keyTable = []keyRow{
	{"K_BKQUOTE", "Backquote", "E00", "`", "~"},
	{"K_1", "Digit1", "E01", "1", "!"}, {"K_2", "Digit2", "E02", "2", "@"}, {"K_3", "Digit3", "E03", "3", "#"},
	{"K_4", "Digit4", "E04", "4", "$"}, {"K_5", "Digit5", "E05", "5", "%"}, {"K_6", "Digit6", "E06", "6", "^"},
	{"K_7", "Digit7", "E07", "7", "&"}, {"K_8", "Digit8", "E08", "8", "*"}, {"K_9", "Digit9", "E09", "9", "("},
	{"K_0", "Digit0", "E10", "0", ")"}, {"K_HYPHEN", "Minus", "E11", "-", "_"}, {"K_EQUAL", "Equal", "E12", "=", "+"},
	{"K_Q", "KeyQ", "D01", "q", "Q"}, {"K_W", "KeyW", "D02", "w", "W"}, {"K_E", "KeyE", "D03", "e", "E"},
	{"K_R", "KeyR", "D04", "r", "R"}, {"K_T", "KeyT", "D05", "t", "T"}, {"K_Y", "KeyY", "D06", "y", "Y"},
	{"K_U", "KeyU", "D07", "u", "U"}, {"K_I", "KeyI", "D08", "i", "I"}, {"K_O", "KeyO", "D09", "o", "O"},
	{"K_P", "KeyP", "D10", "p", "P"}, {"K_LBRKT", "BracketLeft", "D11", "[", "{"},
	{"K_RBRKT", "BracketRight", "D12", "]", "}"}, {"K_BKSLASH", "Backslash", "D13", "\\", "|"},
	{"K_A", "KeyA", "C01", "a", "A"}, {"K_S", "KeyS", "C02", "s", "S"}, {"K_D", "KeyD", "C03", "d", "D"},
	{"K_F", "KeyF", "C04", "f", "F"}, {"K_G", "KeyG", "C05", "g", "G"}, {"K_H", "KeyH", "C06", "h", "H"},
	{"K_J", "KeyJ", "C07", "j", "J"}, {"K_K", "KeyK", "C08", "k", "K"}, {"K_L", "KeyL", "C09", "l", "L"},
	{"K_COLON", "Semicolon", "C10", ";", ":"}, {"K_QUOTE", "Quote", "C11", "'", "\""},
	{"K_oE2", "IntlBackslash", "B00", "\\", "|"},
	{"K_Z", "KeyZ", "B01", "z", "Z"}, {"K_X", "KeyX", "B02", "x", "X"}, {"K_C", "KeyC", "B03", "c", "C"},
	{"K_V", "KeyV", "B04", "v", "V"}, {"K_B", "KeyB", "B05", "b", "B"}, {"K_N", "KeyN", "B06", "n", "N"},
	{"K_M", "KeyM", "B07", "m", "M"}, {"K_COMMA", "Comma", "B08", ",", "<"}, {"K_PERIOD", "Period", "B09", ".", ">"},
	{"K_SLASH", "Slash", "B10", "/", "?"}, {"K_oC1", "IntlRo", "B11", "", ""},
	{"K_SPACE", "Space", "A03", " ", " "},
	{"K_BKSP", "Backspace", "E14", "", ""}, {"K_TAB", "Tab", "D00", "", ""}, {"K_ENTER", "Enter", "C13", "", ""},
	{"K_ESC", "Escape", "", "", ""}, {"K_DEL", "Delete", "", "", ""},
	{"K_NP0", "Numpad0", "", "", ""}, {"K_NP1", "Numpad1", "", "", ""}, {"K_NP2", "Numpad2", "", "", ""},
	{"K_NP3", "Numpad3", "", "", ""}, {"K_NP4", "Numpad4", "", "", ""}, {"K_NP5", "Numpad5", "", "", ""},
	{"K_NP6", "Numpad6", "", "", ""}, {"K_NP7", "Numpad7", "", "", ""}, {"K_NP8", "Numpad8", "", "", ""},
	{"K_NP9", "Numpad9", "", "", ""}, {"K_NPSTAR", "NumpadMultiply", "", "", ""},
	{"K_NPPLUS", "NumpadAdd", "", "", ""}, {"K_NPMINUS", "NumpadSubtract", "", "", ""},
	{"K_NPDOT", "NumpadDecimal", "", "", ""}, {"K_NPSLASH", "NumpadDivide", "", "", ""},
	{"K_NPENTER", "NumpadEnter", "", "", ""},
}

var (
	byK   = map[string]*keyRow{}
	byPos = map[string]*keyRow{}
	byISO = map[string]*keyRow{}
	// byUS finds the key and Shift state that type a character on the US layout (a virtual character key or a
	// character in a key part, `+ 'a'`, names that key).
	byUS = map[string]struct {
		row   *keyRow
		shift bool
	}{}
)

func init() {
	for i := range keyTable {
		r := &keyTable[i]
		byK[strings.ToUpper(r.k)] = r
		byPos[r.pos] = r
		if r.iso != "" {
			byISO[r.iso] = r
		}
		if r.base != "" && r.pos != "IntlBackslash" {
			if _, ok := byUS[r.base]; !ok {
				byUS[r.base] = struct {
					row   *keyRow
					shift bool
				}{r, false}
			}
			if _, ok := byUS[r.shift]; !ok {
				byUS[r.shift] = struct {
					row   *keyRow
					shift bool
				}{r, true}
			}
		}
	}
	byK["K_?C1"] = byK["K_OC1"] // Keyman's table writes the ABNT2 key both ways
}

// lookupKey finds a K_ name (any case) or an ISO 9995 code.
func lookupKey(code string) *keyRow {
	if r := byK[strings.ToUpper(code)]; r != nil {
		return r
	}
	return byISO[strings.ToUpper(code)]
}

// charKey reports a key that types a character (the keys with US characters): these pass through to the US
// character when no rule matches.
func (r *keyRow) charKey() bool { return r.base != "" }

// functionKey maps the Keyman keys that are a function of SPEC §8 (coverage/keymantouch.md §3).
var functionKey = map[string]string{"K_BKSP": "backspace", "K_ENTER": "enter", "K_SPACE": "space", "K_TAB": "tab",
	"K_SHIFT": "shift", "K_CAPS": "capsLock", "K_LOPT": "nextKeyboard", "K_ESC": "escape"}

// functionLabel is the special label of a function key (coverage/keymantouch.md §3).
var functionLabel = map[string]string{"backspace": "*BkSp*", "enter": "*Enter*", "tab": "*Tab*", "shift": "*Shift*",
	"capsLock": "*Caps*", "nextKeyboard": "*Menu*", "space": "", "escape": "*Esc*"}

// functionK is the Keyman key of a function.
var functionK = map[string]string{"backspace": "K_BKSP", "enter": "K_ENTER", "space": "K_SPACE", "tab": "K_TAB",
	"shift": "K_SHIFT", "capsLock": "K_CAPS", "nextKeyboard": "K_LOPT", "escape": "K_ESC"}

// layerMods maps the modifier part names of a Keyman touch layer id (README of the touch layout schema: the
// reserved ids name modifier states joined by '-') to modifier components.
var layerMods = map[string]string{"shift": "shift", "caps": "caps", "ctrl": "ctrl", "leftctrl": "ctrlL",
	"rightctrl": "ctrlR", "alt": "alt", "leftalt": "altL", "rightalt": "altR"}

// layerModifiers returns the modifier components of a touch layer id, or nil for a layer that is not a modifier
// layer ("default", "numeric", "symbol", ...).
func layerModifiers(id string) []string {
	var out []string
	for _, p := range strings.Split(strings.ToLower(id), "-") {
		c, ok := layerMods[p]
		if !ok {
			return nil
		}
		out = append(out, c)
	}
	return out
}

// kmnMods maps modifier components to Keyman's modifier names in a virtual key.
var kmnMods = map[string]string{"shift": "SHIFT", "ctrl": "CTRL", "ctrlL": "LCTRL", "ctrlR": "RCTRL", "alt": "ALT",
	"altL": "LALT", "altR": "RALT", "caps": "CAPS"}

// modOrder is the order modifier names are written in.
var modOrder = []string{"ncaps", "caps", "ctrl", "ctrlL", "ctrlR", "alt", "altL", "altR", "shift"}

// scanCodes are the scan codes of the table's positions (kbl-spec Appendix A), written into an imported layout's
// positions.
var scanCodes = map[string]string{"Escape": "01", "Digit1": "02", "Digit2": "03", "Digit3": "04", "Digit4": "05",
	"Digit5": "06", "Digit6": "07", "Digit7": "08", "Digit8": "09", "Digit9": "0A", "Digit0": "0B", "Minus": "0C",
	"Equal": "0D", "Backspace": "0E", "Tab": "0F", "KeyQ": "10", "KeyW": "11", "KeyE": "12", "KeyR": "13",
	"KeyT": "14", "KeyY": "15", "KeyU": "16", "KeyI": "17", "KeyO": "18", "KeyP": "19", "BracketLeft": "1A",
	"BracketRight": "1B", "Enter": "1C", "KeyA": "1E", "KeyS": "1F", "KeyD": "20", "KeyF": "21", "KeyG": "22",
	"KeyH": "23", "KeyJ": "24", "KeyK": "25", "KeyL": "26", "Semicolon": "27", "Quote": "28", "Backquote": "29",
	"Backslash": "2B", "KeyZ": "2C", "KeyX": "2D", "KeyC": "2E", "KeyV": "2F", "KeyB": "30", "KeyN": "31",
	"KeyM": "32", "Comma": "33", "Period": "34", "Slash": "35", "NumpadMultiply": "37", "Space": "39",
	"Numpad7": "47", "Numpad8": "48", "Numpad9": "49", "NumpadSubtract": "4A", "Numpad4": "4B", "Numpad5": "4C",
	"Numpad6": "4D", "NumpadAdd": "4E", "Numpad1": "4F", "Numpad2": "50", "Numpad3": "51", "Numpad0": "52",
	"NumpadDecimal": "53", "IntlBackslash": "56", "IntlRo": "73", "NumpadEnter": "E01C", "NumpadDivide": "E035",
	"Delete": "E053"}

// numpad reports a number-pad position (subject to Num Lock, SPEC §6.1).
func numpad(pos string) bool { return strings.HasPrefix(pos, "Numpad") && pos != "NumpadEnter" }
