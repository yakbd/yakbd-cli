package setup

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// The indicator icon (kbl targets.windows.indicatorIcon, targets/windows-install.md): the taskbar's input indicator
// and the Windows key + Space list show, for a layout a user has, the icon that
// HKU\<user>\Software\Microsoft\CTF\LayoutIcon\<LANGID>\<KLID> names with IconFile and IconIndex. Explorer reads the
// key when it starts (so the icon shows after signing out and in) and opens the file at every switch to the layout.
// Undocumented by Microsoft; measured in yakbd guest runs (2026-12-08).
//
// The installer writes the key wherever it adds the layout to a user's list (kbl targets/windows-install.md §7.2):
// the installing user's hive and, when §7.1 is applied, the Default profile and .DEFAULT (not S-1-5-19 and
// S-1-5-20). An upgrade or repair writes it again there with the new version's values, or deletes it when the version
// has no icon. Uninstall deletes the key in every loaded hive and the Default profile. LANGID is the one the hive
// lists the layout under (a per-user one for a 0C00 layout). A key or file that cannot be written is logged and
// named in the end message; it never fails the run (best effort).

// LayoutIconKey is the key below a user hive.
const LayoutIconKey = `Software\Microsoft\CTF\LayoutIcon`

// IconFileName is the file of placement "file", in the install folder (Program Files\YAKBD\<product code>), which
// the uninstall entry's program lives in, every upgrade and repair keeps, and uninstall deletes.
const IconFileName = "indicator.ico"

// iconFile is what IconFile (REG_EXPAND_SZ for both placements) holds for the manifest's icon; "" without an icon.
// Placement "dll": the layout DLL in System32 (one icon group, so index 0). Placement "file": the absolute path of
// the .ico, the same in every hive.
func (s *Setup) iconFile() (string, error) {
	ic := s.m().Layout.Icon
	switch {
	case ic == nil:
		return "", nil
	case ic.Placement == "file":
		dir, err := s.installDir()
		if err != nil {
			return "", err
		}
		return joinPath(dir, IconFileName), nil
	}
	return `%SystemRoot%\system32\` + s.m().Layout.File, nil
}

func layoutIconRoot(hive string) string { return Users + `\` + hive + `\` + LayoutIconKey }

// setIcon writes LayoutIcon\<lang>\<klid> into a hive for the manifest's icon, or deletes it when there is none.
func (s *Setup) setIcon(hive, lang, klid string) error {
	file, err := s.iconFile()
	if err != nil {
		return err
	}
	if file == "" {
		s.removeIcon(hive, klid)
		return nil
	}
	k := layoutIconRoot(hive) + `\` + strings.ToUpper(lang) + `\` + strings.ToLower(klid)
	if _, err := s.Sys.CreateKey(k); err != nil {
		return fmt.Errorf("cannot create %s: %v", k, err)
	}
	if err := s.Sys.SetString(k, "IconFile", file, true); err != nil {
		return fmt.Errorf("cannot write %s\\IconFile: %v", k, err)
	}
	if err := s.Sys.SetDWORD(k, "IconIndex", 0); err != nil {
		return fmt.Errorf("cannot write %s\\IconIndex: %v", k, err)
	}
	s.logf("indicator icon: %s = %s, 0", k, file)
	return nil
}

// removeIcon deletes LayoutIcon\<any LANGID>\<klid> in a hive, and a LANGID key it leaves empty.
func (s *Setup) removeIcon(hive, klid string) {
	root := layoutIconRoot(hive)
	langs, err := s.Sys.SubKeys(root)
	if err != nil {
		return
	}
	for _, l := range langs {
		subs, _ := s.Sys.SubKeys(root + `\` + l)
		for _, k := range subs {
			if strings.EqualFold(k, klid) {
				if err := s.Sys.DeleteKey(root + `\` + l + `\` + k); err == nil {
					s.logf("indicator icon: %s\\%s\\%s deleted", root, l, k)
				}
			}
		}
		s.deleteIfEmpty(root + `\` + l)
	}
}

// trySetIcon is setIcon whose failure is logged and remembered for the end message, never returned (§7.2).
func (s *Setup) trySetIcon(hive, lang, klid string) {
	if err := s.setIcon(hive, lang, klid); err != nil {
		s.logf("indicator icon: hive %s: %v", hive, err)
		s.iconFailed = true
	}
}

// iconPlace reports whether a §7.1 place gets the icon key: .DEFAULT and the Default profile, not S-1-5-19/20.
func iconPlace(hive string) bool { return strings.EqualFold(hive, ".DEFAULT") || ownHive(hive) }

// iconForUser writes the icon key again (upgrade, repair) in the hive of the user this process runs as, when that
// hive lists the layout: under each LANGID its User Profile lists the KLID with, else the KLID's own. The user's
// enabling (Enable) writes it too; this covers an upgrade that does not enable.
func (s *Setup) iconForUser(klid string) {
	sid, err := s.Sys.UserSID()
	if err != nil {
		return
	}
	r := s.refsIn(sid, map[string]bool{strings.ToLower(klid): true})
	if !r.refs {
		return
	}
	langs := map[string]bool{}
	for _, pv := range r.profileVals {
		v := pv[strings.IndexByte(pv, '\\')+1:]
		langs[strings.ToUpper(v[:strings.IndexByte(v, ':')])] = true
	}
	if len(langs) == 0 && len(klid) == 8 {
		langs[strings.ToUpper(klid[4:])] = true
	}
	s.removeIcon(sid, klid)
	for _, l := range sortedKeys(langs) {
		s.trySetIcon(sid, l, klid)
	}
}

// placeIconFile writes the .ico of placement "file" into the install folder, or deletes a file an earlier version
// left there when this one has none (or places it in the DLL). Explorer opens the file at each switch only, so it
// is replaced in place. A failure is logged and remembered (§7.2).
func (s *Setup) placeIconFile(u *undo) {
	dir, err := s.installDir()
	if err != nil {
		s.logf("indicator icon: %v", err)
		s.iconFailed = s.m().Layout.Icon != nil
		return
	}
	p := joinPath(dir, IconFileName)
	ic := s.m().Layout.Icon
	if ic == nil || ic.Placement != "file" {
		if err := s.Sys.Remove(p); err == nil {
			s.logf("%s deleted", p)
		} else if !errors.Is(err, ErrNotFound) {
			s.logf("cannot delete %s: %v", p, err)
		}
		return
	}
	old, rerr := s.Sys.ReadFile(p)
	if rerr == nil && bytes.Equal(old, ic.ICO) {
		return
	}
	if err := s.Sys.MkdirAll(dir); err != nil {
		s.logf("indicator icon: cannot create %s: %v", dir, err)
		s.iconFailed = true
		return
	}
	if err := s.Sys.WriteFile(p, ic.ICO); err != nil {
		s.logf("indicator icon: cannot write %s: %v", p, err)
		s.iconFailed = true
		return
	}
	if rerr != nil {
		u.push(func() { _ = s.Sys.Remove(p) })
	}
	s.logf("wrote %s (%d bytes)", p, len(ic.ICO))
}

// iconNote adds the sentence about the icon to the end message: that it shows after signing out and in (a pending
// restart has its own sentence), or that it could not be registered.
func (s *Setup) iconNote(res *Result) {
	switch {
	case s.m().Layout.Icon == nil:
	case s.iconFailed:
		res.note("The layout's taskbar icon could not be registered (see the log); the layout works without it.")
	case !res.Reboot:
		res.note("The taskbar shows the layout's icon after you sign out and sign in again.")
	}
}
