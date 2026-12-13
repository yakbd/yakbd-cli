# Programmable keyboards (QMK)

yakbd writes the keymap of a programmable keyboard that runs QMK firmware from a `.kbl.json` file: QMK's
`keymap.json` for one board, and reads a `keymap.json` back. The keyboard sends keys, not characters: each character
of the layout is sent as the key press that types it on the computer the keyboard is plugged into, under the
keyboard layout selected there (the **host layout**). The output types the file's layout only while the host has that
layout selected. What every choice means is the kbl specification's `targets/qmk.md` and `coverage/qmk.md`, in
[`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.12). yakbd writes data files; building and flashing
the firmware are done with QMK's own tools.

## What the file holds

- `targets.qmk`: the board (`keyboard`, the QMK keyboard name; `layout`, its layout macro `LAYOUT_<name>`; `keys`, the
  keys of that macro in its order, each with the position of the file it is, its `matrix` place and an optional
  pinned `keycode`), the layers built above the base layer (`layers`), and `onLoss`.
- `hostLayout`: the host table, per character the host key and modifiers that type it (`"€": {"position":
  "KeyE", "modifiers": ["altR"]}`), and the host layout's `name`.

Both are filled from files you name, and `pin` writes them into the `.kbl.json` file:

    yakbd pin -target qmk -board keyboards/dz60/keyboard.json -board-layout LAYOUT_60_ansi -keyboard dz60 \
        -host us.klc layout.kbl.json                 # targets.qmk and hostLayout written into the file

| flag | fills |
|---|---|
| `-board FILE` | `targets.qmk.layout`, `keys` (with their `matrix` places), and the USB ids of `targets.via` when the file adds `via`, from the board's QMK `info.json` or `keyboard.json`; or `targets.qmk` (and `hostLayout`, without `-host`) from another `.kbl.json` |
| `-board-layout NAME` | the layout macro of the board to take (default: for a `keymap.json` input its `layout`, else `targets.qmk.layout`, else the board's only layout) |
| `-keyboard NAME` | `targets.qmk.keyboard`, the QMK keyboard name (its folder under `keyboards/`); `info.json` does not hold it |
| `-host FILE` | `hostLayout` from the host's layout file: `.klc`, `.dll`, `.keylayout`, an XKB symbols file (its default section), or a `.kbl.json` (its `hostLayout`, else its layers) |

The flags work with `compile`, `validate` and `pin` (`-target qmk`) and with `convert`; what the file has is replaced
for that run. A `convert` whose input is not a `keymap.json` and whose output is not `qmk`, `via`, `vial` or
`kanata` does not use them and reports `cli.fillUnused` (warning).
The positions of the board's keys come from rule `positions` (`targets/qmk.md` §3: rows by their `y`,
matched from the bottom row up to six fixed rows of a 60 % board, keys in a row by `x`); the report lists them as
`qmkDefault.positions`. The rule knows nothing of split, ortholinear, ISO or 40 % boards: edit `keys[].position` in the
file for those. A position the board gives that the file does not define is added to `positions` (without a scan
code), each reported as `board.positionAdded` (info; kbl D332).

The host table takes, per character, the press with the fewest modifiers: the states none, Shift, AltGr, Shift+AltGr,
Alt, Shift+Alt, then the Control states, in that order, and within a state the keys in the order of the position
table. Dead keys, strings and Caps Lock states are not read; GUI is never part of a press read from a file. A
character the host types only with a dead key or several presses has no entry.

## Build

The layout file must add the target: `"targets": {"qmk": {}}`, `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target qmk layout.kbl.json            # keymap.json
    yakbd compile -target qmk -o mine.keymap.json layout.kbl.json
    yakbd validate -target qmk layout.kbl.json           # the build's report, nothing written
    yakbd convert layout.kbl.json mine.keymap.json       # the same file; the format from the name (keymap.json, *.keymap.json, or -to qmk)

The `keymap.json` holds `keyboard`, `keymap` (rule `keymap`: `yakbd`), `layout` and `layers`, one array per layer with
one keycode per board key:

- **Base layer.** A pinned `keys[].keycode`; else `MO(n)` for a key of layer *n*; else the host press of the character
  the key types (`KC_E`, `LSFT(KC_1)`, `RALT(KC_E)`, `RSFT(RALT(KC_E))`; with AltGr every modifier is right-hand); else
  the key's own keycode from the position table (rule `keycode`: Escape, Enter, the arrows and the modifiers stay those
  keys; `KC_NO` for a key without a position or without a row).
