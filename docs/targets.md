# Targets: how a platform plugs into the command line

A **target** is a platform a layout is built for: `windows` (layout DLLs and an installer), `macos`
(`.keylayout` in a `.bundle`, [macos.md](macos.md)), `xkb` (symbols and Compose files for Wayland and X11,
[linux.md](linux.md)), `android` (a folder with a key character map for physical keyboards) and `androidime`
(the sources of an on-screen keyboard; both for the developer's own app, [android.md](android.md)), `ios` (the
sources of a keyboard extension,
[ios.md](ios.md)), `chromeos` (an input-method extension, [chromeos.md](chromeos.md)), `keyman` (a `.kmp` package
built with Keyman's compiler, [keyman.md](keyman.md)), `qmk` (a QMK `keymap.json`, [qmk.md](qmk.md)), `kanata` (a
Kanata `.kbd` file, [kanata.md](kanata.md)) and `keyd` (a keyd `.conf` file with its compose lines, [keyd.md](keyd.md)). `yakbd targets` lists them with their commands and outputs
(`-json` prints it as JSON, [commands.md](commands.md#targets)). The commands `compile`, `installer`, `pin` and `validate`
work on a target, picked with `-target`:

    yakbd compile -target windows layout.kbl.json        # the same as without -target when the file adds only windows
    yakbd compile -target windows -build x64,wow64 layout.kbl.json
    yakbd validate -target windows layout.kbl.json       # the same as validate -windows

## Add a target to the file

A layout file is built only for the targets it adds (kbl SPEC §16). The core (keys, layers, dead keys, tests) is
defined once. Each target is a translation of it into that platform's format, which loses what the format cannot
express and has settings of its own. A target is added by its member in `targets`, `{}` for its default rules:

```json
"targets": {
  "windows": {},
  "macos": {}
}
```

The member holds that target's settings (`targets.windows.registration.langId`, `targets.macos.bundleId`, ...). Every
setting is optional. Where the member is silent, the target's default rules choose, and each choice is reported
(`yakbd pin -target T` writes them into the member). The file formats `convert` writes have members of their own
(`klc`, `cldr`, `via`, `vial`, `dof`, `akl`, `kbdgen`, and `macos`, `xkb`, `android`, `keyman`, `qmk`, `kanata`, `keyd` for
their targets' formats): `convert` writes a format only when the file adds its member. `yakbd targets -layout FILE`
lists the outputs a file adds.

A command for a target the file does not add writes nothing and fails with the error `target.notAdded`. Its
message names the member to add, and the report entry has it in `detail.member`:

    $ yakbd compile -target macos layout.kbl.json
    error (loss): compile -target macos needs the output macos, which the file does not add; add it to the file: "targets": {"macos": {}} [target.notAdded]

An import (`convert` to `.kbl.json`) adds the member of the format it reads and no other: a `.klc` adds `windows`
and `klc`, a DLL `windows`, a CLDR file `cldr`, a `.keylayout` `macos`, XKB symbols `xkb`, a `.kcm` `android`, a
`.kmn`, `.keyman-touch-layout` or `.kps` `keyman`, a kbdgen bundle `kbdgen`, a QMK `keymap.json` `qmk`, a `.dof`
`dof`, an akl.gg file `akl`. A build from a file of another format (`yakbd compile -target macos in.klc`) needs
that file converted to `.kbl.json` first, with the target added there.

## 1. The command line

- Without `-target`, `compile`, `installer` and `pin` use the file's only added build target. A file that adds
  none fails with `target.notAdded` (exit code 1, with a report); one that adds several is a usage error (exit code
  2) whose message lists them. `validate` without `-target` (and without `-windows`) checks the file only; with
  `-target T` it also builds for `T` and reports what that build would drop or default. `-windows` is
  `-target windows`.
- Before targets, `compile -target` took the list of Windows builds (`-target x64,wow64`). That spelling still works:
  a `-target` value that names no target but lists a Windows build means `-target windows -build <list>`. New
  command lines use `-build`.
- An unknown target is a usage error: exit code 2, no report file (docs/report-file.md §1), and the message lists
  the known targets. So is a command the target does not have (`the target T has no installer command`).
- Each target adds its own flags to a command (Windows: `-build`, `-langid`, `-emit-expectations` of compile;
  `-build`, `-enable`, `-signin`, `-langid` of installer), and `-h` lists those of the target given. The shared
  flags are the command line's: `-report`, `-q`, `-strict-defaults` (which makes `<DefaultsKind>.*` an error, for
  Windows `windowsDefault.*`) and `-accept` of compile and installer. A target never registers these names (nor `-target`
  or validate's `-windows`): the flag package panics on a flag defined twice.
- Windows without `registration.langId` (kbl D284): `compile` (a bare DLL) fails with `windows.langIdMissing`,
  whose message names the known LANGIDs of `metadata.id`'s language (the spec's `kbl.known-values.json`, embedded in
  `knownvalues/`, for messages only), unless an `onLoss` policy of the file (or `-accept`) applies to the kind;
  `validate -target windows` reports it as a warning, its default (kbl D321), and fails with it only when the file
  makes it `error`. `installer` and `pin` judge the file as an installer: it is valid, the DLL strings are filed under `0000` (LANG_NEUTRAL), and the installer takes the LANGID
  of the user's keyboard when it runs. The report says so in the `windowsDefault.registration` entry
  (`detail.langId: "atInstall"`). `pin` writes every other value but no `langId`, so a pinned file keeps that one
  entry. `installer` also reports the warning `installer.supplies` at
  `/targets/windows/registration/langId` (a diagnostic, not a loss kind, kbl D290): leaving `langId` out is supported (the installer then uses the
  user's keyboard language at install time); to fix the layout to one language, or for a bare DLL (`compile`), which
  needs it, set it, and how. One list in `target/windows/build` (`InstallerSupplied`) drives both that warning and the error of
  `compile`. Its only member is `registration.langId` (docs/report-file.md §8). A fixed `klid` without `langId` is `windows.registrationInvalid` (the KLID's low word is the LANGID).
  From 0.7.1 `installer` and `validate -target windows` also report a `dllName` the installer cannot use as the error
  `installer.dllNameTaken` (a layout DLL name Windows ships; `compile` warns; kbl D300, `target/windows/build/dllname.go`).
  From 0.8.0 the same three commands check `indicatorIcon` whatever its placement: `icon.invalid` (error),
  `icon.notSquare` and `icon.sizesMissing` (warnings; docs/report-file.md), `target/windows/build/resources.go`.
  From 0.8.1 `installer` and `validate -target windows` warn `installer.layoutTextNotShown` when `registration.layoutText`
  differs from the name Windows shows (`strings.layoutName`, by rule `metadata.name`), `target/windows/build/layouttext.go`.
- The report file does not change: its entries carry the target's loss kinds (`windows.*`, later `macos.*`,
  `xkb.*`) and defaulted kinds (`windowsDefault.*`, later `macosDefault.*`, ...).

## 2. The interface

Package `target` (`target/target.go`) holds the interface, and `target/registry` lists the targets. The command line
(`internal/cli/target.go`) reads the layout, runs the target's command, prints the report and writes the files.

| | job |
|---|---|
| `Target.Name()` | the `-target` value |
| `Target.DefaultsKind()` | the prefix of the target's defaulted kinds (`windowsDefault`) |
| `Target.Command(name, fs)` | registers the command's own flags on `fs` and returns the command, or nil when the target has no such command; called before the flags are parsed |
| `Target.Output(command)` | what the command writes at `-o`: `target.Dir` (a folder the build goes into), a folder the build becomes, or `target.FileOutput(default, suffix)`, and what `-runtime` names; the zero `Output` for a command without `-o`. `yakbd targets` prints it, and a test (`TestTargetOutputs`) checks it against the `-o` and `-runtime` help |
| `Command.Check()` | after parsing, before the layout is read: an error is a usage error |
| `Command.Run(job)` | the work, on a layout read without errors; adds entries to `job.Report` and returns a `Result` |

`Job` carries the layout, the report, the command line's policy (`Policy`: `-strict-defaults` and `-accept`;
`StrictPolicy`: `-strict-defaults` alone) and the tool's version. `Result` holds the files to write (each with the
line to print once it is written), more lines to print, the pinned layout of `pin`, or a failure message. A command
with an error entry writes nothing: the command line checks the report before it writes any file.

Rules a target keeps:
- Every choice taken from a default rule is a `defaulted` entry of kind `<DefaultsKind>.<rule>` with the value in
  `detail.value` (SPEC §17.1), and every loss a loss kind of the spec. Resolve them with `policy.Resolve(report,
  layout, "<target name>", job.Policy)`: the loss and policy code is shared.
- A target never writes files itself and never prints; it returns them.
- Output paths are the target's business (its own `-o` flag), and so is what each printed line says.

## 3. Adding a target

1. A package `target/<name>` (for example `target/macos`) with a type that implements `target.Target`. Keep the
   build itself in that package or below it. The type only wires it to the command line (Windows:
   `target/windows/wintarget` over `target/windows` and `target/windows/build`).
2. One line in `target/registry/registry.go`: `macos.Target{},` in `Targets`.
3. The file's own choices: `targets.<name>` in `model.Targets` (`model/model.go`) as the spec's schema defines it
   (every target of the schema has its own type: add members to your own type, in schema order), and a `case "<name>"` in `policy.Resolve`
   (every target of the schema is there). The loss kinds `<name>.*` come from the
   spec's kind table (`policy/kinds.go`, tested against the schema).
4. Tests: the target's own package tests, plus one command-line case in `internal/cli` (see `TestTargetInterface`
   for a target with one command and a flag of its own).

