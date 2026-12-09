// Package kbdgen reads and writes kbdgen bundles (a `.kbdgen` folder of Divvun kbdgen: project.yaml,
// targets/<target>.yaml, layouts/<tag>.yaml, resources/) as YAML node trees, with a YAML reader and writer of its
// own for the subset the bundles use. What the members mean, and how they map to `.kbl.json`, is
// convert/kbdgenkbl (kbl-spec coverage/kbdgen.md, kbdgen 3.0.0-beta.5 at commit 7a93e95). docs/kbdgen.md.
package kbdgen

import (
	"errors"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// Bundle is the files of a kbdgen bundle, each parsed.
type Bundle struct {
	Project *Node
	// Targets are the files targets/<name>.yaml by name ("android", "ios", "macos", "windows", "chrome").
	Targets map[string]*Node
	// Layouts are the files layouts/<tag>.yaml, in the order of their tags.
	Layouts []*LayoutFile
	// Resources are the files under resources/, as paths inside the bundle (never read).
	Resources []string
	// Skipped are the entries left out because they hold YAML outside the subset (ParseSkipping), each with its file.
	Skipped []*FileError
}

// LayoutFile is one layout file.
type LayoutFile struct {
	Tag  string // the file name without .yaml: kbdgen's language tag of the layout
	Node *Node
}

// FileError is an error of one file of a bundle.
type FileError struct {
	File string // the path inside the bundle
	Err  error
}

func (e *FileError) Error() string { return e.File + ": " + e.Err.Error() }

// Line returns the line of a syntax error, 0 when it has none.
func (e *FileError) Line() int {
	var se *SyntaxError
	if errors.As(e.Err, &se) {
		return se.Line
	}
	return 0
}

// Read reads a bundle from a folder (os.DirFS of the .kbdgen folder). It refuses a bundle without project.yaml or
// layouts/, and a file that is not valid YAML; the error is a *FileError. Entries outside the YAML subset are left
// out and listed in Skipped.
func Read(fsys fs.FS) (*Bundle, error) {
	b := &Bundle{Targets: map[string]*Node{}}
	var err error
	if b.Project, err = b.readYAML(fsys, "project.yaml"); err != nil {
		return nil, err
	}
	names, err := yamlFiles(fsys, "layouts")
	if err != nil {
		return nil, &FileError{"layouts", err}
	}
	for _, n := range names {
		node, err := b.readYAML(fsys, "layouts/"+n)
		if err != nil {
			return nil, err
		}
		b.Layouts = append(b.Layouts, &LayoutFile{Tag: strings.TrimSuffix(n, ".yaml"), Node: node})
	}
	if names, err := yamlFiles(fsys, "targets"); err == nil {
		for _, n := range names {
			node, err := b.readYAML(fsys, "targets/"+n)
			if err != nil {
				return nil, err
			}
			b.Targets[strings.TrimSuffix(n, ".yaml")] = node
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, &FileError{"targets", err}
	}
	_ = fs.WalkDir(fsys, "resources", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b.Resources = append(b.Resources, p)
		}
		return nil
	})
	return b, nil
}

func (b *Bundle) readYAML(fsys fs.FS, name string) (*Node, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, &FileError{name, err}
	}
	n, skipped, err := ParseSkipping(data)
	if err != nil {
		return nil, &FileError{name, err}
	}
	for _, s := range skipped {
		b.Skipped = append(b.Skipped, &FileError{name, s})
	}
	if n.Kind != Map {
		return nil, &FileError{name, errors.New("the file is not a mapping")}
	}
	return n, nil
}

// yamlFiles lists the *.yaml files of a folder, sorted.
func yamlFiles(fsys fs.FS, dir string) ([]string, error) {
	ents, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && path.Ext(e.Name()) == ".yaml" {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// Files returns the files of a bundle as paths inside the bundle folder and their contents.
func (b *Bundle) Files() map[string][]byte {
	out := map[string][]byte{"project.yaml": Marshal(b.Project)}
	for n, t := range b.Targets {
		out["targets/"+n+".yaml"] = Marshal(t)
	}
	for _, l := range b.Layouts {
		out["layouts/"+l.Tag+".yaml"] = Marshal(l.Node)
	}
	return out
}
