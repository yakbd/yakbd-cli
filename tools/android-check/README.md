# Android check

Proves on GitHub's Linux runners (Android emulator with KVM), with our own small test files only, what the
Android targets rely on: a code-free keyboard-layout APK installs and is listed; a layout can be chosen for a
physical keyboard without the Settings screens; key codes from a real (uinput) keyboard go through the chosen
`.kcm`; and an on-screen keyboard (input method) can be enabled, tapped and read back headless. The workflow is
`.github/workflows/android-check.yml` (`workflow_dispatch` only; inputs `cases` and `apis`): one build job, then
one emulator job per API level (x86_64 `google_apis` images).

## Files

| file | what |
|---|---|
| `kcm-nocode/` | the code-free layout APK: `android:hasCode="false"`, no `classes.dex`, a receiver for `android.hardware.input.action.QUERY_KEYBOARD_LAYOUTS` whose class does not exist, meta-data `android.hardware.input.metadata.KEYBOARD_LAYOUTS`, one `.kcm` overlay (`check_nocode`). |
| `kcm-nodex/` | the same without `android:hasCode="false"` (layout `check_nodex`): the control that a dex-free APK needs the attribute. |
| `kbl/yakbd-kcm.kbl.json` | the layout of the cases 12 to 14: `build.sh` builds it with `yakbd compile -target android -package org.yakbd.androidcheck.yakbd` (a layout folder) and the test host app of `tools/android-host` around it (`yakbd-kcm.apk`, applicationId `org.yakbd.androidcheck.yakbd`, layout `check_yakbd`); Q types ħ, AltGr+W ø, S and D are swapped by `map key` lines, IntlBackslash (scan code 86) types § through `map key 86 PLUS`, P has a two-character output (a loss: it must type nothing), Caps Lock has its own layer (W types ŵ), and six dead keys compose with A: acute, grave, circumflex, tilde, diaeresis and caron (one beyond the five accents of AOSP's documentation). |
| `app/` | the check app (Gradle, Kotlin, no libraries): `MainActivity` (one text field; every change is written to `files/text.txt`), `CheckIme` (an input method with one subtype, language `eo`; writes its key rectangles to `files/keys.txt` and the physical keys it sees to `files/ime-keys.txt`), `LayoutTool` (an instrumentation that takes the shell's permissions and calls the hidden keyboard-layout methods of `InputManager`), `CodeLayouts` (a receiver with three `.kcm` overlays: `check_auto` with language `eo`, `check_api`, `check_root`). |
| `build.sh OUTDIR` | builds `yakbd-kcm.apk`, `yakbd-spec.apk` (the 0.3 spec example) and `yakbd-klc.apk` (a `.klc`): the layout folder `yakbd compile -target android` writes, built into the test host app of `tools/android-host` as the folder's README says (debug key; `aapt2 dump` of each); `kcm-nocode.apk` and `kcm-nodex.apk` with `aapt2`, `zipalign` and `apksigner` only (signed with a key generated for the run); and `app.apk` with Gradle. `YAKBD` may name a yakbd binary, else Go builds one. |
| `run.sh OUTDIR APKDIR` | the driver: installs the APKs, enables and selects the check keyboard, runs every case against the running emulator and writes `OUTDIR/summary.txt` (one line per case, then the API level and the timing). |
| `cases/*.case` | one case per file (`key=value` lines): `kind`, the APK or keyboard (`apk`, `device`, `vid`, `pid`), how its layout is chosen (`select`, `layout`), the keys or taps, and the expectation (`expect`, `expect_ime`, `install`). |

The layouts differ only in what Q types (`check_auto` ð, `check_api` þ, `check_root` æ, `check_nocode` ß); all
type ø on AltGr+W and make E a dead acute accent, so `Q RALT+W E A` shows which layout was used, that `ralt`
applies and that a dead key composes (`ðøá`, `þøá`, `æøá`, `ßøá`).

## Kinds of case

- `listed`: the APK installed (or, with `install=`, was refused with that text), the package has no `HAS_CODE`
  flag (`nocode=yes`), and `InputManager.getKeyboardLayouts()` lists the layouts (descriptor
  `package/receiver class/name`). `LayoutTool dump` also prints what `PackageManager.queryBroadcastReceivers`
  returns for the action (meta-data, stopped state, `hasCode`).
- `uinput`: registers a keyboard with `adb shell uinput -` (own name, vendor 0x1209, product per case), chooses its
  layout, sends Linux key codes and reads the text field. `select=auto`: nothing is done, the system picks by the
  current keyboard subtype's language. `select=api`: `LayoutTool` calls
  `setKeyboardLayoutForInputDevice(identifier, user 0, check keyboard, its subtype, descriptor)`, and on API 34 also
  `addKeyboardLayoutForInputDevice` and `setCurrentKeyboardLayoutForInputDevice`. `select=root`: the entry the api
  route stored (case fields `from_*`) is copied, with this keyboard's ids and layout, into
  `/data/system/input-manager-state.xml` (binary XML, through `abx2xml`/`xml2abx`) while the system is stopped;
  then the system is started again and the keyboard registered.
- `keyevent`: the control. `adb shell input keyevent` sends key codes from the virtual keyboard, whose map ignores
  every chosen layout; it must type plain `qea`.
- `tap`: taps the centres of the check keyboard's reported keys with `adb shell input tap` and reads the field.
- `imehw`: a uinput keyboard while the check keyboard is active: the key must reach `CheckIme.onKeyDown` with the
  character of the chosen layout (`unicode=240`, ð) and, passed on unchanged, the text field.

The current keyboard subtype stays fixed for the whole run (the check keyboard's only subtype), because Android 15
and later store the layout choice per keyboard, user and keyboard subtype.

## Facts for the Android targets

- **`.kcm` text is ASCII inside quotes.** A UTF-8 character literal (`'ð'`) makes the platform parser reject the
  whole file ("Malformed character literal", `Loading KeyCharacterMap failed with status BAD_VALUE` in logcat) and
  the keyboard silently keeps the generic map; write `'\u00f0'` (backslash, u, four hex digits).
- A code-free layout APK needs `android:hasCode="false"`: without it and without `classes.dex` the install fails
  with `INSTALL_FAILED_INVALID_APK ... code is missing`. With it, the APK installs (no `HAS_CODE` flag), stays in
  the stopped state, and its layouts are listed and used.
- The descriptor of a layout is `package/receiver class/name` (the receiver class name as the manifest resolves it).
- The keyboard subtype handle in the stored keys is `<input method id>:subtype:<subtype hash code>`.
- `input keyevent` and `input text` never go through a chosen layout; only a real input device (uinput here) does.

## Android keyboard flavours

Checked against the AOSP documentation (source.android.com, "Key layout files", "Key character map files", "Input
device configuration files") and the platform sources listed in `CLEAN-ROOM.md`:

| flavour | an app can ship it |
|---|---|
| `.kcm` overlay in an APK (receiver + meta-data `android.hardware.input.metadata.KEYBOARD_LAYOUTS`) | yes; measured here (`listed`, `uinput`), also code-free |
| on-screen input method (`InputMethodService`) | yes; measured here (`tap`) |
| an input method handling physical keys (`onKeyDown`) | yes; measured here (`imehw`) |
| `.kl` key layout files | no: read only from `/odm`, `/vendor`, `/system` and `/data/system/devices/keylayout` |
| `.idc` input device configuration files | no: read only from system partitions and `/data/system/devices/idc` |
| dead keys in a `.kcm` | five only (combining U+0300, U+0301, U+0302, U+0303, U+0308) |

## Results

Run 46135619206 (2026-11-28, GitHub `ubuntu-latest`, `reactivecircus/android-emulator-runner@v2`, x86_64
`google_apis` images; commit on the branch that became this folder):

| case | API 34 | API 35 | API 36 |
|---|---|---|---|
| 01-app-listed | PASS | PASS | PASS |
| 02-nocode-listed | PASS | PASS | PASS |
| 03-nodex-refused | PASS | PASS | PASS |
| 04-ime-tap | PASS | PASS | PASS |
| 05-kcm-auto | FAIL (typed `qea`) | PASS | PASS |
| 06-kcm-api | FAIL (typed `qea`) | PASS | PASS |
| 07-nocode-api | FAIL (typed `qea`) | PASS | PASS |
| 09-keyevent-control | PASS | PASS | PASS |
| 10-ime-hw | FAIL (typed `q`) | PASS | PASS |
| 11-kcm-root | FAIL (typed `qea`) | PASS | PASS |
| job: start to booted / setup / cases / total | 89 / 17 / 143 / 249 s | 89 / 17 / 161 / 267 s | 101 / 16 / 178 / 295 s |

The build job takes under 2 minutes; one dispatch with three API levels is about 7 minutes wall time.

- **Code-free APK** (question 1): installs with `android:hasCode="false"` on 34, 35 and 36 and its layout is
  listed and offered for the keyboard (`getKeyboardLayoutListForInputDevice`, what Settings shows). Without the
  attribute and without `classes.dex` the install is refused (`INSTALL_FAILED_INVALID_APK`, "code is missing").
- **Choosing a layout without the Settings screens** (question 2), keyboard subtype fixed:
  (a) automatic by the subtype's language works on 35 and 36 (`LAYOUT_SELECTION_CRITERIA_VIRTUAL_KEYBOARD`);
  (b) `setKeyboardLayoutForInputDevice` from an instrumentation with the shell's permissions works on 35 and 36
  (`LAYOUT_SELECTION_CRITERIA_USER`), including for the code-free APK's layout;
  (c) the root edit of `input-manager-state.xml` plus a system restart works on 35 and 36.
  On 34 all three store and report the choice, but no chosen overlay is ever applied: the keyboard keeps the
  generic map (the check app's own `KeyCharacterMap` reads Q as `q` too), and the older per-keyboard methods
  log "API not supported". Not resolved; the check keeps API 34 as a known failure.
- **uinput typing** (question 3): on 35 and 36 the uinput keyboard's key codes go through the chosen `.kcm`: the
  remapped Q, `ralt` on W and the dead acute on E followed by A (`á`). `input keyevent` types `qea` with any
  layout chosen (the control).
- **On-screen keyboard** (question 4): `ime enable` / `ime set` work headless on 34, 35 and 36 (on 34 only after
  the system has registered the freshly installed input method: the driver waits for `ime list -a -s`); taps at
  the reported key centres type the keys' text on all three (keys must stay above the navigation bar, which lies
  over the bottom of the keyboard window); physical uinput keys reach `onKeyDown` with the chosen layout's
  character on 35 and 36.
- **API levels** (question 5): the workflow runs 35 and 36 by default; 34 (input `apis` = `[34, 35, 36]`) only
  repeats the failure above.

### The APK written by yakbd (run 46155692254, 2026-11-28, API 35 and 36)

Cases 01, 02, 06, 09 (controls) and 12 to 14, on main 8115e46:

| case | API 35 | API 36 |
|---|---|---|
| 12-yakbd-listed | PASS | PASS |
| 13-yakbd-type | FAIL (typed `aäǎ`) | FAIL (typed `ħäǎ`) |
| 14-yakbd-capslock | PASS | PASS |

- The APK `yakbd compile -target android` writes (no Android SDK) installs, has no `HAS_CODE` flag and its layout is
  listed; `apksigner verify` and `zipalign -c` passed in the build job.
- Case 14: its own Caps Lock layer (W types ŵ, Q Ħ) and Caps Lock off again: typed through the yakbd `.kcm`.
- Case 13 failed in the harness, not in the layout: the check keyboard saw only the last five of the 24 keys of the
  one inject burst (`ime-keys.txt`), and those typed right: the dead diaeresis and the dead caron (an accent beyond
  the five of AOSP's documentation) each composed with A (`äǎ`), and on 36 Q typed ħ. `run.sh` now sends one inject
  per key with a delay; rerun in the verification run below.

### Verification run 46208698532 (2026-11-29, API 35 and 36)

All 15 cases PASS on both levels, on main ea2c83c. Case 13 now types every key: the S/D swap by `map key`,
`map key 86 PLUS`, AltGr through `ralt`, the six dead accents, and the two-character loss key, which types nothing.
New cases: 15, a `.kcm` built from the 0.3 spec example, and 16, one built from a `.klc` import.

Not measured: real devices and keyboards; why API 34 never applies a chosen layout; the Settings screens.

## Since the layout became a folder (2026-11-29)

Cases 12 to 16 now install test host apps (`tools/android-host`) built around the folders `compile -target android`
writes; case 12 no longer expects a package without code. Not run on the emulator yet: the next run is part of the
release checks.
