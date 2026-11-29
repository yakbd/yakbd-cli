# iOS

## On-screen keyboard (target `ios`)

yakbd builds an iOS on-screen keyboard from one `.kbl.json` file: an Xcode project for one app that carries one
keyboard extension for that one layout, with the app's own name and bundle ids, so keyboards for several layouts
install side by side. What every choice means is the kbl specification's `targets/ios.md` and
`targets/touch-runtime.md`, in [`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec) (branch `spec-0.3` while
format 0.3 is a draft). iOS has no third-party layouts for physical keyboards: this target builds the touch layers
only.

### Build

    yakbd compile -target ios -runtime <runtime folder> layout.kbl.json                 # writes <slug>-ios/
    yakbd compile -target ios -runtime <runtime folder> -team ABCDE12345 -o da-ios layout.kbl.json
    yakbd validate -target ios layout.kbl.json        # the build's report, nothing written
    yakbd pin -target ios layout.kbl.json pinned.kbl.json

The build needs no Mac. It compiles the layout into a *touch runtime file* (the keys, their positions, labels,
long-press and multi-tap choices, flicks, dead keys and literal transforms) and writes a folder with

- the YAKBD iOS runtime's Swift sources, copied from the runtime source folder named with `-runtime` (its `App/`,
  `Keyboard/` and `Engine/` folders, `LICENSE`, `NOTICE` and its manifest `yakbd-runtime.json`);
- the touch runtime file at the place the runtime's manifest names (`Keyboard/layout.json`), a resource of the
  keyboard extension;
- `Plists/App-Info.plist` and `Plists/Keyboard-Info.plist`: the app's and the keyboard's display name, version,
  the keyboard's primary language, and `RequestsOpenAccess` false (the keyboard never asks for full access);
- `Yakbd.xcodeproj` with the targets `YakbdApp` (the app) and `YakbdKeyboard` (the extension, embedded in the
  app) and the shared scheme `YakbdApp`; the bundle ids are in its build settings, and with `-team` your Apple
  team id is too;
- `README.txt`: these steps for the folder at hand.

yakbd itself contains no runtime; the builder names it. A runtime declares the touch runtime file versions it
reads, and yakbd refuses one that does not read the version it writes. The report names the runtime's version
(`ios.runtime`). The names inside the project are fixed; only the Info.plists and the bundle ids carry the
layout's names, so every generated project builds the same way.

Everything the file does not state comes from a default rule, each listed in the report as `iosDefault.<rule>`:
the app name (`metadata.name`), the bundle id `org.yakbd.keyboard.<slug of metadata.id>`, the extension's bundle id
(the app's with `.extension`), the language (the language subtag of `metadata.id`), the version (from
`metadata.version`), the system row (layer switch, next keyboard, space, Return) of touch sets that ask for one, a
next-keyboard key in sets without one, the Return key's labels, the long-press popup's columns, and, for a file
without touch layers, a touch keyboard derived from its hardware layers (rule `touchFromHardware`). Put the real
choices into `targets.ios`, or run `pin` to write every decided value into the file. An extension bundle id that
does not begin with the app's bundle id and a dot is an error (`ios.extensionBundleIdNotPrefixed`).

### Bundle ids belong to an Apple team

The default `org.yakbd.keyboard.` ids are for your own builds and tests. An organisation that publishes keyboards
sets its own reverse-DNS `targets.ios.bundleId` (and `extensionBundleId` if it wants another one); the Apple team
that signs the app registers those ids. yakbd registers nothing and signs nothing.

### On a Mac

You need a Mac with Xcode. The project is in the format of Xcode 16 and later (object version 77); builds have been
measured with Xcode 26.6 only.

- **Without an Apple account**: open `Yakbd.xcodeproj`, choose the scheme `YakbdApp` and an iPhone simulator, and
  run. Or from Terminal, unsigned:

      xcodebuild build -project Yakbd.xcodeproj -scheme YakbdApp -destination 'generic/platform=iOS Simulator' CODE_SIGNING_ALLOWED=NO

  then `xcrun simctl install booted <the built YakbdApp.app>`.
- **With a free Apple ID** (added in Xcode, Settings, Accounts): choose your personal team for both targets
  (Signing & Capabilities) or build with `-team <your team id>`, connect your iPhone or iPad and run. The app runs
  on your own devices for 7 days, after which you build and install it again.
- **With a paid Apple Developer Program membership** (your own or your organisation's): installs that do not
  expire, TestFlight and the App Store, each under your own team and your own bundle ids.

Then turn the keyboard on: Settings, General, Keyboard, Keyboards, Add New Keyboard, your keyboard's name; switch
to it with the globe key. iOS gives secure text fields and phone-number fields its own keyboard.

### What has been tested

The check `tools/ios-check` ([README](../tools/ios-check/README.md), "Target mode") builds the projects this target
writes, unsigned, on GitHub's Mac runners, installs them in a simulator, enables the keyboard and types with it by
taps at its keys. Device installs, TestFlight and the App Store need an Apple account and have not been tested by
the project.

With the YAKBD runtime (iPhone 11 simulator, iOS 26.5, Xcode 26.6; 2026-11-29) taps, long press, multi-tap, flicks
and transforms type their expected text, with two known issues of the runtime prototype: a transform whose match
ends inside a character of the field (a base and a combining mark) deletes the whole character, and a flick
released outside the key types nothing (a sideways drag past the key's side; shorter flicks type). Not tested: iPad,
landscape, a device with a home button, Return in a single-line field. Details: kbl-spec `targets/ios.md` §7.
