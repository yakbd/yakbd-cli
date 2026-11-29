# Android

yakbd builds two kinds of Android keyboard from one `.kbl.json` file, each one APK for that one layout: a layout for
physical keyboards (target `android`, below) and an on-screen keyboard (target `androidime`). Both APKs of one
layout have different package names and install side by side. Signing keys and developer verification work the
same for both: [Your signing key](#your-signing-key) and [Developer verification](#developer-verification).

## Physical keyboards (target `android`)

A hardware keyboard on Android (USB, Bluetooth, a laptop running Android) types through a *key character map*
(`.kcm`), which an app can ship. yakbd writes the `.kcm` and wraps it in an APK without code. What every choice means
is the kbl specification's `targets/android.md` and `coverage/kcm.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (branch `spec-0.3` while format 0.3 is a draft).

### Build

    yakbd compile -target android -key mykey.pem layout.kbl.json   # <packageName>.apk
    yakbd compile -target android -kcm -o out/fo.apk layout.kbl.json   # a test key, with a warning; also out/fo.kcm
    yakbd installer -target android layout.kbl.json   # the same APK: it is its own installer
    yakbd validate -target android layout.kbl.json    # the build's report, nothing written
    yakbd pin -target android layout.kbl.json pinned.kbl.json
    yakbd convert layout.kbl.json fo.kcm              # the .kcm alone; and back: yakbd convert fo.kcm fo.kbl.json

The build needs no Android SDK. Every key and modifier state (Shift, Caps Lock, left and right Control and Alt)
types what the file's layers say; keys the file does not bind keep Android's generic map, and system keys (Enter,
Backspace, Tab, Escape, modifiers, arrows, function keys) keep their own behaviour. A position can be moved to
another key code (`targets.android.keys.<p>.keyCode`, for example a Dvorak layout that keeps Ctrl+C on its C, or
Caps Lock as Escape): the build then writes a `map key` line. Defaults, each in the report as
`androidDefault.<rule>`: the package name `org.yakbd.keyboard.<id>.kcm`, the layout's name in the settings
(`metadata.name`), its locale (the language of `metadata.id`, then `metadata.locales`), the version (from
`metadata.version`), the key codes and scan codes of the position table, and the accent of each dead key.

### What a key character map cannot do

- One character per key and state: an output of several characters (`android.outputMultiCharacter`) or outside
  the BMP (`android.outputOutsideBmp`) types nothing.
- Dead keys only through Android's own accents (grave, acute, circumflex, tilde, diaeresis, caron, ring, cedilla,
  ogonek and about twenty more); Android composes them by Unicode, so a dead key's entries that compose otherwise
  are reported (`android.deadKeyEntryDiffers`), and a dead key with no Android accent types its spacing character
  (`android.deadKeyNoAccent`).
- No custom modifiers (`android.modifierUnmapped`), no transforms (`android.transformNotCompiled`).
- The on-screen keyboard target `androidime` with its physical-key mode lifts these limits for users who install it.

### Install and select

    adb install fo.apk

or open the APK on the device and allow installs from that source. Then connect the keyboard and choose the layout:
Settings › System › Keyboard › Physical keyboard › your keyboard › the layout's name. Android 15 and later remember
the choice per keyboard and on-screen keyboard language, and may pick the layout by itself when its locale matches
the on-screen keyboard's language.

Tested on Android 15 and 16 (API 35, 36; emulator, `tools/android-check`). On Android 14 (API 34) the APK installs
and its layout is listed, but in measurement no chosen layout was ever applied: treat Android 14 as not working.

## On-screen keyboard (target `androidime`)

yakbd builds an Android on-screen keyboard from one `.kbl.json` file: one input-method APK for that one layout, with
its own package name, so keyboards for several layouts install side by side. What every choice means is the kbl
specification's `targets/androidime.md` and `targets/touch-runtime.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (branch `spec-0.3` while format 0.3 is a draft).

### Build

    yakbd compile -target androidime -runtime runtime.apk -key mykey.pem layout.kbl.json   # <packageName>.apk
    yakbd compile -target androidime -runtime runtime.apk -o out/da.apk layout.kbl.json      # a test key, with a warning
    yakbd validate -target androidime layout.kbl.json        # the build's report, nothing written
    yakbd pin -target androidime layout.kbl.json pinned.kbl.json

The build does not need the Android SDK. It compiles the layout into a *touch runtime file* (the keys, their
positions, labels, long-press and multi-tap choices, flicks, dead keys, literal transforms and, for physical
keyboards, a key map) and puts it into a prebuilt YAKBD keyboard runtime, `-runtime runtime.apk`: an Android app
that draws the keys and types through the input connection. yakbd itself contains no runtime; the builder names
it. A runtime declares the touch runtime file versions it reads, and yakbd refuses one that does not read the
version it writes. The build then

- writes the touch runtime file into the APK (`-touch-file f.json` also writes it next to the APK, for a look);
- sets the package name (also in names derived from it), the app label, `versionCode` and `versionName`;
- gives the input method's one subtype the layout's language;
- signs the APK (signature schemes v1, v2 and v3) with `-key`, or with a generated test key and a warning.

