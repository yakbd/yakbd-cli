package setup

import (
	"errors"
	"fmt"
	"strings"
)

// The LANGID a layout is filed under (kbl targets/windows-install.md §6.1, D284). A file without
// registration.langId gives a payload without one; the installer then takes, on a fresh install, the LANGID
// property, else the session user's current input language. An installed product keeps its recorded LANGID.

// RecLangIDSource is the record value (uninstall entry) that says where the recorded LANGID came from.
const RecLangIDSource = "YakbdLangIdSource"

// Where a LANGID came from (the values of RecLangIDSource and of the internal LANGSOURCE property).
const (
	SourceFile     = "file"     // the file's registration.langId
	SourceProperty = "property" // LANGID=XXXX on the command line
	SourceKeyboard = "keyboard" // the session user's current input language at the start of the run
)

// ErrNoSessionUser is the keyboard reader's error when this process is not the session user's first process (an
// elevated copy, LocalSystem, another account): its keyboard means nothing for the user.
var ErrNoSessionUser = errors.New("no session user")

// LangInput is what the installer program knows when it chooses the LANGID.
type LangInput struct {
	// Property is LANGID=XXXX (upper case), "" when not given; in the elevated copy, the first process's choice.
	Property string
	// Locale and Source are the internal LOCALE and LANGSOURCE of the elevated copy, "" otherwise.
	Locale, Source string
	// Keyboard returns the session user's current input language as read at the start of the run (the low word of
	// GetKeyboardLayout of the foreground window's thread) and how it was read, for the log; ErrNoSessionUser
	// when this process may not use it.
	Keyboard func() (langID uint16, how string, err error)
	// Uninstall: take the installed LANGID without any check.
	Uninstall bool
}

// LangChoice is the outcome.
type LangChoice struct {
	LangID string // four hex digits, upper case
	Locale string // the tag of a per-user language (LangID 0C00 from a transient LANGID), else ""
	Source string // SourceFile, SourceProperty or SourceKeyboard
	// Installed is set when the LANGID is the installed product's record (upgrade, repair, uninstall, a second
	// user).
	Installed bool
	// How says, for the log, how the keyboard was read.
	How string
}

// transient reports whether id is one of the LANGIDs Windows hands out per user for a language without an LCID
// (0x2000 to 0x4C00 in steps of 0x400; inst §6).
func transient(id uint16) bool { return id >= 0x2000 && id <= 0x4C00 && id%0x400 == 0 }

// unusable reports whether a LANGID cannot file a layout: unspecified (0000), the custom placeholders 1000 and
// 1400, or transient (inst §6; the build refuses the same values in a file).
func unusable(id uint16) bool { return id == 0 || id == 0x1000 || id == 0x1400 || transient(id) }

const noKeyboardMsg = "Could not tell your keyboard language. Switch to the keyboard you want this layout for and run the installer again, or run it with LANGID=XXXX. Nothing was changed."

