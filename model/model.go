// Package model is the format-neutral in-memory layout: the hub every format reader writes into and every writer
// and compiler reads from. Its types follow the `.kbl.json` formats 0.4 and 0.5 (kbl-spec SPEC.md and
// schema/0.5/kbl.schema.json, which is 0.4 plus targets.windows.indicatorIcon) one to one, so that a `.kbl.json` file decodes into it and encodes back with the
// same meaning. Union types of the format (Binding, MarkedText, TextOrUnits, ...) have their own JSON methods in
// json.go. The semantic rules of the format (resolution, matching) are in resolve.go.
package model

import "encoding/json"

// FormatVersion is the `kbl` value a converter writes into a new layout: the oldest format version this package
// implements, which every file without a member of a later version keeps (kbl COMPATIBILITY.md).
const FormatVersion = "0.4"

// NewestFormatVersion is the newest `kbl` value this package implements. Format 0.5 adds
// targets.windows.indicatorIcon to 0.4, 0.6 the loss kind klc.importPinsDropped to 0.5, and 0.7 loss kinds, one
// default rule and six integer maxima to 0.6, and 0.8 the host table and the targets qmk and kanata to 0.7; MinFormatVersion tells which one a layout needs.
const NewestFormatVersion = "0.8"

// KindsAddedIn06 are the loss kinds format 0.6 added (kbl D308): an onLoss that names one needs 0.6.
var KindsAddedIn06 = []string{"klc.importPinsDropped"}

// KindsAddedIn07 are the loss kinds and default rules format 0.7 added (kbl D311, D312, D315, D317, D320): an onLoss that
// names one needs 0.7.
var KindsAddedIn07 = []string{"windows.keyNameShared", "windows.stringKeyDuplicate", "androidime.nameInvalid", "cldr.controlKeyLeftOut",
	"cldr.layerSetDropped", "cldr.idShortened", "cldr.valueDropped", "kbdgen.entrySkipped", "keymanDefault.touchFromHardware"}

// MinFormatVersion is the oldest format version that can hold the layout: 0.8 when it has a member, provenance
// format or onLoss kind of 0.8; 0.7 or 0.6 when an onLoss names a kind
// that version added, 0.5 when it has a member that 0.5 added, else 0.4.
func (l *Layout) MinFormatVersion() string {
	if l.needs08() {
		return "0.8"
	}
	for _, p := range l.onLosses() {
		for _, k := range KindsAddedIn07 {
			if _, ok := p.Kinds[k]; ok {
				return "0.7"
			}
		}
	}
	for _, p := range l.onLosses() {
		for _, k := range KindsAddedIn06 {
			if _, ok := p.Kinds[k]; ok {
				return "0.6"
			}
		}
	}
	if l.Targets != nil && l.Targets.Windows != nil && l.Targets.Windows.IndicatorIcon != nil {
		return "0.5"
	}
	return FormatVersion
}

// onLosses are the file's onLoss and every target's, those that are set.
func (l *Layout) onLosses() []*OnLoss {
	out := []*OnLoss{l.OnLoss}
	if t := l.Targets; t != nil {
		if t.Windows != nil {
			out = append(out, t.Windows.OnLoss)
		}
		if t.KLC != nil {
			out = append(out, t.KLC.OnLoss)
		}
		if t.CLDR != nil {
			out = append(out, t.CLDR.OnLoss)
		}
		if t.MacOS != nil {
			out = append(out, t.MacOS.OnLoss)
		}
		if t.XKB != nil {
			out = append(out, t.XKB.OnLoss)
		}
		if t.Android != nil {
			out = append(out, t.Android.OnLoss)
		}
		if t.AndroidIME != nil {
			out = append(out, t.AndroidIME.OnLoss)
		}
		if t.IOS != nil {
			out = append(out, t.IOS.OnLoss)
		}
		if t.ChromeOS != nil {
			out = append(out, t.ChromeOS.OnLoss)
		}
		if t.Keyman != nil {
			out = append(out, t.Keyman.OnLoss)
		}
		if t.QMK != nil {
			out = append(out, t.QMK.OnLoss)
		}
		if t.Kanata != nil {
			out = append(out, t.Kanata.OnLoss)
		}
		if t.Dof != nil {
			out = append(out, t.Dof.OnLoss)
		}
		if t.Akl != nil {
			out = append(out, t.Akl.OnLoss)
		}
	}
	var set []*OnLoss
	for _, p := range out {
		if p != nil {
			set = append(set, p)
		}
	}
	return set
}

