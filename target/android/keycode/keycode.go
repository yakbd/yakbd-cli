// Package keycode is the position table of the Android targets: the default Android key code and Linux scan code
// of each position name, the key code Android's generic key layout gives that scan code, and whether the build
// writes the key (kbl-spec targets/android-default-keycode.tsv, embedded unchanged; rules keyCode and mapKey of
// targets/android.md, rule keyCode of targets/androidime.md).
package keycode

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

//go:embed android-default-keycode.tsv
var table string

// SpecCommit is the kbl-spec commit (branch spec-0.3) the embedded table was copied from.
const SpecCommit = "46b510ac6b4a08d85988eedb39b3479b40eb3563"

// Row is one row of the table.
type Row struct {
	Position string
	KeyCode  string // KEYCODE_ name
	ScanCode int
	Generic  string // the generic key layout's key code of ScanCode, KEYCODE_ name
	System   bool   // class system: the system keeps the key
}

// Rows are the table's rows in file order.
var Rows = parse(table)

var (
	byPosition = map[string]Row{}
	byKeyCode  = map[string]Row{}
	byScan     = map[int]Row{}
)

func init() {
	for _, r := range Rows {
		byPosition[r.Position] = r
		byKeyCode[r.KeyCode] = r
		byScan[r.ScanCode] = r
	}
}

func parse(s string) []Row {
	var rows []Row
	header := true
	for _, line := range strings.Split(s, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if header {
			header = false
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 6 {
			panic(fmt.Sprintf("keycode: malformed row %q", line))
		}
		sc, err := strconv.Atoi(f[2])
		if err != nil {
			panic(fmt.Sprintf("keycode: row %q: %v", line, err))
		}
		rows = append(rows, Row{Position: f[0], KeyCode: f[1], ScanCode: sc, Generic: f[3], System: f[4] == "system"})
	}
	return rows
}

// ForPosition returns the row of a position name.
func ForPosition(p string) (Row, bool) { r, ok := byPosition[p]; return r, ok }

// ForKeyCode returns the row whose default key code is kc (KEYCODE_ name).
func ForKeyCode(kc string) (Row, bool) { r, ok := byKeyCode[kc]; return r, ok }

// ForScanCode returns the row of a Linux scan code.
func ForScanCode(sc int) (Row, bool) { r, ok := byScan[sc]; return r, ok }

// GenericKeyCode returns the generic key layout's key code of a scan code the table names ("" otherwise).
func GenericKeyCode(sc int) string { return byScan[sc].Generic }

// Of returns the table's key code (KEYCODE_ name) of a position, system rows included: the lookup of rule keyCode
// for both Android targets (kbl-spec D151, D167).
func Of(position string) (string, bool) {
	r, ok := byPosition[position]
	return r.KeyCode, ok
}
