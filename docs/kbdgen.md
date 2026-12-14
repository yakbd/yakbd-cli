# kbdgen bundles

[kbdgen](https://github.com/divvun/kbdgen) (Divvun) builds keyboards from a **bundle**: a folder `<name>.kbdgen`
with `project.yaml`, `targets/<target>.yaml`, one `layouts/<tag>.yaml` per layout and `resources/`. yakbd reads and
writes bundles with `convert`. What each member becomes, and what is lost, is the spec's
[coverage/kbdgen.md](https://github.com/yakbd/kbl-spec/blob/main/coverage/kbdgen.md) (format 0.12, kbdgen
3.0.0-beta.5 at commit `7a93e95`). The loss kinds are `kbdgen.*` (SPEC §17.3).

## 1. Commands

    yakbd convert sme.kbdgen out                 # several layouts: out/<tag>.kbl.json, one report each
    yakbd convert fao.kbdgen fo.kbl.json         # one layout: the output file
    yakbd convert -report reports sme.kbdgen out # and reports/<tag>.report.json
    yakbd convert -layout se-NO sme.kbdgen se-NO.kbl.json   # one layout, one report
    yakbd convert se-NO.kbl.json se-NO.kbdgen    # a new bundle holding this one layout
    yakbd validate one-layout.kbdgen             # a bundle with one layout reads like a file

An import adds `targets.kbdgen` and no other output ([targets.md](targets.md#add-a-target-to-the-file)). To write
another format or build for a target, add its member to the `.kbl.json` file and convert or build that file.

- A bundle is named by the suffix `.kbdgen`, or by `-from kbdgen` / `-to kbdgen` for a folder named otherwise.
- **One layout per file.** A `.kbl.json` describes one layout. A bundle of one layout converts like a file: the output
  is the file named. An output without a suffix needs `-to`. Without `-layout`, a bundle of several layouts gives a folder with
  `<tag>.kbl.json` per layout, and `-report` names a
  folder of `<tag>.report.json`. Each report has `input.layout` (docs/report-file.md §2).
- Data of the bundle that has a home is copied into every layout's file; data without one (signing and store data,
  app versions and iOS app ids, kbdgen's installer data, `dependencies`, `resources/`; kbl-spec D278) is reported in **every** layout's report as
  `kbdgen.bundleDataDropped`, naming the file and member, never the value.
- Export writes a new bundle holding exactly the one layout, with `project.yaml`, `targets/android.yaml`
  (from `targets.kbdgen.android.packageId`, version `1.0.0`, build `1`) and `macos.yaml` (from
  `targets.kbdgen.macos`: `packageId`, `bundleName`, `version`), each when the file has its field; no `ios.yaml` (`targets.ios` holds no app data), and an
  empty `resources/` and `targets/` (kbdgen refuses a bundle without them; a layout with touch sets also gets an `en` display name, its name, which kbdgen's Android build requires). An existing output folder is refused: adding the layout
  to another bundle is the author's step. Values kbdgen requires and the file does not give are written as `''`,
  version `1.0.0` and build `1`.
- `validate` reads a bundle with one layout directly. With several, convert first. An import adds no build target:
  `compile` and `pin` need the `.kbl.json` file with the target added. Positions get their scan codes from SPEC
  Appendix A (kbdgen names keys by ISO position only), so an import with `"windows": {}` added builds for Windows.

## 2. YAML

kbdgen has no schema. Bundles are YAML read by serde_yaml. yakbd has its own reader and writer (`format/kbdgen`,
standard library only) for the subset the bundles use: block mappings and sequences, flow sequences of scalars,
plain (also continued on deeper indented lines), single- and double-quoted scalars on one line, literal (`|`) and
folded (`>`, `>-`) block scalars with chomping and indentation indicators, comments, a leading `---`. A mapping
entry or sequence item that holds anything else (anchors and aliases, tags, flow mappings, a mapping on one line or
in a sequence item, quoted scalars or flow sequences over several lines) is left out with the lines indented under
it, as a warning `kbdgen.entrySkipped` with its file and line. The rest is read and the layout is written. Refused, as
`kbdgen.malformed`: several documents, tab indentation, an indentation that fits no node, duplicate keys (serde_yaml
0.9 refuses them too; two of the 78 GiellaLT bundles have them). Every
scalar is read as text. The writer quotes every scalar, so that no text is read back as a number or a boolean, and
writes layers as literal blocks.

Report locations: `file` is the bundle file (`layouts/se.yaml`, `project.yaml`), `line` its line, `path` a YAML
path without a leading `/` (`iOS/iPad-9in/layers/shift`), because a `/` path means a place in `.kbl.json` terms
(docs/report-file.md §3).

## 3. Choices the importer makes

Those of coverage/kbdgen.md, and:
- Hardware: one layer set, from `windows`, else `macOS`, else `chromeOS`. The others are compared key by key
  (`kbdgen.hardwareSectionsDiffer` with the differences in `detail`). A layer's texts are bound in kbdgen's flat ISO
  order (the line breaks do not matter, as in kbdgen), and `\u{0}` is no binding. macOS's `space` gives the binding of
  `Space` whichever section gives the layers (only macOS has that key).
- Touch: `iOS` sets when the layout has them, else `android`. Key ids are made from the text (`a`, `u00e1`), special
  keys by role and width (`shift-shift`, `backspace-w1.25`, `gap-w0.25`). A special key that switches to a layer its
  set does not have keeps its function without the switch (shift, caps), or is left out
  (`kbdgen.specialKeyDropped`).
- Left out and reported as `kbdgen.layoutDataDropped`: `decimal`, the sections' `config`, members kbdgen does not
  read (`iGvp-12in`), `longpress` texts no touch key types, `keyNames` of a layout without touch sets, empty layers.
- `metadata.description` is the project's description in the layout's language (else `en`); the project's name and
  the other languages are `general.metadataDropped`.

## 4. Export notes

- Hardware layers are written to all three sections. A layer a section has no name for (`alt+caps` in `chromeOS`)
  and positions outside the ISO order are `kbdgen.layerNotExpressible`. In the `windows` section, outputs beyond the
  BMP or longer than four UTF-16 units (kbdgen's `.klc` writer stops on them) are left out, reported the same way.
- Touch sets go to `iOS` (`primary`, `iPad-9in`, `iPad-12in`) and `android` (`primary`, `tablet-600`). Widths of
  special keys are kept on iOS only. An android-only layout imports again from the iOS blocks, so its tablet set's
  `minDeviceWidth` 95 comes back as 100.
- A dead key without entries is written in the sections' `deadKeys` lists only. A dead key whose spacing text
  another dead key has is `kbdgen.deadKeyNotExpressible` (kbdgen names dead keys by their text).

## 5. Tests and the kbdgen check

- `go test ./format/kbdgen ./convert/kbdgenkbl`: the YAML reader and writer, and twelve GiellaLT bundles
  (`testdata/third_party/giellalt-keyboards`, MIT, pinned in its README). Every layout imports without errors,
  writes as `.kbl.json` that reads back, exports and imports again to the same `.kbl.json`, and reports the loss
  kinds of `testdata/kbdgen/<repository>/<tag>.txt` (`-update` rewrites them). Every spec example exports to a
  bundle that imports again. With `YAKBD_KBDGEN_CORPUS=<folder of keyboard-* checkouts>` the same for every bundle
  (2026-11-28: all 78 GiellaLT repositories, 99 layouts, all equal after the round trip; 2 refused for duplicate keys).
- `FuzzRead` (docs/fuzzing.md).
- `tools/kbdgen-check/run.sh <yakbd> <kbdgen> <out> [<giellakbd-android checkout>]`: unmodified kbdgen, built from
  the pinned commit, runs its `windows`, `macos generate` and `android generate` steps on each exported layout and
  on the original bundle cut down to that layout. A case passes when the export's step succeeds, or the original's
  fails too. The spec examples' exports go through `windows` (and `android generate`). One line per case in
  `summary.txt`. Workflow `.github/workflows/kbdgen-check.yml` (manual, Linux): builds kbdgen (cached), runs the
  check, and with the input `android` also builds the APK of one export with kbdgen's `android build`.
- Not checkable at the pinned commit: kbdgen's `svg` step writes no files (a stub), so there are no SVG previews to
  compare; its `chromeos` step fails on the GiellaLT bundles themselves; `macos generate` needs `resources/macos`
  (the check copies the original's `resources/` into the export). Its `.klc` writer has `todo!()` for chained dead keys
  (a transform tree deeper than one level): such an example passes when kbdgen read the bundle and stopped there.
