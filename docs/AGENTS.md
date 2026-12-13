# docs: agent rules

What the tool does. Most files here are pages of https://yakbd.github.io/, fetched by
`yakbd/yakbd.github.io` at the commit pinned in its `sources.json`; a change shows on the site only after that re-pin.

| file | site page | kind |
|---|---|---|
| `commands.md` | `/cli/` | every command and its main flags, and the JSON of `targets -json` (later versions only add members); update with any command or flag change |
| `targets.md` | `/cli/targets` | `-target` and the target interface |
| `report-file.md` | `/cli/report-file` | the JSON report that `-report` writes: its members, locations and stability rules; later versions only add members |
| `updates.md` | `/guide/updates` | update checks and the editor's download of an update: what is asked and sent, when, how to turn them off; the JSON Schema of `release.json` (its `json` block is read by `go test ./tools/release`) |
| `installer.md`, `installer-cli.md` | `/cli/installer`, `/cli/installer-cli` | Windows installers; `installer-cli.md` tables drive `installer/cmdline` tests |
| `cldr.md`, `dll-import.md`, `release.md`, `kbdgen.md`, `dof-akl.md` | `/cli/cldr`, `/cli/dll-import`, `/cli/release`, `/cli/kbdgen`, `/cli/dof-akl` | reference |
| `github-actions.md` | `/cli/github-actions` | "Reusable build workflow": the inputs, outputs and artifact of `build-layouts.yml` |
| `migrating-from-msklc.md`, `recover-a-layout.md`, `windows-security-prompts.md`, `code-signing-policy.md` | `/guide/...` (same name) | guides |
| `macos.md`, `linux.md`, `android.md`, `ios.md`, `chromeos.md`, `keyman.md`, `qmk.md`, `kanata.md` | `/guide/<name>` | platform guides |
| `via.md` | `/guide/via` (to be added in the site repo) | VIA and Vial saved layouts written by `convert` |
| `arm64x.md`, `fuzzing.md`, `touch-runtime.md` | none (GitHub only) | developer notes; `touch-runtime.md` is the internal contract between `target/touchrt` and `runtime/` |

    go test ./tools/release ./installer/...   # link rule (no tag links) and the installer-cli.md tables

- Keep normal relative links between these files: the site's fetch script rewrites them to site pages, or to GitHub
  at the pinned commit for files it does not fetch.
- A new page for people: add the file here, then ask for it in the site repo (`sources.json` entry, nav). Each topic
  has one home: link to the site page instead of repeating it in `README.md` or another file.
- Where a document and the spec repo disagree, the spec wins (root `AGENTS.md`, "Which text wins").
