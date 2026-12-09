package build

import (
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"github.com/yakbd/yakbd-cli/format/ico"
	"github.com/yakbd/yakbd-cli/format/ico/icoconv"
	"github.com/yakbd/yakbd-cli/knownvalues"
	"github.com/yakbd/yakbd-cli/loss"
	"github.com/yakbd/yakbd-cli/model"
	"github.com/yakbd/yakbd-cli/target/windows"
)

// drops reports the general data a Windows build does not carry (SPEC §17.3, targets/windows.md §8, §11).
func (b *lowerer) drops() {
	l := b.l
	if l.Hardware == nil && len(l.Touch) == 0 {
		b.lost("general.noLayers", "", "the file has neither hardware nor touch layers")
	}
	if l.Hardware == nil {
		b.lost("windows.noHardwareLayers", "/hardware", "the file has no hardware layers: the DLL would hold only Table A's default rows (D89); add hardware layers")
	}
	if len(l.Touch) > 0 || len(l.Flicks) > 0 {
		b.lost("general.touchDropped", "/touch", "touch layouts and gestures are not part of a Windows layout")
	} else {
		// Long-press and multi-tap choices of keys are gestures too (SPEC §17.3), also on a keyboard without touch
		// layers (CLDR fr.xml: super-2).
		for _, id := range sortedKeys(l.Keys) {
			if k := l.Keys[id]; len(k.LongPressKeyIDs) > 0 || len(k.MultiTapKeyIDs) > 0 {
				b.lost("general.touchDropped", "/keys/"+model.Escape(id), "long-press and multi-tap choices are not part of a Windows layout")
				break
			}
		}
	}
	if l.Displays != nil {
		b.lost("general.displayDropped", "/displays", "displays are not part of a Windows layout")
	}
	if len(l.Tests) > 0 {
		b.lost("general.testsDropped", "/tests", "tests are not part of a Windows layout")
	}
	if len(l.Extensions) > 0 || len(l.CLDRSpecial) > 0 {
		b.lost("general.extensionDropped", "/extensions", "extensions and CLDR special elements are not part of a Windows layout")
	}
	if t := l.Transforms; t != nil {
		for i := range t.Simple {
			b.lost("windows.transformNotCompiled", fmt.Sprintf("/transforms/simple/%d", i), "transforms are not compiled")
		}
		for i := range t.Backspace {
			b.lost("windows.transformNotCompiled", fmt.Sprintf("/transforms/backspace/%d", i), "backspace transforms are not compiled")
		}
	}
	if b.file.NLS != nil {
		b.pin.NLS = b.file.NLS
		b.lost("windows.nlsNotCompiled", "/targets/windows/nls", "the NLS table is carried, not built")
	}
	if b.file.Dispatcher != nil {
		b.pin.Dispatcher = b.file.Dispatcher
		b.lost("windows.dispatcherNotCompiled", "/targets/windows/dispatcher", "the dispatcher data is carried, not built")
	}
	if b.norm {
		b.lost("general.normalizationNotApplied", "/settings/normalization", "each output is NFC-normalised at build time; text that several keystrokes make together is not (Windows does not normalise while typing; D73)")
	}
}

// localeOf is rule strings' localeName: metadata.id up to its first singleton extension.
func localeOf(id string) string {
	parts := strings.Split(id, "-")
	for i, p := range parts {
		if i > 0 && len(p) == 1 {
			return strings.Join(parts[:i], "-")
		}
	}
	return id
}

