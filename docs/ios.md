# iOS

## On-screen keyboard (target `ios`)

yakbd builds an iOS on-screen keyboard from one `.kbl.json` file: the sources of one keyboard extension for that
one layout, for a developer to add to their own iOS app. yakbd writes no app, no Xcode project and no bundle ids,
and signs nothing: the app, its ids and its signing are the developer's. What every choice means is the kbl
specification's `targets/ios.md`, in [`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (format 0.12). The layout goes into the extension as a touch runtime file (build output, internal to yakbd:
[`touch-runtime.md`](touch-runtime.md)). iOS has no third-party layouts for physical keyboards: this target
builds the touch layers only.

### Build

The layout file must add the target: `"targets": {"ios": {}}`, `{}` for its default rules ([targets.md](targets.md#add-a-target-to-the-file)). For a target the file does not add, the commands write nothing and fail with `target.notAdded`.

    yakbd compile -target ios layout.kbl.json                 # writes <slug>-ios/
    yakbd compile -target ios -o da-ios layout.kbl.json
    yakbd validate -target ios layout.kbl.json        # the build's report, nothing written
    yakbd pin -target ios layout.kbl.json pinned.kbl.json

The build needs no Mac. It compiles the layout into a *touch runtime file* (the keys, their positions, labels,
long-press and multi-tap choices, flicks, dead keys and literal transforms) and writes a folder:

- `Keyboard/`: everything that goes into the keyboard extension target:
  - `KeyboardViewController.swift` and `Engine/`: the YAKBD iOS keyboard, Swift with UIKit and Foundation only. Its
    sources are part of yakbd (`runtime/ios/` in this repository) and are copied as they are;
  - `layout.json`: the touch runtime file, a resource of the extension;
  - `Info.plist`: the extension's plist: the keyboard's name (`metadata.name`), its primary language,
    `RequestsOpenAccess` false (the keyboard never asks for full access) and the principal class
    `$(PRODUCT_MODULE_NAME).KeyboardViewController`. The bundle id and the version are the target's build settings
    (`PRODUCT_BUNDLE_IDENTIFIER`, `MARKETING_VERSION`, `CURRENT_PROJECT_VERSION`).
- `README.md`: how to add it to an app, for the folder at hand.

The report names the keyboard's version (`ios.runtime`). Everything the file does not state comes from a default
rule, each listed in the report as `iosDefault.<rule>`: the language (the language subtag of `metadata.id`), the
system row (layer switch, next keyboard, space, Return) of touch sets that ask for one, a next-keyboard key in sets
without one, the Return key's labels, the long-press popup's columns, and, for a file without touch layers, a touch
keyboard derived from its hardware layers (rule `touchFromHardware`). When the hardware layers give no letter or digit row, the derived keyboard has a Backspace row and
the system row. A file with neither touch nor hardware layers is `ios.noTouchLayout` (fatal). Put the real choices into `targets.ios`, or run
`pin` to write every decided value into the file. The keyboard's name is `metadata.name`, and `targets.ios` has no
app fields (the format has no `appName`, bundle ids or version: those are your app's).

### Add it to your app

On a Mac with Xcode 16 or later:

1. In your app's project: File, New, Target, Custom Keyboard Extension. Xcode makes a folder for the new target with
   its own `KeyboardViewController.swift` and `Info.plist`.
2. Delete those two files and copy the contents of the generated `Keyboard/` folder into the target's folder. The
   Swift files are compiled into the extension, and `Info.plist` takes the place of Xcode's. The file `layout.json`
   must be in its Copy Bundle Resources (the runtime loads it from the extension's bundle; Xcode 16's folders add it
   by themselves).
3. Build and run your app, then turn the keyboard on: Settings, General, Keyboard, Keyboards, Add New Keyboard, the
   keyboard's name. Switch to it with the globe key. iOS gives secure text fields and phone-number fields its own
   keyboard.

The extension's bundle id begins with your app's and a dot (Xcode refuses an embedded extension whose id does not,
also without signing). Without an Apple account the app runs in the simulator; with a free Apple ID on your own
devices for 7 days; with a paid Apple Developer Program membership also through TestFlight and the App Store,
signed by your own team.

### The keyboard's sources

`runtime/ios/` holds the Swift sources compile copies (`Engine/`, `Keyboard/`) and their tests. The `Engine/` folder is plain
Swift with Foundation only, so its tests run on Linux:

    docker run --rm -v "$PWD/runtime/ios":/src:ro -w /src swift:6.1-noble swift test --scratch-path /tmp/build

`KeyboardViewController` draws one button per placed key (its accessibility identifier the placement id), shows
long-press choices (`lp:<KeyId>`) inside the keyboard's own view, shows its next-keyboard key only when
`needsInputModeSwitchKey` is true, and types through the text document proxy. Text is compared as Unicode scalars,
never as Swift strings.

### What has been tested

- Locally on every change: the Go tests (the folder holds the embedded sources byte for byte, the plist never asks
  for full access and names no app) and the engine's Swift tests on Linux.
- The check `tools/ios-check` ([README](../tools/ios-check/README.md), "Target mode") builds a test-only host app
  around the folder this target writes, unsigned, installs it in a simulator, enables the keyboard and types with
  it by taps at its keys. It runs on GitHub's Mac runners by hand, once per release, not per change.

With the same Swift sources inside a generated app (iPhone 11 simulator, iOS 26.5, Xcode 26.6; 2026-11-29), taps,
long press, multi-tap, flicks and transforms typed their expected text. The host-app form of the check has not run
yet. Device installs, TestFlight and the App Store need an Apple account and have not been tested by the project.
Not tested: iPad, landscape, a device with a home button, Return in a single-line field. Details: kbl-spec
`targets/ios.md` §7.
