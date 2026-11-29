# Commands

`yakbd` has seven commands. Each but `targets` and `version` reads one layout file and prints a report: errors,
warnings, losses (what a format or platform could not hold), and every choice taken from a default rule.
`yakbd <command> -h` lists a command's flags; `yakbd <command> -target T -h` adds that target's own flags. Flags may
come before or after the file names.

| command | what it does |
|---|---|
| [`convert`](#convert) | converts a layout between `.kbl.json`, `.klc`, CLDR `.xml`, macOS `.keylayout`, Android `.kcm`, Keyman `.kmn` (with its `.keyman-touch-layout`), XKB symbols and kbdgen bundles, reads a Windows layout DLL back and the keyboards of a Keyman package source `.kps` |
| [`validate`](#validate) | checks a layout file and, with `-target`, that it builds for a platform |
| [`compile`](#compile) | builds the platform files of a layout (Windows DLLs, a macOS bundle, XKB files) |
| [`installer`](#installer) | builds one ready-to-install package (Windows `-setup.exe`, macOS `.zip`, Linux `.tar.gz`) |
| [`pin`](#pin) | writes every default choice of a target into the `.kbl.json` file |
| [`targets`](#targets) | lists the targets, their commands and outputs, and the formats `convert` reads and writes; `-json` for programs |
| `version` | prints `yakbd` and its version |

## Targets

`compile`, `installer`, `pin` and `validate -target` build for a platform, chosen with `-target` (`yakbd targets` lists them):

| `-target` | builds | guide |
|---|---|---|
| `windows` (the default) | layout DLLs for x64, WOW64, x86 and ARM64; one `-setup.exe` | [Moving from MSKLC](migrating-from-msklc.md) |
| `macos` | a `.keylayout` in a `.bundle`; a `.zip` with the bundle and install steps | [macOS](macos.md) |
| `xkb` | XKB symbols, registry and Compose files for Wayland and X11; a `.tar.gz` with `install.sh` | [Linux](linux.md) |
| `android` | one code-free Android APK with a key character map (`.kcm`) for physical keyboards, signed with your key (`-key`); `installer` writes the same APK | [Android](android.md) |
| `androidime` | one Android input-method APK (on-screen keyboard) per layout, from a YAKBD runtime APK (`-runtime`), signed with your key (`-key`) | [Android](android.md) |
| `ios` | one folder with an Xcode project for one app with one keyboard extension per layout, from a YAKBD iOS runtime source folder (`-runtime`); `-team` for your Apple team | [iOS](ios.md) |
| `chromeos` | a ChromeOS input-method extension (Manifest V3) in a folder; a `.zip` of it | [ChromeOS](chromeos.md) |
| `keyman` | a Keyman package folder (sources, and with Keyman's compiler `kmc` the `.kmp`); `installer` writes the `.kmp` alone | [Keyman](keyman.md) |

How a target plugs into the command line: [targets.md](targets.md).

## Flags every command shares

| flag | meaning |
|---|---|
| `-report FILE` | also write the report as JSON ([report-file.md](report-file.md)) |
| `-q` | print only errors and warnings |
| `-strict-defaults` | make every choice taken from a default rule an error (`windowsDefault.*`, `macosDefault.*`, `xkbDefault.*`, `androidDefault.*`, `androidimeDefault.*`) |
| `-accept KINDS` | `compile`, `installer`: comma-separated loss kinds (or `prefix.*`) to accept for this run |

Exit codes: `0` success; `1` the input has errors or the operation failed: no output file is written, but the report file is; `2` a usage error
(unknown flag, wrong arguments, unknown target).

## convert

    yakbd convert in.klc out.kbl.json              # the format comes from the suffix, in both directions
    yakbd convert layout.kbl.json out.keylayout    # .kbl.json, .klc, CLDR .xml, .keylayout, .kcm
    yakbd convert -from xkb symbols out.kbl.json   # XKB symbols files have no suffix: -from / -to xkb
    yakbd convert kbdmine.dll out.kbl.json         # read an installed Windows layout DLL back
    yakbd convert sme.kbdgen out                   # a kbdgen bundle: out/<tag>.kbl.json per layout (docs/kbdgen.md)
    yakbd convert mine.kmn out.kbl.json            # Keyman source; its touch layout (&LAYOUTFILE) is read beside it
    yakbd convert layout.kbl.json mine.kmn         # writes mine.kmn and, with touch sets, mine.keyman-touch-layout
    yakbd convert -include ../kb pkg.kps out       # a Keyman package source: out/<ID>.kbl.json per keyboard

| flag | meaning |
|---|---|
| `-from F`, `-to F` | the format by name, for a file without a suffix: `kbl`, `klc`, `cldr`, `dll`, `keylayout`, `kcm`, `kmn`, `keymantouch`, `kps`, `xkb`, `kbdgen` (a folder) |
| `-o FILE` | the output file, instead of the second argument |
| `-variant V` | XKB input: the `xkb_symbols` section to read (default: the file's default section) |
| `-compose FILE` | XKB: the Compose file of the dead keys (read with an XKB input; written next to an XKB output) |
| `-include DIRS` | XKB input: folders of included symbols files; `.kps` input: folders of the keyboards' `.kmn` sources; separated by `:` |
| `-layout TAG` | kbdgen input: convert only `layouts/TAG.yaml`; `.kps` input: only the keyboard with this ID; into the output file. Without it a bundle or package of several layouts gives a folder, and `-report` a folder of `<tag>.report.json` |
| `-tests FILE` | CLDR input: a CLDR keyboard test file to add |
| `-msklc` | `.klc` output for MSKLC's editor: report what it would change |
| `-langid XXXX` | the Windows LANGID to record when the input has none (a DLL never has one) |
| `-keep-keyboard-type` | DLL input: keep its keyboard type and subtype |

More: [Recovering a layout from a DLL](recover-a-layout.md), [CLDR keyboards](cldr.md), [kbdgen bundles](kbdgen.md), [Keyman](keyman.md).

## validate

    yakbd validate layout.kbl.json                 # the file only
    yakbd validate -target macos layout.kbl.json   # and what a macOS build would drop or default

`-windows` is the same as `-target windows`.

A kbdgen bundle or a Keyman package source (`.kps`) that holds one layout is read like a file by `validate`,
`compile`, `installer` and `pin` (a `.kps` keyboard's `.kmn` beside the `.kps`); one of several layouts is an error
(`io.layout`): convert the one you want first (`convert -layout`).

## compile

    yakbd compile layout.kbl.json                        # Windows DLLs, one folder per build
    yakbd compile -build x64,wow64 layout.kbl.json       # only these Windows builds
    yakbd compile -target macos layout.kbl.json          # <bundleName>.bundle
    yakbd compile -target xkb -o out layout.kbl.json     # out/xkb/ and out/compose/
    yakbd compile -target androidime -runtime runtime.apk -key key.pem layout.kbl.json   # <packageName>.apk
    yakbd compile -target android -key key.pem layout.kbl.json   # <packageName>.apk (physical keyboards)

| flag | meaning |
|---|---|
| `-o DIR` | output folder (default `.`; `android`, `androidime`: the APK file, default `<packageName>.apk`) |
| `-build LIST` | Windows: the builds (`x64`, `wow64`, `x86`, `arm64x`, `arm64`); default: the file's `targets.windows.builds` |
| `-langid XXXX` | Windows: LANGID for a file without one |
| `-emit-expectations` | also write what every key types, for the test runners |
| `-runtime FILE` | `androidime`: the YAKBD runtime APK the keyboard is built on (required) |
| `-key FILE` | `android`, `androidime`: your signing key (PEM, PKCS #8); without it a test key and a warning |
| `-touch-file FILE` | `androidime`: also write the touch runtime file the APK carries |
| `-kcm` | `android`: also write the key character map next to the APK (`<file>.kcm`) |
| `-kmc PATH` | `keyman`: Keyman's compiler (default: `kmc` on `PATH`; `off`: write the sources and the `kmc` commands) |
| `-route R` | `keyman`: `ldml` or `kmn` (default `targets.keyman.route`, else `kmn` for a file with touch sets) |

## installer

    yakbd installer layout.kbl.json                  # <name>-setup.exe for every Windows architecture
    yakbd installer -target macos layout.kbl.json    # <bundleName>.zip: the bundle and a README
    yakbd installer -target xkb layout.kbl.json      # <name>.tar.gz: the files, install.sh and a README
    yakbd installer -target android layout.kbl.json  # <packageName>.apk: the same APK as compile, its own installer
    yakbd installer -target keyman layout.kbl.json   # <packageId>.kmp, built with kmc

| flag | meaning |
|---|---|
| `-o FILE` | the output file |
| `-build LIST` | Windows: the machine kinds to carry (`x64`, `arm64`, `x86`); default: all |
| `-enable`, `-signin` | Windows: `true`/`false`, enable the layout for the user, or also for the sign-in screen and new users |
| `-langid XXXX` | Windows: LANGID for a file without one |
| `-kmc PATH`, `-route R` | `keyman`: as for compile; the `.kmp` needs `kmc` (`-kmc off` is refused) |

What the Windows installer does and its command line: [installer.md](installer.md),
[installer-cli.md](installer-cli.md).

## pin

    yakbd pin layout.kbl.json                        # rewrite the file with every Windows default written out
    yakbd pin -target xkb layout.kbl.json pinned.kbl.json
    yakbd pin -target keyman layout.kbl.json        # targets.keyman, the route included

A pinned file carries every choice itself and no longer depends on yakbd's default rules for that target.

## targets

    yakbd targets          # one line per target: what it builds from, its commands and what each writes
    yakbd targets -json    # the same for programs, with every flag of each command and the formats

What it lists comes from the tool itself (the target registry and the format table), so it always matches the
commands. `-json` prints one object, for programs such as the editor that would otherwise run `-h` of each command:

| member | meaning |
|---|---|
| `format` | `1`; a later tool adds members and keeps this number unless a member changes meaning |
| `tool` | the tool's version, as `yakbd version` prints it |
| `defaultTarget` | the target without `-target`: `windows` |
| `targets[]` | `name`, `defaultsKind` (the prefix `-strict-defaults` makes an error), `layers` (`hardware`, `touch` or `touchOrDerived`: what it builds from, [targets.md](targets.md) §5), `commands` |
| `commands.<command>` | one entry per command the target has (`compile`, `installer`, `pin`, `validate`): `output`, `default`, `suffix`, `runtime`, `flags` |
| `output` | what `-o` names: `dir` (a folder the build is written into), `folder` (the folder the build becomes) or `file`; absent without `-o` |
| `default`, `suffix` | `-o`'s default as its help says (`.`, `<packageName>.apk`), and a file's suffix (`.apk`, `.tar.gz`) |
| `runtime` | `file` or `folder` when the command takes `-runtime`; absent otherwise |
| `flags[]` | the target's own flags of that command, `name` and `usage` (`runtime`, `key`, `team`, `kmc`, `route`, ...); the shared ones are `sharedFlags[]` |
| `formats[]` | `name` (the value of `-from` / `-to`), `suffix` (absent: named only by `-from` / `-to`), `read`, `write`, `folder` (a folder, a kbdgen bundle), `manyLayouts` (a read gives several layouts, a `.kps`) |