// resources decides strings, versionInfo and registration (§2, §9) and builds the DLL value.
func (b *lowerer) resources() *windows.DLL {
	l, f, p := b.l, b.file, b.pin
	reg := &model.Registration{}
	if f.Registration != nil {
		*reg = *f.Registration
	}
	langID := reg.LangID
	// atInstall: the installer chooses the LANGID on the machine (kbl D284, targets/windows-install.md §6.1).
	atInstall := langID == "" && b.opt.LangIDAtInstall
	if !b.opt.LangIDAtInstall || b.opt.LangIDForDLL {
		b.missingForDLL()
	}
	// A klid that does not fit langId (or has none) is left to the installer when accepted (SPEC §17.3, D316).
	if atInstall && reg.KLID != "" {
		b.lost("windows.registrationInvalid", "/targets/windows/registration/klid", "KLID %s needs langId, its low word (targets/windows-install.md §2): set targets.windows.registration.langId or remove the klid", reg.KLID)
		reg.KLID = ""
	} else if b.opt.LangIDAtInstall && reg.KLID != "" && len(reg.KLID) == 8 && !strings.EqualFold(reg.KLID[4:], langID) {
		b.lost("windows.registrationInvalid", "/targets/windows/registration/klid", "KLID %s is not of LANGID %s: correct or remove the klid", reg.KLID, langID)
		reg.KLID = ""
	}
	// strKey files the strings without a LANGID under LANG_NEUTRAL (targets/windows.md §2).
	strKey := langID
	if strKey == "" {
		strKey = "0000"
	}
	st := &model.WindowsStrings{}
	if f.Strings != nil {
		*st = *f.Strings
	}
	var defaulted []string
	if st.LayoutName == nil {
		st.LayoutName = map[string]string{strKey: l.Metadata.Name}
		defaulted = append(defaulted, "layoutName")
	}
	if st.LanguageName == nil {
		st.LanguageName = map[string]string{strKey: strings.Split(l.Metadata.ID, "-")[0]}
		defaulted = append(defaulted, "languageName")
	}
	if st.LocaleName == nil {
		v := localeOf(l.Metadata.ID)
		st.LocaleName = &v
		defaulted = append(defaulted, "localeName")
	}
	if len(defaulted) > 0 {
		b.defaulted("strings", memberFields("strings", defaulted), defaulted, "DLL strings %s by rule", strings.Join(defaulted, ", "))
	}
	if len(l.Metadata.LocalizedNames) > 0 && (f.Strings == nil || f.Strings.LayoutName == nil) {
		b.lost("windows.stringLanguageUnmapped", "/metadata/localizedNames", "localised names have no LANGID; pin targets.windows.strings.layoutName")
	}
	st.LayoutName = b.oneKeyPerLangID("layoutName", st.LayoutName)
	st.LanguageName = b.oneKeyPerLangID("languageName", st.LanguageName)
	p.Strings = st
	d := &windows.DLL{FileName: strings.ToLower(p.DLLName) + ".dll", Tables: b.t}
	for _, x := range []struct {
		id uint16
		m  map[string]string
	}{{windows.StringLayoutName, st.LayoutName}, {windows.StringLanguageName, st.LanguageName}} {
		for _, k := range sortedKeys(x.m) {
			lang, _ := strconv.ParseUint(k, 16, 16)
			d.Strings = append(d.Strings, windows.String{ID: x.id, Lang: uint16(lang), Text: x.m[k]})
		}
	}
	// lang is the version resource's language: 0409 without a LANGID.
	lang := uint16(0x0409)
	if v, err := strconv.ParseUint(langID, 16, 16); err == nil {
		lang = uint16(v)
	}
	if *st.LocaleName != "" {
		sl, _ := strconv.ParseUint(strKey, 16, 16)
		d.Strings = append(d.Strings, windows.String{ID: windows.StringLocaleName, Lang: uint16(sl), Text: *st.LocaleName})
	}

	vi := &model.VersionInfo{}
	if f.VersionInfo != nil {
		*vi = *f.VersionInfo
	}
	var vdef []string
	if vi.FileVersion == "" {
		vi.FileVersion = b.versionOf(l.Metadata.Version)
		vdef = append(vdef, "fileVersion")
	}
	if vi.ProductVersion == "" {
		vi.ProductVersion = vi.FileVersion
		vdef = append(vdef, "productVersion")
	}
	if vi.CompanyName == nil && l.Metadata.Organization != "" {
		v := l.Metadata.Organization
		vi.CompanyName = &v
		vdef = append(vdef, "companyName")
	}
	if vi.LegalCopyright == nil && l.Metadata.Copyright != "" {
		v := l.Metadata.Copyright
		vi.LegalCopyright = &v
		vdef = append(vdef, "legalCopyright")
	}
	if vi.FileDescription == nil {
		v := l.Metadata.Name
		vi.FileDescription = &v
		vdef = append(vdef, "fileDescription")
	}
	if len(vdef) > 0 {
		b.defaulted("versionInfo", memberFields("versionInfo", vdef), vdef, "version resource %s by rule", strings.Join(vdef, ", "))
	}
	p.VersionInfo = vi
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	d.Version = windows.DefaultVersion(d.FileName, str(vi.FileDescription), str(vi.CompanyName), str(vi.LegalCopyright), lang, b.opt.ToolVersion)
	fv := parseVersion4(vi.FileVersion)
	d.Version.FileVersion = fv
	d.Version.ProductVersion = parseVersion4(vi.ProductVersion)
	for i, kv := range d.Version.Strings {
		switch kv.Key {
		case "FileVersion":
			d.Version.Strings[i].Value = vi.FileVersion
		case "ProductVersion":
			// The tool's own version stays the product version string of the resource's ProductName.
		}
	}

	var rdef []string
	if reg.LayoutText == "" {
		reg.LayoutText = l.Metadata.Name
		rdef = append(rdef, "layoutText")
	}
	// A LANGID chosen on the machine may be 0C00 (or a per-user one, which the installer files as 0C00), so the
	// installer always carries the custom-language values (targets/windows-install.md §6.1).
	if strings.EqualFold(langID, "0C00") || atInstall {
		if reg.LocaleName == "" {
			reg.LocaleName = *st.LocaleName
			rdef = append(rdef, "localeName")
		}
		if reg.CustomLanguageName == "" {
			reg.CustomLanguageName = st.LanguageName[strKey]
			if reg.CustomLanguageName == "" && atInstall && len(st.LanguageName) > 0 {
				reg.CustomLanguageName = st.LanguageName[sortedKeys(st.LanguageName)[0]]
			}
			if reg.CustomLanguageName != "" {
				rdef = append(rdef, "customLanguageName")
			}
		}
	}
	if len(rdef) > 0 || atInstall {
		var msg []string
		if len(rdef) > 0 {
			msg = append(msg, "registration "+strings.Join(rdef, ", ")+" by rule")
		}
		fields := memberFields("registration", rdef)
		if atInstall {
			msg = append(msg, "langId: chosen when the layout is installed (the user's current keyboard language)")
			if len(fields) == 0 {
				// The entry of a pinned file without langId: pin cannot write the value (targets/windows.md §10).
				fields = []string{"/targets/windows/registration"}
			}
		}
		var value any = rdef
		if len(rdef) == 0 {
			value = "atInstall"
		}
		e := DefaultedEntry("registration", fields, value, strings.Join(msg, "; "))
		if atInstall {
			// No value can be pinned: the installer takes the LANGID of the user's keyboard (kbl D284).
			e.Detail["langId"] = "atInstall"
		}
		b.r.Append(e)
	}
	p.Registration = reg
	b.indicatorIcon(d)
	return d
}