// Layout is one `.kbl.json` file (SPEC §3).
type Layout struct {
	Schema          string                     `json:"$schema,omitempty"`
	Kbl             string                     `json:"kbl"`
	Metadata        Metadata                   `json:"metadata"`
	Settings        *Settings                  `json:"settings,omitempty"`
	Positions       map[string]*Position       `json:"positions,omitempty"`
	Forms           map[string]*Form           `json:"forms,omitempty"`
	CustomModifiers map[string]*CustomModifier `json:"customModifiers,omitempty"`
	Keys            map[string]*Key            `json:"keys,omitempty"`
	Hardware        *Hardware                  `json:"hardware,omitempty"`
	Touch           []*TouchLayerSet           `json:"touch,omitempty"`
	DeadKeys        map[string]*DeadKey        `json:"deadKeys,omitempty"`
	Flicks          map[string]*Flick          `json:"flicks,omitempty"`
	Displays        *Displays                  `json:"displays,omitempty"`
	Variables       []*Variable                `json:"variables,omitempty"`
	Transforms      *Transforms                `json:"transforms,omitempty"`
	Tests           []*TestFile                `json:"tests,omitempty"`
	Targets         *Targets                   `json:"targets,omitempty"`
	OnLoss          *OnLoss                    `json:"onLoss,omitempty"`
	Extensions      map[string]json.RawMessage `json:"extensions,omitempty"`
	CLDRSpecial     []string                   `json:"cldrSpecial,omitempty"`
}

// Metadata is SPEC §4.
type Metadata struct {
	ID             string            `json:"id"`
	Locales        []string          `json:"locales,omitempty"`
	Name           string            `json:"name"`
	LocalizedNames map[string]string `json:"localizedNames,omitempty"`
	Description    string            `json:"description,omitempty"`
	Authors        []Author          `json:"authors,omitempty"`
	Attribution    string            `json:"attribution,omitempty"`
	LayoutPattern  string            `json:"layoutPattern,omitempty"`
	Indicator      string            `json:"indicator,omitempty"`
	Version        string            `json:"version,omitempty"`
	License        string            `json:"license,omitempty"`
	Copyright      string            `json:"copyright,omitempty"`
	Organization   string            `json:"organization,omitempty"`
	Draft          string            `json:"draft,omitempty"`
	Provenance     *Provenance       `json:"provenance,omitempty"`
	// Year and URL: SPEC §4 (format 0.8).
	Year *int   `json:"year,omitempty"`
	URL  string `json:"url,omitempty"`
}

// Author is one entry of metadata.authors.
type Author struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

// Provenance is metadata.provenance (informative).
type Provenance struct {
	Source         string   `json:"source,omitempty"`
	Format         string   `json:"format,omitempty"`
	CLDRConformsTo int      `json:"cldrConformsTo,omitempty"`
	CLDRImports    []string `json:"cldrImports,omitempty"`
	Notes          string   `json:"notes,omitempty"`
}

// Settings is SPEC §5. Nil pointers mean the default.
type Settings struct {
	Normalization             string `json:"normalization,omitempty"`
	CapsLockFallback          *bool  `json:"capsLockFallback,omitempty"`
	CapsLockOffBy             string `json:"capsLockOffBy,omitempty"`
	BidiMarksOnShiftBackspace *bool  `json:"bidiMarksOnShiftBackspace,omitempty"`
}

// Position is one physical key (SPEC §6.1).
type Position struct {
	ScanCode    string `json:"scanCode,omitempty"`
	Name        string `json:"name,omitempty"`
	NumLock     *bool  `json:"numLock,omitempty"`
	Finger      string `json:"finger,omitempty"` // SPEC §6.1 (format 0.8)
	Description string `json:"description,omitempty"`
}

// Form is a hardware arrangement (SPEC §6.2).
type Form struct {
	Rows        [][]string `json:"rows"`
	CLDRSpecial []string   `json:"cldrSpecial,omitempty"`
}

// CustomModifier is SPEC §7.2.
type CustomModifier struct {
	Kind        string   `json:"kind"` // held or lock
	Positions   []string `json:"positions"`
	Fallback    *bool    `json:"fallback,omitempty"`
	Description string   `json:"description,omitempty"`
}

