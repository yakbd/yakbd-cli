package keyman

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
)

// KMC runs Keyman's compiler. The command line uses Exec; tests use a fake.
type KMC interface {
	// Version is what `kmc --version` prints.
	Version() (string, error)
	// Build runs `kmc build --no-error-reporting <src> --out-file <out>` in dir and returns what kmc printed.
	Build(dir, src, out string) (string, error)
}

// Exec is kmc as a program.
type Exec struct{ Path string }

// Version runs kmc --version.
func (e Exec) Version() (string, error) {
	out, err := exec.Command(e.Path, "--version").Output()
	return strings.TrimSpace(string(out)), err
}

// Build runs kmc build.
func (e Exec) Build(dir, src, out string) (string, error) {
	c := exec.Command(e.Path, BuildArgs(src, out)...)
	c.Dir = dir
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	err := c.Run()
	return buf.String(), err
}

// BuildArgs are the arguments of one kmc build (no error reports leave the machine).
func BuildArgs(src, out string) []string {
	return []string{"build", "--no-error-reporting", src, "--out-file", out}
}

// Step is one kmc build in the package folder: a source and the files kmc writes from it (the first is the
// --out-file).
type Step struct {
	Src  string
	Outs []string
}

// Steps are the two builds of a route A package: the keyboard, then the package.
func (r *Result) Steps() []Step {
	return []Step{{r.XMLPath(), []string{r.KMXPath(), r.KVKPath()}}, {r.KPSPath(), []string{r.KMPPath()}}}
}

// Commands are the kmc command lines of steps, run in the package folder.
func Commands(steps []Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, "kmc "+strings.Join(BuildArgs(s.Src, s.Outs[0]), " "))
	}
	return out
}

// Built is what kmc made, by path inside the package folder, and the messages it printed that are not errors.
type Built struct {
	Files    map[string][]byte
	Messages []string
}

var reMessage = regexp.MustCompile(`\b(fatal|error|warn|hint) (KM[0-9A-F]{5})\b`)

// Compile builds a route A package with kmc (Run on its sources and steps).
func Compile(res *Result, k KMC, r *loss.Report) *Built {
	return Run(k, res.Pins.KMCVersion, map[string][]byte{res.XMLPath(): res.XML, res.KPSPath(): res.KPS}, res.Steps(), r)
}

// Run writes sources (by path inside the package folder) into a temporary folder, runs the kmc steps there and
// returns what they wrote. A failure is a keyman.compilerRejected entry (fatal) with kmc's error messages; a kmc of
// another version than kmcVersion (empty: rule kmcVersion) a keyman.kmcVersionUntested warning (targets/keyman.md
// §5, §6).
func Run(k KMC, kmcVersion string, sources map[string][]byte, steps []Step, r *loss.Report) *Built {
	want := kmcVersion
	if want == "" {
		want = DefaultKMCVersion
		r.Append(loss.Entry{Class: loss.Defaulted, Severity: loss.Accepted, Code: "keymanDefault.kmcVersion",
			Where: loss.Where{Path: "/targets/keyman/kmcVersion"}, Detail: map[string]any{"value": want},
			Message: "kmc version tested: " + want})
	}
	got, err := k.Version()
	if err != nil {
		reject(r, fmt.Sprintf("kmc --version: %v", err), nil)
		return nil
	}
	if got != want {
		r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Warning, Code: "keyman.kmcVersionUntested",
			Where: loss.Where{Path: "/targets/keyman/kmcVersion"}, Detail: map[string]any{"kmc": got, "tested": want},
			Message: fmt.Sprintf("kmc %s runs; the layout was tested with %s", got, want)})
	}
	tmp, err := os.MkdirTemp("", "yakbd-keyman-")
	if err != nil {
		reject(r, err.Error(), nil)
		return nil
	}
	defer os.RemoveAll(tmp)
	for p, data := range sources {
		f := filepath.Join(tmp, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			reject(r, err.Error(), nil)
			return nil
		}
		if err := os.WriteFile(f, data, 0o644); err != nil {
			reject(r, err.Error(), nil)
			return nil
		}
	}
	built := &Built{Files: map[string][]byte{}}
	for _, s := range steps {
		out, err := k.Build(tmp, s.Src, s.Outs[0])
		var errs []string
		for _, ln := range strings.Split(out, "\n") {
			ln = strings.TrimSpace(ln)
			m := reMessage.FindStringSubmatch(ln)
			if m == nil {
				continue
			}
			if m[1] == "error" || m[1] == "fatal" {
				errs = append(errs, ln)
			} else {
				built.Messages = append(built.Messages, ln)
			}
		}
		for _, p := range s.Outs {
			data, rerr := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(p)))
			if rerr != nil {
				if err == nil && len(errs) == 0 {
					errs = append(errs, "kmc wrote no "+p)
				}
				continue
			}
			built.Files[p] = data
		}
		if err != nil || len(errs) > 0 {
			msg := "kmc build " + s.Src + " failed"
			if err != nil {
				msg += ": " + err.Error()
			}
			reject(r, msg, errs)
			return nil
		}
	}
	return built
}

func reject(r *loss.Report, msg string, errs []string) {
	d := map[string]any{}
	if len(errs) > 0 {
		d["messages"] = errs
		msg += ": " + strings.Join(errs, "; ")
	}
	r.Append(loss.Entry{Class: loss.Loss, Severity: loss.Error, Code: "keyman.compilerRejected", Where: loss.Where{},
		Detail: d, Message: msg})
}
