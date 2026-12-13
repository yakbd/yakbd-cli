// Package keyname is the position table of the kanata target: the Kanata key name of each position name
// (kbl-spec targets/kanata-default-keyname.tsv, embedded unchanged; rule keyName and the host keys of
// targets.hostLayout, targets/kanata.md §2).
package keyname

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed kanata-default-keyname.tsv
var table string

// SpecCommit is the kbl-spec revision (release tag or commit) whose file the embedded table equals.
const SpecCommit = "7dffaaaaa4156a9770530c18b8665d8bd2e6dcb2"

// Row is one row of the table.
type Row struct {
	Position, Name string
}

// Rows are the table's rows in file order.
var Rows = parse(table)

var byPosition = map[string]Row{}

func init() {
	for _, r := range Rows {
		byPosition[r.Position] = r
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
		if len(f) < 3 {
			panic(fmt.Sprintf("keyname: malformed row %q", line))
		}
		rows = append(rows, Row{Position: f[0], Name: f[1]})
	}
	return rows
}

// ForPosition returns the row of a position name.
func ForPosition(p string) (Row, bool) {
	r, ok := byPosition[p]
	return r, ok
}
