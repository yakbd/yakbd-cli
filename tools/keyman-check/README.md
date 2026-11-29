# keyman-check: do yakbd's layouts work in Keyman?

`tools/keyman-check/` takes the layouts of `cases.tsv` through yakbd's Keyman target (`compile -target keyman`,
[docs/keyman.md](../../docs/keyman.md)) into Keyman's own tools and checks them in four venues, all in rootless Docker (no root, no KVM, no GPU):

    tools/keyman-check/run.sh OUTDIR                          # builds yakbd and the images, runs everything
    KEYMAN_CHECK_VENUES="kmc core" tools/keyman-check/run.sh OUTDIR   # a subset (kmc always runs first)
    KEYMAN_CHECK_NO_BUILD=1 tools/keyman-check/run.sh OUTDIR  # reuse the images of an earlier run

`KEYMAN_CHECK_PREFIX` (default `keyman-check-`) prefixes every image and container name; `KEYMAN_CHECK_MAX`
limits the typed cases per layout (default 0: all). A full run takes about 25 minutes once the images exist,
almost all of it in the ibus venue (one key-press run per case); the first image builds take about 10 minutes.

## Venues

| venue | image | what runs | what it proves |
|---|---|---|---|
| `kmc` | `kmc` (Node 22, npm `@keymanapp/kmc` 18.0.255) | `sources`: the two `kmc` commands yakbd prints for the sources it wrote with `-kmc off`; `yakbd-compile`: `yakbd compile -target keyman` with kmc on `PATH` (yakbd runs kmc), whose `.kmp` the later venues use; the imported CLDR original as a control; `.kmn` sources → `.kmx` (packaged by the harness), or → KeymanWeb `.js` when they name a touch layout | kmc builds what yakbd writes, both ways; its message codes |
| `core` | `core` (Debian trixie; Keyman Core and its LDML unit runner built from tag `release@18.0.255`) | `kmc build ldml-test-data` of the layout's CLDR test file, then `core/tests/unit/ldml/ldml` on the `.kmx` | Keyman Core types the layout's CLDR tests (hardware key map) |
| `ibus` | `ibus` (Debian trixie: ibus 1.5.32, ibus-keyman / keyman / libkeymancore 18.0.235) | `km-package-install` of the `.kmp`, ibus-daemon + ibus-engine-keyman, the engine selected with `ibus engine`, XTest key presses by key code into Xvfb, read back from a GTK 4 window (GTK_IM_MODULE=ibus) | **the bar on Linux**: the package installs, is selected and types the expected text from key codes |
| `touch` | `touch` (Debian trixie Chromium, KeymanWeb 18.0.255 engine files, SHA-256 checked) | `kmwtouch` loads the `.js` keyboard in a page under phone emulation, taps the text area, then taps each key's rectangle with `Input.dispatchTouchEvent` and reads the text back | KeymanWeb's touch keyboard types the expected text from touch events at key positions |

The image of the core venue builds only Keyman Core and the `ldml` runner: the npm kmc of the same version stands in
for the `developer/src/kmc` source folder, and the other unit-test folders (which build fixtures with more of the
developer tree at configure time) are left out.

### What the Keyman target changes (kmc venue)

kmc 18.0's LDML schema refuses parts of what yakbd's CLDR conversion writes: the kbl `<special>` element
(KM01001, every yakbd output has it), `draft` on `<keyboard3>` and `attribution` on `<info>` (KM01001), and a
`<version number>` with fewer than three parts (KM0000D). An earlier version of this check removed them from a copy
with sed; the Keyman target now writes its source without them (kbl-spec `targets/keyman.md` §3) and leaves the keys
a CLDR form has no place for (Backspace, Enter, Tab, the number pad) to the system, so the cases run as the files
stand.

Other messages seen, not errors: KM0002B (a string neither NFC nor NFD), KM00001 (`normalization="disabled"` not
recommended), KM00008 (locale not minimal, e.g. `en-US`), KM04015 and KM0400C (package language tags), KM02093 (a
touch layer lacks `K_LOPT`/`K_ENTER`). The case's keyboard id is the one the target chose (`yakbd_` and a slug
of `metadata.id`); hand-written `.kmn` cases use the case name with `-` → `_`.

## Cases

`cases.tsv`: `case`, `kind`, `source`, CLDR test file, harness steps. Kinds: `kbl` (a `.kbl.json`), `klc`
(converted by `yakbd convert`), `cldr` (imported by `yakbd convert -tests`, written back; the original is compiled
and run beside it as a control), `kmn` (a hand-written Keyman source in `cases/`: `control-kmn` is the ibus venue's
control, a keyboard whose keys type what US does not; `touch-kmn` the touch venue's keyboard with a
`.keyman-touch-layout`), `kmnb` (route B: a `.kbl.json` in `cases/` that `yakbd convert` writes as `.kmn` and
`.keyman-touch-layout` at run time, then compiled and tapped like `kmn`; `kmnb-touch` has outputs unlike its caps and
US, a dead key with its noMatch and Backspace, and a one-shot Shift layer). Each case folder in `cases/` holds its own
`expect.tsv`. The route A cases call `compile -target keyman -route ldml`, since a file with touch sets defaults to route
`kmn`.

