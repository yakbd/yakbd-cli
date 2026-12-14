# ChromeOS

yakbd builds a ChromeOS input method from a `.kbl.json` file: one Manifest V3 extension for that one layout, using
`chrome.input.ime`. The extension is a small fixed runtime (`background.js`, the same for every layout of a yakbd
version) and the layout as data (`layout.js`). What every choice means is the kbl specification's
`targets/chromeos.md` and `coverage/chromeos.md`, in [`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format
0.4). There is no import: a ChromeOS input method is a program, not layout data.

## Build

The layout file must add the target: `"targets": {"chromeos": {}}`, `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target chromeos -o out layout.kbl.json          # out/<engineId>/manifest.json, background.js, layout.js
    yakbd installer -target chromeos layout.kbl.json               # <engineId>.zip: the same files at the zip's root
    yakbd validate -target chromeos layout.kbl.json                # the build's report, nothing written
    yakbd pin -target chromeos layout.kbl.json pinned.kbl.json     # every decided value written into the file

Everything the file does not state comes from a default rule, listed in the report as `chromeosDefault.<rule>`: the
extension's name and description, its version (from `metadata.version`), the input method's id (`engineId`,
`yakbd-` and the slug of `metadata.id`; this is the input component's id, not Chrome's extension id), its language,
the system layout under it (`us`), and the DOM `code` of each position (the table
`targets/chromeos-default-code.tsv`, the identity on the W3C code names). Put the real choices into
`targets.chromeos`, or run `pin` and edit the file. `-strict-defaults` makes every default an error.

A file without hardware layers is `chromeos.noHardwareLayers` (error): a ChromeOS input method types a physical
keyboard. Accepted in the file's `onLoss`, the input method has no key handlers, so its system layout types every key.

## Install

1. Unpacked (any Chromebook): open `chrome://extensions`, turn on **Developer mode**, choose **Load unpacked** and
   pick the folder `out/<engineId>/`. ChromeOS developer mode is not needed.
2. Add the input method: ChromeOS **Settings**, Keyboard and inputs (Device, Keyboard and inputs, Input), **Add input
   methods**, pick the layout's name, then select it from the shelf's input menu or with Ctrl+Space.
3. Publishing: the zip of `installer` is what the Chrome Web Store takes, uploaded by the publisher's own developer
   account. Managed Chromebooks can force-install it by policy. yakbd signs and publishes nothing.

The names of the settings pages are not yet checked on a Chromebook.

## What it does, and its limits

- **Keys by position.** The runtime finds each key by the event's `code` and types what the layout says for the
  modifier state (Shift, Caps Lock, left and right Control and Alt, AltGr, up to four custom modifiers). It never
  reads the event's `key`, which comes from the system layout under the input method.
- **Shortcuts.** A press with Control or Alt that the layout gives no text goes to the system, so Control+C, Alt+Tab
  and the like work, with the letters of the system layout (`us` by default; `targets.chromeos.systemLayout`). On a
  layout whose letters sit elsewhere (AZERTY), shortcuts follow the US key caps: the build reports
  `chromeos.shortcutsFollowSystemLayout`.
- **Dead keys and transforms** run as composition: a pending dead key, and text a transform may still change, are
  shown underlined and committed once final. Transforms that cannot be expanded into literal rules (regular
  expressions with `*`, `+`, `.`, alternation, markers) and `reorders` are left out and reported.
- **Not built:** an own on-screen keyboard (touch layers), displays, markers, `capsLockOffBy: shift`.
- **Unmeasured on a Chromebook:** whether Right Alt reaches the input method with the `us` system layout, which
  system shortcuts are taken before the input method, Num Lock on the number pad (read from `key`), what happens to
  an uncommitted composition on a click. `tools/chromeos-check/README.md` lists the steps for that check.

## The check

`tools/chromeos-check/run.sh OUTDIR` builds the test layouts with yakbd and drives each extension through a fake of
`chrome.input.ime` in a Node container: key events in, committed text and composition recorded, one line per case in
`OUTDIR/summary.txt`. It checks the runtime against the specification, not ChromeOS.