// Key is one entry of the bag of keys (SPEC §8).
type Key struct {
	Output                *MarkedText `json:"output,omitempty"`
	DeadKey               string      `json:"deadKey,omitempty"`
	Gap                   bool        `json:"gap,omitempty"`
	Width                 *float64    `json:"width,omitempty"`
	Stretch               bool        `json:"stretch,omitempty"`
	LayerID               string      `json:"layerId,omitempty"`
	FlickID               string      `json:"flickId,omitempty"`
	LongPressKeyIDs       []string    `json:"longPressKeyIds,omitempty"`
	LongPressDefaultKeyID string      `json:"longPressDefaultKeyId,omitempty"`
	MultiTapKeyIDs        []string    `json:"multiTapKeyIds,omitempty"`
	Function              string      `json:"function,omitempty"`
	// Hint is a small secondary label on the touch key cap (display only).
	Hint string `json:"hint,omitempty"`
}

// ModifierSet is an array of modifier components (SPEC §7.1); empty = none, ["other"] = other.
type ModifierSet []string

// Hardware is SPEC §9.1.
type Hardware struct {
	FormID         string           `json:"formId,omitempty"`
	MinDeviceWidth int              `json:"minDeviceWidth,omitempty"`
	Layers         []*HardwareLayer `json:"layers"`
	CLDRSpecial    []string         `json:"cldrSpecial,omitempty"`
}

// HardwareLayer is one hardware layer.
type HardwareLayer struct {
	ID          string              `json:"id,omitempty"`
	Modifiers   []ModifierSet       `json:"modifiers"`
	Bindings    map[string]*Binding `json:"bindings"`
	CLDRSpecial []string            `json:"cldrSpecial,omitempty"`
}

// TouchLayerSet is SPEC §9.4.
type TouchLayerSet struct {
	MinDeviceWidth int           `json:"minDeviceWidth,omitempty"`
	Layers         []*TouchLayer `json:"layers"`
	CLDRSpecial    []string      `json:"cldrSpecial,omitempty"`
	// Orientation, DeviceClass and SystemRow: SPEC §9.4.
	Orientation string `json:"orientation,omitempty"`
	DeviceClass string `json:"deviceClass,omitempty"`
	SystemRow   *bool  `json:"systemRow,omitempty"`
}

// TouchLayer is one touch layer.
type TouchLayer struct {
	ID          string        `json:"id"`
	Modifiers   []ModifierSet `json:"modifiers,omitempty"`
	Rows        [][]string    `json:"rows"`
	CLDRSpecial []string      `json:"cldrSpecial,omitempty"`
	// RowHeights and ReturnLayerID: SPEC §9.4.
	RowHeights    []float64 `json:"rowHeights,omitempty"`
	ReturnLayerID string    `json:"returnLayerId,omitempty"`
}

// DeadKey is SPEC §10.
type DeadKey struct {
	Spacing TextOrUnits    `json:"spacing"`
	Name    string         `json:"name,omitempty"`
	Entries []DeadKeyEntry `json:"entries"`
	NoMatch string         `json:"noMatch,omitempty"`
	Display *MarkedText    `json:"display,omitempty"`
}

// DeadKeyEntry is one composition.
type DeadKeyEntry struct {
	Base   Value `json:"base"`
	Result Value `json:"result"`
}

// Flick is SPEC §11.1.
type Flick struct {
	Segments    []FlickSegment `json:"segments"`
	CLDRSpecial []string       `json:"cldrSpecial,omitempty"`
}

// FlickSegment is one flick path.
type FlickSegment struct {
	Directions []string `json:"directions"`
	KeyID      string   `json:"keyId"`
}

// Displays is SPEC §12.
type Displays struct {
	Entries       []DisplayEntry `json:"entries,omitempty"`
	BaseCharacter string         `json:"baseCharacter,omitempty"`
	CLDRSpecial   []string       `json:"cldrSpecial,omitempty"`
}

// DisplayEntry is one displays entry.
type DisplayEntry struct {
	Output  *MarkedText `json:"output,omitempty"`
	KeyID   string      `json:"keyId,omitempty"`
	Display MarkedText  `json:"display"`
}