// ChooseLangID decides the LANGID of this run and puts it into the manifest (Layout.LangID, and Layout.LocaleName
// for a per-user language), so that every later step reads it from there. It changes nothing on the machine. For an
// uninstall it only fills in the record's LANGID.
func (s *Setup) ChooseLangID(in LangInput) (*LangChoice, error) {
	m := s.m()
	prop := strings.ToUpper(in.Property)
	// A payload without a LANGID carries the custom-language values only for a choice of 0C00 (kbl
	// targets/windows-install.md §6.1); for any other LANGID they are not written.
	fromPayload := m.Layout.LangID == ""
	defer func() {
		if fromPayload && !strings.EqualFold(m.Layout.LangID, "0C00") {
			m.Layout.LocaleName, m.Layout.CustomLanguageName = "", ""
		}
	}()
	if klid, src, ok := s.installedKLID(); ok {
		// Upgrade, repair, uninstall, or a second user: the installed KLID's LANGID wins; nothing is chosen again.
		lang := strings.ToUpper(klid[4:])
		if !in.Uninstall {
			if prop != "" && prop != lang {
				return nil, fail(ExitFailed, "The installed layout is filed under LANGID %s; this run asks for %s. Uninstall it first. Nothing was changed.", lang, prop)
			}
			if m.Layout.LangID != "" && !strings.EqualFold(m.Layout.LangID, lang) && prop == "" {
				return nil, fail(ExitFailed, "The installed layout (KLID %s) is filed under another language than this installer's (%s). Uninstall it first. Nothing was changed.", klid, m.Layout.LangID)
			}
		}
		m.Layout.LangID = lang
		if lang == "0C00" {
			if t := s.values(klidKey(klid))["layout locale name"].Str; validTag(t) {
				m.Layout.LocaleName = t
			}
		}
		s.langSource = src
		s.logf("LANGID %s: from the installed KLID %s (first chosen from %s)", lang, klid, src)
		return &LangChoice{LangID: lang, Locale: m.Layout.LocaleName, Source: src, Installed: true}, nil
	}
	if in.Uninstall {
		return &LangChoice{LangID: strings.ToUpper(m.Layout.LangID), Source: SourceFile}, nil
	}

	c := &LangChoice{}
	switch {
	case prop != "":
		id := hex16(prop)
		if unusable(id) {
			return nil, fail(ExitFailed, "LANGID=%s cannot file a keyboard layout (an unspecified or per-user LANGID). Nothing was changed.", prop)
		}
		if m.Layout.KLID != "" && !strings.EqualFold(m.Layout.KLID[4:], prop) {
			return nil, fail(ExitFailed, "LANGID=%s differs from the layout's fixed KLID %s. Nothing was changed.", prop, m.Layout.KLID)
		}
		if m.Layout.LangID != "" && !strings.EqualFold(m.Layout.LangID, prop) {
			s.logf("LANGID=%s replaces the file's %s", prop, m.Layout.LangID)
		}
		c.LangID, c.Source = prop, SourceProperty
		if in.Source != "" {
			c.Source = in.Source // the first process's choice, passed on
		}
		if prop == "0C00" && in.Locale != "" {
			c.Locale = in.Locale
		}
	case m.Layout.LangID != "":
		c.LangID, c.Source = strings.ToUpper(m.Layout.LangID), SourceFile
	default:
		if in.Keyboard == nil {
			return nil, fail(ExitFailed, "The language is not known: build the installer from a file with targets.windows.registration.langId, or run it with LANGID=XXXX. Nothing was changed.")
		}
		id, how, err := in.Keyboard()
		c.How = how
		switch {
		case errors.Is(err, ErrNoSessionUser):
			return nil, fail(ExitFailed, "The language is not known: build the installer from a file with targets.windows.registration.langId, or run it with LANGID=XXXX. Nothing was changed.")
		case err != nil:
			s.logf("keyboard language: %v", err)
			return nil, fail(ExitFailed, "%s", noKeyboardMsg)
		}
		c.Source = SourceKeyboard
		switch {
		case transient(id):
			tag := s.transientTag(id)
			if tag == "" {
				s.logf("keyboard language: transient LANGID %04X, but no language of the user has it", id)
				return nil, fail(ExitFailed, "%s", noKeyboardMsg)
			}
			c.LangID, c.Locale = "0C00", tag
		case unusable(id) || id == 0x0C00:
			s.logf("keyboard language: LANGID %04X (%s) cannot file a layout", id, how)
			return nil, fail(ExitFailed, "%s", noKeyboardMsg)
		default:
			c.LangID = fmt.Sprintf("%04X", id)
		}
	}
	m.Layout.LangID = c.LangID
	if c.Locale != "" {
		m.Layout.LocaleName = c.Locale
	} else if c.LangID == "0C00" {
		c.Locale = m.Layout.LocaleName
	}
	s.langSource = c.Source
	return c, nil
}

// transientTag finds the language of this process's user whose transient LANGID is id (User Profile\<tag>
// TransientLangId, inst §6).
func (s *Setup) transientTag(id uint16) string {
	sid, _ := s.Sys.UserSID()
	up := userProfile(sid)
	tags, _ := s.Sys.SubKeys(up)
	for _, t := range tags {
		if v, ok := s.values(up + `\` + t)["transientlangid"]; ok && v.Type == RegDWORD && uint16(v.DWord) == id && validTag(t) {
			return t
		}
	}
	return ""
}

// installedKLID is the installed product's KLID (the record's, else a KLID that carries the product code) and
// where its LANGID came from (RecLangIDSource; "file" for an install that did not record it).
func (s *Setup) installedKLID() (klid, source string, ok bool) {
	if rec, found := s.readRecord(); found && len(rec.klid) == 8 {
		src := s.values(s.arpKey())[strings.ToLower(RecLangIDSource)].Str
		if src == "" {
			src = SourceFile
		}
		return strings.ToLower(rec.klid), src, true
	}
	ks, _ := s.scanKLIDs()
	for _, k := range ks {
		if strings.EqualFold(k.product, s.m().Product.Code) && len(k.name) == 8 {
			return strings.ToLower(k.name), SourceFile, true
		}
	}
	return "", "", false
}
