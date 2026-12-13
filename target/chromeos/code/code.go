// Package code is the position table of the ChromeOS target: the DOM KeyboardEvent code of each position name
// (kbl-spec targets/chromeos-default-code.tsv, embedded unchanged; rule code of targets/chromeos.md).
package code

import (
	_ "embed"
	"fmt"
	"strings"
)

//go:embed chromeos-default-code.tsv
var table string

// SpecCommit is the kbl-spec revision (release tag) whose file the embedded table equals.
const SpecCommit = "19175e411a70e1e423149f76b444fc074dd00641"

// Row is one row of the table.
type Row struct {
	Position string
	Code     string
}

// Rows are the table's rows in file order.
var Rows = parse(table)

var byPos = func() map[string]Row {
	m := map[string]Row{}
	for _, r := range Rows {
		m[r.Position] = r
	}
	return m
}()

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
		if len(f) != 3 {
			panic(fmt.Sprintf("code: malformed row %q", line))
		}
		rows = append(rows, Row{Position: f[0], Code: f[1]})
	}
	return rows
}

// ForPosition returns the row of a position.
func ForPosition(pos string) (Row, bool) { r, ok := byPos[pos]; return r, ok }
