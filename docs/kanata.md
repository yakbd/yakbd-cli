# Kanata

yakbd writes a Kanata configuration file (`.kbd`) from a `.kbl.json` file. Kanata runs on the computer, reads the
keys of the keyboard and sends other keys in their place. It sends keys, not characters: each character of the layout
is sent as the key press, with its modifiers, that types it under the keyboard layout selected on the computer (the
**host layout**, `hostLayout`, as for [QMK](qmk.md)). What every choice means is the kbl specification's
`targets/kanata.md` and `coverage/kanata.md`, in [`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.13).
There is no import.

## Build

The layout file must add the target: `"targets": {"kanata": {}}`, `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target kanata layout.kbl.json             # <slug of metadata.id>.kbd
    yakbd compile -target kanata -host us.klc -o mine.kbd layout.kbl.json
    yakbd validate -target kanata layout.kbl.json            # the build's report, nothing written
    yakbd pin -target kanata -host us.klc layout.kbl.json    # hostLayout and targets.kanata written into the file
    yakbd convert layout.kbl.json mine.kbd                   # the same file

`-host FILE` fills `hostLayout` from the host's layout file for that run (`.klc`, `.dll`, `.keylayout`, an
XKB symbols file, or a `.kbl.json`). `pin` writes it into the file. How the table is read: [qmk.md](qmk.md).

The file:

    ;; <metadata.name>, for the host layout <hostLayout.name>
    (defsrc <the key names of the keys the file remaps>)
    (deflayer base <one action per key>)
    (deflayer layer1 <...>)

- `defsrc` holds every position a hardware layer binds and every layer key, in the order of the position table
  (`targets/kanata-default-keyname.tsv`), then the others in code-point order. Keys outside it are left to the host.
- A key's name is `targets.kanata.keys.<p>.name`, else the table's (rule `keyName`, `kanataDefault.keyName`). A
  remapped position without a name is `kanata.keyNameMissing`; two positions with one name `kanata.keyNameDuplicate`.
- **Base layer.** A key of a built layer is `(layer-while-held layer<n>)`; else the host press of the character the
  key types, as a chord: `C-` Control, `A-` Alt or `RA-` AltGr, `S-` Shift, `M-` GUI, then the host key's name
  (`RA-e`, `S-1`, `RA-S-q`); else the key itself.
- **Modifiers.** Without `targets.kanata.layers` the modifier keys are not in `defsrc` (unless a hardware layer binds
  them): Shift and AltGr reach the host, which types what its layout gives for them (rule `layers`; every state no
  built layer types is reported as `kanata.stateFromHost`).
- **Built layers.** `targets.kanata.layers` (`{ "modifiers": [...], "keys": [...] }`): layer *n* types the bindings of
  that state while one of its keys is held. Its own keys are `_`, a state the file does not type is `XX`, and keys the
  file never binds are `_`.

What Kanata cannot send is left out as for QMK, with the `kanata.*` kinds: dead keys, bindings of no or several
characters, characters the host table lacks, every character without a host table. Accepted, such a binding is `XX`
in the base layer and `_` in a built layer. No `defcfg` is written. Installing Kanata and its permissions are not part
of the file.

`pin -target kanata` writes the key name of every position of `defsrc` and `layers` (`[]` for rule `layers`).

## Checked

A written file of a test layout (US characters on a German host, Shift and AltGr layers built) runs in Kanata 1.12.0's
simulator: each key press sends the host press of its character, and the layer keys send nothing. Not measured with Kanata
on a real host.
