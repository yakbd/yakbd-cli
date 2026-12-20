# Android

yakbd builds two kinds of Android keyboard from one `.kbl.json` file: a layout for physical keyboards (target
`android`, below) and an on-screen keyboard (target `androidime`). Neither is an app: each is a folder of sources
and resources that you build into **your own** Android app, with a README naming the one manifest entry to paste.
Your app's applicationId, name, version, signing and publishing stay yours. yakbd writes no APK, no Gradle project
and signs nothing.

## Physical keyboards (target `android`)

A hardware keyboard on Android (USB, Bluetooth, a laptop running Android) types through a *key character map*
(`.kcm`), which an app can carry. yakbd writes the `.kcm` and the resources that offer it to the system. What every
choice means is the kbl specification's `targets/android.md` and `coverage/kcm.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.13).

### Build

The layout file must add the target: `"targets": {"android": {}}` (`"androidime": {}` for the on-screen keyboard), `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target android layout.kbl.json                       # the folder <id>-android/
    yakbd compile -target android -package com.example.kb -o out/fo layout.kbl.json
    yakbd validate -target android layout.kbl.json    # the build's report, nothing written
    yakbd pin -target android layout.kbl.json pinned.kbl.json
    yakbd convert layout.kbl.json fo.kcm              # the .kcm alone; and back: yakbd convert fo.kcm fo.kbl.json

The folder holds `src/main/res/raw/<layoutName>.kcm`, the keyboard-layouts resource
`src/main/res/xml/yakbd_layouts_<layoutName>.xml` that names it with its label and locales, a receiver class
`<package>.Layouts` (Java, empty: the system only reads its meta-data), `receiver.xml` (the `<receiver>` element
with the `android.hardware.input.action.QUERY_KEYBOARD_LAYOUTS` intent filter and the
`android.hardware.input.metadata.KEYBOARD_LAYOUTS` meta-data) and a README. Copy `src/main/` into your app module
and paste the receiver into `<application>`. The layout's descriptor on the device is
`<your applicationId>/<package>.Layouts/<layoutName>`.

Every key and modifier state (Shift, Caps Lock, left and right Control and Alt) types what the file's layers say.
Keys the file does not bind keep Android's generic map, and system keys (Enter, Backspace, Tab, Escape, modifiers,
arrows, function keys) keep their own behaviour. A position can be moved to another key code
(`targets.android.keys.<p>.keyCode`, for example a Dvorak layout that keeps Ctrl+C on its C, or Caps Lock as
Escape): the build then writes a `map key` line. Defaults, each in the report as `androidDefault.<rule>`: the Java
package of the receiver class `org.yakbd.keyboard.<id>.kcm` (`-package` sets another), the layout's name in the
settings (`metadata.name`), its locale (the language of `metadata.id`, then `metadata.locales`), the key codes and
scan codes of the position table, and the accent of each dead key. The version is your app's: `targets.android` has
no version fields.

### What a key character map cannot do

- One character per key and state: an output of several characters (`android.outputMultiCharacter`) or outside
  the BMP (`android.outputOutsideBmp`) types nothing.
- Dead keys only through Android's own accents (grave, acute, circumflex, tilde, diaeresis, caron, ring, cedilla,
  ogonek and about twenty more). Android composes them by Unicode, so a dead key's entries that compose otherwise
  are reported (`android.deadKeyEntryDiffers`), and a dead key with no Android accent types its spacing character
  (`android.deadKeyNoAccent`).
- No custom modifiers (`android.modifierUnmapped`), no transforms (`android.transformNotCompiled`).
- The on-screen keyboard target `androidime` with its physical-key mode lifts these limits.

What the file can settle (each an error by default; `onLoss` accepts it):

- `android.noHardwareLayers`: the file has no hardware layers. Accepted, the key character map is an overlay with no
  keys, so the system's map types every key.
- `android.keyCodeUnknown` (a pinned key code Android does not know), `android.keyCodeDuplicate` and
  `android.scanCodeDuplicate` (two positions on one code): pin another `targets.android.keys.<p>.keyCode` or
  `.scanCode`. Accepted, the position is left out.
- `android.nameInvalid`: a pinned `packageName` that is not an Android package name, or a `layoutName` that is not a
  resource name. Accepted, the default rule's value is used. `-package` is checked the same way: a bad value is a
  usage error (exit 2).

### Select

With your app installed, connect the keyboard and choose the layout: Settings › System › Keyboard › Physical
keyboard › your keyboard › the layout's name. Android 15 and later remember the choice per keyboard and on-screen
keyboard language, and may pick the layout by itself when its locale matches the on-screen keyboard's language.

Measured before the layout became a folder (a code-free APK per layout, emulator, `tools/android-check`): Android
15 and 16 (API 35, 36) apply the chosen layout; on Android 14 (API 34) the layout is listed, but no chosen layout
was ever applied: treat Android 14 as not working. The same check now builds a test-only host app around the
folder (`tools/android-host`). Its emulator run is part of the release checks.

## On-screen keyboard (target `androidime`)

yakbd writes the YAKBD on-screen keyboard for one layout: the Kotlin sources of an `InputMethodService` (no
libraries: the Kotlin standard library and the Android framework), its input-method declaration and the layout
compiled into a *touch runtime file* (build output, internal to yakbd: [`touch-runtime.md`](touch-runtime.md)).
What every choice means is the kbl specification's `targets/androidime.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.13).

