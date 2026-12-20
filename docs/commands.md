# Commands

`yakbd` has eight commands. Each but `icon`, `targets` and `version` reads one layout file and prints a report: errors,
warnings, losses (what a format or platform could not hold), and every choice taken from a default rule.
`yakbd <command> -h` lists a command's flags; `yakbd <command> -target T -h` adds that target's own flags. Flags may
come before or after the file names.

| command | what it does |
|---|---|
| [`convert`](#convert) | converts a layout between `.kbl.json`, `.klc`, CLDR `.xml`, macOS `.keylayout`, Android `.kcm`, Keyman `.kmn` (with its `.keyman-touch-layout`), XKB symbols, kbdgen bundles, QMK `keymap.json`, `.dof` and akl.gg layout `.jsonc`, writes Kanata `.kbd`, reads a Windows layout DLL back and the keyboards of a Keyman package source `.kps` |
| [`validate`](#validate) | checks a layout file and, with `-target`, that it builds for a platform |
| [`compile`](#compile) | builds the platform files of a layout (Windows DLLs, a macOS bundle, XKB files) |
| [`installer`](#installer) | builds one ready-to-install package (Windows `-setup.exe`, macOS `.zip`, Linux `.tar.gz`) |
| [`pin`](#pin) | writes every default choice of a target into the `.kbl.json` file |
| [`icon`](#icon) | makes the taskbar icon of a Windows layout from a `.png` (or checks an `.ico`) and puts it into a `.kbl.json` file |
| [`targets`](#targets) | lists the targets, their commands and outputs, and the formats `convert` reads and writes; `-json` prints the same as one JSON object |
| [`version`](#version) | prints `yakbd` and its version; `-check` asks whether a newer release exists, `-download` fetches it |

## Targets

`compile`, `installer`, `pin` and `validate -target` build for a platform, chosen with `-target` (`yakbd targets` lists them).
The layout file must add the target: its member in `targets`, `{}` for the default rules (`"targets": {"macos": {}}`;
[targets.md](targets.md#add-a-target-to-the-file)). A target the file does not add is refused with the error
`target.notAdded`, which names the member to add, and nothing is written. Without `-target` they use the file's only
added build target. Without it, a file that adds none gets `target.notAdded`, and one that adds several is a usage
error that lists them. `yakbd targets -layout FILE` lists what a file adds.

| `-target` | builds | guide |
|---|---|---|
| `windows` | layout DLLs for x64, WOW64, x86 and ARM64; one `-setup.exe` | [Moving from MSKLC](migrating-from-msklc.md) |
| `macos` | a `.keylayout` in a `.bundle`; a `.zip` with the bundle and install steps | [macOS](macos.md) |
| `xkb` | XKB symbols, registry and Compose files for Wayland and X11; a `.tar.gz` with `install.sh` | [Linux](linux.md) |
| `android` | a folder with a key character map (`.kcm`) for physical keyboards, its resources and the manifest `<receiver>` to paste, for your own Android app | [Android](android.md) |
| `androidime` | a folder with the Kotlin sources of an Android on-screen keyboard (input method service) for one layout and the manifest `<service>` to paste, for your own Android app | [Android](android.md) |
| `ios` | one folder with the sources of one keyboard extension per layout (Swift, `layout.json`, `Info.plist`), to add to your own app | [iOS](ios.md) |
| `chromeos` | a ChromeOS input-method extension (Manifest V3) in a folder; a `.zip` of it | [ChromeOS](chromeos.md) |
| `keyman` | a Keyman package folder (sources, and with Keyman's compiler `kmc` the `.kmp`); `installer` writes the `.kmp` alone | [Keyman](keyman.md) |
| `qmk` | QMK `keymap.json` for one board (the keymap of a programmable keyboard) | [QMK](qmk.md) |
| `kanata` | a Kanata configuration file (`.kbd`) | [Kanata](kanata.md) |
| `keyd` | a keyd configuration file (`.conf`) and its compose lines; a `.tar.gz` with `install.sh` | [keyd](keyd.md) |

How a target plugs into the command line: [targets.md](targets.md).

## Flags every command shares

| flag | meaning |
|---|---|
| `-report FILE` | also write the report as JSON ([report-file.md](report-file.md)) |
| `-q` | print only errors and warnings |
| `-strict-defaults` | make every choice taken from a default rule an error (`windowsDefault.*`, `macosDefault.*`, `xkbDefault.*`, `androidDefault.*`, `androidimeDefault.*`, `qmkDefault.*`, `kanataDefault.*`, `keydDefault.*`, …) |
| `-accept KINDS` | `compile`, `installer`, `convert`: comma-separated loss kinds (or `prefix.*`) to accept for this run, on top of the file's `onLoss` (where `"accept"` accepts a kind for every run) |

Exit codes: `0` success; `1` the input has errors or the operation failed: no output file is written, but the report file is; `2` a usage error
(unknown flag, wrong arguments, unknown target): one line names the problem, such as `yakbd installer: unexpected
argument "out/": the output goes with -o`, then the command's usage follows once.

## convert

    yakbd convert in.klc out.kbl.json              # the format comes from the suffix, in both directions
    yakbd convert layout.kbl.json out.keylayout    # .kbl.json, .klc, CLDR .xml, .keylayout, .kcm
    yakbd convert -from xkb symbols out.kbl.json   # XKB symbols files have no suffix: -from / -to xkb
    yakbd convert kbdmine.dll out.kbl.json         # read an installed Windows layout DLL back
    yakbd convert sme.kbdgen out                   # a kbdgen bundle: out/<tag>.kbl.json per layout (docs/kbdgen.md)
    yakbd convert mine.kmn out.kbl.json            # Keyman source; its touch layout (&LAYOUTFILE) is read beside it
    yakbd convert layout.kbl.json mine.kmn         # writes mine.kmn and, with touch sets, mine.keyman-touch-layout
    yakbd convert -include ../kb pkg.kps out       # a Keyman package source: out/<ID>.kbl.json per keyboard
    yakbd convert layout.kbl.json mine.keymap.json  # QMK keymap.json (also a file named keymap.json; docs/qmk.md)
    yakbd convert -board layout.kbl.json keymap.json out.kbl.json   # read a keymap.json back with that board and host table
    yakbd convert layout.kbl.json mine.kbd          # Kanata
    yakbd convert layout.kbl.json mine.conf         # keyd: mine.conf, and mine.compose for characters U+0080 and above
    yakbd convert de mine.kbl.json -from keyd       # a keyd .conf file or one of keyd's layout snippets (docs/keyd.md)
    yakbd convert layout.kbl.json board.layout.json # VIA saved layout; board.vil for Vial (written only, docs/via.md)
    yakbd convert canary.dof canary.kbl.json       # a .dof layout file (docs/dof-akl.md)
    yakbd convert night.jsonc night.kbl.json       # an akl.gg layout file; -from akl / -to akl for another suffix

| flag | meaning |
|---|---|
| `-from F`, `-to F` | the format by name, for a file without a suffix: `kbl`, `klc`, `cldr`, `dll`, `keylayout`, `kcm`, `kmn`, `keymantouch`, `kps`, `xkb`, `kbdgen` (a folder), `qmk`, `dof`, `akl`, `keyd` (`.conf`); written only: `kanata` (`.kbd`), `via` (`.layout.json`), `vial` (`.vil`) |
| `-o FILE` | the output file, instead of the second argument (its suffix gives the format; a folder only for a kbdgen bundle or several layouts) |
| `-variant V` | XKB input: the `xkb_symbols` section to read (default: the file's default section) |
| `-compose FILE` | XKB: the Compose file of the dead keys (read with an XKB input; written next to an XKB output) |
| `-include DIRS` | XKB input: folders of included symbols files; `.kps` input: folders of the keyboards' `.kmn` sources; separated by `:` |
| `-layout TAG` | kbdgen input: convert only `layouts/TAG.yaml`; `.kps` input: only the keyboard with this ID; into the output file. Without it a bundle or package of several layouts gives a folder, and `-report` a folder of `<tag>.report.json` |
| `-tests FILE` | CLDR input: a CLDR keyboard test file to add |
| `-msklc` | `.klc` output for MSKLC's editor: report what it would change |
| `-langid XXXX` | the Windows LANGID to record when the input has none (a DLL never has one; on Windows the import takes it from the registry when the registry names the DLL under one language, [dll-import.md](dll-import.md) §2) |
| `-langid auto` | DLL input on Windows: when the registry names the DLL under several languages, take the lowest KLID whose Layout Text is a plain layout name (no ` - `, as in `Chinese (Traditional) - US Keyboard`); `kbdus.dll` gives `0409` "US". The report's `dll.registration` names the KLID taken. Without a registry (other systems, `-no-registry`) it takes nothing. The result is the file's `targets.windows.registration.langId`, which can also be set there by hand |
| `-keep-keyboard-type` | DLL input: keep its keyboard type and subtype |
| `-no-registry` | DLL input on Windows: do not read the LANGID and Layout Text from the registry: the result depends on the DLL alone |
| `-accept KINDS` | loss kinds to accept for this run; for a `.kbl.json` input on top of its `onLoss` |
| `-host FILE` | `qmk`, `kanata` output and `qmk` input: fill `hostLayout` from the host's layout file ([qmk.md](qmk.md)) |
| `-board FILE`, `-board-layout NAME`, `-keyboard NAME` | `qmk` output and input: fill `targets.qmk` from the board's `info.json` (or another `.kbl.json`), its layout macro, and the QMK keyboard name ([qmk.md](qmk.md)) |

Given with any other input and output, `-host`, `-board`, `-board-layout` and `-keyboard` are not used: the report
has the warning `cli.fillUnused` naming them, and the conversion goes on. The commands `compile`, `validate` and
`pin` have these flags only for `-target qmk` and `kanata`. Another target refuses them as unknown flags (exit 2).

The loss kinds found while reading or writing follow the input file's `onLoss` (with `targets.T.onLoss` of the output
format's target, such as `targets.klc` and `targets.windows` for a `.klc`) and `-accept`, as for a build. An import (any input
but `.kbl.json`) always writes the `.kbl.json` file: what it could not take is in the report, at most as a warning.
It writes nothing only when there is no layout to write: a DLL of an architecture yakbd does not read
(`dll.architectureUnsupported`), a `.kps` keyboard whose `.kmn` is not found (`kmn.sourceMissing`; `-include` names
more folders), or a file it cannot read as a layout (the report says why).

**Outputs.** A format other than `.kbl.json` is written only when the layout adds its member (`klc` for `.klc`,
`cldr` for CLDR `.xml`, `macos` for `.keylayout`, `xkb`, `android` for `.kcm`, `keyman` for `.kmn`, `qmk`, `via`,
`vial`, `kanata`, `keyd`, `dof`, `akl`, `kbdgen`; `yakbd targets -json` gives each format's `member`). Otherwise `convert`
writes nothing and fails with `target.notAdded`, naming the member. An import (into `.kbl.json`) adds the member of
the format it reads and no other ([targets.md](targets.md#add-a-target-to-the-file)), so converting `in.klc` to
`out.keylayout` is refused: convert to `.kbl.json`, add `"macos": {}` there, and convert that file. `-langid` with a
`.kbl.json` output whose layout does not add `windows` writes no LANGID and says so (`cli.langid`, a warning).

More: [Recovering a layout from a DLL](recover-a-layout.md), [CLDR keyboards](cldr.md), [kbdgen bundles](kbdgen.md), [Keyman](keyman.md), [.dof and akl.gg layout files](dof-akl.md), [keyd](keyd.md).

## validate

    yakbd validate layout.kbl.json                 # the file only
    yakbd validate -target macos layout.kbl.json   # and what a macOS build would drop or default

`-windows` is the same as `-target windows`.

With `-target`, `validate` builds for that target without writing anything and reports what the build reports, with
the same severities and exit code. For Windows it builds the installer package (not written), with the checks and
exit code of `installer`, with one difference: a file without `targets.windows.registration.langId` gets the warning
`windows.langIdMissing` in place of `installer.supplies` (the message says that a bare DLL build needs `langId` and
that an installer takes the language when it is installed). `"windows.langIdMissing": "error"` in the file's
`targets.windows.onLoss.kinds` (or `onLoss.kinds`) makes such a file fail, as `compile` does; setting `langId` removes
the entry.

**Tests.** `validate` also runs the file's own `tests` (SPEC §15), with or without `-target`. They run on the
format's model (SPEC §14: resolution, the dead-key machine, `transforms.simple`), not on a target build, so a test
checks what the file says, and the build's losses (for example `windows.deadKeyResultUnencodable`) say what a target
types differently. A check that does not hold is an error `kbl.testFailed` at that step (`/tests/<f>/suites/<s>/tests/<t>/steps/<n>`),
naming the suite and test (`"suite/test", step 3: check wants "é", the layout types "´e"`). A test that needs
something the runner does not model is listed as `kbl.testNotRun` (info) with the reason, never counted as passed:
markers, reorder or backspace transforms, a transform that does not expand to literal rules, a `longPress` other
than 0 or one on a key without `longPressDefaultKeyId`, a function key other than `backspace`, `space`, `shift`
and `capsLock`. Repertoires are not run
(`kbl.testNotRun`). Num Lock counts as on. One `kbl.tests` entry (info) at `/tests` gives the counts. `compile`,
`installer` and `pin` do not run tests.

Every command reads `.kbl.json` formats 0.12 and 0.13 (`"kbl": "0.13"`, `"$schema":
"https://yakbd.github.io/kbl-spec/schema/0.13/kbl.schema.json"`). A file of another format version (the withdrawn
0.1 to 0.8, or a newer one) is refused with one error, `kbl.schema` at `/kbl`, whose message names 0.12 and 0.13. A
0.12 file with a member that is new in 0.13 (`targets.keyd`, the provenance format `keyd`, a `keyd.*` loss kind) is
refused with `kbl.schema` at that member; the message says to set `"kbl"` and `"$schema"` to 0.13.

yakbd writes new files and imports as format 0.13. It writes a 0.12 file back as 0.12 (`pin`, `convert` to
`.kbl.json`), unless the layout now has a member that is new in 0.13: then it writes 0.13, moves `$schema` to the
0.13 schema when it named the 0.12 one, and the report has the info `kbl.versionRaised`.

A kbdgen bundle or a Keyman package source (`.kps`) that holds one layout is read like a file by `validate`,
`compile`, `installer` and `pin` (a `.kps` keyboard's `.kmn` beside the `.kps`). One that holds several layouts is an error
(`io.layout`): convert the one you want first (`convert -layout`). Such a file adds only its own output, `keyman` for a
`.kps` and `kbdgen` for a bundle (a format, no build target). To build a bundle's layout, convert it to `.kbl.json`
and add the target there.

## compile

    yakbd compile layout.kbl.json                        # Windows DLLs, one folder per build
    yakbd compile -build x64,wow64 layout.kbl.json       # only these Windows builds
    yakbd compile -target macos layout.kbl.json          # <bundleName>.bundle
    yakbd compile -target xkb -o out layout.kbl.json     # out/xkb/ and out/compose/
    yakbd compile -target androidime layout.kbl.json    # <id>-androidime/: keyboard sources for your app
    yakbd compile -target android layout.kbl.json       # <id>-android/: .kcm and resources for your app
    yakbd compile -target qmk layout.kbl.json           # keymap.json
    yakbd compile -target kanata layout.kbl.json        # <slug of metadata.id>.kbd
    yakbd compile -target keyd layout.kbl.json          # <name>.conf, and <name>.compose for characters U+0080 and above

| flag | meaning |
|---|---|
| `-o DIR` | output folder (default `.`; `android`, `androidime`: the folder itself, default `<slug of metadata.id>-android`, `-androidime`; `qmk`, `kanata`: the file, default `keymap.json`, `<slug of metadata.id>.kbd`; `keyd`: the folder of `<name>.conf` and `<name>.compose`, `<name>` from `targets.keyd.name`) |
| `-build LIST` | Windows: the builds (`x64`, `wow64`, `x86`, `arm64x`, `arm64`); default: the file's `targets.windows.builds` |
| `-langid XXXX` | Windows: LANGID for this run when the file has no `targets.windows.registration.langId`; a DLL build without either fails with `windows.langIdMissing` (set the member in the file; the message names the known LANGIDs of `metadata.id`'s language; `"accept"` in the file's `onLoss` writes the strings under `0000`) |
| `-emit-expectations` | also write a file listing what every key types (Windows: `<name>.expect.txt`; macOS, XKB, ChromeOS: `expect.tsv`) |
| `-package P` | `android`: the Java package of the layout's receiver class; `androidime`: the Kotlin package of the keyboard's sources (default the file's `packageName`, else `org.yakbd.keyboard.<id>.kcm` / `.ime`) |
| `-touch-file FILE` | `androidime`: also write the touch runtime file (the keyboard's asset) to this file |
| `-kmc PATH` | `keyman`: Keyman's compiler (default: `kmc` on `PATH`; `off`: write the sources and the `kmc` commands) |
| `-route R` | `keyman`: `ldml` or `kmn` (default `targets.keyman.route`, else `kmn` for a file with touch sets) |
| `-host FILE` | `qmk`, `kanata` (also `pin`, `validate`): fill `hostLayout` for this run from the host's layout file (`.klc`, `.dll`, `.keylayout`, XKB symbols, `.kbl.json`) |
| `-board FILE`, `-board-layout NAME`, `-keyboard NAME` | `qmk` (also `pin`, `validate`): fill `targets.qmk` for this run from the board's `info.json`, or another `.kbl.json` ([qmk.md](qmk.md)) |

## installer

    yakbd installer layout.kbl.json                  # <dllName>-setup.exe for every Windows architecture
    yakbd installer -target macos layout.kbl.json    # <bundleName>.zip: the bundle and a README
    yakbd installer -target xkb layout.kbl.json      # <name>.tar.gz: the files, install.sh and a README
    yakbd installer -target keyman layout.kbl.json   # <packageId>.kmp, built with kmc
    yakbd installer -target keyd layout.kbl.json     # <name>.tar.gz: the .conf, compose lines, install.sh and a README

| flag | meaning |
|---|---|
| `-o FILE` | the output file; an existing directory gets the default file name inside it (`-o out` writes `out/<dllName>-setup.exe`) |
| `-build LIST` | Windows: the machine kinds to carry (`x64`, `arm64`, `x86`); default: all |
| `-enable`, `-signin` | Windows: `true`/`false`, enable the layout for the user, or also for the sign-in screen and new users |
| `-langid XXXX` | Windows: LANGID for this run when the file has no `targets.windows.registration.langId`; without either, the installer takes the user's keyboard language when it runs (reported as the warning `installer.supplies`, below) |
| `-kmc PATH`, `-route R` | `keyman`: as for compile; the `.kmp` needs `kmc` (`-kmc off` is refused) |

`android`, `androidime` and `ios` have no `installer`: `installer -target` with one of them is a usage error (exit 2)
whose message names `yakbd compile -target <name>`, which writes what the platform takes.

**Members the installer supplies.** A Windows file without `targets.windows.registration.langId` builds an
installer with one warning, `installer.supplies` at that member (`validate -target windows` reports the warning
`windows.langIdMissing` instead, see [validate](#validate); `compile` fails with it). It says that leaving `langId` out is a supported choice (the
installer then uses the user's keyboard language at install time, or `LANGID=XXXX` on its command line), and offers a
value only as the way to fix the layout to one language or to build a bare DLL (`compile`), which needs one (the known LANGIDs of `metadata.id`'s language, or
`-langid`). It is a diagnostic of the tool, not a loss kind (kbl D290): it never fails a run, and `onLoss`,
`-accept` and `-strict-defaults` do not change it. Setting `langId` or passing `-langid` removes it. `langId` is the
only such member: `klid` and `layoutId` are allocated by the installer but not needed by a DLL, and
`keyboardType` is compiled into the DLL, so no installer can supply it ([report-file.md](report-file.md) §8).

**A DLL name the installer cannot use** (from 0.7.1, kbl D300). The installer never overwrites a file it does not
own, so it refuses a `targets.windows.dllName` (or the name rule `dllName` makes from `metadata.id`) that is the name
of a layout DLL Windows ships, such as `kbdda` or `kbdus`, which an import of one of Windows' own DLLs keeps.
`installer` and `validate -target windows` report it as the error `installer.dllNameTaken`, `compile` as a warning
(`compile` still builds a bare DLL of that name). The message suggests a
free name from `metadata.id` or `metadata.name`; pick any new name of 1 to 8 characters (a letter, then letters,
digits or `_`). A `dllName` equal to the DLL or `.klc` file the layout was imported from
(`metadata.provenance.source`) is a warning: where that layout is installed, its file has the name. A diagnostic,
not a loss kind: `onLoss` and `-accept` do not change it ([report-file.md](report-file.md) §8).

**A Layout Text Windows does not show** (from 0.8.1). Windows shows the DLL's name, string 1000
(`targets.windows.strings.layoutName` for the layout's LANGID, by rule `metadata.name`), in the input switcher and in
Settings. Windows reads the `Layout Text` registry value (`targets.windows.registration.layoutText`, by rule
`metadata.name`) only when that string is missing. When the two differ, `installer` and `validate -target windows`
report the warning `installer.layoutTextNotShown` at `/targets/windows/registration/layoutText`. Its message names
the name Windows shows and where it comes from, and `detail.shown` holds it. Set `strings.layoutName` (or `metadata.name`)
to the name you want shown and `layoutText` to the same. A file that sets neither, or both the same, gets no warning.
`pin` does not change the outcome. Plain `validate` (no target) does not report it. A diagnostic, not a loss kind
([report-file.md](report-file.md) §8).

What the Windows installer does and its command line: [installer.md](installer.md),
[installer-cli.md](installer-cli.md).

## pin

    yakbd pin layout.kbl.json                        # rewrite the file with every Windows default written out
    yakbd pin -target xkb layout.kbl.json pinned.kbl.json
    yakbd pin -target keyman layout.kbl.json        # targets.keyman, the route included
    yakbd pin -target keyd layout.kbl.json          # targets.keyd: ids, name, key names, Caps Lock and dead-key order
    yakbd pin -target qmk -board info.json -keyboard dz60 -host us.klc layout.kbl.json   # board, host table and qmk defaults

A pinned file carries every choice itself and no longer depends on yakbd's default rules for that target. One
exception: a Windows file without `registration.langId` stays without one, because the installer takes the user's
keyboard language when it runs ([targets.md](targets.md) §1).

`pin` applies the file's `onLoss` as a build does, to the installation rules too: a fixed `registration.klid` that
does not fit `langId` (`windows.registrationInvalid`), when the file accepts that kind, is left out of the pinned file
and left to the installer. A file pinned after accepting `windows.tooManyColumns` rebuilds with that kind (accepted)
and no `windowsDefault.modNumber`: the layer states past the 15th column stay without one.

## icon

    yakbd icon logo.png                               # writes logo.ico beside it
    yakbd icon logo.png -into layout.kbl.json         # puts the icon into the layout (placement dll)
    yakbd icon logo.ico -into layout.kbl.json -placement file
    yakbd icon logo.png -json                         # {"ico": base64, "frames": [...], "diagnostics": [...]}

The icon a Windows layout shows in the taskbar's input indicator and in the Windows key + Space list instead of the
language's abbreviation (`targets.windows.indicatorIcon`; kbl `targets/windows.md` §2.2). Only `.png`
and `.ico` are read:

- a `.png` (any colour type, 8 or 16 bits, with or without alpha) becomes an `.ico` with square frames of 16, 20, 24,
  28, 32, 40, 48, 56, 64 and 80 px, the sizes Windows picks predictably at 100 % to 250 % display scaling. Each frame
  is resampled with Lanczos3 on premultiplied alpha and stored as a 32-bit PNG. A non-square image is centred on a
  transparent square (warning `icon.notSquare`), an image smaller than 80 px is upscaled (warning `icon.small`).
  Draw for 16 px: the indicator draws the icon in a 16 px square at 100 % (32 px at 200 %), never larger.
- an `.ico` is checked and kept byte for byte: it must parse and every frame must be a decodable PNG or bitmap
  (error `icon.invalid`); non-square frames (`icon.notSquare`) and sizes of the set above it lacks
  (`icon.sizesMissing`, the detail lists them) are warnings.

Without `-o`, `-json` or `-into`, a `.png` is written as an `.ico` of the same name beside it and an `.ico` is only
checked. `-into FILE` sets `targets.windows.indicatorIcon` of a `.kbl.json` file that adds the `windows` output and
writes it back in the writer's form. A file without `targets.windows` is refused with `target.notAdded` and left as it
is. `-placement
dll|file` (with `-into`; without it the file's placement stays) chooses where the installer puts the icon: `dll`
(the default) builds it into the layout DLL as its only icon group; `file` installs the `.ico` as a file of its own
([installer.md](installer.md) §2.6), which can be replaced without a restart. `validate -target windows`, `compile` and
`installer` check the icon of a file with the same diagnostics. `-q` prints only errors and warnings; `-report` and
`-strict-defaults` do not apply.

## targets

    yakbd targets          # one line per target: what it builds from, its commands and what each writes
    yakbd targets -json    # the same as JSON, with every flag of each command and the formats
    yakbd targets -layout layout.kbl.json          # the outputs the file adds: "<member>\ttarget" or "<member>\tformat" per line
    yakbd targets -layout layout.kbl.json -json    # {"layout", "outputs": [...], "buildTargets": [...]}

What it lists comes from the tool itself (the target registry and the format table), so it always matches the
commands. `-json` prints one object:

| member | meaning |
|---|---|
| `format` | `2` (yakbd 0.12.0 on; `1` had `defaultTarget`); a later tool adds members and keeps this number unless a member changes meaning |
| `tool` | the tool's version, as `yakbd version` prints it |
| `outputs[]` | every member of `targets` a file can add, in the schema's order: `name` and `kind` (`target`: a build target `-target` names; `format`: a format only `convert` writes) |
| `targets[]` | `name`, `defaultsKind` (the prefix `-strict-defaults` makes an error), `layers` (`hardware`, `touch` or `touchOrDerived`: what it builds from, [targets.md](targets.md) §5), `commands` |
| `commands.<command>` | one entry per command the target has (`compile`, `installer`, `pin`, `validate`): `output`, `default`, `suffix`, `flags` |
| `output` | what `-o` names: `dir` (a folder the build is written into), `folder` (the folder the build becomes) or `file`; absent without `-o` |
| `default`, `suffix` | `-o`'s default as its help says (`.`, `<packageId>.kmp`), and a file's suffix (`.kmp`, `.tar.gz`) |
| `flags[]` | the target's own flags of that command, `name` and `usage` (`package`, `kmc`, `route`, ...); the shared ones are `sharedFlags[]` |
| `formats[]` | `name` (the value of `-from` / `-to`), `suffix` (absent: named only by `-from` / `-to`), `read`, `write`, `folder` (a folder, a kbdgen bundle), `manyLayouts` (a read gives several layouts, a `.kps`), `member` (the output a write needs the file to add), `adds` (the members an import into `.kbl.json` adds) |

With `-layout FILE`, `targets` prints the outputs that layout file adds instead, in the schema's order; with `-json`,
one object: `layout` (the file as given), `outputs[]` (every added member) and `buildTargets[]` (the added build
targets). A file that cannot be read is exit code 1 with its report on stderr.

## version

    yakbd version                                   # yakbd 0.4.0
    yakbd version -check                            # asks whether a newer release exists
    yakbd version -check -json                      # the same as one JSON object
    yakbd version -check -json -product editor -current 0.4.0   # for the editor: its own release
    yakbd version -check -download ~/Downloads      # downloads the newer release's installer for this computer

`version` prints `yakbd` and the tool's version. With `-check` it fetches the small file `release.json` of the newest
release ([updates.md](updates.md): the address, what is sent, and how the automatic notice is turned off) and prints
one line on stdout, `yakbd 0.4.1 is available: <release page>` or `yakbd 0.4.0 is up to date`. When the file cannot
be fetched or read (offline, a proxy, a timeout of 3 seconds), it prints one line on stderr. The exit code is 0
either way: a failed check is not an error of the tool.

| flag | meaning |
|---|---|
| `-check` | check now, also in a development or rehearsal build, which never checks by itself |
| `-json` | print one JSON object (below) instead of the line |
| `-product P` | `yakbd` (the default) or `editor`: whose newest release to ask for |
| `-current V` | the version to compare with (a semantic version such as `0.4.0`); the default is the tool's own version with `-product yakbd`, and it is required with `-product editor` |
| `-download DIR` | when a newer release exists, download its file for this computer into the folder `DIR` (below) |

`-json`, `-product`, `-current` and `-download` need `-check`. `-json` prints one object on stdout; later versions only
add members:

| member | meaning |
|---|---|
| `product` | `yakbd` or `editor`, as asked |
| `current` | the version compared with (`-current` or the tool's own) |
| `latest` | the newest release's version, `major.minor.patch`; absent when the check failed |
| `page` | the newest release's page on GitHub, `https://github.com/yakbd/<repo>/releases/tag/v<latest>`, built by the tool from the constant repository and the checked version, never taken from the downloaded file; absent when the check failed |
| `newer` | `true` when `latest` is above `current` (semantic-version precedence, numbers compared as integers, a pre-release below its release); `false` otherwise and when the check failed |
| `error` | present only when the check (or, with `-download`, the download) failed: one line saying why (the same line is printed on stderr) |
| `file` | with `-download`: the downloaded file's full path; absent when nothing was downloaded |
| `kind` | with `-download`, beside `file`: what the file is, `setup` (a Windows installer: run it), `dmg` (a macOS disk image: open it, drag the app to Applications), `appimage` (the Linux editor itself, made executable: start it) or `archive` (a `.tar.gz` of yakbd: unpack it) |

    {"product":"yakbd","current":"0.4.0","latest":"0.4.1","page":"https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.1","newer":true}
    {"product":"editor","current":"0.4.0","newer":false,"error":"fetching the editor's release.json: timeout after 3s"}

`-product editor` asks for `yakbd/yakbd-gui`; `<repo>` is `yakbd-cli` for `yakbd`. A newest release whose
`release.json` has a pre-release version, another product or another format is not used: the check fails with an
`error`.

### Downloading a release: `-download DIR`

With `-download DIR` and a newer release, `version` downloads that release's file for this computer into `DIR` (an
existing folder) and checks it before giving it its name. Without a newer release it downloads nothing and answers as
`-check` does. The editor's "Download and install" runs it ([updates.md](updates.md#downloading-an-update)).

| product | Windows (any) | macOS | Linux x86-64 | Linux ARM64 |
|---|---|---|---|---|
| `yakbd` | `yakbd-cli-setup.exe` | `yakbd-macos.tar.gz` | `yakbd-linux-amd64.tar.gz` | `yakbd-linux-arm64.tar.gz` |
| `editor` | `yakbd-gui-setup.exe` | `yakbd-gui.dmg` | `yakbd-gui-x86_64.AppImage` | `yakbd-gui-aarch64.AppImage` |

The file name comes from this table (the machine `yakbd` was built for), never from `release.json`. It must be listed
there with its size and SHA-256. The address is built from the constant repository and the checked version,
`https://github.com/yakbd/<repo>/releases/download/v<latest>/<file>`.

1. The file is written as `<file>.part` in `DIR` (an earlier `.part` of the same name is replaced). An answer whose
   length differs from the size in `release.json` is refused at once, and more bytes than that size are never read. When
   no byte arrives for 30 seconds, the download fails.
2. When all bytes are there, their size and SHA-256 must equal `release.json`'s; otherwise the `.part` file is deleted
   and the download fails. These values come from the same release as the file: they catch a broken download, not a
   forged release ([updates.md](updates.md#downloading-an-update)).
3. On Windows the file gets Windows' download mark (the `Zone.Identifier` stream with `ZoneId=3`, the Internet zone),
   as a browser's download does, so that Windows checks it before it runs ([updates.md](updates.md#downloading-an-update)).
   A disk that cannot hold the mark (FAT32, exFAT) gives a warning on stderr, not a failure. An AppImage is made
   executable (mode 0755).
4. The `.part` file is renamed to `<file>`. A file of that name already in `DIR` is never overwritten: when it has the
   same bytes, it is the result and the `.part` file is deleted; otherwise the name gets ` (1)`, ` (2)` ... before
   its suffix (`yakbd-gui-setup (1).exe`, `yakbd-linux-amd64 (1).tar.gz`).
5. It prints the full path, `YAKBD Editor 0.4.1 downloaded: <path>`, on stdout.

Interrupted (Ctrl+C) or failed, it deletes its `.part` file and exits with 1 (also when the check itself failed).
The first JSON line names the `.part` file. With `-json` it prints JSON
Lines: first `{"event":"download","part":"<path of the .part file>","size":<bytes>}`, then
`{"event":"progress","received":<bytes>,"size":<bytes>}` at most every 200 ms, and last the object above with
`file` and `kind` (or `error`). Lines with `event` are additive: a reader ignores events it does not know.

    {"event":"download","part":"C:\\Users\\me\\Downloads\\yakbd-gui-setup.exe.part","size":51868780}
    {"event":"progress","received":8388608,"size":51868780}
    {"product":"editor","current":"0.4.0","latest":"0.4.1","page":"https://github.com/yakbd/yakbd-gui/releases/tag/v0.4.1","newer":true,"file":"C:\\Users\\me\\Downloads\\yakbd-gui-setup.exe","kind":"setup"}

`YAKBD_UPDATE_URL` ([updates.md](updates.md#testing-yakbd_update_url)) moves the download too: the file is fetched
from the same folder as that `release.json`, and only when that address is on this computer (`127.0.0.1`, `::1` or
`localhost`). Another address is refused for `-download`. A computer without a file in the table (another system or
machine) gets an `error`.

Every other command may print one more line on stderr after it finishes, at most once a day, when a newer yakbd
exists. [updates.md](updates.md) says when, and how to turn it off. It never changes the exit code or stdout.
