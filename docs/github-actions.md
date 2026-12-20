# Reusable build workflow

[`build-layouts.yml`](../.github/workflows/build-layouts.yml) is a reusable GitHub Actions workflow: it builds every
layout file for each build target the file adds (its `targets` members, [targets.md](targets.md#add-a-target-to-the-file)), in one job, with the released `yakbd`, uploads one artifact with the files and
their reports, and writes a table of the results. It is part of yakbd from 0.4.0 on.

## 1. Use it

Add a workflow to your repository, for example `.github/workflows/layouts.yml`:

```yaml
name: layouts
on:
  push:
  workflow_dispatch:
permissions:
  contents: read
jobs:
  layouts:
    uses: yakbd/yakbd-cli/.github/workflows/build-layouts.yml@v0.12.2
```

That builds every `.kbl.json` file of the repository for each build target it adds: a file with `"targets":
{"windows": {}, "macos": {}, "xkb": {}}` gets a Windows installer (`<name>-setup.exe`), a macOS `.zip` and a Linux
`.tar.gz` ([commands.md](commands.md#installer)). The run's page shows a table (layout, target, result,
warnings, losses), and the artifact `keyboard-layouts` holds the files.

The tag after `@` is a yakbd release (the [releases page](https://github.com/yakbd/yakbd-cli/releases/latest) names
the newest). The workflow builds with the yakbd of that same release, so a build at a tag stays the same until you
move to a newer tag. You may also give the tag's full commit SHA (`@<sha> # v0.12.2`): the workflow file at
that commit names the same release. (GitHub's policy that requires actions pinned to a commit lets reusable workflows
be called by tag; the actions this workflow uses are pinned by commit.)

## 2. Inputs

All are optional.

| input | default | meaning |
|---|---|---|
| `layouts` | `**/*.kbl.json` | the layout files: one path or glob per line, relative to the repository root (`**` matches any folders but does not enter those that start with `.`). A line that matches no file is an error. A path may hold spaces. Any layout format `yakbd` reads works (a `.klc` gets the folder `<name>.klc/`) |
| `targets` | empty | empty: each file is built for every build target it adds (`yakbd targets -layout FILE`). Else build targets separated by spaces, commas or new lines (`windows`, `macos`, `xkb`, `android`, `androidime`, `ios`, `chromeos`, `keyman`, `qmk`, `kanata`, `keyd`; [commands.md](commands.md#targets)): each file is built for those of them it adds, and a file that adds none of them is not built (a notice says so). An unknown name is an error before anything is built |
| `command` | `installer` | `installer`: one ready-to-install file per layout and target; `android`, `androidime`, `ios`, `qmk` and `kanata` have no installer and get their `compile` output. `compile`: the platform files of every target (Windows DLLs, a macOS bundle, XKB files, ...) |
| `accept` | empty | loss kinds to accept for this run on top of each file's `onLoss`, as `yakbd -accept` takes them (`windows.capsNotExpressible,general.*`). To accept a kind for a layout, put it in that file's `onLoss` |
| `strict-defaults` | `false` | `true`: every choice taken from a default rule is an error (`yakbd -strict-defaults`); `yakbd pin` writes those choices into the file |
| `version` | the release of the tag | the yakbd release to build with, such as `0.12.2`, or `latest` |
| `artifact-name` | `keyboard-layouts` | the name of the uploaded artifact |
| `retention-days` | `0` | days to keep the artifact; `0`: the repository's setting (90 days unless changed) |
| `runs-on` | `ubuntu-slim` | the runner: `ubuntu-slim` is GitHub's cheapest (one CPU; a job ends after 15 minutes); a large set of layouts can use `ubuntu-latest` or `ubuntu-24.04-arm` (any Linux x64 or arm64 runner) |

A layout that fails for one target does not stop the others: everything is built, the artifact holds what was
built, and the job fails at the end when any build failed. Each failure is shown on the run's page with the layout
file. The step log has yakbd's full report of every build.

Warnings never fail a build: they are counted in the summary's `warnings` column. For example, a Windows file
without `registration.langId` builds its installer with the warning `installer.supplies` (the installer uses the
user's keyboard language; [report-file.md](report-file.md) §8). Such a file fails with `command: compile`
(`windows.langIdMissing`, until the file has `targets.windows.registration.langId`) and with `strict-defaults: true`
(`windowsDefault.registration` becomes an error).

A file that adds no build target, or that yakbd cannot read, is run once without `-target`: it fails with its
report (`target.notAdded` names the member to add), in the table with the target `-`.

The `keyman` target builds its `.kmp` with Keyman's compiler `kmc` ([keyman.md](keyman.md)). When a file is built for
`keyman`, the workflow installs `kmc` 18.0.255 with npm first.

## 3. Outputs and the artifact

The artifact has one folder per layout file (its path without `.kbl.json`) and one folder per target in it, with the
report file of each build ([report-file.md](report-file.md)) beside the folder:

    layouts/fo/layout/windows/kblfo-setup.exe     # from layouts/fo/layout.kbl.json
    layouts/fo/layout/windows.report.json
    layouts/fo/layout/macos/Faroese.zip
    layouts/fo/layout/macos.report.json
    ...

A failed build has its report but no folder. The workflow's outputs:

| output | meaning |
|---|---|
| `artifact-name` | the artifact's name |
| `artifact-id` | the artifact's ID |
| `failed` | the number of builds that failed (`0` when the job passed) |

## 4. Settings and costs

- **Nothing to set up** in a public repository on GitHub.com: a workflow of a public repository may call this one,
  and its runner minutes are free. In a private repository, minutes count against your plan's included minutes.
  `ubuntu-slim` is the cheapest runner (a third of the price of `ubuntu-latest`), and GitHub bills each job by the
  started minute, which is why the workflow is one job and not one job per layout or target.
- If your organisation limits which actions and reusable workflows may run (Settings > Actions > General), allow
  `yakbd/yakbd-cli/.github/workflows/build-layouts.yml` (the pattern `yakbd/*` allows it) and the actions it uses, `actions/checkout` and
  `actions/upload-artifact` (both pinned by commit in the workflow; "Allow actions created by GitHub" covers them).
- The workflow asks for `contents: read` only. It downloads yakbd from this repository's release and checks it
  against the release's `SHA256SUMS` before running it.

The check `build-layouts-check.yml` of this repository calls the workflow as a caller would, with four layouts
that add `windows`, `macos` or `xkb`, and checks the artifact's tree. It runs only when started by hand. Tested on GitHub with
yakbd 0.3 on `ubuntu-slim`.