A target can start with one command (`compile`) and add `installer` or `pin` later; the others give the usage error
of §1 until then.

## 4. Native formats (`convert`)

`convert` and every command's input go through one table of file formats, `formats` in `internal/cli/formats.go`:
a name, the report's `input.format`, the file name suffix, a reader (file → model, with the checks of SPEC §19)
and a writer (model → file, its losses resolved under the file's policies). A native format of a new target
(`.keylayout`, an XKB symbols file) is one more row, its code in `format/<name>` and `convert/<name>kbl` as for
`.klc`. A format without a fixed suffix (XKB symbols files have none) needs a way to name it on the command line.
Add that flag with the format, additively: XKB symbols files are named with `convert -from xkb` / `-to xkb` (`formatByName`). A writer may add files next to its output (`writeOptions.side`, the Compose file of an XKB output). A format that is a folder (a kbdgen bundle) has a row with stand-in reader and writer. `readLayout` and `convert` handle it in `internal/cli/kbdgen.go`, one output per layout (docs/kbdgen.md).

## 5. On-screen keyboards, runtimes and signing keys

The format has targets for on-screen keyboards (Android `androidime`, `ios`) and for platforms whose packages are
signed by the builder (Android). What they share:

- **Which layers a target builds from.** A target may implement `target.LayerSource` (`Layers()`): `Hardware` (the
  default: every target without it, Windows, macOS, XKB), `Touch` (the touch layers only) or `TouchOrDerived` (the
  touch layers; for a file that has none, touch layers derived from its hardware layers by the target's default
  rule, reported as `<DefaultsKind>.touchFromHardware`; `target.DeriveTouch(t, layout)` says when). The command line
  rejects no file for its layers: a file without the layers a target needs is that target's own loss
  (`<name>.noHardwareLayers` and the like), so `validate -target` reports it like any other. `-h` of a touch target
  says that it builds an on-screen keyboard.
- **One layout per build.** Every building command takes exactly one layout file and writes one installable
  keyboard for the target. There is no list or set input.
- **No apps, no runtimes, no signing.** The on-screen and Android targets write the keyboard's sources for a
  developer's own app. Their code is part of this repository (`runtime/android`, `runtime/ios`, embedded with
  `go:embed`), so no target takes a prebuilt runtime (`-runtime`) or a signing key (`-key`).