// versionOf is rule versionInfo's version: the first three numbers of metadata.version and .0.
func (b *lowerer) versionOf(v string) string {
	parts := strings.SplitN(v, ".", 4)
	nums := []int{0, 0, 0}
	for i := 0; i < 3 && i < len(parts); i++ {
		p := parts[i]
		if j := strings.IndexAny(p, "-+"); j >= 0 {
			p = p[:j]
		}
		n, err := strconv.Atoi(p)
		if v != "" && (err != nil || n > 65535 || n < 0) {
			b.lost("windows.versionUnrepresentable", "/metadata/version", "metadata.version %q does not fit four 16-bit numbers", v)
			n = 0
		}
		nums[i] = n
	}
	return fmt.Sprintf("%d.%d.%d.0", nums[0], nums[1], nums[2])
}

func parseVersion4(s string) [4]uint16 {
	var out [4]uint16
	for i, p := range strings.SplitN(s, ".", 4) {
		n, _ := strconv.Atoi(p)
		out[i] = uint16(n)
	}
	return out
}

// langIDHint names the known LANGIDs of metadata.id's language for the message of windows.langIdMissing ("; for
// fo: 0438 Faroese (Faroe Islands)"), from the spec's list of known values (messages only: never a value, D16).
func langIDHint(id string) string {
	c := knownvalues.LangIDsFor(id)
	if len(c) == 0 {
		return ""
	}
	var s []string
	for i, v := range c {
		if i == 4 {
			s = append(s, fmt.Sprintf("and %d more", len(c)-4))
			break
		}
		s = append(s, v.Value+" "+v.Label)
	}
	return fmt.Sprintf(" (for %s: %s)", strings.ToLower(strings.Split(id, "-")[0]), strings.Join(s, ", "))
}

