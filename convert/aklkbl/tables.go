package aklkbl

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

// The position table of targets/akl.md §2, embedded unchanged from the kbl spec.
//
//go:embed akl-default-cell.tsv
var tableData string

// SpecCommit is the kbl-spec commit whose file the embedded table equals.
const SpecCommit = "5d646381c5d875c7aa621a23a6cf0ffe8b01c22f"

// Cell is a row (number, top, home, bottom, leftThumb, rightThumb) and a column counted from 0.
type Cell struct {
	Row string
	Col int
}

var (
	cellOf   = map[string]Cell{}
	fingerOf = map[string]string{}
	at       = map[Cell]string{}
)

func init() {
	header := true
	for _, line := range strings.Split(tableData, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if header {
			header = false
			continue
		}
		f := strings.Split(line, "\t")
		rc := strings.Fields(f[1])
		if len(f) < 3 || len(rc) != 2 {
			panic(fmt.Sprintf("aklkbl: bad row %q", line))
		}
		c, err := strconv.Atoi(rc[1])
		if err != nil {
			panic(fmt.Sprintf("aklkbl: bad cell %q", f[1]))
		}
		cellOf[f[0]] = Cell{rc[0], c}
		fingerOf[f[0]] = f[2]
		at[Cell{rc[0], c}] = f[0]
	}
}

// positionAt returns the position of a cell: the table's, ThumbLeft<n+1> / ThumbRight<n+1> for thumb cells, ""
// for none.
func positionAt(c Cell) string {
	switch c.Row {
	case "leftThumb":
		return fmt.Sprintf("ThumbLeft%d", c.Col+1)
	case "rightThumb":
		return fmt.Sprintf("ThumbRight%d", c.Col+1)
	}
	return at[c]
}

// tableCell returns the cell rule cells gives a position: the table's, or the thumb cell of ThumbLeft<n> /
// ThumbRight<n>.
func tableCell(p string) (Cell, bool) {
	if c, ok := cellOf[p]; ok {
		return c, true
	}
	for _, t := range []struct{ prefix, row string }{{"ThumbLeft", "leftThumb"}, {"ThumbRight", "rightThumb"}} {
		if n, err := strconv.Atoi(strings.TrimPrefix(p, t.prefix)); strings.HasPrefix(p, t.prefix) && err == nil && n >= 1 && n <= 256 &&
			strconv.Itoa(n) == strings.TrimPrefix(p, t.prefix) {
			return Cell{t.row, n - 1}, true
		}
	}
	return Cell{}, false
}

// ruleFinger is rule finger of a position: the table's finger column; LT and RT for thumb positions.
func ruleFinger(p string) string {
	switch {
	case strings.HasPrefix(p, "ThumbLeft"):
		return "LT"
	case strings.HasPrefix(p, "ThumbRight"):
		return "RT"
	}
	return fingerOf[p]
}
