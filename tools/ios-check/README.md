# iOS keyboard check

Proves, on GitHub's Mac runners and without an Apple account, that an iOS app with one custom keyboard extension
builds unsigned, installs in the simulator, can be enabled without the Settings app, and types the expected text
when a UI test taps its keys. The workflow `.github/workflows/ios-check.yml` (manual only) runs `run.sh` in three
jobs: `macos-15` with Xcode 16.4, `macos-15` with the newest Xcode 26, and `macos-26` with its newest Xcode. Each
job tests every iOS simulator runtime its Xcode can use and writes one `summary.txt`; a last job joins them into
the artifact `summary` (`summary.txt`, each line with the job's name after the status).

Everything here is our own code and text. The keyboard and its layout file are a small format of this check, not
the touch runtime file of the yakbd iOS target.

## What run.sh does

1. Lists the installed Xcodes and the iOS runtimes (`INFO` lines), picks the Xcode (`IOS_CHECK_XCODE`: a version,
   a version prefix such as `26`, or `latest`) through `DEVELOPER_DIR`, and keeps the runtimes that are available
   and not newer than that Xcode's simulator SDK (`IOS_CHECK_RUNTIMES` narrows them).
2. Copies this folder and one case (`cases/<case>/layout.json`, `expect.tsv`) into a build folder and generates the
   Xcode project with XcodeGen (`project.yml`; the generated `project.pbxproj` is kept as `<case>-project.pbxproj`).
3. `xcodebuild build-for-testing` for the simulator, unsigned: `CODE_SIGNING_ALLOWED=NO`, or with
   `IOS_CHECK_SIGNING=adhoc` the ad-hoc identity `-`. Checks that the app holds `PlugIns/YakCheckKeyboard.appex`
   with the keyboard extension point.
4. Per runtime: a fresh iPhone simulator (`simctl create`), boot, `simctl install`, then
   - the hosted unit test `YakCheckUnitTests` (the weaker level, below);
   - enabling the keyboard: `simctl spawn <udid> defaults write -g AppleKeyboards -array "en_US@sw=QWERTY;hw=Automatic"
     org.yakbd.check.keyboard` and `defaults write -g AppleKeyboardsExpanded -bool true`, a reboot, and the value
     read back (`enable-default`);
   - the UI test `YakCheckUITests`: launches the app, taps its text field, taps the system next-keyboard key until
     the check keyboard's first key appears (`reach`), then types every case by tapping keys, which XCUITest sends as
     touch events at the keys' places, and reads the field back (`ui:<case>`).
   The simulator is deleted afterwards. Before the first boot the Simulator preference `ConnectHardwareKeyboard` is
   set to false, and the UI test is one method with one app launch, both because the simulator can otherwise
   connect the Mac's keyboard and hide software keyboards.

## summary.txt

One line per check: `PASS|FAIL|INFO <case>/<check> [: detail]`, with `<case>/iOS-<version>/<check>` for the checks
per runtime. A typing failure gives what came out and what was expected as code points. Times: `build`, `unit-run`,
`ui-run` and `time` (everything for one runtime). Next to it in the artifact: the build and test logs, the
`.xcresult` bundles (screenshots of the keyboard when reached and on each failure), a filtered simulator log per
runtime, the runtime list and the generated project.

## The two levels

- **`ui:<case>` is the bar**: iOS runs the extension as the system keyboard of another app's text field, enabled
  through the system's own keyboard list; the test only taps the screen and reads the field.
- **`unit-weaker:<case>` is weaker**: the extension's sources are compiled into a unit-test bundle hosted in the app,
  its controller gets a fake `UITextDocumentProxy` (a subclass overrides `textDocumentProxy`), and the test sends
  the buttons' actions directly. It proves the key logic and the layout file, not that iOS loads, enables or shows
  the extension. Report it as such, never as the bar.

## Cases

`cases/<case>/layout.json`: rows of keys (`id`, `label`, `output`, `special` = `backspace`, `space` or `globe`,
`longPress` choices) and `deadKeys` (dead key text → next text → composed text). Each key's `id` is its
accessibility identifier; long-press choices are `lp-<key id>-<n>`, n from 1. A dead key types its own character at
once; the next key replaces it through the text document proxy (`documentContextBeforeInput`, `deleteBackward`,
`insertText`) when a composition exists, and a space leaves it. The globe key shows only when
`needsInputModeSwitchKey` is true.

`cases/<case>/expect.tsv`: `name<TAB>steps<TAB>expected`. A step is a key id (tap) or `long:<key id>=<choice id>`
(hold one second, then tap the choice). In the expected text `\s` is a space, `\\` a backslash and `\u{HEX}` any
code point; lines starting with `#` are comments. The first step of the first case must be a key of the check
keyboard: the UI test waits for it to know the keyboard is up. Give a case an output the system keyboard cannot
type at that place (here `k-Q` types `æ`), so typing with the wrong keyboard cannot pass.

## What waits for an Apple account

Nothing in this check needs one. The account (the builder's own) is needed for: installing on a device (a free
Apple ID allows 7-day installs on up to 3 devices; a paid membership for longer), TestFlight, the App Store and
distribution signing. None of that is tested here; a device install is the next level above this check.

## Runs

2026-11-28, unsigned (`CODE_SIGNING_ALLOWED=NO`), case `check` (8 typing cases), every check PASS unless noted:

| run | commit | job | Xcode | iOS runtimes |
|---|---|---|---|---|
| 46132884885 | a743d7a | `macos-15` (15.8.2) | 16.4 (SDK 18.5) | 18.5 |
| 46132884885 | a743d7a | `macos-26` (26.7.2) | 26.6 (SDK 26.5) | 26.2, 26.4.1, 26.5 |
| 46132884885 | a743d7a | `macos-15` | 26.3 (SDK 26.2) | 18.5, 18.6; then the first boot of a fresh 26.0.1 simulator hung until the job's 90-minute limit (no result) |
| 46150978533 | 33c6d94 | `macos-15` | 26.3 | 26.0.1, 26.1, 26.2 (runtimes `26.0.1 26.1 26.2`) |
| 46150978533 | 33c6d94 | `macos-26` | 26.6 | 26.2 |

What the runs showed:
- The app with its embedded keyboard extension builds for the simulator without signing (the linker's ad-hoc
  signature is all it has), installs with `simctl install`, and `pluginkit` lists the extension.
- Writing `AppleKeyboards` and `AppleKeyboardsExpanded` after the install and rebooting enables it on every runtime
  tested (18.5 to 26.5); one or two taps on the system next-keyboard key reach it. The hardware-keyboard problem did
  not appear (preference `ConnectHardwareKeyboard` false, one test method per boot).
- Typing by taps at the keys' places works on every runtime: a remapped letter, a long-press choice, a dead key
  composed by the extension through `documentContextBeforeInput` / `deleteBackward` / `insertText`, dead key with
  space and with a key that has no composition, backspace, and a mixed sequence; the field reads back exactly.
- Times: build 22 to 44 s once per job; per runtime 5.5 to 11 minutes (simulator create and boots, unit test 33 to
  112 s, UI test 115 to 208 s). A job over all runtimes of `macos-15` with Xcode 26 takes about 50 minutes.
- Since the hung boot, boots have a 10-minute limit and test runs a 20-minute limit (`FAIL ... boot` instead of a
  hung job).

Run 46150978533 ran branch commit fb3d31e, which became 33c6d94 unchanged.

Pins for later checks: `macos-26` with Xcode 26.6 and iOS 26.5 (the newest pair), and `macos-15` with Xcode 16.4
and iOS 18.5 (the oldest iOS the runners have; an 8-minute job). Pass `runtimes` to test one runtime per job.

Project files: XcodeGen 2.48.0 (Homebrew, in the job) wrote the project; the generated `project.pbxproj` is in each
artifact (`objectVersion` 77; 4 native targets, 3 target dependencies with container proxies, one copy-files
phase that embeds the `.appex` in `PlugIns`, sources and resources phases, 10 build configurations, a shared
scheme). For the yakbd iOS target a `.pbxproj` and `.xcscheme` writer in Go, modelled on that output, keeps
builders free of extra tools; it has not been tried yet, and XcodeGen is the fallback.

## Target mode

`run-target.sh OUTDIR` checks what `yakbd compile -target ios` writes (docs/ios.md): the sources of one keyboard
extension, no app. It needs a yakbd binary (`YAKBD`); the keyboard's Swift sources are inside yakbd
(`runtime/ios/`). The workflow `.github/workflows/ios-target-check.yml` (manual only, one `macos-26` job) runs it.
It is not run per change: the project runs it once at a release.

Per case of `target-cases/<case>/` (`layout.kbl.json`, `expect.tsv`):
1. `compile`: yakbd writes the keyboard folder (report and `Keyboard/Info.plist` kept in the artifact).
2. A TEST-ONLY host app is generated around it with XcodeGen (`target/project.yml`, its `project.pbxproj` kept): this
   check's app (`App/`, its text field) embeds a keyboard extension target whose folder is compile's `Keyboard/`
   as it is, the way the output's README tells a developer to add it (its `Info.plist` as the target's plist,
   bundle id `org.yakbd.check.keyboard`, version from the build settings); the UI test (`UITests/`); and a
   unit-test bundle hosted in the app that compiles the same `Keyboard/` sources with the runtime's hosted test
   (`hosted/`), `Shared/CheckCases.swift`, `layout.json` and `expect.tsv`. The host app is never part of
   compile's output.
