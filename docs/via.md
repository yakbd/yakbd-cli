# VIA and Vial saved layouts

`yakbd convert` writes the keymap of a programmable keyboard as a saved layout of the VIA application
(`.layout.json`) or of the Vial application (`.vil`). Both are the `qmk` target's build (kbl-spec `targets/qmk.md`,
[qmk.md](qmk.md)) placed in the board's switch matrix. The user loads the file in VIA or Vial. yakbd writes the file
only. VIA and Vial files are not read.

    yakbd convert layout.kbl.json board.layout.json   # VIA
    yakbd convert layout.kbl.json board.vil           # Vial
    yakbd convert -to via layout.kbl.json out.json    # by format name: via, vial

## 1. What the file needs

| member | VIA | Vial | without it |
|---|---|---|---|
| `targets.via` (VIA), `targets.vial` (Vial): the output added | yes | yes | `target.notAdded` (fatal); nothing is written |
| `targets.qmk.keyboard`, `layout`, `keys` | yes | yes | `qmk.boardMissing` (fatal) |
| `targets.qmk.keys[].matrix` on every key | yes | yes | `qmk.matrixMissing` (fatal) |
| `targets.via` (`vendorId`, `productId`) | yes | no | `qmk.viaIdMissing` (fatal) |
| `targets.qmk.matrix` | rule `matrix` | rule `matrix` | one more than the largest row and column of `keys[].matrix` |
| `targets.qmk.layerCount` | rule `layerCount` | rule `layerCount` | 4 |
| `targets.via.name` | rule `viaName` | — | `metadata.name`, cut to 250 characters |
| `targets.vial.uid` | — | rule `vialUid` | `0` |
| `targets.vial.layoutOptions` | — | rule `vialLayoutOptions` | `0` |

[qmk.md](qmk.md) says how yakbd fills `keyboard`, `layout`, `keys` (with their matrix places) and the USB ids of
`targets.via` from the board's `info.json`. `targets.via.onLoss` and `targets.vial.onLoss` apply to their own output. A key whose matrix place lies outside a pinned `targets.qmk.matrix` is `qmk.matrixMissing` too.
More built layers than `layerCount` is `qmk.tooManyLayers` (error). Accepted, the layers past `layerCount` are left
out and the keys that turn them on hold `KC_NO`. Every other kind and rule is the `qmk` target's and is reported the
same way ([report-file.md](report-file.md)).

## 2. What the file holds

Keycodes are written in the spelling VIA and Vial use: each name the position table holds in QMK's short or long
spelling becomes its `via` spelling, inside wrappers too (`KC_SCRL` → `KC_SLCK`, `LSFT(KC_INT1)` → `LSFT(KC_RO)`).
Other names are written as they stand. For each pinned `keys[].keycode` with such a name, `convert` reports the
warning `via.keycodeUnchecked`, which names them ([report-file.md](report-file.md)). Matrix places no key uses hold
`KC_NO`.

**VIA `.layout.json`**: `name`, `vendorProductId` (vendor id × 65536 + product id, a JSON number) and `layers`, one
array per built layer of rows × cols keycodes, row by row. No `macros` member.

**Vial `.vil`**: `version` 1, `uid` (a JSON number of up to 20 digits, written as its digits), `layout` (per layer,
per row, per column), `encoder_layout` (one empty array per layer), `layout_options`, empty `tap_dance`, `combo`,
`key_override` and `alt_repeat_key`, an empty `settings` object, `vial_protocol` 6 and `via_protocol` 9. No `macro`
member.

## 3. What loading the file does

From the applications' loaders (VIA's source; Vial's own loader run on a simulated board):

- VIA loads the file only on the board with its `vendorProductId`, and only when each layer has the board's number
  of matrix places. A file with fewer layers than the board changes the board's first layers; VIA fails on a file
  with more layers than the board.
- VIA does not take a file whose `vendorProductId` is 0 (vendor and product id `0x0000`).
- Vial asks before it loads a file whose `uid` is not the board's. It changes the layers and places the board has
  and skips the rest. It sends `layout_options` to the board when it differs. The empty lists and `settings` leave the
  board's tap dances, combos, key overrides, alternate repeat keys and settings as they are. With no `macro` member,
  the board's macros stay too.
- Both load a keycode name they do not know as `KC_NO`, without a message. Every `via` spelling of the position
  table, `KC_NO`, `KC_TRNS`, `MO(n)` and the nested wrappers `LCTL`, `LSFT`, `LALT`, `LGUI`, `RCTL`, `RSFT`, `RALT`,
  `RGUI` are names both know; QMK's newer names `KC_SCRL`, `KC_NUM` and `KC_LNG1` are not names Vial knows.

## 4. How it was checked

No physical board was used: the files are checked by firmware build and host tests only. For the boards `dz60`
(`LAYOUT_60_ansi`) and `crkbd/rev1` (`LAYOUT_split_3x6_3`) in QMK 0.34.8, the written `.layout.json` and `.vil`
were converted to a `keymap.json` by QMK's `qmk via2json`, and the firmware's host tests sent the same HID reports for
every layer and key as the `keymap.json` that `compile -target qmk` writes for the same file. The written `.vil`
files, and one holding every `via` spelling of the table bare and in nested wrappers, were loaded by Vial's loader
with no name read as `KC_NO`.
