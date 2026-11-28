# keyman-check: do yakbd's layouts work in Keyman?

`tools/keyman-check/` takes the layouts of `cases.tsv` through yakbd's CLDR keyboard writer into Keyman's own
tools and checks them in four venues, all in rootless Docker (no root, no KVM, no GPU):

    tools/keyman-check/run.sh OUTDIR                          # builds yakbd and the images, runs everything
    KEYMAN_CHECK_VENUES="kmc core" tools/keyman-check/run.sh OUTDIR   # a subset (kmc always runs first)
    KEYMAN_CHECK_NO_BUILD=1 tools/keyman-check/run.sh OUTDIR  # reuse the images of an earlier run

`KEYMAN_CHECK_PREFIX` (default `keyman-check-`) prefixes every image and container name; `KEYMAN_CHECK_MAX`
limits the typed cases per layout (default 0: all). A full run takes about 25 minutes once the images exist,
almost all of it in the ibus venue (one key-press run per case); the first image builds take about 10 minutes.

## Venues

| venue | image | what runs | what it proves |
|---|---|---|---|
| `kmc` | `kmc` (Node 22, npm `@keymanapp/kmc` 18.0.255) | `kmc build` of yakbd's CLDR XML as written, then of a normalised copy (below), then a `.kps` with that one keyboard → `.kmp`; the imported CLDR original as a control; `.kmn` sources → `.kmx`, or → KeymanWeb `.js` when they name a touch layout | what kmc accepts; its message codes (future `keyman.*` loss kinds) |
| `core` | `core` (Debian trixie; Keyman Core and its LDML unit runner built from tag `release@18.0.255`) | `kmc build ldml-test-data` of the layout's CLDR test file, then `core/tests/unit/ldml/ldml` on the `.kmx` | Keyman Core types the layout's CLDR tests (hardware key map) |
| `ibus` | `ibus` (Debian trixie: ibus 1.5.32, ibus-keyman / keyman / libkeymancore 18.0.235) | `km-package-install` of the `.kmp`, ibus-daemon + ibus-engine-keyman, the engine selected with `ibus engine`, XTest key presses by key code into Xvfb, read back from a GTK 4 window (GTK_IM_MODULE=ibus) | **the bar on Linux**: the package installs, is selected and types the expected text from key codes |
| `touch` | `touch` (Debian trixie Chromium, KeymanWeb 18.0.255 engine files, SHA-256 checked) | `kmwtouch` loads the `.js` keyboard in a page under phone emulation, taps the text area, then taps each key's rectangle with `Input.dispatchTouchEvent` and reads the text back | KeymanWeb's touch keyboard types the expected text from touch events at key positions |

The image of the core venue builds only Keyman Core and the `ldml` runner: the npm kmc of the same version stands in
for the `developer/src/kmc` source folder, and the other unit-test folders (which build fixtures with more of the
developer tree at configure time) are left out.

### Normalising steps (kmc venue)

kmc 18.0's LDML schema rejects some of what yakbd writes. `kmc.sh` removes it in a copy and names each step on the
`normalised` line, so the `as-written` line shows the raw result and the `normalised` line what is left:

- `strip-kbl-special`: yakbd's `<special xmlns:kbl=…>` element (the round-trip data) — KM01001
  "/keyboard3/special/0: type: must be string". Every yakbd output has it.
- `strip-draft`: `draft="…"` on `<keyboard3>` — KM01001 additionalProperty "draft".
- `strip-info-attribution`: `attribution` on `<info>` — KM01001 additionalProperty "attribution".
- `semver-version`: a `<version number>` with fewer than three parts — KM0000D.

Other messages seen, not errors: KM0002B (a string neither NFC nor NFD), KM00001 (`normalization="disabled"` not
recommended), KM00008 (locale not minimal, e.g. `en-US`), KM04015 (package), KM02093 (a touch layer lacks
`K_LOPT`/`K_ENTER`). A package id must be lower case letters, digits and `_` (KM0400E), so the harness uses the
case name with `-` → `_`.

Harness step before yakbd (`cases.tsv`): `accept-nonform` sets `cldr.positionNotInForm` to "warning" in a copy of
the layout, because yakbd's CLDR writer stops on keys such as Backspace, Enter, Tab and the number pad, which a
CLDR form has no place for.

## Cases

`cases.tsv`: `case`, `kind`, `source`, CLDR test file, harness steps. Kinds: `kbl` (a `.kbl.json`), `klc`
(converted by `yakbd convert`), `cldr` (imported by `yakbd convert -tests`, written back; the original is compiled
and run beside it as a control), `kmn` (a hand-written Keyman source in `cases/`: `control-kmn` is the ibus venue's
control, a keyboard whose keys type what US does not; `touch-kmn` the touch venue's keyboard with a
`.keyman-touch-layout`). Each case folder in `cases/` holds its own `expect.tsv`.

For yakbd layouts the ibus expectations are `yakbd compile -target xkb -emit-expectations` of the same `.kbl.json`:
derived from the model, keyed by XKB key name (`<AC01>`, `+<LFSH>` holds, `-<LFSH>` lets go), pressed by the key
codes of `tools/xkb-check/keycodes.tsv`. The test file of the core venue is the layout's own (`kmprep -tests`,
`cldr.WriteTests`). Touch expectations: `case`, key ids tapped in the shown layer, expected text.

## summary.txt

One line per step and case: `VENUE CASE STEP PASS|FAIL|SKIP|INFO reason`, one `version` line per image and a
`total` line. Logs are under `OUTDIR/logs/` (`ibus-CASE.typed` holds what each case typed).

## Results (2026-11-28)

One run, all venues: `total PASS=1082 FAIL=52` (the 9 FAIL lines of `kmc … as-written` included).

- **kmc**: all nine yakbd outputs fail as written (KM01001, the kbl `<special>`); all nine build after the
  normalising steps, and every `.kmp` builds. The five CLDR originals build too (bn with KM0002B in both).
- **core**: the five CLDR corpus keyboards (bn, fr-t-k0-test, ja-Latn, pcm, pt-t-k0-abnt2), round-tripped through
  yakbd: every test passes in both normalisation modes, as for the originals beside them (2+3+3+3+5 tests).
- **ibus**: 1029 of 1072 typed cases pass, including the controls (US through the same path: 3/3; the `.kmn`
  control: 5/5). The failures are known losses, not venue faults:
  - `IntlRo` (the JIS key left of right Shift; cldr-ja 2, cldr-pt 3) types nothing: ibus-keyman maps no
    virtual key to that key code.
  - klc-msklc (34): the number pad and `IntlBackslash`, which yakbd's CLDR writer drops
    (`cldr.positionNotInForm`, accepted by the harness step); Keyman then types the US key or nothing.
  - spec-winfeat (4): the example's lone surrogate and marker outputs (U+FFFD and a private-use value expected),
    and a dead key whose no-match text Keyman emits (`´u`) where the model types nothing. That file is "not a
    usable layout" by design.
- **touch**: the hand-written `touch_check` keyboard: the touch keyboard shows (10 keys), and 7/7 tap cases type
  what the rules say (layer switch with Shift and back via `nextlayer`, space and backspace included).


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
  those apps themselves. It taps; long-press, flicks and multitap are not driven yet. Only hand-written `.kmn`
  keyboards reach it until yakbd writes `.kmn` and `.keyman-touch-layout`.
- Nothing is signed or published; kmc runs with `--no-error-reporting` and the Keyman tools with
  `KEYMAN_NOSENTRY=1`, so no error reports leave the containers.