// Variable is SPEC §13.1.
type Variable struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// Transforms is SPEC §13.2.
type Transforms struct {
	Simple      []*TransformGroup      `json:"simple,omitempty"`
	Backspace   []*TransformGroup      `json:"backspace,omitempty"`
	CLDRSpecial *TransformsCLDRSpecial `json:"cldrSpecial,omitempty"`
}

// TransformsCLDRSpecial keeps the special elements of the transforms elements.
type TransformsCLDRSpecial struct {
	Simple    []string `json:"simple,omitempty"`
	Backspace []string `json:"backspace,omitempty"`
}

// TransformGroup is a group of transforms or of reorders.
type TransformGroup struct {
	Transforms  []Transform `json:"transforms,omitempty"`
	Reorders    []Reorder   `json:"reorders,omitempty"`
	CLDRSpecial []string    `json:"cldrSpecial,omitempty"`
}

// Transform is one transform (CLDR syntax, verbatim).
type Transform struct {
	From string  `json:"from"`
	To   *string `json:"to,omitempty"`
}

// Reorder is one reorder; the numeric fields are an integer or an array of integers, kept as JSON.
type Reorder struct {
	From         string          `json:"from"`
	Before       string          `json:"before,omitempty"`
	Order        json.RawMessage `json:"order,omitempty"`
	Tertiary     json.RawMessage `json:"tertiary,omitempty"`
	TertiaryBase json.RawMessage `json:"tertiaryBase,omitempty"`
	PreBase      json.RawMessage `json:"preBase,omitempty"`
}

// TestFile is SPEC §15.
type TestFile struct {
	Info        TestInfo     `json:"info"`
	Repertoires []Repertoire `json:"repertoires,omitempty"`
	Suites      []*Suite     `json:"suites,omitempty"`
	CLDRSpecial []string     `json:"cldrSpecial,omitempty"`
}

// TestInfo is a test file's info.
type TestInfo struct {
	Name     string `json:"name"`
	Author   string `json:"author,omitempty"`
	Keyboard string `json:"keyboard,omitempty"`
}

// Repertoire is one repertoire test.
type Repertoire struct {
	Name  string `json:"name"`
	Chars string `json:"chars"`
	Type  string `json:"type,omitempty"`
}

// Suite is a test suite.
type Suite struct {
	Name        string   `json:"name"`
	Tests       []*Test  `json:"tests"`
	CLDRSpecial []string `json:"cldrSpecial,omitempty"`
}

// Test is one test.
type Test struct {
	Name         string   `json:"name"`
	StartContext *string  `json:"startContext,omitempty"`
	Steps        []Step   `json:"steps"`
	CLDRSpecial  []string `json:"cldrSpecial,omitempty"`
}

// Step is one test step; exactly one field is set.
type Step struct {
	Keystroke *Keystroke `json:"keystroke,omitempty"`
	Emit      *string    `json:"emit,omitempty"`
	Backspace bool       `json:"backspace,omitempty"`
	Check     *string    `json:"check,omitempty"`
}

// Keystroke is a CLDR keystroke (Key) or a kbl hardware keystroke (Position).
type Keystroke struct {
	Key       string   `json:"key,omitempty"`
	Flick     []string `json:"flick,omitempty"`
	LongPress *int     `json:"longPress,omitempty"`
	TapCount  int      `json:"tapCount,omitempty"`
	Position  string   `json:"position,omitempty"`
	Modifiers []string `json:"modifiers,omitempty"`
	Locks     []string `json:"locks,omitempty"`
}

// Targets is SPEC §16.
type Targets struct {
	Windows *WindowsTarget `json:"windows,omitempty"`
	KLC     *KLCTarget     `json:"klc,omitempty"`
	CLDR    *CLDRTarget    `json:"cldr,omitempty"`
	// MacOS and XKB: SPEC §16.4, §16.5; the platform targets fill them.
	MacOS *MacOSTarget `json:"macos,omitempty"`
	XKB   *XKBTarget   `json:"xkb,omitempty"`
	// Android, AndroidIME, IOS, ChromeOS and Keyman: SPEC §16.6 to §16.10;
	// their platform targets fill them.
	Android    *AndroidTarget    `json:"android,omitempty"`
	AndroidIME *AndroidIMETarget `json:"androidime,omitempty"`
	IOS        *IOSTarget        `json:"ios,omitempty"`
	ChromeOS   *ChromeOSTarget   `json:"chromeos,omitempty"`
	Keyman     *KeymanTarget     `json:"keyman,omitempty"`
	// HostLayout, QMK and Kanata: SPEC §16.12 to §16.14 (format 0.8).
	HostLayout *HostLayout   `json:"hostLayout,omitempty"`
	QMK        *QMKTarget    `json:"qmk,omitempty"`
	Kanata     *KanataTarget `json:"kanata,omitempty"`
	// Dof and Akl: SPEC §16.15, §16.16 (format 0.8).
	Dof *DofTarget `json:"dof,omitempty"`
	Akl *AklTarget `json:"akl,omitempty"`
}

