# yakbd

**A keyboard layout's core is defined once. Each platform the file adds is a translation of it with its own
settings: it loses what the platform cannot express and reports each loss.** `yakbd` is the command-line tool of
[YAKBD](https://yakbd.github.io/): it converts layouts to and from the open [`.kbl.json`](https://yakbd.github.io/spec/)
format (0.13), checks them, and builds layouts that install like any other.

| platform | state |
|---|---|
| Windows (`.klc`, layout DLLs, one installer for x64, x86 and ARM64) | available |
| macOS (`.keylayout` bundle) | available |
| Linux (XKB, Wayland and X11) | available |
| ChromeOS (input-method extension) | available |
| Android (physical-keyboard `.kcm` layout and on-screen keyboard, as sources for your own app) | available |
| iOS (keyboard extension sources to add to your own app) | available |
| Keyman (`.kmp` package, `.kmn` and touch layouts) | available |
| QMK (`keymap.json` of a programmable keyboard, read and written; VIA `.layout.json` and Vial `.vil` written; typing through the host layout) | available |
| Kanata (`.kbd` configuration, typing through the host layout) | available |
| keyd (`.conf` configuration with its compose lines and `install.sh`; `.conf` files and keyd's layout snippets read) | available |
| `.dof` and akl.gg layout files (read and written) | available |

## Get it

- Windows: [`yakbd-cli-setup.exe`](https://github.com/yakbd/yakbd-cli/releases/latest/download/yakbd-cli-setup.exe)
- Linux: [`yakbd-linux-amd64.tar.gz`](https://github.com/yakbd/yakbd-cli/releases/latest/download/yakbd-linux-amd64.tar.gz),
  [`yakbd-linux-arm64.tar.gz`](https://github.com/yakbd/yakbd-cli/releases/latest/download/yakbd-linux-arm64.tar.gz)
- macOS: [`yakbd-macos.tar.gz`](https://github.com/yakbd/yakbd-cli/releases/latest/download/yakbd-macos.tar.gz)
- With Go: `go install github.com/yakbd/yakbd-cli/cmd/yakbd@latest`

```
yakbd convert my-layout.klc my-layout.kbl.json   # into the open format, with a report of every change
yakbd installer my-layout.kbl.json               # a Windows installer; -target names the others (macos, xkb, ...)
```

## Documentation

- [Install](https://yakbd.github.io/guide/) and [quick start](https://yakbd.github.io/guide/quick-start)
- [Moving from MSKLC](https://yakbd.github.io/guide/migrating-from-msklc), [recovering a layout](https://yakbd.github.io/guide/recover-a-layout)
- [Windows](https://yakbd.github.io/guide/windows), [macOS](https://yakbd.github.io/guide/macos), [Linux](https://yakbd.github.io/guide/linux),
  [ChromeOS](https://yakbd.github.io/guide/chromeos), [Android](https://yakbd.github.io/guide/android), [iOS](https://yakbd.github.io/guide/ios), [Keyman](https://yakbd.github.io/guide/keyman),
  [QMK](https://yakbd.github.io/guide/qmk), [VIA and Vial](https://yakbd.github.io/guide/via), [Kanata](https://yakbd.github.io/guide/kanata), [keyd](https://yakbd.github.io/guide/keyd) and [.dof and akl.gg](https://yakbd.github.io/cli/dof-akl)
- [Command reference](https://yakbd.github.io/cli/)
- [Reusable build workflow](https://yakbd.github.io/cli/github-actions)
- [What's new](https://yakbd.github.io/releases)

For contributors: [`ARCHITECTURE.md`](ARCHITECTURE.md) and [`AGENTS.md`](AGENTS.md).

## Contributing and licence

Bug reports and pull requests are welcome: see [contributing](https://yakbd.github.io/contributing).
MIT-0 ([`LICENSE`](LICENSE)); third-party material keeps its own licence ([`NOTICE`](NOTICE)).
Releases are not code-signed: check a download with its checksum and attestation ([why and how](https://yakbd.github.io/guide/code-signing-policy)).
