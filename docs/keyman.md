# Keyman

yakbd builds a [Keyman](https://keyman.com) keyboard package from a `.kbl.json` file: one `.kmp` holding that one
keyboard. yakbd writes the sources, a CLDR keyboard 3.0 file and a package source (`.kps`); Keyman's own compiler
`kmc` turns them into the package. What every choice means is the kbl specification's `targets/keyman.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.3, a draft).

## kmc

`kmc` is Keyman's compiler (MIT), an npm package that needs Node.js 20 or later:

    npm install -g @keymanapp/kmc@18.0.255

yakbd never bundles it. `compile` runs `kmc` when it is on `PATH` (or named with `-kmc <path>`); without it, or with
`-kmc off`, it writes the sources and prints the two commands that build the package. yakbd always runs `kmc` with
`--no-error-reporting`, so no error report leaves your machine.

## Build

    yakbd compile -target keyman -o out layout.kbl.json        # out/<keyboardId>/source/ and, with kmc, build/
    yakbd compile -target keyman -kmc off -o out layout.kbl.json   # the sources only
    yakbd validate -target keyman layout.kbl.json              # the build's report, nothing written, kmc not run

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
version. Put the real choices into `targets.keyman`; `-strict-defaults` makes every default an error. When `kmc`
fails, the report has `keyman.compilerRejected` with `kmc`'s messages and nothing is written; a `kmc` of another
version than `targets.keyman.kmcVersion` (default 18.0.255) builds with the warning `keyman.kmcVersionUntested`.

## Install

- **Linux** (ibus): `km-package-install -f out/<keyboardId>/build/<packageId>.kmp`, then add the keyboard in the
  input-method settings (it is listed under its name; with `ibus` the engine is
  `…/<packageId>/<keyboardId>.kmx`).
- **Windows and macOS**: open the `.kmp` with Keyman (Keyman Configuration, Install keyboard).

Nothing is signed: Keyman packages carry no signature.

## What it does, and its limits

- **Desktop Keyman only.** `kmc` 18 compiles a CLDR keyboard for Keyman for Windows, macOS and Linux; it makes no
  KeymanWeb keyboard, which Keyman for Android, iOS and the web need. Every build says so (`keyman.desktopOnly`,
  accepted), and a file's touch layers and flicks are left out (`keyman.touchNotCompiled`). The `.kmn` route (format
  `kmn`, with a touch layout) is the way to those platforms.
- **The keys of the form.** `kmc` knows the keys of the alphanumeric block, the space bar and the ISO, JIS and ABNT2
  extra keys. Bindings on any other key (Backspace, Tab, Enter, Escape, the number pad, function keys) are left out,
  and Keyman leaves those keys to the system, a warning `keyman.positionUnreachable` per key (for example a number pad
  decimal key that types `,`).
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
