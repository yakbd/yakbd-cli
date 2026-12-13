package wincheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/format/cldr"
	"github.com/yakbd/yakbd-cli/format/kbljson"
	"github.com/yakbd/yakbd-cli/model"
)

// WithWindows returns a layout file of path that adds the windows output (SPEC §16): a .kbl.json or CLDR XML file
// without targets.windows is written into dir as <name>.kbl.json with the member added, as a person adds it before a
// Windows build; any other file (a .klc adds windows when read) is returned as it is.
func WithWindows(path, dir string) (string, error) {
	low := strings.ToLower(path)
	if !strings.HasSuffix(low, ".kbl.json") && !strings.HasSuffix(low, ".xml") {
		return path, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var l *model.Layout
	var r interface{ Summary() string }
	if strings.HasSuffix(low, ".xml") {
		l2, r2 := cldr.ReadIn(b, filepath.Base(path), filepath.Dir(path))
		l, r = l2, r2
	} else {
		l2, r2 := kbljson.Read(b, filepath.Base(path))
		l, r = l2, r2
	}
	if l == nil {
		return "", fmt.Errorf("%s: %s", path, r.Summary())
	}
	if l.Adds("windows") {
		return path, nil
	}
	l.Add("windows")
	out, wr := kbljson.Write(l)
	if out == nil {
		return "", fmt.Errorf("%s: %s", path, wr.Summary())
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(path), ".kbl.json"), ".xml")
	p := filepath.Join(dir, name+".kbl.json")
	return p, os.WriteFile(p, out, 0o644)
}