// The targets of SPEC §16.6 to §16.10: each platform adds its members to its own type, in schema order.

// AndroidTarget is targets.android (physical keyboards, .kcm; SPEC §16.6, kbl-spec targets/android.md).
type AndroidTarget struct {
	PackageName        string                     `json:"packageName,omitempty"`
	Label              string                     `json:"label,omitempty"`
	LayoutName         string                     `json:"layoutName,omitempty"`
	KeyboardLocale     []string                   `json:"keyboardLocale,omitempty"`
	KeyboardLayoutType string                     `json:"keyboardLayoutType,omitempty"`
	Keys               map[string]*AndroidKey     `json:"keys,omitempty"`
	DeadKeys           map[string]*AndroidDeadKey `json:"deadKeys,omitempty"`
	OnLoss             *OnLoss                    `json:"onLoss,omitempty"`
}

// AndroidKey is targets.android.keys.<p>: the position's Android key code (KEYCODE_ name) and Linux scan code.
type AndroidKey struct {
	KeyCode  string `json:"keyCode,omitempty"`
	ScanCode *int   `json:"scanCode,omitempty"`
}

// AndroidDeadKey is targets.android.deadKeys.<id>: the combining character Android composes the dead key with.
type AndroidDeadKey struct {
	Accent string `json:"accent,omitempty"`
}

// AndroidIMETarget is targets.androidime (the on-screen keyboard; SPEC §16.7, kbl-spec targets/androidime.md).
type AndroidIMETarget struct {
	PackageName     string            `json:"packageName,omitempty"`
	Language        string            `json:"language,omitempty"`
	PhysicalKeys    *bool             `json:"physicalKeys,omitempty"`
	ReturnKeyLabels map[string]string `json:"returnKeyLabels,omitempty"`
	PopupColumns    int               `json:"popupColumns,omitempty"`
	SystemRow       []SystemRowItem   `json:"systemRow,omitempty"`
	OnLoss          *OnLoss           `json:"onLoss,omitempty"`
}

// SystemRowItem is one key of a touch target's systemRow (targets.androidime, targets.ios): one of the keys the
// target makes ("layerSwitch", "nextKeyboard", "space", "enter") in Name, or a key of the file in KeyID.
type SystemRowItem struct {
	Name  string
	KeyID string
}

// IOSTarget is targets.ios (SPEC §16.8, kbl-spec targets/ios.md).
type IOSTarget struct {
	Language        string            `json:"language,omitempty"`
	ReturnKeyLabels map[string]string `json:"returnKeyLabels,omitempty"`
	PopupColumns    int               `json:"popupColumns,omitempty"`
	SystemRow       []SystemRowItem   `json:"systemRow,omitempty"`
	OnLoss          *OnLoss           `json:"onLoss,omitempty"`
}

// ChromeOSTarget is targets.chromeos (SPEC §16.9, kbl-spec targets/chromeos.md).
type ChromeOSTarget struct {
	Name         string                  `json:"name,omitempty"`
	EngineID     string                  `json:"engineId,omitempty"`
	Version      string                  `json:"version,omitempty"`
	Language     string                  `json:"language,omitempty"`
	Description  string                  `json:"description,omitempty"`
	SystemLayout string                  `json:"systemLayout,omitempty"`
	Keys         map[string]*ChromeOSKey `json:"keys,omitempty"`
	OnLoss       *OnLoss                 `json:"onLoss,omitempty"`
}

// ChromeOSKey is one position of targets.chromeos.keys.
type ChromeOSKey struct {
	Code string `json:"code"`
}

