# The report file (`-report`)

Every command that reads a layout (`compile`, `installer`, `convert`, `validate`, `pin`) prints its report as text
on stderr. With `-report FILE` the same report is also written as JSON. The text may change; the JSON file's shape
is described here and stays stable within one `format` (§6). It is written by `internal/cli/report.go`; the tests in
`internal/cli/report_test.go` check this contract for every command over the spec's examples, the reference
corpus and the CLDR keyboards (each converted to `.kbl.json` first).

## 1. When it is written

- Exit code 0: success. Exit code 1: the input has errors, or the operation failed; no output file is written, but
  the report file is.
- Every exit code 1 has at least one `error` entry that says why (since 2026-12-09). Besides the input's own errors
  these are `build.failed` (a target's build stopped, for example because Keyman's compiler `kmc` is missing; the
  message is the target's), `io.write` (an output file could not be written, `where.file` names it; output files are
  written before the report), `io.host` and `io.board` (the file of `-host` or `-board` was not read as one, docs/qmk.md) and
  `cli.failed` (a failure no other entry explains: a fault of yakbd). What `-host`, `-board` and `-keyboard` filled is
  listed as `cli.host` and `cli.board` (info), the layout macro a `keymap.json` import took from the keymap as
  `cli.boardLayout` (info), each position a board added as `board.positionAdded` (info, one entry per
  position, kbl D332); fill flags a `convert` does not use as `cli.fillUnused` (warning, `detail.flags` names them).
- Exit code 2: a usage error (unknown flag, wrong number of arguments, an unknown `-target` or a command the target does not have, docs/targets.md). One error line (for example the unexpected argument) and the usage text go to stderr and **no**
  report file is written.
- `yakbd version` prints `yakbd V` and writes no report; `tool.version` of every report (§2) is the same `V`.

## 2. Shape

```json
{
  "format": 1,
  "tool": { "name": "yakbd", "version": "0.4.0" },
  "command": "validate",
  "input": { "file": "minimal-qwerty.kbl.json", "format": "kbl.json" },
  "entries": [
    {
      "class": "loss",
      "severity": "accept",
      "kind": "windows.ctrlLetterFallback",
      "where": { "pointer": "/hardware/layers" },
      "message": "Ctrl+letter gives U+0001 to U+001A on 26 key(s) the file leaves empty"
    },
    {
      "class": "defaulted",
      "severity": "accept",
      "kind": "windowsDefault.dllName",
      "where": { "pointer": "/targets/windows/dllName", "missing": true },
      "message": "DLL name entk0kbl from metadata.id",
      "detail": { "value": "entk0kbl" }
    }
  ]
}
```

| member | meaning |
|---|---|
| `format` | the version of this shape, 1 today (§6) |
| `tool.name`, `tool.version` | `yakbd` and the version `yakbd version` prints |
| `command` | the command: `compile`, `installer`, `convert`, `validate` or `pin` |
| `input.file` | the input file as given on the command line |
| `input.format` | `kbl.json`, `klc`, `cldr` (CLDR keyboard XML), `dll`, `keylayout` (macOS, since 2026-11-28) or `xkb` (an XKB symbols file, named by `convert -from xkb`, since 2026-11-28), `kbdgen` (a kbdgen bundle folder, since 2026-11-28), `qmk` (a QMK `keymap.json`, by the name `keymap.json` or `*.keymap.json` or `-from qmk`, format 0.8), `dof` (a `.dof` file) or `akl` (an akl.gg layout `.jsonc`; both since 2026-12-13), `keyd` (a keyd `.conf` file or layout snippet, by `.conf` or `-from keyd`, since 2026-12-20), by the file's extension or convert's `-from`; empty for an unknown one |
| `input.layout` | kbdgen input only (since 2026-11-28): the layout of the bundle the report is for (its file `layouts/<layout>.yaml`). A bundle with several layouts gives one report per layout: `convert -report DIR` then names a folder and writes `DIR/<layout>.report.json` (docs/kbdgen.md §1) |
| `entries` | every entry, in the order the steps made them; an empty list when there is nothing to say |
| `class` | `diagnostic` (a remark on the input), `loss` (data a conversion or build dropped or changed) or `defaulted` (a value a default rule chose, §4) |
| `severity` | `info`, `accept` (a loss a policy accepts), `warning` or `error`; any `error` means exit code 1 |
| `kind` | a stable identifier: the spec's loss kinds (SPEC §17.3), `windowsDefault.<rule>`, or a diagnostic code of the tool (`kbl.schema`, `klc.vk.unknown`, `ios.runtime` (§7), ...); policies (`onLoss`, `-accept`) refer to it |
| `where` | the location, §3; every member optional |
| `message` | the text of the entry; its wording may change |
| `detail` | free-form data of some kinds; for `defaulted` entries `value` (the chosen value) and, for a rule that fills several members, `fields` (§4); `inFile`, `inFileMember`, `accepted` (below) |