3. `build`: `xcodebuild build-for-testing`, unsigned as in `run.sh`; `embedded`: the app holds
   `PlugIns/YakCheckKeyboard.appex` with the keyboard extension point (name, language and principal class from the
   built plist); `resource`: `layout.json` is in the extension; `no-full-access`: `RequestsOpenAccess` is false.

Then per iOS runtime one simulator; per case one after another: the app installed, `unit-weaker:<name>` (the
hosted test, the weaker level), the keyboard enabled alone (`AppleKeyboards`: the system's US keyboard and this
one), a reboot, the UI test (`reach`, an INFO line `next-keyboard-key` saying whether the keyboard showed its own
next-keyboard key, and `ui:<name>`).

What is measured: that compile's folder, added to an app as its README says, builds into an extension Xcode
accepts, installs, is enabled, and types the expected text when the UI test taps at its keys (the bar), plus the
hosted level. Not measured: the steps a developer takes in Xcode's own Custom Keyboard Extension template (the
check builds the same target shape with XcodeGen).

In `expect.tsv` a step is a placement id of the touch runtime file (the runtime's accessibility identifiers;
`targets/touch-runtime.md` §3.1), a long press is `long:<placement id>=lp:<KeyId>` (the runtime's popup choices are
`lp:<KeyId>`), `multi:<placement id>=<n>` is n quick taps (XCUITest's multi-tap) and `flick:<placement id>=<direction>`
a drag of 0.8 key heights from the key's centre (`n`, `e`, `s`, `w` and the diagonals). A case folder holds
`layout.kbl.json`, or a file `source` naming an input of another format in this repository (a kbdgen bundle),
compiled as it is. A pending dead key shows nothing in the field. The first step of the first line must be a key
that shows the yakbd keyboard is up. `IOS_CHECK_ONLY` keeps only the named lines; `IOS_CHECK_CASES` the named case
folders.

The host-app form above has not run yet. The runs below measured the earlier form, in which yakbd wrote a whole
app (its own Xcode project) around the same keyboard sources.

Runs of the earlier form (2026-11-28, `macos-26`, Xcode 26.6, iOS 26.5 on an iPhone 11 simulator, unsigned):
- 46178236316 (commit 4b85c8b, a stub keyboard): the generated projects built in 16 to 25 s, embedded the
  extension, installed, were listed by `pluginkit`, enabled by the default and reached with one tap on the system
  next-keyboard key; taps typed the expected text. The keyboard's own next-keyboard key was not shown
  (`needsInputModeSwitchKey` false on this device). An extension bundle id without the app's id as prefix: Xcode
  refuses the build in its `ValidateEmbeddedBinary` step ("Embedded binary's bundle identifier is not prefixed
  with the parent app's bundle identifier"), also without signing.

Runs with the YAKBD iOS runtime (simulator runs 46208839569 and 46210388827 of the runtime's repository,
2026-11-29, yakbd main ea2c83c and 00b8234, the same runner, Xcode and device): cases da-touch 11/11 (with Shift
tapped twice for Caps Lock), derived-qwerty 4/4 (rule `touchFromHardware`), kbdgen-fao 6/6 (a bundle compiled as it
is), gestures 10/10 (long press, multi-tap, flicks in four directions) after the second run, transforms 3/4; the
hosted unit tests (the weaker level) 35/35. The second run dispatched only `gestures`, after the flick drag was
shortened from 0.8 to 0.6 key heights (the check drags 0.8 again: that is the case the
runtime has to type; not rerun since). Known issues of the iOS runtime prototype found there:
- a transform whose `from` ends inside a character of the field (`e`, U+0301, then `s`, with a rule from U+0301
  `s` to `ś`) deletes the whole character on the real text document proxy: `ś` typed, `eś` expected (line
  `inside-character` of `transforms`; the hosted test with its fake proxy passes);
- a flick released outside the key's button types nothing: sideways drags of 0.8 key heights on the iPhone 11 (keys
  taller than wide) typed nothing, 0.6 typed the flick; up and down at 0.8 typed.

Both were fixed in the keyboard sources that are now `runtime/ios/`: run 46212941836 (2026-11-29, yakbd 28162c9,
same runner, Xcode and device) typed gestures 10/10 (sideways flicks at 0.8 key heights) and transforms 4/4
(`inside-character`: `eś`), hosted level 14/14.

Not run yet: a device with a home button (`needsInputModeSwitchKey` true), iPad, landscape, Xcode 16.4 with iOS 18.5
and the YAKBD runtime, Return in a single-line field.
