package kcm

import (
	"sort"
	"sync"
	"unicode/utf16"

	"github.com/yakbd/yakbd-cli/internal/unicode/norm"
)

// The dead keys of a .kcm file: a key whose character is one of these combining characters is a dead key, shown as
// its spacing accent; the next character is composed with it (android.view.KeyCharacterMap, AOSP frameworks/base at
// the tag android-15.0.0_r1, sCombiningToAccent and getDeadChar; read for facts only).

// combiningToAccent maps each combining character to its spacing accent; the two-way pairs first.
var combiningToAccent = map[uint16]uint16{
	0x0300: 0x02CB, 0x0301: 0x00B4, 0x0302: 0x02C6, 0x0303: 0x02DC, 0x0304: 0x00AF, 0x0306: 0x02D8,
	0x0307: 0x02D9, 0x0308: 0x00A8, 0x0309: 0x02C0, 0x030A: 0x02DA, 0x030B: 0x02DD, 0x030C: 0x02C7,
	0x0312: 0x02BB, 0x0313: 0x1FBD, 0x0314: 0x02BD, 0x0315: 0x02BC, 0x031B: '\'', 0x0323: '.',
	0x0327: 0x00B8, 0x0328: 0x02DB, 0x0329: 0x02CC, 0x0331: 0x02CD, 0x0335: '-',
	// one way: the same accents as preferred combining characters
	0x0340: 0x02CB, 0x0341: 0x00B4, 0x0343: 0x1FBD, 0x030D: '\'', 0x030E: '"',
}

// twoWay are the combining characters whose accent maps back to them: the ones a build chooses.
var twoWay = []uint16{0x0300, 0x0301, 0x0302, 0x0303, 0x0304, 0x0306, 0x0307, 0x0308, 0x0309, 0x030A, 0x030B,
	0x030C, 0x0312, 0x0313, 0x0314, 0x0315, 0x031B, 0x0323, 0x0327, 0x0328, 0x0329, 0x0331, 0x0335}

// accentToCombining maps a spacing accent back to its combining character, with the legacy and one-way forms.
var accentToCombining = func() map[uint16]uint16 {
	m := map[uint16]uint16{}
	for _, c := range twoWay {
		m[combiningToAccent[c]] = c
	}
	m['`'], m['^'], m['~'] = 0x0300, 0x0302, 0x0303
	m['\''], m['"'] = 0x0301, 0x0308
	return m
}()

// nonStandard are the compositions the platform adds to NFC (its addDeadKey table): accent, character, result.
var nonStandard = map[[2]uint16]uint16{
	{'-', 'D'}: 0x0110, {'-', 'G'}: 0x01E4, {'-', 'H'}: 0x0126, {'-', 'I'}: 0x0197, {'-', 'L'}: 0x0141,
	{'-', 'O'}: 0x00D8, {'-', 'T'}: 0x0166, {'-', 'd'}: 0x0111, {'-', 'g'}: 0x01E5, {'-', 'h'}: 0x0127,
	{'-', 'i'}: 0x0268, {'-', 'l'}: 0x0142, {'-', 'o'}: 0x00F8, {'-', 't'}: 0x0167,
}

// IsCombining reports whether c makes a key a dead key on Android.
func IsCombining(c uint16) bool { _, ok := combiningToAccent[c]; return ok }

// AccentOf returns the spacing accent the platform shows for the combining character c (0 for none).
func AccentOf(c uint16) uint16 { return combiningToAccent[c] }

// CombiningOfAccent returns the combining character of a spacing accent, legacy forms included (0 for none).
func CombiningOfAccent(a uint16) uint16 { return accentToCombining[a] }

// Combinings returns the combining characters a build may choose, ascending.
func Combinings() []uint16 { return append([]uint16(nil), twoWay...) }

// DeadChar is what a dead key with the combining character comb gives followed by the character c, as
// KeyCharacterMap.getDeadChar does: the spacing accent for space or the accent itself, else the composition of c
// with the accent if it is one character, else 0 (the accent stays and c follows).
func DeadChar(comb, c uint16) uint16 {
	accent := combiningToAccent[comb]
	if accent == 0 {
		return 0
	}
	if c == accent || c == ' ' {
		return accent
	}
	base := accentToCombining[accent]
	if r, ok := nonStandard[[2]uint16{accent, c}]; ok {
		return r
	}
	s := norm.NFC(string(utf16.Decode([]uint16{c, base})))
	rs := []rune(s)
	if len(rs) != 1 || rs[0] > 0xFFFF {
		return 0
	}
	return uint16(rs[0])
}

var (
	compositionsOnce sync.Once
	compositions     map[uint16][][2]uint16
)

// Compositions returns every (character, result) pair the dead key comb composes besides space and the accent,
// ascending by character. The candidates come from one pass over the canonical decompositions of the BMP.
func Compositions(comb uint16) [][2]uint16 {
	compositionsOnce.Do(func() {
		compositions = map[uint16][][2]uint16{}
		seen := map[[2]uint16]bool{}
		add := func(cm, c, r uint16) {
			if r != 0 && !seen[[2]uint16{cm, c}] && DeadChar(cm, c) == r && c != ' ' && c != combiningToAccent[cm] {
				seen[[2]uint16{cm, c}] = true
				compositions[cm] = append(compositions[cm], [2]uint16{c, r})
			}
		}
		for r := rune(0xC0); r < 0xFFFF; r++ {
			if r >= 0xD800 && r < 0xE000 {
				continue
			}
			d := []rune(norm.NFD(string(r)))
			if len(d) < 2 {
				continue
			}
			// any one mark of the decomposition may be the one the dead key adds
			for i := 1; i < len(d); i++ {
				if d[i] > 0xFFFF {
					continue
				}
				rest := append(append([]rune(nil), d[:i]...), d[i+1:]...)
				base := []rune(norm.NFC(string(rest)))
				if len(base) != 1 || base[0] > 0xFFFF {
					continue
				}
				for _, cm := range append(Combinings(), 0x0340, 0x0341, 0x0343, 0x030D, 0x030E) {
					if accentToCombining[combiningToAccent[cm]] == uint16(d[i]) {
						add(cm, uint16(base[0]), uint16(r))
					}
				}
			}
		}
		// characters NFC replaces (singletons such as U+212B) compose as their replacement
		alias := map[uint16][]uint16{}
		for r := rune(0x20); r < 0xFFFF; r++ {
			if r >= 0xD800 && r < 0xE000 {
				continue
			}
			if n := []rune(norm.NFC(string(r))); len(n) == 1 && n[0] != r && n[0] <= 0xFFFF {
				alias[uint16(n[0])] = append(alias[uint16(n[0])], uint16(r))
			}
		}
		for cm, pairs := range compositions {
			for _, p := range pairs {
				for _, a := range alias[p[0]] {
					add(cm, a, DeadChar(cm, a))
				}
			}
		}
		for k, r := range nonStandard {
			for _, cm := range Combinings() {
				if combiningToAccent[cm] == k[0] {
					add(cm, k[1], r)
				}
			}
		}
		for cm := range compositions {
			sort.Slice(compositions[cm], func(i, j int) bool { return compositions[cm][i][0] < compositions[cm][j][0] })
		}
	})
	return compositions[comb]
}
