// Package keycode is the position table of the qmk target: the QMK keycode of each position name in QMK's short and
// long spelling and in the spelling of VIA and Vial (kbl-spec targets/qmk-default-keycode.tsv, embedded unchanged;
// rule keycode and the host keys of targets.hostLayout, targets/qmk.md §2).
package keycode

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed qmk-default-keycode.tsv
var table string

// SpecCommit is the kbl-spec revision (release tag or commit) whose file the embedded table equals.
const SpecCommit = "19175e411a70e1e423149f76b444fc074dd00641"

// Row is one row of the table.
type Row struct {
	Position string
	// Keycode is QMK's short spelling (what keymap.json gets), Long its long spelling, VIA the spelling of VIA and
	// Vial.
	Keycode, Long, VIA string
}

// Rows are the table's rows in file order.
var Rows = parse(table)

var (
	byPosition = map[string]Row{}
	byName     = map[string]Row{}
)

func init() {
	for _, r := range Rows {
		byPosition[r.Position] = r
		for _, n := range []string{r.Keycode, r.Long, r.VIA} {
			if _, dup := byName[n]; !dup {
				byName[n] = r
			}
		}
	}
}

func parse(s string) []Row {
	var rows []Row
	header := true
	for _, line := range strings.Split(s, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if header {
			header = false
			continue
		}
		if len(f) < 5 {
			panic(fmt.Sprintf("keycode: malformed row %q", line))
		}
		rows = append(rows, Row{Position: f[0], Keycode: f[1], Long: f[2], VIA: f[3]})
	}
	return rows
}

// ForPosition returns the row of a position name.
func ForPosition(p string) (Row, bool) {
	r, ok := byPosition[p]
	return r, ok
}

// ForName returns the row whose short, long or VIA spelling is name.
func ForName(name string) (Row, bool) {
	r, ok := byName[name]
	return r, ok
}

// VIASpelling returns a keycode in the spelling of VIA and Vial (targets/qmk.md §6): each name inside it that the
// table's keycode or long column holds becomes its via spelling; every other name stays as it stands. Wrappers
// such as LSFT(…) and MO(1) keep their shape.
func VIASpelling(kc string) string {
	var b strings.Builder
	i := 0
	for i < len(kc) {
		j := i
		for j < len(kc) && (kc[j] == '_' || kc[j] >= 'A' && kc[j] <= 'Z' || kc[j] >= 'a' && kc[j] <= 'z' || kc[j] >= '0' && kc[j] <= '9') {
			j++
		}
		if j == i {
			b.WriteByte(kc[i])
			i++
			continue
		}
		name := kc[i:j]
		if r, ok := byName[name]; ok && (name == r.Keycode || name == r.Long) {
			name = r.VIA
		}
		b.WriteString(name)
		i = j
	}
	return b.String()
}
