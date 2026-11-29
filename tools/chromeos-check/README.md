# chromeos-check: does a ChromeOS input method type what it should?

`tools/chromeos-check/` builds ChromeOS input-method extensions with yakbd (`compile -target chromeos
-emit-expectations` and `installer -target chromeos`) and drives each one through a fake of `chrome.input.ime` and
`chrome.storage.session` (`fake.mjs`, Node 22, no dependencies) in a container. The fake loads the extension's
`background.js` into a fresh JavaScript realm, as Chrome starts a service worker, sends `onActivate`, `onFocus` and
key events by `code` with modifier flags, records `commitText`, `setComposition` and `clearComposition`, and compares
what the text field would show (committed text and composition) with the case's expected text. It checks the runtime
against the kbl specification (`targets/chromeos.md`), not ChromeOS: a real Chromebook check is below.

    tools/chromeos-check/run.sh OUTDIR                        # builds, runs every case, writes OUTDIR/summary.txt
    CHROMEOS_CHECK_LOCAL=1 tools/chromeos-check/run.sh OUTDIR # with the host's node instead of a container

`CHROMEOS_CHECK_PREFIX` (default `chromeos-check-`) prefixes the container's name; `CHROMEOS_CHECK_IMAGE` (default
`node:22-slim`) is the Node image. Needs Go and rootless Docker (or Node 22). A run takes a few seconds.

## summary.txt

`generate - CASE INFO n cases` per layout (or `FAIL` with yakbd's message), then one line per mode, layout and case:
`MODE LAYOUT CASE PASS` or `... FAIL want "..." got "..."` (with protocol errors in brackets: a call with another
context id, a key event never answered), and a `total PASS=n FAIL=n` line.

Every case runs in three **modes**: `altgr` (Right Alt sets `altgrKey`), `alt` (Right Alt sets `altKey` only) and
`restart` (the service worker is started again between focus and the first key, with only `chrome.storage.session`
kept). Every key event carries the `key` value `§`, which no test layout types, so a runtime that read `key` would
fail. A key the runtime passes through is the system's: Backspace deletes, any other key appears as `⟨code⟩`.

## Cases

The layouts are every `gen/<case>/layout.kbl.json` and the spec examples named in `examples.txt` (from
`testdata/kbl-spec/examples/`). Their `cases.tsv` is generated from the `.kbl.json` (the model, not the built data):
`case`, `keys`, `expected`, tab-separated; keys are DOM codes, `KeyA` taps a key, `+ShiftLeft` holds it, `-ShiftLeft`
lets it go, `CapsLock` toggles Caps Lock. The generated cases cover every built key in every reachable state
(SPEC §9.3), each dead key with its bases and its `noMatch` (SPEC §14.2), the compiled simple transforms (SPEC §13.2
on an unbounded context), a Control shortcut passed through and a Backspace. `gen/<case>/extra.tsv` adds hand-written
cases in the same format (`gen/transforms`: keys the layout does not own, Control layers, an explicit nothing with
AltGr, a custom held modifier, dead keys with Backspace and chains, the transform window, backspace transforms, bidi
marks); `gen/normalized`: the default normalisation with transforms, and an `["other"]` layer that Control and Alt
never reach).

## Results

2026-11-28, Node 22 (`node:22-slim`): 8 layouts, 745 cases, 2235 lines PASS, 0 FAIL.

2026-11-29 (verification run, yakbd main ea2c83c): 13 layouts, the spec examples of `examples.txt` (with the 0.3
example) and the inputs of `sources.txt` (a CLDR keyboard, a `.klc`, a kbdgen bundle, a Keyman source): 5028 lines
PASS, 0 FAIL.

## A real Chromebook (not yet done)

1. Build: `yakbd compile -target chromeos -o out tools/chromeos-check/gen/transforms/layout.kbl.json` (and a real
   layout, such as `testdata/kbl-spec/examples/latin-altgr-deadkeys.kbl.json`).
2. On the Chromebook: `chrome://extensions`, Developer mode on, Load unpacked, the folder `out/<engineId>/`. Note
   any manifest warning.
3. Settings, Keyboard and inputs, Add input methods: the layout's name is listed; add it and select it (shelf input
   menu, Ctrl+Space). Note the names of the pages on the way.
4. In a text field (a Docs page and a plain `<textarea>`), type the cases of `OUTDIR/gen/<case>/cases.tsv` by hand:
   base, Shift, Caps Lock, AltGr (Right Alt), dead keys, the transforms (`^` then `e`), Shift+Backspace (bidi mark).
5. The unmeasured points of `targets/chromeos.md` §8: does Right Alt reach the input method with the `us` system
   layout (AltGr cases type, not shortcuts)? Do Control+C/V, Alt+Tab and Search shortcuts still work? Does the number
   pad type digits with Num Lock on? Click elsewhere while a dead key is pending: is the composition kept, committed
   or dropped? Leave the field idle for a minute, then type: does the first key still type (service-worker restart)?
6. Record the device, ChromeOS version, date and results here and in `targets/chromeos.md` §8.
