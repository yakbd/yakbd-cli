package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/yakbd/yakbd-cli/convert/kmnkbl"
	"github.com/yakbd/yakbd-cli/format/keymantouch"
	"github.com/yakbd/yakbd-cli/format/kmn"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/policy"
)

// inputDir is the folder of the file readLayout reads: a .kmn names its touch layout relative to it.
var inputDir string

// readKMN reads a Keyman source and the touch layout its &LAYOUTFILE names (next to it).
func readKMN(b []byte, name string) (*model.Layout, *loss.Report) {
	return readKMNWith(b, name, inputDir, kmnkbl.ImportOptions{})
}

func readKMNWith(b []byte, name, dir string, o kmnkbl.ImportOptions) (*model.Layout, *loss.Report) {
	f, r := kmn.Read(b, name)
	if f == nil || r.HasErrors() {
		return nil, r
	}
	if lf, ok := f.SystemText("LAYOUTFILE"); ok && lf != "" {
		p := filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(lf, `\`, "/")))
		tb, err := os.ReadFile(p)
		if err != nil {
			r.Lost(loss.Warning, "kmn.touchLayoutMissing", loss.Where{File: name},
				"the touch layout %s cannot be read: the layout has no touch sets", lf)
		} else {
			t, tr := keymantouch.Read(tb, filepath.Base(p))
			if t == nil || tr.HasErrors() {
				// a damaged touch layout is left out like a missing one: the hardware layout is still imported
				var why []string
				for _, e := range tr.Entries {
					if e.Severity == loss.Error {
						why = append(why, e.Message)
					}
				}
				r.Lost(loss.Warning, "kmn.touchLayoutMissing", loss.Where{File: name},
					"the touch layout %s cannot be read (%s): the layout has no touch sets", lf, strings.Join(why, "; "))
			} else {
				r.Merge(tr)
				o.Touch = t
			}
		}
	}
	l, ir := kmnkbl.FromKMN(f, name, o)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

// writeKMN writes a .kmn; with touch sets, the touch layout goes next to it as <base>.keyman-touch-layout.
func writeKMN(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	base := strings.TrimSuffix(filepath.Base(o.out), filepath.Ext(o.out))
	f, t, r := kmnkbl.ToKMN(l, kmnkbl.Options{ID: base})
	policy.Resolve(r, l, "keyman", o.extra)
	if t != nil && o.side != nil {
		*o.side = append(*o.side, sideFile{path: filepath.Join(filepath.Dir(o.out), base+".keyman-touch-layout"), data: keymantouch.Write(t)})
	}
	return kmn.Write(f, "Written by yakbd from "+l.Metadata.Name+" (kbl-spec coverage/kmn.md)."), r
}

func readKeymanTouch(b []byte, name string) (*model.Layout, *loss.Report) {
	t, r := keymantouch.Read(b, name)
	if t == nil || r.HasErrors() {
		return nil, r
	}
	l, ir := kmnkbl.FromTouch(t, name)
	r.Merge(ir)
	checked(l, r)
	return l, r
}

func writeKeymanTouch(l *model.Layout, o writeOptions) ([]byte, *loss.Report) {
	t, r := kmnkbl.ToTouch(l)
	policy.Resolve(r, l, "keyman", o.extra)
	if t == nil {
		return nil, r
	}
	return keymantouch.Write(t), r
}