// indicatorIcon checks targets.windows.indicatorIcon (format 0.5) and, for placement "dll", puts its frames into the
// DLL (targets/windows.md): an .ico that cannot be used is the error icon.invalid; a non-square frame and sizes the
// file lacks are the warnings icon.notSquare and icon.sizesMissing. Placement "file" leaves the DLL as it is (the
// installer writes the .ico as a file of its own). The file's value is carried into the pins as it is.
func (b *lowerer) indicatorIcon(d *windows.DLL) {
	ic := b.file.IndicatorIcon
	if ic == nil {
		return
	}
	b.pin.IndicatorIcon = ic
	const at = "/targets/windows/indicatorIcon/ico"
	data, err := base64.StdEncoding.DecodeString(ic.ICO)
	if err != nil {
		b.r.Errorf(icoconv.CodeInvalid, loss.Where{Path: at}, "not base64: %v", err)
		return
	}
	res := icoconv.Check(data)
	for _, dg := range res.Diags {
		if dg.Error {
			b.r.Errorf(dg.Code, loss.Where{Path: at}, "%s", dg.Message)
		} else {
			b.r.Warnf(dg.Code, loss.Where{Path: at}, "%s", dg.Message)
			if dg.Missing != nil {
				b.r.Entries[len(b.r.Entries)-1].Detail = map[string]any{"sizes": dg.Missing}
			}
		}
	}
	if res.HasErrors() || ic.Placement == model.IconAsFile {
		return
	}
	d.Icon, _ = ico.Parse(data)
}

// oneKeyPerLangID returns m without the keys that name a LANGID an earlier key names in other case ("0c09" after
// "0C09"), reporting windows.stringKeyDuplicate for each such LANGID. Of the keys of one LANGID the first in code-point
// order is written (upper-case letters sort first). The file's map is not changed.
func (b *lowerer) oneKeyPerLangID(member string, m map[string]string) map[string]string {
	keep := map[string]string{}
	var dups []string
	for _, k := range sortedKeys(m) {
		u := strings.ToUpper(k)
		if first, ok := keep[u]; ok {
			b.lost("windows.stringKeyDuplicate", "/targets/windows/strings/"+member, "strings.%s has the keys %s and %s for one LANGID: remove one of them (%s is written)", member, first, k, first)
			dups = append(dups, k)
			continue
		}
		keep[u] = k
	}
	if len(dups) == 0 {
		return m
	}
	out := map[string]string{}
	for _, k := range keep {
		out[k] = m[k]
	}
	return out
}
