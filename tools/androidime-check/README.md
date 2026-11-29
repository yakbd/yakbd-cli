# androidime check

Checks the on-screen keyboard that `yakbd compile -target androidime` writes, the way a developer uses it: each
layout's keyboard folder is built into a TEST-ONLY host app (`tools/android-host`: an otherwise empty app whose
manifest is generated from the folder's `service.xml`, whose sources are the folder's `src/main/`). The host app
lives here, never in compile's output.

## Build half (local, no emulator)

`build.sh OUTDIR` (gradle 8.11, JDK 17, `ANDROID_HOME` with platform and build-tools 35; `YAKBD` may name a yakbd
binary, else it is built with Go) writes into OUTDIR, for each `layouts/*.kbl.json` and each `layouts/*.from`
input (a kbdgen bundle, a Keyman package source converted first):

- `<layout>/`: the keyboard folder, `compile -target androidime -package org.yakbd.check.<layout>.ime`;
- `<layout>.apk`: the host app around it, applicationId `org.yakbd.check.<layout>` (so all install side by side),
  checked to declare the service `org.yakbd.check.<layout>.ime.YakbdIme`;
- `app.apk`: the text field of `tools/android-check/app`, for read-back; `packages.txt`, `build.txt`.

It also runs the keyboard engine's JVM tests (`runtime/android/test`, JUnit 4) on a keyboard folder compiled with
`-package org.yakbd.runtime`, the package the tests are written in. What this half measures: the folder compiles
as a developer would add it (Kotlin sources, resource, asset, pasted manifest entry) with the Android Gradle
plugin, the package rewrite is complete, and the engine passes its tests. It does not show a keyboard.

## Emulator half (GitHub, manual)

`.github/workflows/androidime-check.yml` (`workflow_dispatch` only, inputs `cases` and `apis`, default API 35 and
36; run once per release): the build half, then per API level an emulator and `run.sh OUTDIR APKDIR`, which runs
every case of `cases/*.case` (`key=value` lines) and writes one line per case to `summary.txt`; it exits 1 when any case failed, so the job fails. The input method of
host `<p>` is `<p>/.ime.YakbdIme`: Android names an input method by the short component name
(`ime list -s`), and `ime enable`/`ime set` accept only that form.

| kind | what it checks |
|---|---|
| `installed` | the host apps install side by side and each carries an input method |
| `selected` | `ime enable` / `ime set` select the keyboard headless and it shows its keys |
| `subtype` | the input method's one subtype has the layout's language |
| `tap` | `input tap` at the centres of the rectangles the keyboard reports (its debug report, `log.tag.YakbdKeys`) types the expected text in the check app's text field. A tap token is a placement id (tap), `N*id` (N quick taps in one shell call: multi-tap), `~id` (held 1 s: long press), `~id=N` (held, then moved to popup cell N), `id>DIR` (a flick of 0.8 key heights, DIR n, e, s or w). |
| `hw` | a uinput keyboard with this keyboard active types the layout's physical-key map |

These are touch events at key positions and real key codes, never characters: the bar of the verification. The
driver never stops at a failed case and keeps logcat, screenshots and `dumpsys input_method` per case.

Cases 01 to 08 passed on API 35 and 36 when the keyboard code was a prebuilt APK in a separate runtime (the later
cases were added after that run);
since the code moved into yakbd-cli and compile writes sources, the emulator half has not run yet.