// KeymanTarget is targets.keyman (SPEC §16.10, kbl-spec targets/keyman.md).
type KeymanTarget struct {
	KeyboardID string   `json:"keyboardId,omitempty"`
	PackageID  string   `json:"packageId,omitempty"`
	Name       string   `json:"name,omitempty"`
	Version    string   `json:"version,omitempty"`
	Copyright  string   `json:"copyright,omitempty"`
	Languages  []string `json:"languages,omitempty"`
	KMCVersion string   `json:"kmcVersion,omitempty"`
	// Route is the source kind: "ldml" (route A, the CLDR keyboard) or "kmn" (route B, targets/keyman.md §9).
	Route  string  `json:"route,omitempty"`
	OnLoss *OnLoss `json:"onLoss,omitempty"`
}

// KLCTarget is SPEC §16.2.
type KLCTarget struct {
	MSKLCEditorCompatible *bool   `json:"msklcEditorCompatible,omitempty"`
	VersionLine           *string `json:"versionLine,omitempty"`
	OnLoss                *OnLoss `json:"onLoss,omitempty"`
}

// CLDRTarget is SPEC §16.3.
type CLDRTarget struct {
	ConformsTo     int     `json:"conformsTo,omitempty"`
	Locale         string  `json:"locale,omitempty"`
	CarryInSpecial *bool   `json:"carryInSpecial,omitempty"`
	OnLoss         *OnLoss `json:"onLoss,omitempty"`
}

// OnLoss is SPEC §17.2.
type OnLoss struct {
	Default string            `json:"default,omitempty"`
	Kinds   map[string]string `json:"kinds,omitempty"`
}

// WindowsTarget is SPEC §16.1.
type WindowsTarget struct {
	DLLName           string                     `json:"dllName,omitempty"`
	Builds            []string                   `json:"builds,omitempty"`
	UseTableA         *bool                      `json:"useTableA,omitempty"`
	LocaleFlags       *LocaleFlags               `json:"localeFlags,omitempty"`
	KbdVersion        *int                       `json:"kbdVersion,omitempty"`
	KeyboardType      *KeyboardType              `json:"keyboardType,omitempty"`
	Modifiers         *WindowsModifiers          `json:"modifiers,omitempty"`
	Keys              map[string]*WindowsKey     `json:"keys,omitempty"`
	ScanCodeTableSize *int                       `json:"scanCodeTableSize,omitempty"`
	Tables            []WindowsTable             `json:"tables,omitempty"`
	ExtraRows         []ExtraRow                 `json:"extraRows,omitempty"`
	DeadKeys          map[string]*WindowsDeadKey `json:"deadKeys,omitempty"`
	Strings           *WindowsStrings            `json:"strings,omitempty"`
	VersionInfo       *VersionInfo               `json:"versionInfo,omitempty"`
	Registration      *Registration              `json:"registration,omitempty"`
	Install           *Install                   `json:"install,omitempty"`
	NLS               *NLS                       `json:"nls,omitempty"`
	Dispatcher        *Dispatcher                `json:"dispatcher,omitempty"`
	OnLoss            *OnLoss                    `json:"onLoss,omitempty"`
	IndicatorIcon     *IndicatorIcon             `json:"indicatorIcon,omitempty"`
}

// IndicatorIcon is targets.windows.indicatorIcon (format 0.5): the icon the taskbar's input indicator shows for the
// layout, an .ico file in base64, and where the installer puts it.
type IndicatorIcon struct {
	ICO       string `json:"ico"`
	Placement string `json:"placement,omitempty"` // "dll" (default) or "file"
}

// Icon placements.
const (
	IconInDLL  = "dll"
	IconAsFile = "file"
)

// LocaleFlags pins KLLF_*.
type LocaleFlags struct {
	AltGr     *bool `json:"altGr,omitempty"`
	ShiftLock *bool `json:"shiftLock,omitempty"`
	LrmRlm    *bool `json:"lrmRlm,omitempty"`
}

// KeyboardType pins dwType and dwSubType.
type KeyboardType struct {
	Type    uint32 `json:"type"`
	SubType uint32 `json:"subType"`
}

// WindowsModifiers pins VK_TO_BIT and ModNumber.
type WindowsModifiers struct {
	Bits              []ModifierBit `json:"bits,omitempty"`
	ModNumber         []*int        `json:"modNumber,omitempty"` // nil entry = SHFT_INVALID
	KanaLockComponent string        `json:"kanaLockComponent,omitempty"`
}

