// Package keyname is the position table of the keyd target: the keyd key name of each position name (kbl-spec
// targets/keyd-default-keyname.tsv, embedded unchanged; rule keyName, targets/keyd.md §2), and its other name, which
// an import reads (coverage/keyd.md §2).
package keyname

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed keyd-default-keyname.tsv
var table string

// SpecCommit is the kbl-spec revision (release tag or commit) whose file the embedded table equals.
const SpecCommit = "27166a4e4a4f90c875c88345eac7e7a0ab053708"

// Row is one row of the table.
type Row struct {
	Position, Name, Alias string
}

// Rows are the table's rows in file order.
var Rows = parse(table)

var byPosition = map[string]Row{}
var byName = map[string]Row{}

func init() {
	for _, r := range Rows {
		byPosition[r.Position] = r
		byName[r.Name] = r
		if r.Alias != "" {
			byName[r.Alias] = r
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
			panic(fmt.Sprintf("keyname: malformed row %q", line))
		}
		rows = append(rows, Row{Position: f[0], Name: f[1], Alias: f[3]})
	}
	return rows
}

// ForPosition returns the row of a position name.
func ForPosition(p string) (Row, bool) {
	r, ok := byPosition[p]
	return r, ok
}

// ForName returns the row of a keyd key name or its other name ("apostrophe" or "'").
func ForName(n string) (Row, bool) {
	r, ok := byName[n]
	return r, ok
}

// Order is the place of a position in the table, len(Rows) for a position the table lacks.
func Order(p string) int {
	for i, r := range Rows {
		if r.Position == p {
			return i
		}
	}
	return len(Rows)
}