- **Modifiers.** Without `targets.qmk.layers`, Shift, AltGr and the other modifier keys are the host's own keys (rule
  `layers`): Shift on the board is Shift on the host, which types what the host layout gives for it. Every modifier
  state of the file that no built layer types is reported as `qmk.stateFromHost` (a warning).
- **Built layers.** `targets.qmk.layers` is a list of `{ "modifiers": [...], "keys": [...] }`: layer *n* types the
  bindings of that modifier state while one of its keys is held (`MO(n)`). Its keys are `KC_TRNS` in it; a state the
  file does not type is `KC_NO`; keys the file never binds fall through (`KC_TRNS`). A layer key sends nothing to the
  host itself.

What a keyboard cannot send is left out and reported: a dead key (`qmk.deadKeyNotCompiled`), a binding of no
character, several characters, code units or a marker (`qmk.outputNotOneCharacter`), a character the host table has
no press for (`qmk.characterNotTypable`), every character when the file has no host table (`qmk.hostLayoutMissing`),
a bound position that no board key has (`qmk.positionWithoutBoardKey`). An explicit nothing (`{"output": ""}`) is
`KC_NO`. Transforms, displays, touch layers and tests are not part of a keymap. The errors among these name the
member to set and the `onLoss` entry that accepts them; accepted, the binding holds `KC_NO` in the base layer and
`KC_TRNS` in a built layer. A file without `keyboard`, `layout` or `keys` is `qmk.boardMissing` (fatal).

`pin -target qmk` writes every value a rule decided: `keymap`, the keycodes of rule `keycode`, `layers` (`[]` for rule
`layers`), `layerCount`, `matrix`, `via.name` and `vial`. A pinned file builds the same keymap and reports no
`qmkDefault.*`.

## Import

    yakbd convert -board layout.kbl.json keymap.json out.kbl.json       # the board and host table of a .kbl.json
    yakbd convert -board info.json -keyboard dz60 -host us.klc keymap.json out.kbl.json

The import reads layer 0 into one hardware layer for the empty modifier state. Each board key whose keycode is a host
press of the host table gets that character (the first in code-point order when several share the press); its own
keycode, `KC_NO` and `KC_TRNS` give no binding; any other keycode gives none and is reported as `qmk.keycodeNotImported`
(layer keys, mod-taps, macros, keycodes of other features). Layers 1 and up are left out (`qmk.layerNotImported`).
The new file has `metadata.name` from the keymap's `keyboard` and `keymap`, the board's positions without scan codes,
`targets.qmk` and the host table. A file that is not a `keymap.json`, or whose layers do not have one keycode per board
key, is `qmk.malformed`; without the board's keys the import is `qmk.boardMissing`. With an `info.json` board and no
`-board-layout`, the import takes the board's layout named by the keymap's own `layout` (reported as `cli.boardLayout`,
info); a board with only one layout is taken when it lists the keymap's layout under another name.

## Checked

Checked by firmware build and host tests only; no physical board was used. Written `keymap.json` files compile with
`qmk compile` (QMK 0.34.8) for `dz60` (`LAYOUT_60_ansi`) and `crkbd/rev1` (`LAYOUT_split_3x6_3`), and QMK's host test
framework shows every host press of a test layout (US characters typed on a German host, with Shift and AltGr layers
built, nested wrappers such as `RSFT(RALT(KC_Q))` included) sent with the host modifiers and the key's HID usage.
Unmeasured: whether each host types the same with a right-hand Shift, Control or GUI as with the left one.