For yakbd layouts the ibus expectations are `yakbd compile -target xkb -emit-expectations` of the same `.kbl.json`:
derived from the model, keyed by XKB key name (`<AC01>`, `+<LFSH>` holds, `-<LFSH>` lets go), pressed by the key
codes of `tools/xkb-check/keycodes.tsv`. The test file of the core venue is the layout's own (`kmprep -tests`,
`cldr.WriteTests`). Touch expectations: `case`, key ids tapped in the shown layer, expected text.

## summary.txt

One line per step and case: `VENUE CASE STEP PASS|FAIL|SKIP|INFO reason`, one `version` line per image and a
`total` line. Logs are under `OUTDIR/logs/` (`ibus-CASE.typed` holds what each case typed).

## Results (2026-11-29, verification run)

One run of every venue with yakbd main ea2c83c: `total PASS=1133 FAIL=40`. The 40 are the ibus limits below
(`IntlRo` 5, klc-msklc number pad 31, spec-winfeat 4), as on 2026-11-28. Touch venue 46/46, with the new route B
cases: `kmnb-gestures` 10 (long press to a subkey, multi-tap, flicks; KeymanWeb starts a flick at 0.75 row heights,
so the check drags 1.2 key heights), `kmnb-spec` 8 (the 0.3 spec example), `kmnb-fao` 5 (a kbdgen bundle) and
`kmnb-kbdfr` 4 (a keymanapp keyboard).

## Results (2026-11-28)

Through the Keyman target (`compile -target keyman`), one run, all venues: `total PASS=1085 FAIL=40`.

- **kmc**: all nine yakbd layouts build as the files stand, both from the sources with the printed commands and with
  yakbd running kmc (18/18); the five CLDR originals build too (bn with KM0002B in both).
- **core**: the five CLDR corpus keyboards (bn, fr-t-k0-test, ja-Latn, pcm, pt-t-k0-abnt2), round-tripped through
  yakbd: every test passes in both normalisation modes, as for the originals beside them.
- **ibus**: 1032 of 1072 typed cases pass, including the controls (US: 3/3; the `.kmn` control: 5/5). Every package
  installs and is selected. The failures are known limits, not venue faults:
  - `IntlRo` (cldr-ja 2, cldr-pt 3) types nothing: ibus-keyman maps no virtual key to that key code.
  - klc-msklc (31): the number pad and two cells of `IntlBackslash`/`NumpadDivide`, which the target leaves to the
    system (`keyman.positionUnreachable`); Xvfb starts with Num Lock off, so the system's number pad navigates and
    the text read back is off for a few cases after it.
  - spec-winfeat (4): the example's lone surrogate and marker outputs, and a dead key whose no-match text Keyman
    emits (`´u`) where the model types nothing. That file is "not a usable layout" by design.
- **touch**: the hand-written `touch_check` keyboard: the keyboard shows and 7/7 tap cases pass.
- **touch, route B** (2026-11-28, one run with `KEYMAN_CHECK_VENUES="kmc touch"`): yakbd's `.kmn` of `kmnb-touch`
  compiles to `.js` (no kmc message) and 10/10 tap cases pass, the keyboard shown with 9 keys.

An earlier run the same day found that Keyman for Linux's `km-package-install` stops ("All strings must be XML
compatible") on a package whose `.kvk` holds a control character, which a `.klc` import's Control layer gives; the
target now leaves every control-character binding to the system (kbl-spec D195). The run before the target existed
(the sed-normalised copies) gave `total PASS=1082 FAIL=52`.

## Limits

- Route A (CLDR XML → `.kmx`) reaches desktop Keyman only: kmc 18's LDML compiler writes `.kmx` + `.kvk`, no
  KeymanWeb `.js` (asked for `x.js`, it writes the `.kvk` under that name), so Keyman for Android, iOS and the web
  cannot load it. LDML on mobile is announced for Keyman 19 (19.0 is in beta; not checked here).
- The ibus venue uses Debian's packaged Keyman 18.0.235, the other venues 18.0.255. Its Debian package needs
  `python3-pkg-resources` (not a declared dependency) for `km-package-install`, and `ibus-engine-keyman` exits at
  start without a system bus ("Init: Can't get connection"), so the venue runs a private one with
  `keyman-system-service` on it. X11 only (Xvfb, no window manager); Wayland compositors and fcitx5 are not run.
- The core venue presses keys through the keyboard's hardware key map only (no touch), skips repertoire tests other
  than `simple`, and runs only layouts with a CLDR test file: yakbd's tests by position cannot be written as CLDR
  tests (`general.testsDropped`), so the spec examples and the `.klc` have none there.
- The touch venue measures KeymanWeb in Chromium, the engine Keyman for Android and iOS run in their web view, not
  those apps themselves. Its steps are taps, quick taps (multi-tap), a hold with a move to a subkey (long press) and short drags (flicks;
  KeymanWeb triggers one at 0.75 row heights); yakbd's route B reaches it through the `kmnb` kind.
- Nothing is signed or published; kmc runs with `--no-error-reporting` and the Keyman tools with
  `KEYMAN_NOSENTRY=1`, so no error reports leave the containers.
