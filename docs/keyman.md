# Keyman

yakbd builds a [Keyman](https://keyman.com) keyboard package from a `.kbl.json` file: one `.kmp` holding that one
keyboard. yakbd writes the sources, a CLDR keyboard 3.0 file and a package source (`.kps`). Keyman's own compiler
`kmc` turns them into the package. What every choice means is the kbl specification's `targets/keyman.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.12).

## kmc

`kmc` is Keyman's compiler (MIT), an npm package that needs Node.js 20 or later:

    npm install -g @keymanapp/kmc@18.0.255

yakbd never bundles it. `compile` runs `kmc` when it is on `PATH` (or named with `-kmc <path>`). Without it, or with
`-kmc off`, it writes the sources and prints the two commands that build the package. yakbd always runs `kmc` with
`--no-error-reporting`, so no error report leaves your machine.

## Build

The layout file must add the target: `"targets": {"keyman": {}}`, `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target keyman -o out layout.kbl.json        # out/<keyboardId>/source/ and, with kmc, build/
    yakbd compile -target keyman -kmc off -o out layout.kbl.json   # the sources only
    yakbd validate -target keyman layout.kbl.json              # the build's report, nothing written, kmc not run
    yakbd installer -target keyman layout.kbl.json             # <packageId>.kmp alone (needs kmc)
    yakbd pin -target keyman layout.kbl.json                   # write the defaults into targets.keyman

The folder `out/<keyboardId>/` has the layout of a Keyman project:

| file | what |
|---|---|
| `source/<keyboardId>.xml` | the keyboard source: yakbd's CLDR keyboard for a Keyman copy of the layout |
| `source/<packageId>.kps` | the package source: name, version, copyright, authors, description, the keyboard and its languages |
| `build/<keyboardId>.kmx`, `build/<keyboardId>.kvk` | the compiled keyboard and its on-screen view (`kmc`) |
| `build/<packageId>.kmp` | the package to install (`kmc`) |

Without `kmc`, build it in that folder with:

    kmc build --no-error-reporting source/<keyboardId>.xml --out-file build/<keyboardId>.kmx
    kmc build --no-error-reporting source/<packageId>.kps --out-file build/<packageId>.kmp

Everything the file does not state comes from a default rule, listed in the report as `keymanDefault.<rule>`: the
keyboard id (`yakbd_` and a slug of `metadata.id`), the package id (the keyboard id), the name, the version (three
numbers, from `metadata.version`), the copyright, the languages (from `metadata.id` and `metadata.locales`), the CLDR
form (`us`, or `iso`, `jis` or `abnt2` when the layout binds those keyboards' extra keys) and the tested `kmc`
version. Put the real choices into `targets.keyman`. `-strict-defaults` makes every default an error. When `kmc`
fails, the report has `keyman.compilerRejected` with `kmc`'s messages and nothing is written. A `kmc` of another
version than `targets.keyman.kmcVersion` (default 18.0.255) builds with the warning `keyman.kmcVersionUntested`.

`pin -target keyman` writes the values of those rules into `targets.keyman`, the route included (`route`, below).
The form goes into `hardware.formId`, with the form itself added to `forms` (and its keys to `positions`), since a
file names only forms it defines. One rule stays a default: an empty copyright (`metadata.copyright` empty).

`installer -target keyman` runs the same build with `kmc` and writes only the package, `<packageId>.kmp` (or
`-o FILE`). It needs `kmc`: without it, the command fails, writes nothing and says so. Instead, `compile -kmc off` writes the
sources and the `kmc` commands.

## Install

- **Linux** (ibus): `km-package-install -f out/<keyboardId>/build/<packageId>.kmp` (or the `installer` output), then add the keyboard in the
  input-method settings (it is listed under its name; with `ibus` the engine is
  `…/<packageId>/<keyboardId>.kmx`).
- **Windows and macOS**: open the `.kmp` with Keyman (Keyman Configuration, Install keyboard).

Nothing is signed: Keyman packages carry no signature.

## What it does, and its limits

- **Desktop Keyman only.** `kmc` 18 compiles a CLDR keyboard for Keyman for Windows, macOS and Linux. It makes no
  KeymanWeb keyboard, which Keyman for Android, iOS and the web need. Every build of this route says so
  (`keyman.desktopOnly`, accepted), and a file's touch layers and flicks are left out (`keyman.touchNotCompiled`).
  The `.kmn` route (format `kmn`, with a touch layout) is the way to those platforms.
  A file without hardware layers is `keyman.noHardwareLayers` (error) on this route. Setting `"route": "kmn"` in
  `targets.keyman` builds it, and so does accepting the kind in `onLoss` (the build then takes route `kmn`).
- **The keys of the form.** `kmc` knows the keys of the alphanumeric block, the space bar and the ISO, JIS and ABNT2
  extra keys. Bindings on any other key (Backspace, Tab, Enter, Escape, the number pad, function keys) are left out
  with a warning `keyman.positionUnreachable` per key (for example a number pad decimal key that types `,`), and
  Keyman leaves those keys to the system.
- **Control characters are the system's.** Every binding that types one control character (Backspace, Tab, Enter
  and Escape of a `.klc` import, Control+letter in its Control layer) is left out on every key, so the system does
  those keys and Control shortcuts reach the application (`keyman.controlKeyLeftOut`, accepted). Keyman for Linux
  18 also cannot install a package whose on-screen view holds one.
- **What CLDR cannot say** is reported with its `cldr.*` kinds, as for `yakbd convert` to `.xml`, and decided by
  `targets.keyman.onLoss`: custom modifiers (`cldr.customModifierDropped`, an error: a layout that needs them does
  not build), the Windows-only settings, CodeUnits outputs. yakbd's own round-trip data (the kbl `<special>`
  element), `metadata.draft` and `metadata.attribution` are not written, because `kmc` refuses them.
- **Measured** with `kmc` 18.0.255 and Keyman for Linux 18 (`tools/keyman-check/`): the packages install, are
  selected and type the layouts' expected text from key codes. `IntlRo` (the JIS/ABNT2 key left of the right Shift)
  types nothing on Linux, a limit of ibus-keyman. Keyman for Windows and macOS are not measured yet.

## Route B: Keyman's keyboard language (`.kmn`), every Keyman platform

A file with touch layer sets builds on route `kmn` (or any file with `-route kmn`, or `targets.keyman.route: "kmn"`;
`-route ldml` keeps the CLDR route). On route `kmn`, yakbd writes a Keyman keyboard source and its touch layout, and `kmc` compiles a
`.kmx` for desktop Keyman and a KeymanWeb `.js` for Keyman for Android, iOS and the web. The package still holds this
one keyboard (kbl-spec `targets/keyman.md` §9).

    yakbd compile -target keyman -o out layout.kbl.json            # with touch sets: route kmn
    yakbd compile -target keyman -route kmn -kmc off -o out x.kbl.json

| file | what |
|---|---|
| `source/<keyboardId>.kmn` | the keyboard source: a key rule for every key and state, dead-key rules, transform groups |
| `source/<keyboardId>.keyman-touch-layout` | the touch layout (with touch sets): one platform per device class, `T_` keys with their rules |
| `source/<packageId>.kps` | the package source, naming the `.kmx` and the `.js` |
| `build/<keyboardId>.kmx`, `build/<keyboardId>.js`, `build/<packageId>.kmp` | what `kmc` makes |

Without `kmc` it prints the three `kmc build` commands. The source states every behaviour, because Keyman's defaults
differ from the format's: `nul` where the layout types nothing (Keyman would type the US English character), the
dead key's no-match result per key, rules per touch layer. What a `.kmn` cannot hold is reported with `kmn.*` and
`keymantouch.*` kinds (coverage pages `coverage/kmn.md` and `coverage/keymantouch.md` of the spec).

**Measured**: in KeymanWeb 18.0.255 (headless Chromium, touch events at the keys; `tools/keyman-check`, case
`kmnb-touch`), a layout yakbd wrote types its expected text: outputs, a dead key, its no-match and Backspace, and a
one-shot Shift layer; long press to a subkey, multi-tap and flicks (case `kmnb-gestures`, 2026-11-29); route B of
a spec example (then format 0.3), a kbdgen bundle and a keymanapp keyboard. Not measured: the `.js` in the Keyman apps for
Android and iOS, the route B `.kmx` on desktop Keyman.

## Converting Keyman sources

    yakbd convert mine.kmn mine.kbl.json        # reads the touch layout &LAYOUTFILE names, beside the .kmn
    yakbd convert mine.kbl.json mine.kmn        # writes mine.kmn and mine.keyman-touch-layout
    yakbd convert -include ../kb pkg.kps out    # a package source: out/<ID>.kbl.json per keyboard
    yakbd convert layout.keyman-touch-layout x.kbl.json   # a touch layout alone: outputs without rules

The import keeps what maps exactly onto the format (kbl D250): key rules become bindings (keys without a rule type
their US English character, as in Keyman, and are written as bindings), rules after one deadkey become dead keys,
rules with a context and `match > use()` groups become transforms. Options are read at their initial value. Every
other rule is reported (`kmn.ruleNotExpressible`). A `.kps` with several keyboards gives one `.kbl.json` and, with
`-report DIR`, one report per keyboard. Each keyboard's `.kmn` is looked for next to the `.kps` and in the
`-include` folders (not found: `kmn.sourceMissing`, fatal, no file for that keyboard), and its languages come from the
package. `validate`, `compile`, `installer` and `pin` read a `.kps`
of one keyboard directly (its `.kmn` beside it; it adds the `keyman` output); a package of several is converted first. A `.kmn` read without its
package and without `&ETHNOLOGUECODE` gets `und-x-` and its keyboard id (the file name, letters and digits, at most
8 per subtag) as `metadata.id`, reported as `kmn.languageUnknown`: set `metadata.id` to the language.
A compiled package (`.kmp`) holds no source and is not read.

A touch layout that `&LAYOUTFILE` names but that cannot be read (missing or damaged) is `kmn.touchLayoutMissing`
(warning, with the reason): the `.kbl.json` is written without touch sets. A touch layout platform without a layer
`default` starts in its first layer, which becomes `base` (`keymantouch.startLayer`, warning). `convert -to keymantouch`
of a file without touch sets derives the touch layout from the hardware layers (rule `touchFromHardware`, reported as `keymanDefault.touchFromHardware`;
`detail.layersNotTaken` lists the hardware layers not on it). A file with neither touch nor hardware layers
is `keymantouch.noLayers` (error).

All 948 sources of keymanapp/keyboards (commit `46980ce`) import (none fails). The kinds reported
most often are `kmn.storeDropped` (presentation stores), `kmn.passThroughKeys`, `kmn.languageUnknown` (a source alone
names no language), `keymantouch.presentationDropped`, `keymantouch.noOutput` (touch keys that type nothing),
`kmn.contextRuleAsTransform` and `kmn.ruleNotExpressible` (219 sources). Every import also writes as `.kmn` and
reads back. 23 of them, and one package of three
keyboards, are test fixtures (`testdata/third_party/keymanapp-keyboards/`): each imports, writes as `.kmn` and reads
back typing the same.
