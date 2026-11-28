package kmn

import (
	"encoding/xml"
	"io"
	"strings"

	"github.com/yakbd/yakbd-cli/loss"
)

// Package is what the importer needs of a Keyman package source (.kps): its keyboards with their languages.
type Package struct {
	Name      string
	Keyboards []PackageKeyboard
}

// PackageKeyboard is one <Keyboard> of a package.
type PackageKeyboard struct {
	Name      string
	ID        string
	Version   string
	Languages []string // BCP 47 tags, in order
}

type kpsXML struct {
	Info struct {
		Name string `xml:"Name"`
	} `xml:"Info"`
	Keyboards struct {
		Keyboard []struct {
			Name      string `xml:"Name"`
			ID        string `xml:"ID"`
			Version   string `xml:"Version"`
			Languages struct {
				Language []struct {
					ID string `xml:"ID,attr"`
				} `xml:"Language"`
			} `xml:"Languages"`
		} `xml:"Keyboard"`
	} `xml:"Keyboards"`
}

// ReadPackage reads the keyboards of a package source. A file that is not a package (or has no keyboard) is
// kmn.malformed.
func ReadPackage(b []byte, name string) (*Package, *loss.Report) {
	r := &loss.Report{}
	if len(b) > maxSize {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "the package source is larger than %d bytes", maxSize)
		return nil, r
	}
	text, ok := decode(b)
	if !ok {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "the package source is not UTF-8 or UTF-16 text")
		return nil, r
	}
	var x kpsXML
	d := xml.NewDecoder(strings.NewReader(text))
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil } // already decoded
	if err := d.Decode(&x); err != nil {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "not a package source: %v", err)
		return nil, r
	}
	p := &Package{Name: strings.TrimSpace(x.Info.Name)}
	for _, k := range x.Keyboards.Keyboard {
		pk := PackageKeyboard{Name: strings.TrimSpace(k.Name), ID: strings.TrimSpace(k.ID), Version: strings.TrimSpace(k.Version)}
		for _, l := range k.Languages.Language {
			if id := strings.TrimSpace(l.ID); id != "" {
				pk.Languages = append(pk.Languages, id)
			}
		}
		if pk.ID == "" || strings.ContainsAny(pk.ID, `/\.`) {
			r.Errorf("kmn.malformed", loss.Where{File: name}, "a keyboard without a valid ID (%q)", pk.ID)
			return nil, r
		}
		p.Keyboards = append(p.Keyboards, pk)
	}
	if len(p.Keyboards) == 0 {
		r.Errorf("kmn.malformed", loss.Where{File: name}, "the package source lists no keyboard")
		return nil, r
	}
	return p, r
}
