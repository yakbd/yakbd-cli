package dofkbl

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"
)

// The position tables of targets/dof.md §2, embedded unchanged from the kbl spec.
var (
	//go:embed dof-ansi-cell.tsv
	ansiTable string
	//go:embed dof-iso-cell.tsv
	isoTable string
	//go:embed dof-ortho-cell.tsv
	orthoTable string
)

// SpecCommit is the kbl-spec commit whose files the embedded tables equal.
const SpecCommit = "5d646381c5d875c7aa621a23a6cf0ffe8b01c22f"

// Cell is a row and column, counted from 0.
type Cell struct{ Row, Col int }

// Table is one position table: each position's cell on the board and its finger (rule finger).
type Table struct {
	Name   string // the file name, for messages
	cellOf map[string]Cell
	finger map[string]string
	at     map[Cell]string
}

// CellOf returns the board cell of a position.
func (t *Table) CellOf(p string) (Cell, bool) { c, ok := t.cellOf[p]; return c, ok }

// At returns the position of a board cell, "" for none.
func (t *Table) At(c Cell) string { return t.at[c] }

// Finger returns the finger column of a position, "" for a position the table does not list.
func (t *Table) Finger(p string) string { return t.finger[p] }

var (
	ansi  = parseTable("dof-ansi-cell.tsv", ansiTable)
	iso   = parseTable("dof-iso-cell.tsv", isoTable)
	ortho = parseTable("dof-ortho-cell.tsv", orthoTable)
)

// TableFor returns the position table of a board (targets/dof.md §2): ansi, iso, or ortho for every other board.
func TableFor(board string) *Table {
	switch board {
	case "ansi":
		return ansi
	case "iso":
		return iso
	}
	return ortho
}

func parseTable(name, data string) *Table {
	t := &Table{Name: name, cellOf: map[string]Cell{}, finger: map[string]string{}, at: map[Cell]string{}}
	header := true
	for _, line := range strings.Split(data, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if header {
			header = false
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 3 {
			panic(fmt.Sprintf("dofkbl: %s: bad row %q", name, line))
		}
		rc := strings.Fields(f[1])
		if len(rc) != 2 {
			panic(fmt.Sprintf("dofkbl: %s: bad cell %q", name, f[1]))
		}
		r, err1 := strconv.Atoi(rc[0])
		c, err2 := strconv.Atoi(rc[1])
		if err1 != nil || err2 != nil {
			panic(fmt.Sprintf("dofkbl: %s: bad cell %q", name, f[1]))
		}
		t.cellOf[f[0]] = Cell{r, c}
		t.finger[f[0]] = f[2]
		t.at[Cell{r, c}] = f[0]
	}
	return t
}