Everything the file does not state comes from a default rule, each listed in the report as
`androidimeDefault.<rule>`: the package name `org.yakbd.keyboard.<id>.ime` (from `metadata.id`), the app name
(`metadata.name`), the language (the language subtag of `metadata.id`), the version (from `metadata.version`), the
system row (layer switch, next keyboard, space, Return) of touch sets that ask for one, the Return key's labels,
the long-press popup's columns, and, for a file without touch layers, a touch keyboard derived from its hardware
layers (rule `touchFromHardware`: the four letter and digit rows of the layers without modifiers and with Shift).
Put the real choices into `targets.androidime`, or run `pin` to write every decided value into the file.

### Your signing key

Android installs only signed APKs, and an installed app can be updated only by an APK signed with the same key.
Keep one key per publisher and reuse it for every build:

    openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out mykey.pem   # once; keep it safe

`-key` takes a PEM file with a PKCS #8 private key (RSA 2048 bits or more, or EC P-256 with its certificate). An
RSA key without a certificate gets one derived from the key alone, the same on every build. The report names the
package name and the SHA-256 fingerprint of the certificate (`apk.signed`, [report-file.md](report-file.md) §7):
the two values Android's developer verification asks for. Without `-key` the APK is signed with a key made for
that run only (`apk.testKey`): fine for a test, but no later build can update that install.

### Install, enable and select

    adb install da.apk

or open the APK on the device and allow installs from that source. Then switch the keyboard on in Settings › System
› Keyboard › On-screen keyboard (Android 15 and later; the path differs slightly between makers) and choose it
with the keyboard switch key or the system's keyboard picker. Headless, for tests:

    adb shell ime enable <package>/org.yakbd.runtime.YakbdIme
    adb shell ime set <package>/org.yakbd.runtime.YakbdIme

Tested on Android 15 and 16 (API 35, 36; emulator, 2026-11-29): several of these keyboards install side by side,
are selected headless and type by taps, long press, multi-tap, flicks, transforms and physical keys. Not tested:
real devices, the Settings path, installs by opening the file. Details: kbl-spec `targets/androidime.md` §8.

The keyboard asks for no permission: no network, no contacts, no data collection.

### Developer verification

Android is introducing developer verification: on certified devices, apps installed from outside the stores will
need a package name that a verified developer registered together with the fingerprint of its signing key (the
start in 2026 covered installs from participating stores only; Google has announced the wider roll-out for 2027,
with dates per region not yet published; see developer.android.com/developer-verification). YAKBD registers
nothing and signs nothing for anyone. What it means for you:

- **An organisation** publishing keyboards sets its own reverse-DNS `targets.androidime.packageName` (and
  `targets.android.packageName` for the physical-keyboard APK), verifies
  itself in the Android Developer Console (or the Play Console), and registers each package name with its key's
  fingerprint (both in the build report). Its APKs then install like any other app. The Play Store needs an
  Android App Bundle, which yakbd does not write yet.
- **An end user** building a keyboard for their own devices: `adb install` keeps working; otherwise Android's
  one-time "advanced flow" on the device, or a free limited-distribution account for a handful of devices, lets
  them register their own package.
- Until verification reaches installs from outside the stores in your region, nothing of this is needed.

The default package names `org.yakbd.keyboard.…` are for your own builds and tests: a published keyboard sets its
own.

### Physical keyboards

With `targets.androidime.physicalKeys` (default: when the file has hardware layers) the keyboard also types the
file's hardware layers when a physical keyboard is used while it is the active input method: strings, every dead
key and characters outside the BMP, which a `.kcm` cannot hold. Keys it has no binding for, and shortcuts with
Control or left Alt, reach the app unchanged. The key code of each position comes from the table of the physical
keyboard target (`targets.android.keys` pins it).

### What the touch runtime file cannot hold

Each is a loss in the report (kinds of SPEC §17.3; a file's `onLoss` can make any of them an error): flick paths of
more than one direction (`androidime.flickPathDropped`); transforms that are not literal after expansion (markers
`\m{id}` and `\m{.}` are expanded, kbl-spec `targets/touch-runtime.md` §5), and
`reorders` (`androidime.transformNotCompiled`); more than 32 markers (`androidime.tooManyMarkers`); hardware layers
the derived touch keyboard leaves out (`androidime.layerNotDerived`); positions without a key code
(`androidime.keyCodeMissing`); side-specific Control (`androidime.sideModifierWidened`) and custom modifiers
(`androidime.modifierUnmapped`) in the physical-key map; `capsLockOffBy` and `bidiMarksOnShiftBackspace`
(`androidime.settingNotCompiled`); code units that are not well-formed UTF-16 (`androidime.outputUnencodable`);
tests (`general.testsDropped`) and extensions (`general.extensionDropped`). Text is NFC-normalised at build time
only (`general.normalizationNotApplied`).
