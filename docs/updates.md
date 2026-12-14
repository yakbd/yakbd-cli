# Update checks

yakbd, the editor and the YAKBD setup wizard can tell you that a newer release exists. When you ask for it, the
editor downloads the new version into your Downloads folder and offers to install it ([below](#downloading-an-update)).
Nothing is ever downloaded or installed without that click. yakbd and the setup wizard only show where to get it.
This page says what is asked, when, what is sent, and how to turn it off. Layout installers made with
`yakbd installer` never check anything and never use the network.

## What is asked

Every release of yakbd and of the editor has a small file `release.json` among its files. A check fetches the
newest one with one HTTPS `GET`:

| product | address |
|---|---|
| yakbd | `https://github.com/yakbd/yakbd-cli/releases/latest/download/release.json` |
| editor | `https://github.com/yakbd/yakbd-gui/releases/latest/download/release.json` |

`releases/latest` is the newest published release. Drafts, pre-releases and rehearsals are never it. The file names
the version, and the check compares it with the version you run (semantic versions, the numbers compared as integers,
so 0.10.0 is above 0.9.0). A `release.json` with a pre-release version, another product or another `format` is not
used.

What the request sends: the address above, the header `User-Agent: yakbd/<the running yakbd's version>` and
`Accept: application/json`, and `Accept-Encoding: gzip` (added by Go). No cookies (GitHub sets some on the redirect; yakbd keeps none), no identifier, nothing
about the machine, the layouts or the user. GitHub sees the IP address of the request, as with any download from
the release page. The answer is not stored except for the time of the check and the version found (below). A
download that you ask for ([below](#downloading-an-update)) sends one more `GET`, for the release's file, with the
same `User-Agent` and nothing else of yours; its redirects are the same as above.

The release page shown is built by yakbd from the repository above and the version found,
`https://github.com/yakbd/<repo>/releases/tag/v<version>`, never taken from the downloaded file.

What GitHub answers (measured 2026-11-29 with an existing release file): `302` to
`github.com/yakbd/<repo>/releases/download/v<version>/<file>`, `302` to a signed, short-lived address on
`release-assets.githubusercontent.com` (both redirects `cache-control: no-cache`), then `200` with the file (`content-type: application/octet-stream`, served
through a cache). None of the three answers had a rate-limit header (`x-ratelimit-*`, `retry-after`), and GitHub's
REST API rate limits (60 requests an hour per IP address without sign-in) apply to `api.github.com`, which the check
does not use. A redirect from `https` to `http` is refused, at most 10 redirects are followed, and an answer of more
than 64 KiB is refused.

Proxies: yakbd uses the environment variables `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` (lower case too), as Go
programs do; it does not read the system's proxy settings or a PAC file. Where the check cannot get through, it
fails silently (the automatic notice) or with one line on stderr (`yakbd version -check`).

## When

**yakbd**: `yakbd version -check` checks at once ([commands.md](commands.md#version)). Besides that, any other
command checks by itself at most once in 24 hours, while it runs, and prints one line on stderr after it finished
when a newer yakbd exists:

    yakbd 0.4.1 is available (this is 0.4.0): <release page> (YAKBD_NO_UPDATE_CHECK=1 turns this notice off)

It never changes the command's output on stdout or its exit code, and it waits at most one second after the command
for an answer (the request itself gives up after 3 seconds). It checks only when all of these hold:

- stderr is a terminal (a pipe, a file or a script's log never gets the notice);
- the environment variable `CI` is not set (GitHub Actions and most CI services set it; the reusable workflow
  [`build-layouts.yml`](github-actions.md) also sets `YAKBD_NO_UPDATE_CHECK=1`);
- neither `YAKBD_NO_UPDATE_CHECK` (any value but `0`) nor `NO_UPDATE_NOTIFIER` is set;
- the running yakbd is a release (`0.4.0`), not a development or rehearsal build (`0.4.0-dev`,
  `0.4.0-rehearsal.1`), unless `YAKBD_UPDATE_URL` is set (below);
- the last check is 24 hours ago or more. The time of each check, the address and the version found are kept in
  `update-check.json` in yakbd's folder of the user cache folder (`~/.cache/yakbd` on Linux,
  `~/Library/Caches/yakbd` on macOS, `%LocalAppData%\yakbd` on Windows; Go's `os.UserCacheDir`). The time is
  written before the request, so a computer without network tries once a day, not on every command. Deleting the
  file only makes the next command check again.

**Editor**: on start it asks the yakbd it runs (`yakbd version -check -json -product editor -current <its version>`)
in the background, at most once in 24 hours, when "Check for updates automatically" is on in Preferences (the
default) and the editor is a release (`0.4.0`; a development or rehearsal build checks by itself only with
`YAKBD_UPDATE_URL` set). A newer version shows a bar above the window's content with "Download and install"
([below](#downloading-an-update)) and Dismiss (that version is not shown again by the automatic check). Help › Check
for Updates… checks at once, whatever the setting, and shows the answer in the same bar: the newer version, "up to
date", or why the check failed (no yakbd, a yakbd before 0.4.0, no network). The editor keeps the time of the last
check, the version found and the dismissed version with its other settings. The editor itself uses no network: the
check and the download are yakbd's.

**YAKBD setup wizard** (`yakbd-cli-setup.exe`, `yakbd-gui-setup.exe`): while its first page shows, it fetches its
own product's `release.json` once in the background (3 seconds at most): yakbd's for `yakbd-cli-setup.exe`, the
editor's for `yakbd-gui-setup.exe`, compared with the version the installer carries. Its request is the same as
yakbd's, with `User-Agent: yakbd-setup/<the installer's version>`. When a newer version exists the page says so at
its foot ("YAKBD 0.4.1 is available. This installer has 0.4.0."), with a Download button that opens
`https://github.com/yakbd/<repo>/releases/latest/download/yakbd-cli-setup.exe` (or `yakbd-gui-setup.exe`) in the
browser. You may still go on with the setup you started. It never checks when run silently (`/q`, `/passive`), when
uninstalling, in its elevated part, when started with Run as administrator (it would open the browser as
administrator), with `YAKBD_NO_UPDATE_CHECK` set (any value but `0`), or when it is a development or rehearsal
installer (unless `YAKBD_UPDATE_URL` is set). It does not download or run anything itself: the browser's download
keeps Windows' download mark and SmartScreen check. Its log says what the check found (`update check: …`). Over an
installed YAKBD of an older version, the setup's ready page says "Ready to upgrade" and its button is Upgrade; over
the same version, "Ready to repair" and Repair; with a component ticked or unticked, "Ready to change" and Change
([installer-cli.md](installer-cli.md#125-the-wizard)).

## Downloading an update

**Editor.** "Download and install" in the update bar runs the yakbd it uses,
`yakbd version -check -json -product editor -current <its version> -download <your Downloads folder>`
([commands.md](commands.md#downloading-a-release--download-dir)), and shows its progress in the bar with Cancel
(which stops it and deletes the partial file). The editor's file for your computer is downloaded from the release
on GitHub (`yakbd-gui-setup.exe` on Windows, `yakbd-gui.dmg` on macOS, the AppImage of your machine on Linux) and
checked against the release's `release.json` before it gets its name. A file of that name already in Downloads is
never overwritten. Then the bar says where the file is and offers:

| system | button | what it does |
|---|---|---|
| Windows | Install now | asks you to save unsaved changes (Cancel keeps the editor open), starts `yakbd-gui-setup.exe` as Explorer would (so Windows checks the downloaded file first, and the setup asks for administrator rights itself), and closes the editor. The setup asks you to close the editor if it still runs ([installer-cli.md](installer-cli.md#125-the-wizard)): no restart is needed afterwards |
| macOS | Install now | asks you to save, opens `yakbd-gui.dmg` (Finder mounts it and shows the editor beside your Applications folder: drag it there and replace the old one) and closes the editor so that it can be replaced |
| Linux | Start the new version | only for an editor run as an AppImage: asks you to save, starts the new AppImage (made executable) and closes this editor. The old AppImage file stays where it is: delete it when the new one works. An editor run otherwise (built from source, a distribution's package) is not downloaded: its bar opens the release page |
| all | Show in folder | opens your Downloads folder |

A failed download (no network, a proxy, a file that does not match `release.json`, a yakbd before 0.6.0 that has no
`-download`) shows the reason with "Open release page", which opens the release page in the browser as before.

**What the check of the file means.** The size and SHA-256 come from `release.json`, which is downloaded from the
same release, through the same GitHub addresses, as the file itself: they catch a broken or cut download and a file
from another release, not a release that someone else made or changed. The build attestations ([release.md](release.md)
§3) are the check against forgery, and `gh attestation verify` runs it on the downloaded file.

**Windows' download mark.** On Windows yakbd writes the mark a browser writes on a download (the `Zone.Identifier`
stream, `[ZoneTransfer]` with `ZoneId=3`, the Internet zone; Microsoft's MS-FSCC "Zone.Identifier Stream Name") on
the file before it gets its name. The installers are not code-signed ([code-signing-policy.md](code-signing-policy.md)),
so without the mark Windows would treat the file as made on this computer and skip the checks it applies to
downloads, Microsoft Defender SmartScreen among them ([windows-security-prompts.md](windows-security-prompts.md)); with
it, starting the setup from the editor looks the same as starting it from a browser's download. Only the two
documented lines are written (no address of the download). On a disk without alternate data streams (FAT32,
exFAT) the mark cannot be written: yakbd warns and goes on. On macOS no quarantine mark is written (the Go standard
library has no call for it); on Linux there is no such mark.

**yakbd and the setup wizard** do not download anything by themselves: yakbd's notice names the release page, and
`yakbd version -check -download DIR` downloads only when you run it. The setup wizard's Download button opens the
browser (above).

## Turning it off

| where | how |
|---|---|
| yakbd, setup wizard | the environment variable `YAKBD_NO_UPDATE_CHECK=1` |
| yakbd | also `NO_UPDATE_NOTIFIER` (any value), and `CI` (any value) |
| editor | Preferences › "Check for updates automatically" (below: the system-wide default) |

The editor's setting is `checkForUpdates` (true or false) in its settings, which the person changes in Preferences.
Its default for every user of the computer is a system-wide setting, which the editor reads when the person has not
changed it:

| platform | system-wide settings |
|---|---|
| Windows | registry `HKEY_LOCAL_MACHINE\Software\YAKBD\YAKBD Editor`, value `checkForUpdates` (`REG_SZ` `false`) |
| Linux | `/etc/xdg/YAKBD/YAKBD Editor.conf`: `checkForUpdates=false` under `[General]` |
| macOS | `/Library/Preferences/io.github.yakbd.YAKBD Editor.plist`, key `checkForUpdates` (boolean false) |

`yakbd version -check` and Help › Check for Updates… are explicit and always check.

## Testing: `YAKBD_UPDATE_URL`

`YAKBD_UPDATE_URL` is the address of a `release.json` to use instead of the release's, for tests: an `https://`
address, or an `http://` address on this computer (`127.0.0.1`, `::1` or `localhost`); any other is refused. With
it set, development and rehearsal builds check too, and the cache only holds back a check of the same address. The
release page shown is still built from the constant repository. `yakbd version -check -download` fetches the file
from the same folder as that `release.json`, and only from an address on this computer (an `https://` address
elsewhere is refused for downloads).

## release.json

The release workflow writes it (`go run ./tools/release`, which builds every file of a yakbd release, and
`go run ./tools/release -manifest DIR -product yakbd-gui -version V` for the editor's release). It is attested with the
other files ([release.md](release.md)). It lists every file of the release except `SHA256SUMS` and itself, and
`SHA256SUMS` lists it. It has no date, so a rebuild gives the same bytes. Example:

    {
      "format": 1,
      "product": "yakbd",
      "version": "0.4.1",
      "tag": "v0.4.1",
      "page": "https://github.com/yakbd/yakbd-cli/releases/tag/v0.4.1",
      "assets": {
        "yakbd-cli-setup.exe": {
          "size": 4123456,
          "sha256": "…"
        }
      }
    }

Its JSON Schema (`go test ./tools/release` checks the written file against it):

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "release.json of a yakbd or YAKBD Editor release",
  "type": "object",
  "required": ["format", "product", "version", "tag", "page", "assets"],
  "additionalProperties": false,
  "properties": {
    "format": {"const": 1, "description": "1; a shape a reader of format 1 cannot use gets another number"},
    "product": {"enum": ["yakbd", "yakbd-gui"]},
    "version": {
      "type": "string",
      "pattern": "^(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)\\.(0|[1-9][0-9]*)(-rehearsal\\.(0|[1-9][0-9]*))?$",
      "description": "major.minor.patch; a rehearsal's file has -rehearsal.N and is never read by a check"
    },
    "tag": {"type": "string", "pattern": "^v[0-9]", "description": "v + version"},
    "page": {"type": "string", "pattern": "^https://github\\.com/yakbd/(yakbd-cli|yakbd-gui)/releases/tag/v[0-9]"},
    "assets": {
      "type": "object",
      "propertyNames": {"pattern": "^[A-Za-z0-9._-]+$", "not": {"enum": ["SHA256SUMS", "release.json"]}},
      "additionalProperties": {
        "type": "object",
        "required": ["size", "sha256"],
        "additionalProperties": false,
        "properties": {
          "size": {"type": "integer", "minimum": 0},
          "sha256": {"type": "string", "pattern": "^[0-9a-f]{64}$"}
        }
      }
    }
  }
}
```

The sizes and hashes are the same origin as the files, so they catch a broken download, not a forged one; the
build attestations ([release.md](release.md) §3) are the check against forgery.
