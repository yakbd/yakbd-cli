// Package chromeos is the ChromeOS target behind the command line's target interface (package target): compile
// (the extension folder: manifest.json, the fixed runtime background.js and the layout's data layout.js),
// installer (the same files as a zip), pin and validate's build check (kbl-spec targets/chromeos.md). The build
// itself is target/chromeos/build, the runtime target/chromeos/runtime.
package chromeos

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"path/filepath"
	"time"

	"github.com/yakbd/yakbd-cli/target"
	"github.com/yakbd/yakbd-cli/target/chromeos/build"
	"github.com/yakbd/yakbd-cli/target/chromeos/runtime"
)

// Target is the ChromeOS target.
type Target struct{}

// Name is "chromeos".
func (Target) Name() string { return "chromeos" }

// DefaultsKind is "chromeosDefault".
func (Target) DefaultsKind() string { return "chromeosDefault" }

// Command returns compile, installer, pin and validate.
func (Target) Command(name string, fs *flag.FlagSet) target.Command {
	switch name {
	case "compile":
		c := &compileCmd{}
		c.out = fs.String("o", ".", "output directory: the extension is written to <dir>/<engineId>/")
		c.expect = fs.Bool("emit-expectations", false, "also write <dir>/expect.tsv: what the layout types, for tools/chromeos-check")
		c.max = fs.Int("max-expectations", 0, "with -emit-expectations: at most this many lines (0: all)")
		return c
	case "installer":
		c := &installerCmd{}
		c.out = fs.String("o", "", "output file (default <engineId>.zip), or an existing directory to write that file into")
		return c
	case "pin":
		return pinCmd{}
	case "validate":
		return validateCmd{}
	}
	return nil
}

// File is one file of the extension, its path relative to the extension's folder.
type File struct {
	Path string
	Data []byte
}

type manifest struct {
	ManifestVersion int               `json:"manifest_version"`
	Name            string            `json:"name"`
	Version         string            `json:"version"`
	Description     string            `json:"description"`
	MinimumChrome   string            `json:"minimum_chrome_version"`
	Permissions     []string          `json:"permissions"`
	Background      map[string]string `json:"background"`
	InputComponents []inputComponent  `json:"input_components"`
}

type inputComponent struct {
	Name     string   `json:"name"`
	ID       string   `json:"id"`
	Language []string `json:"language"`
	Layouts  []string `json:"layouts"`
}

func marshal(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Files are the extension's files (targets/chromeos.md §5).
func Files(res *build.Result) []File {
	p := res.Pins
	m := manifest{ManifestVersion: 3, Name: p.Name, Version: p.Version, Description: p.Description, MinimumChrome: "111",
		Permissions: []string{"input", "storage"}, Background: map[string]string{"service_worker": "background.js"},
		InputComponents: []inputComponent{{Name: p.Name, ID: p.EngineID, Language: []string{p.Language}, Layouts: []string{p.SystemLayout}}}}
	var data bytes.Buffer
	data.WriteString("// The layout's data for the yakbd ChromeOS runtime (background.js), written by yakbd compile -target chromeos.\nself.YAKBD_LAYOUT = ")
	d := marshal(res.Data)
	data.Write(bytes.TrimRight(d, "\n"))
	data.WriteString(";\n")
	return []File{
		{Path: "manifest.json", Data: marshal(m)},
		{Path: "background.js", Data: runtime.Background},
		{Path: "layout.js", Data: data.Bytes()},
	}
}

// Zip is the extension as a zip with the files at its root (what the Chrome Web Store takes); the same bytes on
// every build.
func Zip(res *build.Result) ([]byte, error) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range Files(res) {
		h := &zip.FileHeader{Name: f.Path, Method: zip.Deflate, Modified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		h.SetMode(0o644)
		fw, err := w.CreateHeader(h)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

type compileCmd struct {
	out    *string
	expect *bool
	max    *int
}

func (c *compileCmd) Check() error {
	if *c.max < 0 {
		return fmt.Errorf("-max-expectations must not be negative")
	}
	return nil
}

func (c *compileCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	out := &target.Result{}
	dir := filepath.Join(*c.out, res.Pins.EngineID)
	for _, f := range Files(res) {
		p := filepath.Join(dir, f.Path)
		out.Files = append(out.Files, target.File{Path: p, Data: f.Data, MkDir: true, Line: "chromeos\t" + p})
	}
	if *c.expect {
		p := filepath.Join(*c.out, "expect.tsv")
		out.Files = append(out.Files, target.File{Path: p, Data: FormatExpectations(Expectations(j.Layout, res, *c.max)), MkDir: true,
			Line: "expectations\t" + p})
	}
	return out
}

type installerCmd struct{ out *string }

func (c *installerCmd) Check() error { return nil }

func (c *installerCmd) Run(j *target.Job) *target.Result {
	res, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	if res == nil {
		return nil
	}
	data, err := Zip(res)
	if err != nil {
		return &target.Result{Fail: err.Error()}
	}
	p := target.OutFile(*c.out, res.Pins.EngineID+".zip")
	return &target.Result{Files: []target.File{{Path: p, Data: data,
		Line: fmt.Sprintf("%s\t%d bytes\tmanifest.json, background.js, layout.js (load unpacked or upload to the Chrome Web Store)", p, len(data))}}}
}

type pinCmd struct{}

func (pinCmd) Check() error { return nil }

// Run writes every ChromeOS default into the layout; the command line's policy is not applied.
func (pinCmd) Run(j *target.Job) *target.Result {
	pinned, pr := build.Pin(j.Layout, build.Options{})
	j.Report.Merge(pr)
	if pinned == nil {
		return nil
	}
	return &target.Result{Layout: pinned}
}

type validateCmd struct{}

func (validateCmd) Check() error { return nil }

// Run builds the layout for ChromeOS without writing anything: the build's report.
func (validateCmd) Run(j *target.Job) *target.Result {
	_, br := build.Build(j.Layout, build.Options{Policy: j.Policy})
	j.Report.Merge(br)
	return nil
}

// Output: compile writes the extension into a folder, installer a .zip.
func (Target) Output(command string) target.Output {
	switch command {
	case "compile":
		return target.Dir
	case "installer":
		return target.FileOutput("<engineId>.zip", ".zip")
	}
	return target.Output{}
}