// ModifierBit is one pinned VK_TO_BIT entry.
type ModifierBit struct {
	VK        string `json:"vk"`
	Bit       int    `json:"bit"`
	Component string `json:"component"`
}

// WindowsKey pins one position's VK, scan-code flags and row attributes.
type WindowsKey struct {
	VK            string   `json:"vk,omitempty"`
	ScanCodeFlags []string `json:"scanCodeFlags,omitzero"` // nil: not pinned; empty: pinned to none
	Attributes    []string `json:"attributes,omitzero"`    // nil: not pinned; empty: pinned to none
}

// WindowsTable pins one character table: its width and row order.
type WindowsTable struct {
	Width int        `json:"width"`
	Rows  []TableRow `json:"rows"`
}

// TableRow is a PositionId or {"vk": VK}.
type TableRow struct {
	Position string
	VK       string
}

// ExtraRow is a character row for a VK no position produces.
type ExtraRow struct {
	VK         string    `json:"vk"`
	Attributes []string  `json:"attributes,omitempty"`
	Cells      []WinCell `json:"cells"`
}

// WindowsDeadKey pins a dead key's Windows dead character.
type WindowsDeadKey struct {
	Character *TextOrUnits `json:"character,omitempty"`
}

// WindowsStrings pins strings 1000, 1100, 1200; the maps go from LANGID (4 hex digits) to text.
type WindowsStrings struct {
	LayoutName   map[string]string `json:"layoutName,omitempty"`
	LanguageName map[string]string `json:"languageName,omitempty"`
	LocaleName   *string           `json:"localeName,omitempty"`
}

// VersionInfo pins the version resource.
type VersionInfo struct {
	FileVersion     string  `json:"fileVersion,omitempty"`
	ProductVersion  string  `json:"productVersion,omitempty"`
	CompanyName     *string `json:"companyName,omitempty"`
	LegalCopyright  *string `json:"legalCopyright,omitempty"`
	FileDescription *string `json:"fileDescription,omitempty"`
}

// Registration is the installer's registry data.
type Registration struct {
	KLID               string `json:"klid,omitempty"`
	LangID             string `json:"langId,omitempty"`
	LayoutID           string `json:"layoutId,omitempty"`
	LayoutText         string `json:"layoutText,omitempty"`
	LocaleName         string `json:"localeName,omitempty"`
	CustomLanguageName string `json:"customLanguageName,omitempty"`
	ProductCode        string `json:"productCode,omitempty"`
}

// Install holds the installer choices of targets/windows-install.md (section 2).
type Install struct {
	EnableForUser *bool `json:"enableForUser,omitempty"`
	// EnableForSignInAndNewUsers is rule enableForSignInAndNewUsers (targets/windows-install.md section 7.1, D87).
	EnableForSignInAndNewUsers *bool  `json:"enableForSignInAndNewUsers,omitempty"`
	ProductName                string `json:"productName,omitempty"`
	ProductVersion             string `json:"productVersion,omitempty"`
	Publisher                  string `json:"publisher,omitempty"`
}

// NLS is the carried KbdNlsLayerDescriptor table.
type NLS struct {
	OEMIdentifier     *int       `json:"oemIdentifier,omitempty"`
	LayoutInformation *int       `json:"layoutInformation,omitempty"`
	VkToF             []NLSVkToF `json:"vkToF,omitempty"`
	MouseVKeys        []NLSMouse `json:"mouseVKeys,omitempty"`
}

// NLSVkToF is one VK_F entry.
type NLSVkToF struct {
	VK          string     `json:"vk"`
	ProcType    int        `json:"procType"`
	ProcCurrent int        `json:"procCurrent"`
	ProcSwitch  int        `json:"procSwitch"`
	Proc        []NLSParam `json:"proc"`
	ProcAlt     []NLSParam `json:"procAlt"`
}

// NLSParam is one VK_FPARAM.
type NLSParam struct {
	Index int    `json:"index"`
	Param uint32 `json:"param"`
}

// NLSMouse is one mouse VK entry.
type NLSMouse struct {
	VK    string   `json:"vk"`
	Flags []string `json:"flags,omitempty"`
}

