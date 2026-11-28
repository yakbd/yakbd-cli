package keyman

import (
	"strings"

	"github.com/yakbd/yakbd-cli/model"
)

// Package is what a package source (.kps) says: one keyboard, its files, and the package's description
// (targets/keyman.md §5). Route B (a .kmn source) fills one too.
type Package struct {
	Name, Version, Copyright, Author, Description string
	// KMCVersion is written as the package's KeymanDeveloperVersion.
	KMCVersion string
	KeyboardID string
	Languages  []string
	// Files are the package's files, relative to the .kps (../build/<id>.kmx, ...).
	Files []string
}

func packageOf(l *model.Layout, res *Result) Package {
	var authors []string
	for _, a := range l.Metadata.Authors {
		authors = append(authors, a.Name)
	}
	kv := res.Pins.KMCVersion
	if kv == "" {
		kv = DefaultKMCVersion
	}
	return Package{Name: res.Pins.Name, Version: res.Pins.Version, Copyright: res.Pins.Copyright,
		Author: strings.Join(authors, ", "), Description: l.Metadata.Description, KMCVersion: kv,
		KeyboardID: res.Pins.KeyboardID, Languages: res.Pins.Languages,
		Files: []string{"../" + res.KMXPath(), "../" + res.KVKPath()}}
}

// KPS writes a package source.
func KPS(p Package) []byte {
	var b strings.Builder
	line := func(indent int, s string) {
		b.WriteString(strings.Repeat("  ", indent))
		b.WriteString(s)
		b.WriteString("\n")
	}
	elem := func(indent int, name, text string, url bool) {
		a := ""
		if url {
			a = ` URL=""`
		}
		line(indent, "<"+name+a+">"+esc(text)+"</"+name+">")
	}
	line(0, `<?xml version="1.0" encoding="utf-8"?>`)
	line(0, "<Package>")
	line(1, "<System>")
	elem(2, "KeymanDeveloperVersion", p.KMCVersion, false)
	elem(2, "FileVersion", "7.0", false)
	line(1, "</System>")
	line(1, "<Info>")
	elem(2, "Name", p.Name, true)
	elem(2, "Version", p.Version, true)
	if p.Copyright != "" {
		elem(2, "Copyright", p.Copyright, true)
	}
	if p.Author != "" {
		elem(2, "Author", p.Author, true)
	}
	if p.Description != "" {
		elem(2, "Description", p.Description, true)
	}
	line(1, "</Info>")
	line(1, "<Files>")
	for _, f := range p.Files {
		line(2, "<File>")
		// kmc reads either separator; the backslash is what Keyman's own projects write.
		elem(3, "Name", strings.ReplaceAll(f, "/", `\`), false)
		line(2, "</File>")
	}
	line(1, "</Files>")
	line(1, "<Keyboards>")
	line(2, "<Keyboard>")
	elem(3, "Name", p.Name, false)
	elem(3, "ID", p.KeyboardID, false)
	elem(3, "Version", p.Version, false)
	line(3, "<Languages>")
	for _, t := range p.Languages {
		line(4, `<Language ID="`+esc(t)+`">`+esc(t)+"</Language>")
	}
	line(3, "</Languages>")
	line(2, "</Keyboard>")
	line(1, "</Keyboards>")
	line(0, "</Package>")
	return []byte(b.String())
}

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func esc(s string) string { return escaper.Replace(s) }