### Build

    yakbd compile -target androidime layout.kbl.json                      # the folder <id>-androidime/
    yakbd compile -target androidime -package com.example.kb -o out/da layout.kbl.json
    yakbd validate -target androidime layout.kbl.json        # the build's report, nothing written
    yakbd pin -target androidime layout.kbl.json pinned.kbl.json

The folder holds

- `src/main/kotlin/<package>/`: the service `<package>.YakbdIme`, its keyboard view and the engine
  (`<package>.engine`), the sources yakbd carries in `runtime/android/`;
- `src/main/res/xml/yakbd_<package>.xml`: the input method's one subtype, with the layout's language;
- `src/main/assets/yakbd/<package>.json`: the touch runtime file (the keys, their positions, labels, long-press
  and multi-tap choices, flicks, dead keys, literal transforms and, for physical keyboards, a key map);
  `-touch-file f.json` also writes it elsewhere, for a look;
- `service.xml`: the `<service>` element to paste into `<application>` of your manifest
  (`android.permission.BIND_INPUT_METHOD`, the `android.view.InputMethod` intent filter, the `android.view.im`
  meta-data);
- `README.md`: these steps for the developer.

Each keyboard has its own package, resource and asset names, so one app can carry several. The sources need
Kotlin in your module and minSdk 35 (Android 15). After installing your app the user switches the keyboard on in
Settings › System › Keyboard › On-screen keyboard; headless, for tests:

    adb shell ime enable <your applicationId>/<package>.YakbdIme
    adb shell ime set <your applicationId>/<package>.YakbdIme

When `<package>` starts with your applicationId, Android shortens the id to
`<your applicationId>/.<rest of the package>.YakbdIme`. The command `adb shell ime list -a -s` prints the exact id.

Everything the file does not state comes from a default rule, each listed in the report as
`androidimeDefault.<rule>`: the Kotlin package `org.yakbd.keyboard.<id>.ime` (from `metadata.id`; `-package`
sets another), the language (the language subtag of `metadata.id`), the system row (layer switch, next keyboard,
space, Return) of touch sets that ask for one, the Return key's labels, the long-press popup's columns, and, for a
file without touch layers, a touch keyboard derived from its hardware layers (rule `touchFromHardware`: the four
letter and digit rows of the layers without modifiers and with Shift). When the hardware layers give no letter or digit
row, the derived keyboard has a Backspace row and the system row. A file with neither touch nor
hardware layers is `androidime.noTouchLayout` (fatal). A pinned `packageName` with a segment that is a Java or Kotlin
keyword is `androidime.nameInvalid` (error; accepted, rule `packageName`'s value is used). Put the real choices into
`targets.androidime`, or run `pin` to write every decided value into the file. The app's name and version are
yours: `targets.androidime` has no app fields.

The keyboard asks for no permission: no network, no contacts, no data collection.

Measured before the keyboard became sources (the same keyboard code in a prebuilt APK, emulator, 2026-11-29):
Android 15 and 16 (API 35, 36) with several keyboards side by side, selected headless, typing by taps, long press,
multi-tap, flicks, transforms and physical keys. The cases now run against test-only host apps built around
compile's folders (`tools/androidime-check`, README there). The engine's JVM tests and the host builds run locally,
and the emulator run is part of the release checks. Not tested: real devices, the Settings path.

### Physical keyboards

With `targets.androidime.physicalKeys` (default: when the file has hardware layers) the keyboard also types the
file's hardware layers when a physical keyboard is used while it is the active input method: strings, every dead
key and characters outside the BMP, which a `.kcm` cannot hold. Keys it has no binding for, and shortcuts with
Control or left Alt, reach the app unchanged. The key code of each position comes from the table of the physical
keyboard target (`targets.android.keys` pins it).

### What the touch runtime file cannot hold

Each is a loss in the report (kinds of SPEC §17.3; a file's `onLoss` can make any of them an error): flick paths of
more than one direction (`androidime.flickPathDropped`); transforms that are not literal after expansion (markers
`\m{id}` and `\m{.}` are expanded, kbl-spec `targets/androidime.md` §4.1), and
`reorders` (`androidime.transformNotCompiled`); more than 32 markers (`androidime.tooManyMarkers`); hardware layers
the derived touch keyboard leaves out (`androidime.layerNotDerived`); positions without a key code
(`androidime.keyCodeMissing`); side-specific Control (`androidime.sideModifierWidened`) and custom modifiers
(`androidime.modifierUnmapped`) in the physical-key map; `capsLockOffBy` and `bidiMarksOnShiftBackspace`
(`androidime.settingNotCompiled`); code units that are not well-formed UTF-16 (`androidime.outputUnencodable`);
tests (`general.testsDropped`) and extensions (`general.extensionDropped`). Text is NFC-normalised at build time
only (`general.normalizationNotApplied`).
