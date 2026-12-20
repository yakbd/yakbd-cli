# `.dof` and akl.gg layout files

`yakbd convert` reads and writes two layout formats of the alternative-keyboard-layout community:

- **`.dof`**: the JSON layout file of [libdof](https://github.com/O-X-E-Y/libdof) (format name `dof`, suffix `.dof`):
  characters per position in layers `main`, `shift` and others, a board (`ansi`, `iso`, `ortho`, `colstag` or one
  given row by row), a fingering, magic and repeat keys.
- **akl.gg layout `.jsonc`**: the layout file that akl.gg downloads and imports (format name `akl`, suffix
  `.jsonc`): the base layer in `layout.fingers` and `layout.thumbs`, a `fingermap`, a `board` and magic rules.

Both are files only: yakbd never reads from or writes to akl.gg, akldb.org or any other address. What each member
becomes, and what is lost, is the spec's [coverage/dof.md](https://github.com/yakbd/kbl-spec/blob/main/coverage/dof.md)
and [coverage/akl.md](https://github.com/yakbd/kbl-spec/blob/main/coverage/akl.md) (format 0.13). Which position each
cell is, and the rules a writer uses where the file is silent, are
[targets/dof.md](https://github.com/yakbd/kbl-spec/blob/main/targets/dof.md) and
[targets/akl.md](https://github.com/yakbd/kbl-spec/blob/main/targets/akl.md). The loss kinds are `dof.*` and `akl.*`,
the default rules `dofDefault.*` and `aklDefault.*` (SPEC §17.3).

## 1. Commands

    yakbd convert canary.dof canary.kbl.json       # import: always writes the file, losses in the report
    yakbd convert night.jsonc night.kbl.json       # akl.gg layout file
    yakbd convert -from akl night.txt night.kbl.json   # a file without the suffix
    yakbd convert canary.kbl.json canary.dof       # export
    yakbd convert canary.kbl.json canary.jsonc     # export as an akl.gg layout file

An export writes a format only when the file adds its output: `"targets": {"dof": {}}` for `.dof`, `"akl": {}` for
an akl.gg file. An import adds only the member of the format it reads (`dof` or `akl`). For the other format, add its
member to the `.kbl.json` file first. An import writes a `.kbl.json` file of format 0.13 whenever the input holds a layout. Only input that is not a `.dof`
or layout `.jsonc` at all is refused (`dof.malformed`, `akl.malformed`). Every member the format of the
`.kbl.json` file has no place for (combos, other akl.gg layers, unknown tokens and members) is a warning in the report.

## 2. What the import writes

- **Positions.** Each cell becomes a position by the board's table: `ansi`, `iso`, or the `ortho` table for every
  other board (`targets/dof.md` §2; akl.gg: `targets/akl.md` §2). Positions get the scan code of SPEC Appendix A
  where they have one, and `finger` from a fingering given cell by cell (`.dof`) or from `fingermap` (akl.gg).
- **Thumb keys and cells outside the tables** become positions of this format: `ThumbLeft1` … `ThumbLeft3`,
  `ThumbRight1` … `ThumbRight3` (the `ortho` thumb row, akl.gg's `layout.thumbs`), `DofR<row>C<column>` and
  `Akl<Row><column>` (with their pin in `targets.dof.keys` or `targets.akl.keys`). These positions have no scan code.
- **A thumb that types a space** is the position `Space` instead (scan code 39): the first such thumb, left thumbs
  before right ones, with its pin in `targets.dof.keys.Space` or `targets.akl.keys.Space` so the export writes it back
  to the same cell (reported as `dofDefault.cells` or `aklDefault.cells`). It types space on Windows, macOS and Linux
  with no lines of its own. A second space thumb keeps its thumb id.
- **Layers.** `main` is the layer `[]` and `shift` the layer `["shift"]`. Without a `shift` layer (and in every akl.gg
  file), the import writes the implied one: upper case letters and the US shifted characters. A `.dof` layer reached by
  `@name` keys becomes a layer with a custom held modifier `name` operated by those positions (`["altR"]` when the key
  is on `AltRight`).
- **Magic and repeat keys** (`.dof`) become markers and the first group of `transforms.simple`. akl.gg magic rules
  become plain transforms of one group.
- **Board data** is kept in `targets.dof` (`board` or `boardKeys`, `anchor`, `fingering` by name, `languages`) and
  `targets.akl.board`, so the export writes it back.

## 3. Building an imported layout for Windows, macOS and Linux

An imported file builds like any `.kbl.json` file. These refusals come up for imported layouts. Lines in the file lift
each of them.

| refusal | when | in the file |
|---|---|---|
| `windows.langIdMissing` | a Windows DLL build (`compile`) of any file without a LANGID | `targets.windows.registration.langId`, for example `"0409"`; an installer build (`yakbd installer`) needs none |
| `windows.scanCodeMissing`, `macos.keyCodeMissing`, `xkb.keyNameMissing` | a bound position without a key on that platform: the thumb positions, `DofR…`, `Akl…` | a key for the position (below), or `onLoss` with the kind at `accept` (the position is left out) |
| `windows.modifierUnmapped`, `macos.modifierUnmapped`, `xkb.modifierUnmapped` | a `.dof` layer reached by a layer key other than `AltRight` | `onLoss` with the kind at `accept` (the layer is left out) |

Giving another thumb position a key of each platform, here the Enter key (a space thumb needs nothing: it is
`Space`, section 2):

```json
"positions": { "ThumbRight1": { "scanCode": "1C" } },
"targets": {
  "macos": { "keys": { "ThumbRight1": { "keyCode": 36 } } },
  "xkb": { "keys": { "ThumbRight1": { "keyName": "RTRN" } } }
}
```

Leaving out the positions and layers the three platforms have no key or modifier for:

```json
"onLoss": { "kinds": {
  "windows.scanCodeMissing": "accept", "macos.keyCodeMissing": "accept", "xkb.keyNameMissing": "accept",
  "windows.modifierUnmapped": "accept", "macos.modifierUnmapped": "accept", "xkb.modifierUnmapped": "accept"
} }
```

The magic and repeat transforms are not compiled by these builds (`windows.transformNotCompiled`,
`macos.transformNotCompiled`, `xkb.transformNotCompiled`, warnings): the magic key types nothing there.

Measured on 2026-12-13 with seven `.dof` files and five akl.gg layout files: three-row `ansi` layouts and akl.gg files
with empty thumbs build for macOS and XKB once the file adds the target, and for Windows with a LANGID as well. Files with thumb keys or layer
keys build once the lines above are in the file. A space thumb needs no lines, since it imports as `Space`.

## 4. What the export writes

- **`.dof`**: `name`, `authors`, `description`, `year` and `link` (`targets.dof.year`, `link`), the board and anchor of
  `targets.dof` (default `ansi`, rule `board`), a grid per layer (`main`, `shift`, and each layer reached by a held
  custom modifier or `altR`, alone or with shift), the fingering (by name from `targets.dof.fingering`, else cell by
  cell when any position has `finger` or the board has no named fingering; a cell with no table position and no
  `finger` takes `LI` in the left half of its row, `RI` in the right half), and `magic` from the magic group. A
  position outside the grid (with the anchor `[1, 1]` of `ansi` and `iso`, the number row) is
  `dof.positionNotExpressible`: `targets.dof.anchor` `[0, 0]` or `targets.dof.keys` places it. On a board of the ortho table, `Space` without a
  pin goes to the first free thumb cell (`ThumbLeft1` first), which the import reads back as `Space`.
- **akl.gg `.jsonc`**: the base layer only (other layers, and a `shift` layer that differs from the implied one, are
  `akl.layerDropped`), one character per key (`space` for a space, `skip` for anything else), the number row when a
  position has a cell there, `fingermap` from `finger` (rule `finger` where missing: a cell with no table position takes `LI` in the left
  half of its row, `RI` in the right half), `board` from
  `targets.akl.board` (rule `board`), and every literal transform as a magic rule. `Space` without a pin goes to the first free
  `leftThumb` cell, which the import reads back as `Space`. A character typed by two
  positions is written once (`akl.duplicateOutput`).
- Metadata the file has no member for is `general.metadataDropped` (accepted). It always lists `metadata.id`, which
  neither format has.
- Every cell, finger and board taken from a rule is a `dofDefault.*` or `aklDefault.*` entry of the report (accepted
  by default; `"dofDefault.*": "error"` in `onLoss` makes the file state them).
