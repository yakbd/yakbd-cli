# Building your layouts on GitHub Actions

If your layouts live in a GitHub repository, the reusable workflow
[`build-layouts.yml`](../.github/workflows/build-layouts.yml) of this repository builds them on every push: every
layout file for every target you name, in one job, with the released `yakbd`. It uploads one artifact with the
files and a report of each build, and writes a table of the results on the run's page. It is part of yakbd from
0.4.0 on.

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
    uses: yakbd/yakbd-cli/.github/workflows/build-layouts.yml@v0.7.0
    with:
      targets: windows macos xkb
```

That builds every `.kbl.json` file of the repository into a Windows installer (`<name>-setup.exe`), a macOS `.zip`
and a Linux `.tar.gz` ([commands.md](commands.md#installer)). The run's page shows a table (layout, target, result,
warnings, losses), and the artifact `keyboard-layouts` holds the files.

The tag after `@` is a yakbd release (the [releases page](https://github.com/yakbd/yakbd-cli/releases/latest) names
the newest). The workflow builds with the yakbd of that same release, so a build at a tag stays the same until you
move to a newer tag. You may also give the tag's full commit SHA (`@<sha> # v0.7.0`): the workflow file at
that commit names the same release. (GitHub's policy that requires actions pinned to a commit lets reusable workflows
be called by tag; the actions this workflow uses are pinned by commit.)

## 2. Inputs

All are optional.

| input | default | meaning |
|---|---|---|
| `layouts` | `**/*.kbl.json` | the layout files: one path or glob per line, relative to the repository root (`**` matches any folders but does not enter those that start with `.`). A line that matches no file is an error. A path may hold spaces. Any layout format `yakbd` reads works (a `.klc` gets the folder `<name>.klc/`) |
| `targets` | `windows macos xkb` | the targets, separated by spaces, commas or new lines: `windows`, `macos`, `xkb`, `chromeos`, `keyman`, `android`, `androidime`, `ios` ([commands.md](commands.md#targets)). An unknown name is an error before anything is built |
| `command` | `installer` | `installer`: one ready-to-install file per layout and target; `android`, `androidime` and `ios` have no installer and get their `compile` folder. `compile`: the platform files of every target (Windows DLLs, a macOS bundle, XKB files, ...) |
| `accept` | empty | loss kinds to accept for this run, as `yakbd -accept` takes them (`windows.capsNotExpressible,general.*`); without it only what each file's `onLoss` accepts |
| `strict-defaults` | `false` | `true`: every choice taken from a default rule is an error (`yakbd -strict-defaults`), for layouts that should have every choice written out (`yakbd pin`) |
| `version` | the release of the tag | the yakbd release to build with, such as `0.7.0`, or `latest` |
| `artifact-name` | `keyboard-layouts` | the name of the uploaded artifact |
| `retention-days` | `0` | days to keep the artifact; `0`: the repository's setting (90 days unless changed) |
| `runs-on` | `ubuntu-slim` | the runner: `ubuntu-slim` is GitHub's cheapest (one CPU; a job ends after 15 minutes); a large set of layouts can use `ubuntu-latest` or `ubuntu-24.04-arm` (any Linux x64 or arm64 runner) |

A layout that fails for one target does not stop the others: everything is built, the artifact holds what was
built, and the job fails at the end when any build failed. Each failure is shown on the run's page with the layout
file; the step log has yakbd's full report of every build.

Warnings never fail a build: they are counted in the summary's `warnings` column. For example, a Windows file
without `registration.langId` builds its installer with the warning `installer.supplies` (the installer uses the
user's keyboard language; [report-file.md](report-file.md) §8). Such a file fails with `command: compile`
(`windows.langIdMissing`) and with `strict-defaults: true` (`windowsDefault.registration` becomes an error).

The `keyman` target builds its `.kmp` with Keyman's compiler `kmc` ([keyman.md](keyman.md)): when `keyman` is one of the
targets, the workflow installs `kmc` 18.0.255 with npm first.

## 3. Outputs and the artifact

The artifact has one folder per layout file (its path without `.kbl.json`) and one folder per target in it, with the
report file of each build ([report-file.md](report-file.md)) beside the folder:

    layouts/fo/layout/windows/kblfo-setup.exe     # from layouts/fo/layout.kbl.json
    layouts/fo/layout/windows.report.json
    layouts/fo/layout/macos/Faroese.zip
    layouts/fo/layout/macos.report.json
    ...

A failed build has its report but no folder. The workflow's outputs, for later jobs of your workflow:

| output | meaning |
|---|---|
| `artifact-name` | the artifact's name, for `actions/download-artifact` |
| `artifact-id` | the artifact's ID |
| `failed` | the number of builds that failed (`0` when the job passed) |

## 4. Example: attach the files to a release

Your own workflow decides what happens with the files. This one builds on every push and, for a tag `v*`, also
creates a release of your repository with the installers:

```yaml
name: layouts
on:
  push:
  workflow_dispatch:
permissions:
  contents: read
jobs:
  layouts:
    uses: yakbd/yakbd-cli/.github/workflows/build-layouts.yml@v0.7.0
    with:
      targets: windows macos xkb chromeos

  release:
    if: startsWith(github.ref, 'refs/tags/v')
    needs: layouts
    runs-on: ubuntu-slim
    permissions:
      contents: write # create the release
    steps:
      - uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2
        with:
          name: ${{ needs.layouts.outputs.artifact-name }}
          path: out
      - name: release
        env:
          GH_TOKEN: ${{ github.token }}
          TAG: ${{ github.ref_name }}
        run: |
          shopt -s globstar nullglob
          gh release create "$TAG" --repo "$GITHUB_REPOSITORY" --title "$TAG" --generate-notes \
            out/**/*-setup.exe out/**/*.zip out/**/*.tar.gz
```

The release job runs only when every build passed (`needs`). Files of two layouts with the same name would collide in
a release: give each layout its own name (`targets.windows.dllName`, `metadata.name`).

## 5. Settings and costs

- **Nothing to set up** in a public repository on GitHub.com: a workflow of a public repository may call this one,
  and its runner minutes are free. In a private repository, minutes count against your plan's included minutes;
  `ubuntu-slim` is the cheapest runner (a third of the price of `ubuntu-latest`), and GitHub bills each job by the
  started minute, which is why the workflow is one job and not one job per layout or target.
- If your organisation limits which actions and reusable workflows may run (Settings > Actions > General), allow
  `yakbd/yakbd-cli/.github/workflows/build-layouts.yml` (the pattern `yakbd/*` allows it) and the actions it uses, `actions/checkout` and
  `actions/upload-artifact` (both pinned by commit in the workflow; "Allow actions created by GitHub" covers them).
- The workflow asks for `contents: read` only. It downloads yakbd from this repository's release and checks it
  against the release's `SHA256SUMS` before running it.

The check `build-layouts-check.yml` of this repository calls the workflow as a caller would, with three layouts
and four targets, and checks the artifact's tree; it runs only when started by hand. Tested on GitHub with
yakbd 0.3 on `ubuntu-slim`.