// Dispatcher is the carried multi-table data.
type Dispatcher struct {
	Tables      []DispatcherTable `json:"tables,omitempty"`
	RealDllFile string            `json:"realDllFile,omitempty"`
}

// DispatcherTable is one KBDTABLE_DESC.
type DispatcherTable struct {
	DLLName string `json:"dllName"`
	Type    uint32 `json:"type"`
	SubType uint32 `json:"subType"`
}

// MacOSTarget is SPEC §16.4: the macOS build choices (kbl-spec targets/macos.md).
type MacOSTarget struct {
	LayoutName     string                   `json:"layoutName,omitempty"`
	BundleName     string                   `json:"bundleName,omitempty"`
	BundleID       string                   `json:"bundleId,omitempty"`
	InputSourceID  string                   `json:"inputSourceId,omitempty"`
	Language       string                   `json:"language,omitempty"`
	LocalizedNames map[string]string        `json:"localizedNames,omitempty"`
	BundleVersion  string                   `json:"bundleVersion,omitempty"`
	Icon           *MacOSIcon               `json:"icon,omitempty"`
	Group          *int                     `json:"group,omitempty"`
	ID             *int                     `json:"id,omitempty"`
	MaxOut         *int                     `json:"maxout,omitempty"`
	HardwareRanges []MacOSHardwareRange     `json:"hardwareRanges,omitempty"`
	Keys           map[string]*MacOSKey     `json:"keys,omitempty"`
	StandardKeys   *bool                    `json:"standardKeys,omitempty"`
	CommandMap     string                   `json:"commandMap,omitempty"`
	ControlMap     string                   `json:"controlMap,omitempty"`
	Modifiers      *MacOSModifiers          `json:"modifiers,omitempty"`
	DeadKeys       map[string]*MacOSDeadKey `json:"deadKeys,omitempty"`
	OnLoss         *OnLoss                  `json:"onLoss,omitempty"`
}

// MacOSIcon is targets.macos.icon: the .icns file in base64.
type MacOSIcon struct {
	ICNS     string `json:"icns"`
	Template *bool  `json:"template,omitempty"`
}

// MacOSHardwareRange is one <layout> element's range of hardware keyboard types.
type MacOSHardwareRange struct {
	First int `json:"first"`
	Last  int `json:"last"`
}

// MacOSKey is the macOS data of one position.
type MacOSKey struct {
	KeyCode int `json:"keyCode"`
}

// MacOSModifiers names the custom components that are macOS modifier keys.
type MacOSModifiers struct {
	Command string `json:"command,omitempty"`
}

// MacOSDeadKey is the macOS data of one dead key.
type MacOSDeadKey struct {
	State string `json:"state,omitempty"`
}

// XKBTarget is SPEC §16.5: the Linux XKB build choices (kbl-spec targets/xkb.md).
type XKBTarget struct {
	SymbolsName      string                 `json:"symbolsName,omitempty"`
	Variant          string                 `json:"variant,omitempty"`
	Description      string                 `json:"description,omitempty"`
	ShortDescription string                 `json:"shortDescription,omitempty"`
	Languages        []string               `json:"languages,omitempty"`
	Characters       string                 `json:"characters,omitempty"`
	Keys             map[string]*XKBKey     `json:"keys,omitempty"`
	CustomTypes      *bool                  `json:"customTypes,omitempty"`
	Modifiers        *XKBModifiers          `json:"modifiers,omitempty"`
	DeadKeys         map[string]*XKBDeadKey `json:"deadKeys,omitempty"`
	Compose          *XKBCompose            `json:"compose,omitempty"`
	OnLoss           *OnLoss                `json:"onLoss,omitempty"`
}

// XKBKey is the XKB data of one position.
type XKBKey struct {
	KeyName string `json:"keyName,omitempty"`
	Type    string `json:"type,omitempty"`
}

// XKBModifiers names the components that shift XKB levels.
type XKBModifiers struct {
	LevelThree string `json:"levelThree,omitempty"`
	LevelFive  string `json:"levelFive,omitempty"`
}

// XKBDeadKey is the XKB data of one dead key.
type XKBDeadKey struct {
	Keysym string `json:"keysym,omitempty"`
}

// XKBCompose is targets.xkb.compose.
type XKBCompose struct {
	Write         *bool `json:"write,omitempty"`
	IncludeLocale *bool `json:"includeLocale,omitempty"`
}