An `error` entry of a loss or defaulted kind that is not fatal carries `detail.inFile` (since 2026-12-09): what to
change in the input file to get through, the member to set or the `onLoss` member that lowers the kind, such as
`set targets.windows.onLoss.kinds["windows.langIdMissing"] or onLoss.kinds["windows.langIdMissing"] to "warning" or
"accept"`. Its message ends with the same text after `; in the file: `. An entry at `warning` or `accept` has no
`inFile`. Some kinds also carry, at every severity, `detail.inFileMember` (the member of the file that settles the
entry) and `detail.accepted` (what the build makes when the kind is accepted; an error entry's message then ends
with ` (accepted: ...)`).

## 3. Locations

| member of `where` | meaning |
|---|---|
| `pointer` | a JSON Pointer ([RFC 6901](https://www.rfc-editor.org/rfc/rfc6901)) into the **input document**. Present only when the input is a `.kbl.json` file and the entry concerns a place in it; `""` is the whole document (a schema error on the top-level object) |
| `missing` | `true` when the input document has no value at `pointer`: the entry concerns a member the file leaves out (a default rule fills it, §4, or the entry asks for it, such as `windows.langIdMissing` at `/targets/windows/registration/langId`). The pointer then names that member; the deepest value of the document along it is an object, the place the member would be added |
| `path` | any other location. It **never** points into the input document. For a `.kbl.json` input it names a part of the output: a table of the DLL (`DLL`, `MODIFIERS`, `pusVSCtoVK`), a build (`x64`), a machine kind of the installer (`arm64`). For any other input (`.klc`, CLDR XML, a DLL), a `path` that starts with `/` names a place in the layout read from it, in `.kbl.json` terms (what `convert` would write), not a place in the input file |
| `file`, `line` | the file the entry comes from, and the 1-based line when known: `.klc` diagnostics give both; the CLDR reader gives the file |

`pointer` names a place in the input document; `missing` says whether the member is there yet. An entry without
`pointer` concerns the whole run, not a place in the file. A binding is located at the layer that holds it
(`/hardware/layers/2/bindings/KeyQ`); an output no layer binds is located at its position (`/positions/KeyQ`).

There are no line or column numbers for `.kbl.json` input. A file that is not valid JSON gives one entry
(`kbl.json`) without a pointer.

## 4. Defaults

Each choice a default rule of the Windows target makes (the spec's `targets/windows.md` and
`targets/windows-install.md`) is one entry of class `defaulted`, kind `windowsDefault.<rule>`, severity `accept`
(`-strict-defaults` makes them errors). It points at the member the rule fills, which is where `yakbd pin` writes
the value. `missing` is `true` unless that member (or, for several members, the object that holds them) is in the
file already. A rule that fills several members points at the deepest object that holds all of them and lists their
pointers in `detail.fields`:

| rule | `pointer` | `detail.fields` |
|---|---|---|
| `dllName`, `builds`, `kbdVersion`, `keyboardType`, `scanCodeTableSize`, `tables` | `/targets/windows/<rule>` | |
| `altGr`, `shiftLock`, `lrmRlm` | `/targets/windows/localeFlags/<rule>` | |
| `modifierBits`, `modNumber` | `/targets/windows/modifiers/bits`, `/targets/windows/modifiers/modNumber` | |
| `vk` | `/targets/windows/keys/<id>/vk`, or `/targets/windows/keys` | each `/targets/windows/keys/<id>/vk`, positions added from Table A included (`detail.value.addedFromTableA` names those; pin also writes them to `/positions/<id>`) |
| `scanCodeFlags`, `attributes` | `/targets/windows/keys/<id>/<rule>`, or `/targets/windows/keys` | each `/targets/windows/keys/<id>/<rule>` |
| `deadCharacter` | `/targets/windows/deadKeys/<id>/character`, or `/targets/windows/deadKeys` | each `/targets/windows/deadKeys/<id>/character` |
| `strings`, `versionInfo`, `registration` | `/targets/windows/<object>/<member>`, or `/targets/windows/<object>` | each member filled |
| `productCode` | `/targets/windows/registration/productCode` | |
| `enableForUser`, `enableForSignInAndNewUsers` | `/targets/windows/install/<rule>` | |
| `uninstallEntry` | `/targets/windows/install/<member>`, or `/targets/windows/install` | each of `productName`, `productVersion`, `publisher` filled |

The other targets' rules (`macosDefault.*`, `xkbDefault.*`, `keydDefault.*`, ...) are entries of the same shape: one
entry per rule, at the member it fills, `detail.value` the chosen value. `keydDefault.<rule>` (since 2026-12-20,
format 0.13): `ids`, `name`, `keyName` (at `/targets/keyd/keys`), `capsLock` and `deadKeys` (the dead keys' order),
at `/targets/keyd/<rule>`.

With one member, `detail.fields` is left out and `pointer` is that member. `detail.value` holds the chosen value,
as before (for the multi-member rules, the members or positions it concerns).

One entry fills nothing: for a Windows file without `registration.langId`, `windowsDefault.registration` carries
`detail.langId: "atInstall"` (the installer takes the user's keyboard language when it runs, kbl D284) and its
message says so. Its `pointer` and `detail.fields` name only the members the rule filled; when it filled none (a
pinned file), `pointer` is `/targets/windows/registration` and `detail.value` is `"atInstall"`. `pin` never writes
a `langId`, so a pinned file keeps this entry.

## 5. Command line

Flags may come before, between or after the arguments, in every command: `yakbd validate layout.kbl.json -windows
-report r.json` is the same as `yakbd validate -windows -report r.json layout.kbl.json`. `--` ends the flags: every
argument after it is a file name, even one that starts with `-`. There is no standard input or output mode: `-` is
a file name.

## 6. Stability

- Within one `format`, members are only added, never renamed or removed; a reader ignores members it does not know.
- A change that would make an old reader misread the file (a member's meaning, the rules of §3) raises `format`.
- `kind` values are stable: a kind is renamed only with the spec's loss kinds, and a renamed kind is named in the
  release notes. Messages are not stable.

## 7. Keyboard sources (since 2026-11-29)

An `ios` build adds a `diagnostic` entry of kind `ios.runtime`, severity `info`, without `where.path`. The keyboard's
Swift sources are part of yakbd. `detail.version` is their version and `detail.touchRuntime` the touch runtime file
version the build wrote.

## 8. Tests and other entries with a detail (since 2026-11-30)

`validate` runs the file's `tests` ([commands.md](commands.md#validate)) and adds `diagnostic` entries:

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `kbl.testFailed` | `error` | the failing `check` step, `/tests/<f>/suites/<s>/tests/<t>/steps/<n>` | the message names the test (`"<suite>/<test>"`), the text wanted and the text the layout types |
| `kbl.testNotRun` | `info` | the test, or `/tests/<f>/repertoires/<r>` | a test the runner does not model, with the reason; every repertoire |
| `kbl.tests` | `info` | `/tests` | the counts: passed, failed, not run. Not written for a file without tests |

`installer` (since 2026-12-01) adds one `diagnostic` entry per member that a layout DLL needs and the Windows
installer supplies on the machine, when the file lacks it (kbl D290). `validate -target windows` reports the loss
`windows.langIdMissing` in its place (a warning unless the file's `onLoss` makes it an error; kbl D318, D321,
[commands.md](commands.md#validate)):

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `installer.supplies` | `warning` | the member, `/targets/windows/registration/langId` (`where.missing` `true`); the only member today | fine if the layout should install for whatever keyboard language is active: leaving it out is supported, and the installer then uses the user's keyboard language at install time (or `LANGID=XXXX`); to fix it to one language, or for a bare DLL (`compile`), which needs a LANGID, set it, and how (the known LANGIDs of `metadata.id`'s language, or `-langid`). Like every diagnostic, `onLoss`, `-accept` and `-strict-defaults` do not change it; a warning never fails the run. `compile` reports the same member as the loss `windows.langIdMissing` (error, unless an `onLoss` policy of the file applies to it), `validate -target windows` as a warning |

`compile`, `installer` and `validate -target windows` report two key names (`targets.windows.keys.<p>.name`) that
would fill the same key-name entry of the DLL (kbl D291), and two keys of one `targets.windows.strings` member that
name one LANGID. Both are loss kinds (class `loss`), so `onLoss` and `-accept` reach them:

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `windows.keyNameShared` | `error` | `/targets/windows/keys/<p>/name` of the position with scan code `E045` | it and the Num Lock key (`45`) both name `pKeyNamesExt` 45: remove the name of the `E045` position. `detail.positions` names the two positions, the Num Lock key first |
| `windows.stringKeyDuplicate` | `error` | `/targets/windows/strings/<member>` | two keys of the member name one LANGID in different case (`0c09` and `0C09`): remove one of them. Accepted, the key first in code-point order (upper-case letters sort first) is written |

`installer` and `validate -target windows` (error) and `compile` (warning) report, from 0.7.1, a DLL name the installer
cannot use (kbl D300):

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `installer.dllNameTaken` | `error` (`installer`, `validate -target windows`), `warning` (`compile`) | `/targets/windows/dllName`; `/metadata/id` when the file has no `dllName` and rule `dllName` gives the name | the name is that of a layout DLL Windows ships (`kbdda`, from a list of the files in a Windows 11 System32): the installer never overwrites such a file and refuses to install. Pick a new name of 1 to 8 characters; the message suggests one. Also a `warning`, everywhere, for a `dllName` equal to the DLL or `.klc` file the layout was imported from (`metadata.provenance.source` without its extension). A diagnostic: `onLoss` and `-accept` do not change it |

From 0.8.0 `validate -target windows`, `compile`, `installer` and `yakbd icon` check the indicator icon
(`targets.windows.indicatorIcon.ico`, kbl D304, D307; `yakbd icon` reports the same kinds with the input
file's name in `path`):

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `icon.invalid` | `error` | `/targets/windows/indicatorIcon/ico` | not base64, not an `.ico`, or a frame that is neither a decodable PNG nor a bitmap |
| `icon.notSquare` | `warning` | `/targets/windows/indicatorIcon/ico` | a frame (or the `.png` given to `yakbd icon`) is not square; Windows squeezes it into the square |
| `icon.sizesMissing` | `warning` | `/targets/windows/indicatorIcon/ico` | sizes of 16, 20, 24, 28, 32, 40, 48, 56, 64, 80 the `.ico` lacks; `detail.sizes` lists them |
| `icon.small` | `warning` | none (`yakbd icon` only) | the `.png` is smaller than 80 px, so the larger frames are upscaled |

From 0.8.1 `installer` and `validate -target windows` compare the Layout Text with the name Windows shows ([commands.md](commands.md#installer)):

| kind | severity | `where.pointer` | what |
|---|---|---|---|
| `installer.layoutTextNotShown` | `warning` | `/targets/windows/registration/layoutText` (`where.missing` `true` when the file leaves it to rule `registration`) | the Layout Text differs from the DLL's name (string 1000: `strings.layoutName` for `registration.langId`, else its `0000` or first entry; by rule `metadata.name`), which Windows shows in the switcher and Settings; Windows reads Layout Text only when that string is missing. `detail.shown` is the shown name. A diagnostic: `onLoss` and `-accept` do not change it |

Entries with these members in `detail`:

| kind | `where` | `detail` |
|---|---|---|
| `windows.deadKeyResultUnencodable` | one entry per dead key, at `/deadKeys/<id>` (before 2026-11-30: one per entry, at `/deadKeys/<id>/entries/<i>`) | `deadCharacter`: the dead key's Windows dead character; `entries`: one object per dropped entry, `entry` (its index in `entries`), `base`, `result` and `windowsTypes`, what Windows types for the dead key and that base instead (the dead character and the base, or under `noMatch` `emitText` the base alone) |
| `xkb.deadKeysymMissing` | `/deadKeys/<id>`, when rule `deadKeysym` has no keysym left | `keysym`: a free dead keysym to pin as `targets.xkb.deadKeys.<id>.keysym` (a different one for each dead key of the run) |
| `dll.sharedVK` (`diagnostic`, `info`; DLL input) | `path` `/positions/<p>` | none. A scan code without a position name that gives the VK of a named position (`kbdda.dll`: 7C gives TAB, as Tab does) gets no bindings of its own ([dll-import.md](dll-import.md) §2) |
| `windows.keyNameShared` | `pointer` `/targets/windows/keys/<p>/name` of the E045 position | `positions`: the two positions, the Num Lock key first (`["NumLock", "scE045"]`) |
| `target.notAdded` (`loss`, `error`, fatal) | none | `member`: the member of `targets` to add (`"macos"`); `members`, in place of `member`, when a build names no target and the file adds no build target: the build targets one of which to add |
| `installer.dllNameTaken` (from 0.7.1) | `pointer` `/targets/windows/dllName` (or `/metadata/id`) | `suggestion`: a free name: `kbd` and the `-t-k0-` name of `metadata.id` (`en-US-t-k0-usfo` gives `kbdusfo`), else, for a file imported from a DLL or `.klc` file, that file's name with a digit (`kbdus1`; from 0.9.0, kbl D310), else rule `dllName` on `metadata.id`, else on `metadata.name`, each with a digit when it is taken; `fix`, when the file has a `dllName`: one `replace` of it by the suggestion |
| `dll.registrationMissing`, `dll.registration` (DLL input on Windows, `convert`) | `file` the DLL | `registry`, when the registry of the machine names the DLL: `candidates`, one object per KLID whose `Layout File` is the DLL's name, lowest KLID first, each with `klid`, `langId` (its low word) and `layoutText`; when values were taken, also `klid`, `langId` and `layoutText` of the KLID they came from, and `auto` `true` when `-langid auto` chose it (from 0.9.0, kbl D309). With candidates of several LANGIDs and no `-langid`, the entry is the warning `dll.registrationMissing` and nothing is taken |
| `kbl.versionRaised` (`diagnostic`, `info`; since 2026-12-20) | `path` `/kbl` | none. A file of format 0.12 that now has a member new in 0.13 (`targets.keyd`, the provenance format `keyd`, a `keyd.*` kind) is written as 0.13, with `$schema` moved to the 0.13 schema when it named the 0.12 one ([commands.md](commands.md#validate)) |
| `keyd.deadKeyFallback` (keyd build) | `path` `/deadKeys` | `deadKeys`: the dead keys built, in their order; `noMatch`: per dead key its `noMatch` (`emitBoth` when the file leaves it out), which keyd does not follow ([keyd.md](keyd.md)) |
| `keyd.capsLockFromHost` (keyd build) | `path` `/targets/keyd/capsLock` | `positions`: the positions whose Caps Lock output differs from what the US Caps Lock of the display server gives (only when there are such) |
| `via.keycodeUnchecked` (`diagnostic`, `warning`; `convert` to `via` or `vial`) | `pointer` `/targets/qmk/keys/<i>/keycode` | `keycode`: the pinned keycode as written; `names`: its names that the position table of the qmk target does not hold (besides `KC_NO`, `KC_TRNS`, `MO` and the modifier wrappers). The keycode is written as it stands; VIA and Vial load a name they do not know as `KC_NO` ([via.md](via.md)) |

A `detail.fix` is a repair of the input document as a list of
[JSON Patch](https://www.rfc-editor.org/rfc/rfc6902) operations, applied in order, each `add`, `remove`, `replace`
or `move` with `path` (and `from`, `value`) as JSON Pointers into the input document. The operations are computed
from the file the report is for. In the editor it is the entry's **Fix** button. From 0.12.0 no kind carries one
(before, `windows.keyNameShared` did, for files of the withdrawn formats).
