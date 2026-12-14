# Installer command line: msiexec-compatible

Owner decision (2026-11-26): MSI is abandoned, for yakbd itself and for the installers it makes. Every installer
program yakbd makes, the layout installers (`<name>-setup.exe`, docs/installer.md) and the YAKBD installers
`yakbd-cli-setup.exe` and `yakbd-gui-setup.exe` (§12), takes **msiexec's command line and gives Windows Installer's
exit codes**: silent install and uninstall, repair, upgrade, restarts, logging. §10 lists what winget, Intune and
Configuration Manager send.

The program *is* the package: where msiexec takes `/i package.msi`, ours take `/i` alone (or their own path or
product code). Everything here is implemented in `installer/cmdline` (parser, codes, restart and log rules) and
used by `installer/stub` and `installer/toolstub`. The tests in `installer/cmdline` read the tables of §4 and §13 of
this file, so code and contract cannot drift apart.

## 0. Sources

Microsoft's public documentation only (read 2026-11-26); each rule names its source by the short name in brackets.

| short | page |
|---|---|
| [CLO] | Command-Line Options, https://learn.microsoft.com/en-us/windows/win32/msi/command-line-options |
| [STD] | Standard Installer Command-Line Options, https://learn.microsoft.com/en-us/windows/win32/msi/standard-installer-command-line-options |
| [ERR] | MsiExec.exe and InstMsi.exe error messages, https://learn.microsoft.com/en-us/windows/win32/msi/error-codes |
| [SYS] | System error codes, https://learn.microsoft.com/en-us/windows/win32/debug/system-error-codes--500-999- , ...--1000-1299- , ...--1300-1699- , ...--1700-3999- |
| [REBOOT] | REBOOT property, https://learn.microsoft.com/en-us/windows/win32/msi/reboot ; System Reboots, https://learn.microsoft.com/en-us/windows/win32/msi/system-reboots |
| [RMC] | MSIRESTARTMANAGERCONTROL, https://learn.microsoft.com/en-us/windows/win32/msi/msirestartmanagercontrol |
| [MUTEX] | _MSIExecute Mutex, https://learn.microsoft.com/en-us/windows/win32/msi/-msiexecute-mutex |
| [LOG] | MsiLogging, https://learn.microsoft.com/en-us/windows/win32/msi/msilogging ; Normal Logging, https://learn.microsoft.com/en-us/windows/win32/msi/normal-logging ; Logging policy, https://learn.microsoft.com/en-us/windows/win32/msi/logging ; Windows Installer Logging, https://learn.microsoft.com/en-us/windows/win32/msi/windows-installer-logging |
| [ALLUSERS] | ALLUSERS, https://learn.microsoft.com/en-us/windows/win32/msi/allusers |
| [REINST] | REINSTALL, https://learn.microsoft.com/en-us/windows/win32/msi/reinstall ; REINSTALLMODE, https://learn.microsoft.com/en-us/windows/win32/msi/reinstallmode ; Applying Small Updates by Reinstalling the Product, https://learn.microsoft.com/en-us/windows/win32/msi/applying-small-updates-by-reinstalling-the-product |
| [UPG] | Major Upgrades, https://learn.microsoft.com/en-us/windows/win32/msi/major-upgrades ; Minor Upgrades, https://learn.microsoft.com/en-us/windows/win32/msi/minor-upgrades ; Small Updates, https://learn.microsoft.com/en-us/windows/win32/msi/small-updates ; Preventing an Old Package from Installing Over a Newer Version, https://learn.microsoft.com/en-us/windows/win32/msi/preventing-an-old-package-from-installing-over-a-newer-version |
| [ARP] | Uninstall Registry Key, https://learn.microsoft.com/en-us/windows/win32/msi/uninstall-registry-key ; ARPNOMODIFY https://learn.microsoft.com/en-us/windows/win32/msi/arpnomodify ; ARPNOREPAIR https://learn.microsoft.com/en-us/windows/win32/msi/arpnorepair ; ARPNOREMOVE https://learn.microsoft.com/en-us/windows/win32/msi/arpnoremove |
| [WINGET] | Create your package manifest, https://learn.microsoft.com/en-us/windows/package-manager/package/manifest ; installer manifest schema 1.12.0, https://github.com/microsoft/winget-pkgs/blob/master/doc/manifest/schema/1.12.0/installer.md ; winget uninstall, https://learn.microsoft.com/en-us/windows/package-manager/winget/uninstall |
| [WINGET-SRC] | public repository microsoft/winget-cli, branch master as of 2026-11-26: `src/AppInstallerCommonCore/Manifest/ManifestCommon.cpp` (default switches and return codes per installer type), `src/AppInstallerCLICore/Workflows/UninstallFlow.cpp`, `.../RepairFlow.cpp`, `src/AppInstallerRepositoryCore/Microsoft/ARPHelper.cpp` (what winget reads from an uninstall entry) |
| [INTUNE] | Add a Win32 app, https://learn.microsoft.com/en-us/intune/app-management/deployment/add-win32 |
| [CM] | Create applications in Configuration Manager, https://learn.microsoft.com/en-us/intune/configmgr/apps/deploy-use/create-applications |
| [SHUT] | InitiateShutdownW, https://learn.microsoft.com/en-us/windows/win32/api/winreg/nf-winreg-initiateshutdownw ; System Shutdown Reason Codes, https://learn.microsoft.com/en-us/windows/win32/shutdown/system-shutdown-reason-codes |
| [ENV] | Environment Variables, https://learn.microsoft.com/en-us/windows/win32/procthread/environment-variables ; WM_SETTINGCHANGE, https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-settingchange ; WOW64 Implementation Details, https://learn.microsoft.com/en-us/windows/win32/winprog64/wow64-implementation-details |
| [RM] | Restart Manager (read 2026-12-01): Using Restart Manager with a Primary Installer, https://learn.microsoft.com/en-us/windows/win32/rstmgr/using-restart-manager-with-a-primary-installer ; RmStartSession, RmRegisterResources, RmGetList, RmEndSession, RM_PROCESS_INFO, RM_UNIQUE_PROCESS, RM_APP_TYPE, https://learn.microsoft.com/en-us/windows/win32/api/restartmanager/ ; Using Windows Installer with Restart Manager, https://learn.microsoft.com/en-us/windows/win32/msi/using-windows-installer-with-restart-manager ; MsiRMFilesInUse Dialog, https://learn.microsoft.com/en-us/windows/win32/msi/msirmfilesinuse-dialog ; MSIRMSHUTDOWN, https://learn.microsoft.com/en-us/windows/win32/msi/msirmshutdown |

Where the pages say nothing, the rule is marked **our choice** and listed again in §14.

## 1. Syntax

- Options are case-insensitive [CLO] [STD]. They start with `/` or `-` (**our choice**: the pages write `/`; one
  row of [CLO] writes `-m`; deployment tools send `/`).
- Arguments are split by Windows' usual command-line rules (the program is a Go program: `os.Args`). A value with
  spaces is quoted, `PROPERTY="a b"`; `PROPERTY=""` clears a property [CLO].
- `NAME=value` sets a property. The name is read in upper case, the value keeps its case [CLO]. A property may
  stand anywhere except between an option and its argument [CLO].
- At most one action (§2). Repeating the same action is allowed (winget appends its repair switch to `ModifyPath`,
  which already holds `/f`; §9). Two different actions are refused with 1639 [CLO: "should not be used together"].
- The operand of `/i`, `/package`, `/x`, `/uninstall` and `/f` is **optional** (msiexec requires it): the program is
  the package, and winget's defaults for MSI-like types send `/quiet /norestart` with no action [WINGET-SRC].
  Attached forms work as in msiexec's own uninstall strings: `/x{GUID}`, `/i{GUID}`, `/fvomus{GUID}`.

### Operand rules (`CheckOperand`)

| operand | result |
|---|---|
| none, or this program's own path | the action runs on this program's product |
| a product code (`{GUID}`) equal to this program's (case-insensitive) | the action runs |
| any other product code | 1605 ERROR_UNKNOWN_PRODUCT (as msiexec for a product it does not know) |
| another file that is a yakbd installer of the same product, with `/x` | the uninstall runs (it acts on the product code) |
| another file with `/i` or `/f`, a file of another product, or a file that is not a yakbd installer | 1619 ERROR_INSTALL_PACKAGE_OPEN_FAILED: "run that file itself" (**our choice**: one program never installs another's payload) |

## 2. Options

"accepted" means the option does what the right column says; "no-op" means accepted with no effect (logged);
"refused" means the program exits with the code given and changes nothing.

| option | msiexec [CLO] [STD] | ours |
|---|---|---|
| *(no action)* | – | install (§6): fresh install, upgrade in place, or repair of the same version |
| `/i [op]`, `/package [op]` | install or configure a product | as *(no action)* |
| `/x [op]`, `/uninstall [op]` | uninstall | uninstall (docs/installer.md §2.4); 1605 when not installed |
| `/f[p\|o\|e\|d\|c\|a\|u\|m\|s\|v] [op]` | repair; letters say which files and registry to rewrite; default `omus` | repair; 1605 when not installed. Every letter is accepted; our repair always does the whole job (files compared and rewritten, KLID and values rewritten, the uninstall entry and the cached installer rewritten, the user's list fixed: in msiexec's letters `amusv`), because the parts cannot be repaired separately without risk. Other letters: 1639 |
| `/a` | administrative install (network image) | refused, 1639: there is no administrative image of these installers |
| `/j[u\|m]` (with `/t`, `/g`) | advertise | refused, 1639: nothing to advertise |
| `/p patch`, `/update patch`, `/uninstall x.msp` | apply or remove a patch | refused, 1635 ERROR_PATCH_PACKAGE_OPEN_FAILED: there are no patches; a new version is a new installer (§6). `/uninstall` with a `.msp` file is an operand that is not a yakbd installer: 1619 |
| `/t transforms` | transforms (with `/j`) | refused, 1624 ERROR_INSTALL_TRANSFORM_FAILURE |
| `/c`, `/g`, `/n {code}`, `/m file`, `/y`, `/z` | instance, language, multiple instances, SMS .mif, DllRegisterServer | refused, 1639 |
| `/?`, `/h`, `/help` | help | the usage dialog, exit 0 |
| `/q`, `/qn` | no UI | no UI (§5) |
| `/qn+` | no UI, a modal dialog at the end | no UI, our end dialog |
| `/qb`, `/qb-`, `/qb!`, `/qb!-`, `/qb-!` | basic UI (progress), `-` no modal dialogs, `!` no Cancel | no question; no end dialog. There is no progress window (a run takes about a second); `!` is a no-op (there is no Cancel button) |
| `/qb+`, `/qb+!`, `/qb!+` | basic UI with a modal dialog at the end | no question; our end dialog |
| `/qr` | reduced UI, no modal dialog at the end | as `/qb` |
| `/qf` | full UI | as the default (full UI) |
| `/qb+-` and other letter mixes | "not a supported UI level" | refused, 1639 |
| `/quiet` | `/qn` | `/qn` |
| `/passive` | `/qb!-` with `REBOOTPROMPT=S` | `/qb!-` with `REBOOTPROMPT=S` |
| `/norestart` | `REBOOT=ReallySuppress` | the same (§5) |
| `/forcerestart` | `REBOOT=Force` | the same (§5) |
| `/promptrestart` | `REBOOTPROMPT=""` (prompt); not with `/quiet` | the same; with `/quiet` or `/qn`: 1639 |
| `/norestart` with `/forcerestart` (or REBOOT values that disagree) | – | refused, 1639 (**our choice**) |
| `/l[i\|w\|e\|a\|r\|u\|c\|m\|o\|p\|v\|x\|+\|!\|*] file` | log; default letters `iwearmo`; `*` = all but `v` `x`; `+` append; `!` flush every line | log to the file (§7): `+` appends, otherwise the file is replaced; the letters are accepted; other letters: 1639 |
| `/log file` | `/l*` | `/l*` |
| `/elevated`, `/result file` | – | internal: the elevated copy the program starts of itself (docs/installer.md §3). With `/elevated` only, the properties `LOCALE=<tag>` and `LANGSOURCE=file\|property\|keyboard` pass the first process's choice of language (§3 `LANGID`); without `/elevated` they are accepted without effect |

Switches of ours that msiexec covers were removed without aliases (prototype, no transition period): `/repair`
(now `/f`), `/enable` and `/noenable` (now `ENABLE=1` and `ENABLE=0`), `/force` (now `FORCE=1`), and the aliases
`/s`, `/silent`, `/u`. `/quiet`, `/uninstall`, `/log` and `/q` keep their names: msiexec has them.

## 3. Properties

| property | Windows Installer | ours |
|---|---|---|
| `REBOOT=Force\|Suppress\|ReallySuppress` | only the first character counts [REBOOT] | `F`: force a restart; `S` or `R`: never restart, 3010 instead (Suppress and ReallySuppress do the same here: there is no ForceReboot in the middle of a run). Other values: no effect |
| `REBOOTPROMPT=S` / `""` | suppress the restart prompt / prompt [STD] | the same (§5) |
| `ALLUSERS=1` | per-machine [ALLUSERS] | accepted: these installers are per machine only |
| `ALLUSERS=2` | per-machine or per-user by privileges and `MSIINSTALLPERUSER` | accepted (per machine); with `MSIINSTALLPERUSER=1`: refused, 1639 |
| `ALLUSERS=""` | per-user | refused, 1639: a keyboard layout and the tool are installed per machine |
| `MSIINSTALLPERUSER` | read only with `ALLUSERS=2` | as Windows Installer |
| `ENABLE=0\|1` | – | **ours** (layout installers): add the layout to the input list of the user who runs the installer, overriding `install.enableForUser` of the `.kbl.json`. Other values: 1639. The tool installer ignores it |
| `LANGID=XXXX` | – | **ours** (layout installers): the LANGID (four hex digits, any case) the layout is filed under on a fresh install, overriding `registration.langId` of the `.kbl.json` (kbl targets/windows-install.md §6.1, D284; docs/installer.md §2.0). An installer built from a file without `langId` and run without the property takes the language of the window the user started it from (the current keyboard language), and says so; run as LocalSystem or another account than the session user's, it needs the property (or the file's `langId`): 1603 "The language is not known: build the installer from a file with targets.windows.registration.langId, or run it with LANGID=XXXX". `0000`, `1000`, `1400` and the per-user values `2000`…`4C00`: 1603, nothing changed; a value that is not the low word of a fixed `klid`: 1603. On an upgrade or repair the recorded LANGID stays; a different `LANGID`: 1603, nothing changed. With `/x` it has no effect. Not four hex digits: 1639. The tool installer ignores it |
| `SIGNIN=0\|1` | – | **ours** (layout installers): also put the layout on the sign-in screen and into the profile new accounts are made from (`1`), or not (`0`), overriding `install.enableForSignInAndNewUsers` of the `.kbl.json` (default off; kbl targets/windows-install.md §7.1, D87; docs/installer.md §2.5). With `/i` on a fresh install it replaces the file's value; on an upgrade or repair (`/i` or `/f`) it replaces the recorded state: `SIGNIN=1` writes the entries and records them, `SIGNIN=0` removes the layout from those places and records that. Without it an upgrade or repair keeps the recorded state. With `/x` it has no effect: uninstall always cleans those places. Not applied (and not a failure) on ARM64 and for a `0C00` layout. A layout whose language the sign-in screen lacks and no signed-in user has: 1603, the layout installed; enable it for a user, then `/f SIGNIN=1` (D97); run as LocalSystem the installer gets the language from Windows itself (D98). Other values: 1639. The tool installer ignores it |
| `FORCE=1` | – | **ours** (layout installers): uninstall even when the layout is the only layout of a user (docs/installer.md §2.4). Other values than 0 and 1: 1639 |
| `REINSTALL=ALL` | reinstall the installed features [REINST] | repair (as `/f`); other values: 1639 (one feature, `ALL`) |
| `REINSTALLMODE=letters` | as `/f`'s letters | letters checked as `/f`'s, logged; with `REINSTALL=ALL`, `msiexec /i x.msi REINSTALL=ALL REINSTALLMODE=vomus` [REINST] works the same as `/fvomus` |
| `REMOVE=ALL` | with `/i`: uninstall | uninstall; other values: 1639 |
| `ADDLOCAL=ALL` | install all features locally | no-op; other values, `ADDSOURCE`, `ADDDEFAULT`, `ADVERTISE`: 1639 |
| `TRANSFORMS=...` | transforms | refused, 1624 (empty value: no-op) |
| `PATCH=...`, `MSIPATCHREMOVE=...` | patches | refused, 1635 (empty value: no-op) |
| `TARGETDIR`, `INSTALLDIR`, `INSTALLLOCATION`, `APPLICATIONFOLDER` | install location (winget's default InstallLocation switch for MSI types is `TARGETDIR="<INSTALLPATH>"` [WINGET-SRC]) | refused, 1639: the layout files go into the system folders, the tool into `%ProgramFiles%\YAKBD` |
| `MSIRESTARTMANAGERCONTROL=0\|Disable\|DisableShutdown` | whether Restart Manager is used for files in use [RMC] | no-op: these installers never close applications. A layout installer replaces or deletes a file in use at the next restart (§5); the YAKBD installers find the programs that use their files with Restart Manager and ask to close them, or refuse with 1603 (§12.2) |
| `MSIDISABLERMRESTART`, `MSIRMSHUTDOWN` | Restart Manager behaviour [REBOOT] [RM] | no-op, as above |
| any other `NAME=value` | sets a public property the package may read | accepted, logged as "accepted without effect" (as Windows Installer sets a property no table reads) |

[CLO] says `/f` ignores properties on the command line. Ours honour `REBOOT`, `REBOOTPROMPT`, `ENABLE`, `SIGNIN` and `FORCE`
with `/f` too (**our choice**: deployment tools add `/norestart` to a repair and expect it to count).

## 4. Exit codes

The program returns Windows Installer's codes [ERR], [SYS]; 0, 1641 and 3010 are success [ERR]. (Table read by the
tests: every code in `installer/cmdline` has a row here with its name.)

| code | name | msiexec meaning | ours: when |
|---|---|---|---|
| 0 | ERROR_SUCCESS | done | done; also an install whose enabling for the user was skipped by design (another account, LocalSystem: docs/installer.md §3) |
| 740 | ERROR_ELEVATION_REQUIRED | the requested operation requires elevation [SYS] | not elevated, and the UI level allows no elevation prompt (`/quiet`, `/qn`); **our choice**: msiexec elevates through its service and has no such case |
| 1602 | ERROR_INSTALL_USEREXIT | user cancelled | the user said No to our question or declined the elevation prompt (ShellExecuteEx reports 1223 ERROR_CANCELLED for the prompt [SYS]; the program returns 1602, as msiexec would) |
| 1603 | ERROR_INSTALL_FAILURE | fatal error during installation | failed and rolled back, or refused with nothing changed: the language cannot be told or is refused (`LANGID`, §3), foreign file, KLID or Layout Id taken, file waiting for deletion at restart, a file of the YAKBD installers in use by a program (§12.2), uninstall refused because the layout is a user's only layout or the only layout of the sign-in screen (`FORCE=1` overrides); and an install whose enabling for the user failed (the machine part stays installed; run the installer again, or add the layout in Settings), or whose sign-in screen step (`SIGNIN`, docs/installer.md §2.5) failed (the machine part and the user's enabling stay; nothing is left on the sign-in screen or in the Default profile) |
| 1605 | ERROR_UNKNOWN_PRODUCT | action only valid for installed products | `/x` or `/f` when the product is not installed; a product code that is not this program's |
| 1618 | ERROR_INSTALL_ALREADY_RUNNING | another installation is in progress | another yakbd installer (layout or tool) is changing the machine (§8) |
| 1619 | ERROR_INSTALL_PACKAGE_OPEN_FAILED | package could not be opened | the operand names a file that is not this program's package (§1) |
| 1620 | ERROR_INSTALL_PACKAGE_INVALID | not a valid installation package | this installer is damaged: its payload does not read, or a file fails its Machine and shape check (docs/installer.md §2.1 step 1) |
| 1622 | ERROR_INSTALL_LOG_FAILURE | log file could not be opened | the `/l` file cannot be opened (its folder must exist [CLO]) |
| 1624 | ERROR_INSTALL_TRANSFORM_FAILURE | transform could not be applied | `/t`, `TRANSFORMS=` |
| 1633 | ERROR_INSTALL_PLATFORM_UNSUPPORTED | package not supported on this platform | the installer carries no build for this machine (docs/installer.md §1) |
| 1635 | ERROR_PATCH_PACKAGE_OPEN_FAILED | patch package could not be opened | `/p`, `/update`, `PATCH=`, `MSIPATCHREMOVE=` |
| 1638 | ERROR_PRODUCT_VERSION | another version of this product is already installed | a newer version of the product is installed (§6) |
| 1639 | ERROR_INVALID_COMMAND_LINE | invalid command-line argument | anything §1–§3 refuses with 1639 |
| 1641 | ERROR_SUCCESS_REBOOT_INITIATED | the installer started a restart | done, and the program started a restart (§5) |
| 3010 | ERROR_SUCCESS_REBOOT_REQUIRED | a restart is required to finish | done; a file waits for the next restart, and no restart was started (`/norestart`, the user said No, or the restart failed) |

Not returned: 1601, 1604, 1606–1617, 1621, 1623, 1625–1632, 1634, 1636, 1637, 1640, 1642–1654, 3011: they concern
the Windows Installer service, its database, features, sources, patches and policies, which these programs do not
have. 1223 ERROR_CANCELLED is never returned (1602 is). 1707 (counted as success by [CM]'s defaults) is
RPC_S_INVALID_NET_ADDR in [SYS] and is never returned.

## 5. User interface and restarts

| level | question first | end dialog | may show the elevation prompt |
|---|---|---|---|
| full (default, `/qf`) | yes | yes | yes |
| reduced (`/qr`) | no | no | yes |
| basic (`/qb`, `/qb-`, `/qb!`, `/passive`) | no | no | yes |
| basic with `+` (`/qb+`) | no | yes | yes |
| none (`/q`, `/qn`, `/quiet`) | no | no | no: not elevated gives 740 |
| none with `+` (`/qn+`) | no | yes | no |

**Restarts.** A layout installer's run needs a restart when a file was in use and could not be renamed aside: an upgrade
renames a loaded file aside and puts the new one in its place without a restart (from 0.8.1, docs/installer.md §2.2),
and only when that fails writes the new file for the next restart; an uninstall deletes a file in use then
(docs/installer.md §2.2, §2.4). Every note that asks for that restart adds "Choose Restart, not Shut down: with Fast
Startup on, Shut down is not a full shutdown and does not finish it." (Microsoft Learn "System power states": with
fast startup a shutdown hibernates the kernel session; a restart is a full shutdown). The YAKBD installers replace no file at the next restart:
they ask to close the programs that use their files first (§12.2). They need a restart only for their own copy that
runs an uninstall, and for a file a program took after their check, which is then deleted at the next restart. At
the end of a successful run the program decides as
Windows Installer does with `REBOOT` and `REBOOTPROMPT` [REBOOT] [STD]:

| `REBOOT` | restart needed | UI none, or `REBOOTPROMPT=S` (`/passive`) | other UI levels |
|---|---|---|---|
| `ReallySuppress`/`Suppress` (`/norestart`) | yes | no restart, 3010 | no restart, 3010 |
| not set | yes | restart without asking, 1641 | ask "Restart now?": Yes 1641, No 3010 |
| not set | no | nothing, 0 | nothing, 0 |
| `Force` (`/forcerestart`) | either | restart without asking, 1641 | ask: Yes 1641, No 3010 |

This matches msiexec, including its sharpest edge: `/quiet` without `/norestart` restarts the computer by itself
when a file was in use ([STD]: "/quiet ... restarts automatically when necessary"). Deployment tools pass
`/norestart` (winget's defaults do [WINGET-SRC]) and read 3010. The uninstall entry's `QuietUninstallString` has it
(§9). The restart is `InitiateShutdownW(NULL, message, 0, SHUTDOWN_RESTART, SHTDN_REASON_MAJOR_APPLICATION |
SHTDN_REASON_MINOR_INSTALLATION | SHTDN_REASON_FLAG_PLANNED)` after enabling `SeShutdownPrivilege` [SHUT]. Without
`SHUTDOWN_FORCE_OTHERS` it fails while other users are signed in, and the program then returns 3010 (**our choice**:
never sign other people out). The log line "restart: initiating a restart (exit code 1641)" is written first.
Windows may restart before the caller sees the code, as with msiexec [REBOOT: restarts are asynchronous].

The elevated copy (docs/installer.md §3) never restarts: the first process decides.

## 6. Install, upgrade, repair, downgrade

A product's code is stable: for a layout it is derived from `metadata.id` and the DLL name (docs/installer.md §7,
D61); for the tool it is fixed (§12). A rebuilt or newer installer of the same layout has the same product code. So
every installer of a product relates to an installed copy as a **minor upgrade** does in Windows Installer (the
product code stays, the version changes [UPG]). There are no major upgrades (no UpgradeCode), patches or small
updates.

Versions are compared by their first three fields, as Windows Installer compares ProductVersion for upgrades [UPG]
(`2.0.0.5` equals `2.0.0.0`). A field counts by its leading digits, so a semantic-version pre-release suffix is
ignored: `0.4.0-rehearsal.1`, `0.4.0-rehearsal.2` and `0.4.0` are the same version, and installing one over another is a
repair in place, never 1638 (**our choice**, simple and the same as Windows Installer for the numbers). The installed
version is the uninstall entry's `DisplayVersion`, written as given (`0.4.0-rehearsal.1`). The version resource holds
four numbers, the leading numbers of the version (`0.4.0.0`), and its `FileVersion` and `ProductVersion` strings the
version as given (docs/installer.md §5.1).

| installed | this installer | `/i` (or no action) | `/f` | `/x` |
|---|---|---|---|---|
| nothing | any | fresh install | 1605 | 1605 |
| older | newer | upgrade in place (same KLID and Layout Id, files replaced, values and entry rewritten) | the same as `/i` | uninstall |
| same | same | repair (the same steps) | repair | uninstall |
| newer | older | refused, **1638**, nothing changed: uninstall first | refused, 1638 | uninstall |

The downgrade refusal follows [UPG] "Preventing an Old Package from Installing Over a Newer Version" (which, for
Windows Installer, only works for major upgrades; ours applies it to every run, **our choice**) and the meaning of
1638 [ERR]. A different product code is a different product: two products never share a layout file (the second is
refused as a foreign file, 1603).

## 7. Logging

- `/l... file` or `/log file`: the program writes its log to that file; without `+` the file is replaced, with `+`
  appended [CLO]. A file that cannot be opened (for example a folder that does not exist: msiexec does not create
  folders either [CLO]) ends the run with 1622 before anything changes.
- The log has one level: one line per step, with time stamps, always as much as `/l*v` would ask for. The letters
  `iwearucmopvx*` are therefore accepted without changing the content; `!` (flush every line) is what the program
  does anyway: each line is written straight to the file.
- A layout installer ends its log with `done: exit code N` and, from 0.8.1, `message: ...`, the end message on one line
  (also with no UI, where it is not shown).
- **Default (the MsiLogging analogue).** Without `/l`, the program logs anyway, appending to
  `%TEMP%\yakbd-<dll name>-setup.log` (layout) or `%TEMP%\yakbd-setup.log` (the YAKBD installers). Windows Installer logs by default
  only when a package sets `MsiLogging` (then to a random `MSI*.LOG` in `%TEMP%`) or the `Logging` machine policy is
  set [LOG]. Ours behave like a package with `MsiLogging` set, under a fixed name, so that a support person finds
  the file. The `Logging` policy is not read (it is Windows Installer's).
- The elevated copy appends to the same file (docs/installer.md §3).

## 8. Concurrency

Windows Installer refuses a second installation while one is executing, with 1618, and marks the executing phase
with the `_MSIExecute` mutex [MUTEX]. Ours hold a machine-wide mutex `Global\YAKBD-Setup` while they change the
machine (the elevated part: files, registry, uninstall entry), in every layout installer and in the YAKBD installers. A
second yakbd installer that finds it held exits with 1618 and changes nothing; [CM] retries such a code ("Fast
Retry"), [INTUNE] has a "Retry" code type, winget maps 1618 to `installInProgress` for MSI types [WINGET-SRC].
**Our choice**: `_MSIExecute` itself is neither taken nor checked. [MUTEX] gives neither its namespace nor a way to
take it, and its only test for a running installation is a check of the Windows Installer service's state. These
programs do not run in that service, so they do not conflict with an MSI installation and do not wait for one.

## 9. Uninstall entry

`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\<product code>` (docs/installer.md §2.3) [ARP]:

| value | content | read by |
|---|---|---|
| `UninstallString` | `"<InstallLocation>\setup.exe" /x <product code>` | Settings, Control Panel; winget when there is no quiet string or `--interactive` [WINGET-SRC] |
| `QuietUninstallString` | `"<InstallLocation>\setup.exe" /x <product code> /quiet /norestart` | winget's default for exe types [WINGET-SRC]; deployment scripts |
| `ModifyPath` | `"<InstallLocation>\setup.exe" /f <product code>` | Settings' Modify button (full UI: "Repair ...?"); winget's `RepairBehavior: modify`, which appends the manifest's `Repair` switch [WINGET-SRC] |
| `DisplayIcon` | `<InstallLocation>\setup.exe` (its icon, docs/installer.md §5.1) | Settings |
| `DisplayName`, `DisplayVersion`, `Publisher`, `InstallLocation`, `EstimatedSize` | as docs/installer.md §2.3 | winget identifies the installed package by these [WINGET-SRC] |
| `NoModify`, `NoRepair`, `NoRemove` | **not written** | winget refuses a repair when `NoModify` or `NoRepair` is set [WINGET-SRC]; repair is supported, removal too. ([ARP] ARPNOMODIFY and ARPNOREMOVE: Windows Installer writes these values only when the package asks for it) |
| `WindowsInstaller` | **not written** | winget treats an entry with it as an MSI product and runs msiexec on its product code [WINGET-SRC]; msiexec does not know ours, so it must not be there |

The key name is a GUID like an MSI product code. Tools that look products up through the Windows Installer API (an
Intune "MSI" detection rule) do not find it. Detect with a registry rule on this key and `DisplayVersion` [INTUNE].

## 10. What deployment tools send

**winget** [WINGET] [WINGET-SRC]. For `InstallerType: msi`, `wix` and `burn`, winget's default switches are
`/quiet /norestart` (silent), `/passive /norestart` (silent with progress, the default experience) and `/log
"<LOGPATH>"`; ours accept them unchanged. Its default return codes for these types map 1618 to `installInProgress`,
3010 to `rebootRequiredToFinish`, 1641 to `rebootInitiated`, 1602 to `cancelledByUser`, 1638 to
`alreadyInstalled`, 1639 and 87 to `invalidParameter`, 1633 to `systemNotSupported`. For `InstallerType: exe`
winget has no defaults: a manifest must say them. A manifest for a yakbd installer (tested in the VM bundle as a
literal command line, §13):

```yaml
InstallerType: exe
Scope: machine
ElevationRequirement: elevationRequired   # winget elevates; /quiet unelevated would be 740
InstallModes: [interactive, silent, silentWithProgress]
InstallerSwitches:
  Silent: /quiet /norestart
  SilentWithProgress: /passive /norestart
  Log: /log "<LOGPATH>"
  Repair: /quiet /norestart
UpgradeBehavior: install                  # same product code: upgrade in place (§6)
RepairBehavior: modify                    # ModifyPath + Repair: setup.exe /f {code} /quiet /norestart
InstallerSuccessCodes: [3010, 1641]
ExpectedReturnCodes:
  - {InstallerReturnCode: 1602, ReturnResponse: cancelledByUser}
  - {InstallerReturnCode: 1618, ReturnResponse: installInProgress}
  - {InstallerReturnCode: 1633, ReturnResponse: systemNotSupported}
  - {InstallerReturnCode: 1638, ReturnResponse: downgrade}
  - {InstallerReturnCode: 1639, ReturnResponse: invalidParameter}
ProductCode: '{...}'                      # the uninstall key's name
AppsAndFeaturesEntries:
  - {ProductCode: '{...}', DisplayName: ..., Publisher: ..., InstallerType: exe}
```

winget uninstalls an exe-type package with the entry's `QuietUninstallString` (with `UninstallString` as the
fallback and for `--interactive`) [WINGET-SRC].

**Intune Win32 apps** [INTUNE]: install command `setup.exe /quiet /norestart`, uninstall command `"%ProgramFiles%..."`
is not expanded by Intune, so use `setup.exe /x /quiet /norestart` from the package (the program's own path is
accepted as package) or the product code form `setup.exe /x {code} /quiet /norestart`. Install behaviour: System (the
layout is installed per machine; enabling for a user is skipped, exit 0, §4). Return codes: the page names the types
Success, Soft reboot, Hard reboot, Retry and Failed, and lists no numbers; **our choice** for an Intune app entry:
3010 Soft reboot, 1641 Hard reboot, 1618 Retry (the numbers [CM] uses for the same types).

**Configuration Manager** [CM]: the Script Installer deployment type's defaults are 0 success, 3010 soft reboot,
1641 hard reboot, 1618 fast retry, which are exactly the success-and-retry codes ours return. Installation program
`setup.exe /quiet /norestart`, uninstall program `setup.exe /x /quiet /norestart`, repair program `setup.exe /f
/quiet /norestart`. "Run installation and uninstall program as 32-bit process on 64-bit clients" changes nothing:
the program is 32-bit anyway and reaches the 64-bit system folder and registry itself (docs/installer.md §2).

## 11. Layout installers: what changed

`installer/stub` parses with `installer/cmdline`; its steps are those of docs/installer.md §2. The `/repair` path
is now `/f`; `/enable`/`/noenable` are `ENABLE=1`/`ENABLE=0`; `/force` is `FORCE=1`. A later change adds `SIGNIN=0|1` (§3; docs/installer.md §2.5). A deployment as LocalSystem
returns 0, not the old 6. Repair and uninstall of a product that is not installed return 1605 (a repair used to
install it fresh). An older installer over a newer version returns 1638 (it used to downgrade).

## 12. The YAKBD installers, `yakbd-cli-setup.exe` and `yakbd-gui-setup.exe`

Two installers, both made by this repository's `tools/toolsetup` and both one 32-bit program (the same reason as
docs/installer.md §2: it starts on x86, x64 and ARM64 Windows):

- **`yakbd-cli-setup.exe`**, the CLI release's installer: the component **YAKBD CLI**, `yakbd.exe` for x86, x64 and
  arm64 with `LICENSE` and `NOTICE`;
- **`yakbd-gui-setup.exe`**, the editor release's installer: the components **YAKBD Editor** (x64 and arm64) and
  **YAKBD CLI**, built from the tagged CLI with the editor's files (§12.1).

They are one product: one Installed apps entry "YAKBD", and either installer adds, upgrades, keeps or removes what
the other installed. They take msiexec's command line and give its exit codes (§1 to §8; `ENABLE`, `SIGNIN` and
`FORCE` are accepted and ignored), plus their own properties (§12.3). Without a `/q` option they show a wizard
(§12.5); `/quiet` without properties does exactly what the wizard's boxes do as they start.

### 12.1 Payload

The payload (`installer/toolsetup`, format 2) lists the components, each with its version, the builds it installs
on and its files (paths relative to the component's folder; a file for one build or for all), the installer's PATH
default, Start-menu shortcuts and the editor's per-user settings. Every file is stored compressed (DEFLATE, RFC 1951,
Go's `compress/flate` at its best compression; reproducible for a given Go version) with its size and SHA-256; the
installer inflates and checks every file of the machine's build before it changes anything (1620 when one does not
match). The manifest is checked on reading: plain relative paths only, a size no DEFLATE stream can exceed refused,
every shortcut target a file of its component, every settings location inside the user's own settings (§12.3).

- **CLI**: `go run ./tools/toolsetup [-o yakbd-cli-setup.exe] [-version V] [-builds x64,arm64]`. At a release tag,
  with the tool's own version and no other option, it writes that release's `yakbd-cli-setup.exe` byte for byte.
- **Editor**: from a checkout of this repository at the CLI's release tag,

      go run ./tools/toolsetup -editor x64=DIR-x64 -editor arm64=DIR-arm64 -editor-json editor.json

  writes `yakbd-gui-setup.exe`: every regular file below each folder (name order, links refused) is the editor's
  file for machines of that build, installed below `Editor\` at its path below the folder (the editor's Qt files
  in its own subfolder, which the editor finds without PATH). `editor.json` is the editor's declaration, data the
  editor's release supplies:

      {"version": "0.4.0",
       "shortcuts": [{"name": "YAKBD Editor", "target": "yakbd-gui.exe"}],
       "userData": [{"kind": "key", "path": "HKCU\\Software\\YAKBD\\YAKBD Editor", "parentIfEmpty": true},
                    {"kind": "dir", "path": "%LOCALAPPDATA%\\YAKBD\\YAKBD Editor", "parentIfEmpty": true}]}

  The command prints the SHA-256 of each `yakbd.exe` it carries. To show that the bundled CLI is the released one,
  run the same command without `-editor`: it writes the release's `yakbd-cli-setup.exe` byte for byte (its sum is in
  `SHA256SUMS`) and prints the same `yakbd.exe` sums. In Go: `relbuild.SetupWith` with `SetupOptions{Editor}`.
- **Product version** (the version resource): the editor's when the installer carries it, else the CLI's.
- **Icon**: YAKBD's own (the editor's `yakbd.ico`, MIT-0, NOTICE), in both installers: Explorer, the wizard's title
  bar and the taskbar, and the Installed apps entry (its `DisplayIcon` is the installer copy). The layout installers
  keep their drawn icon.

### 12.2 On disk and in the registry

- **Folders** in the native Program Files (`%ProgramW6432%` for this 32-bit program on 64-bit Windows, [ENV] WOW64
  Implementation Details): `YAKBD\CLI\` (`yakbd.exe` of the machine's build by IsWow64Process2, inst §2.2, no
  fallback; `LICENSE`, `NOTICE`), `YAKBD\Editor\` (the editor's files), and `YAKBD\setup.exe`, the copy of an
  installer the entry runs. The copy is the installer that ran last, unless that one lacks a component that stays
  (the CLI installer over CLI + editor keeps the editor installer's copy, which can change the editor).
- **PATH**: only `YAKBD\CLI` is put on the machine `Path` (`HKLM\SYSTEM\CurrentControlSet\Control\Session
  Manager\Environment`, the value's type kept, REG_EXPAND_SZ when new; `WM_SETTINGCHANGE` "Environment" broadcast
  [ENV]). Removing the CLI always removes its entry (it would point at nothing).
- **Uninstall entry** `...\Uninstall\{F257BACA-1D4A-509F-9245-821ACEAAA3CC}` (UUID version 5 of the namespace of
  docs/installer.md §7 and `YAKBD installers`: `installer.SuiteProductCode`): `DisplayName` "YAKBD",
  `DisplayVersion` the editor's version when the editor is installed, else the CLI's; `Publisher`,
  `InstallLocation` (the `YAKBD` folder), `DisplayIcon`, `UninstallString` `"…\setup.exe" /x {code}` (the uninstall
  wizard), `QuietUninstallString` (with `/quiet /norestart`), `ModifyPath` `"…\setup.exe" /i {code}` (the wizard to
  change components and PATH), `EstimatedSize`, and the record: `YakbdComponents` (`CLI` or `CLI,Editor`),
  `YakbdCLIVersion`, `YakbdCLIFiles`, `YakbdEditorVersion`, `YakbdEditorFiles` (paths joined by `|`), `YakbdBuild`,
  `YakbdPathAdded`, `YakbdShortcuts`, `YakbdUserData` (the editor's settings declaration, so that any installer can
  remove them). Every path read back from the record is checked again; nothing outside the folders, the common
  Programs folder and the user's settings is ever named.
- **Files** are written beside, renamed over and read back. A first installation that fails is rolled back; one over
  an installed YAKBD stops where it failed (as §6). A pending deletion of the folder (an uninstall waiting for the
  restart) refuses with 1603.
- **Files in use.** Before it changes anything, a run asks Restart Manager [RM] which programs use the files it will
  replace or delete: every installed file of a component it upgrades, repairs or removes (in `CLI\` and `Editor\`,
  never `setup.exe`, which may be the running installer), one session per component, the editor's first
  (`RmStartSession`, one
  `RmRegisterResources` with all paths, `RmGetList`, `RmEndSession`). This finds YAKBD Editor of any version, a
  `yakbd.exe` that runs, and any other program that has one of the files open. When there are such
  programs:
  - the wizard (§12.5) says "Close YAKBD Editor to continue." (or, when only the CLI's files are used, "Close the
    programs that use YAKBD CLI to continue."), names them as Restart Manager does (`strAppName`, with the process
    id), and offers Retry and Cancel. Retry asks again; Cancel returns to the ready page with nothing changed. The
    check runs in the wizard's own, unelevated process, so Retry needs no new permission prompt; the elevated copy
    checks again before it changes anything;
  - every other run (`/quiet`, `/passive`, `/qb`, `/qr`, and the elevated copy) changes nothing and ends with 1603;
    the log names the programs ("files in use: …"), and with a UI that shows the end, the message says the same.
    **Our choice**, not msiexec's: Windows Installer's silent installs shut such programs down through Restart
    Manager [RM] ("Silent UI level installations always shut down applications and services"), which could close an
    editor with unsaved work without asking anyone. A deployment that sees 1603 asks the user to close YAKBD and
    runs again.

  The installers never close a program themselves (no `RmShutdown`; `MSIRMSHUTDOWN` stays a no-op): the editor's
  own update closes itself after asking to save (updates.md, "Downloading an update"). No file of a component is
  replaced at the next restart any more. When Restart Manager itself fails (it is a service of Windows), the run
  logs it and goes on. A file that is then in use, or that a program took after the check, makes the run fail
  where it was (1603, "close … and run the setup again"); only a file to delete is left for the next restart (3010).

### 12.3 What a run does: components, versions, PATH, settings

**Properties** (taken before the msiexec parsing; letter case of names and components ignored):

| property | meaning |
|---|---|
| `ADDLOCAL=CLI`, `=Editor`, `=CLI,Editor` | the components to have installed, besides the installed ones; `ALL` or absent: every component the installer carries for the machine |
| `REMOVE=Editor` | remove the editor, keep the CLI; `REMOVE=ALL` (as `/x`) removes everything |
| `ADDTOPATH=0`, `=1` | YAKBD CLI on the machine PATH; absent: the current state (an installed CLI keeps its PATH choice, an existing entry stays), else the installer's default: on for `yakbd-cli-setup.exe`, off for `yakbd-gui-setup.exe` |
| `REMOVEUSERDATA=0`, `=1` | with the editor's removal, also remove the starting user's editor settings (default 0) |

**Decision** (`toolsetup.Decide`, one function for the wizard and the command line): the components afterwards are
the installed ones plus `ADDLOCAL` (or the defaults), minus `REMOVE`; `/x` removes all. Then, per component this
installer carries: not installed → install; this installer's version newer (semantic
version precedence, so `0.4.1` is newer than `0.4.0` and `0.4.0` newer than `0.4.0-rehearsal.2`) → upgrade; the same → repair (every
differing file written again); older → **kept**, with a note ("YAKBD CLI 0.4.1 is installed, newer than
this installer's 0.4.0; it is kept."; exit 0). A component this installer does not carry stays as it is.

**Refused, nothing changed**: the editor without the CLI (`REMOVE=CLI` with the editor staying, `ADDLOCAL=Editor`
on a machine without the CLI) → 1639; the editor on 32-bit Windows → 1639 ("YAKBD Editor needs 64-bit Windows");
the editor from `yakbd-cli-setup.exe` → 1639; a machine without a CLI build → 1633; `/x` or `/f` with nothing
installed → 1605. Each refusal is a log line.

**Settings**: the editor's per-user settings are the payload's declaration (`HKCU\Software\…` keys and
`%LOCALAPPDATA%\…`/`%APPDATA%\…` folders; a parent marked `parentIfEmpty` goes when empty afterwards). They are the
starting user's: the first, unelevated process checks and removes them after the elevated copy succeeded, never the
elevated copy (which may be another account). `REMOVEUSERDATA` is not passed to it.

**Elevation**: as §4. The first process runs the wizard (or reads the properties), then starts its elevated copy
with `/qn` and the request as properties (`ADDLOCAL`, `REMOVE`, `ADDTOPATH`); the copy writes its notes for the
first process.

### 12.4 Start-menu shortcut

When the editor is installed, `YAKBD Editor.lnk` in the common Start-menu Programs folder (FOLDERID_CommonPrograms,
by default `%ALLUSERSPROFILE%\Microsoft\Windows\Start Menu\Programs` [KF]) points at `Editor\yakbd-gui.exe`, with
its icon and `Editor\` as working folder, made with the Shell's link object [SL]: written anew on every install or
repair (an earlier file deleted first), counted only when `IPersistFile::Save` returns S_OK (S_FALSE means not
saved), then read back (`IPersistFile::Load`, `IShellLinkW::GetPath`, `GetWorkingDirectory`); a missing file or
another target or folder fails with 1603, logged (a first installation is rolled back). Removed with the editor.
Names are recorded, not paths. No AppUserModelID (optional, set through `IPropertyStore` [AUMID]).

[KF] KNOWNFOLDERID, https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid ; SHGetKnownFolderPath,
https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shgetknownfolderpath .
[SL] Shell Links, https://learn.microsoft.com/en-us/windows/win32/shell/links ; IShellLinkW,
https://learn.microsoft.com/en-us/windows/win32/api/shobjidl_core/nn-shobjidl_core-ishelllinkw ; IPersistFile::Save
and Load, https://learn.microsoft.com/en-us/windows/win32/api/objidl/nf-objidl-ipersistfile-save . Method order and
ids: CLEAN-ROOM.md.
[AUMID] Application User Model IDs, https://learn.microsoft.com/en-us/windows/win32/shell/appids .

### 12.5 The wizard

One window (class `YakbdSetupWizard`, title "YAKBD Setup", the installer's icon) with standard controls, Common Controls 6 visual styles
(the manifest's dependency), per-monitor DPI (PerMonitorV2; laid out again on WM_DPICHANGED), keyboard
navigation by IsDialogMessage (Tab, Space ticks, Enter is the main button, Esc cancels). The look follows Windows 11
dialogs: a white page above a command band with a separator line (system colours, so high contrast themes apply), the
Windows 11 type ramp (body 14 px, title 20 px semibold, notes in grey) in Segoe UI Variable when Windows has it and
otherwise the face of the system's message font (Segoe UI), smoothed as the user set font smoothing (default quality,
as the system's dialogs), 24 DIP margins and an 8 DIP grid. It stays light in dark app mode (measured on Windows 11). Pages: **choose**
(what is installed, the boxes, stacked from the top: a hidden box or note takes no space; Next), **ready** (what will happen, line by line; Back and the main button),
**progress** (Windows may ask for permission), **finish** (the result and notes, or "You can close this window."; Close alone at the right). Cancel exits with 1602,
nothing changed. Its rules are `toolsetup.Wizard`, tested on any OS; the window only draws it.

- **Order** (`toolsetup.Rows`, also the Tab order): "YAKBD CLI" first, "YAKBD Editor" below it indented one step (20 DIP), a
  passive sign that the editor needs the CLI, each with its note under it; then the PATH and settings boxes. The
  ready page and the "is installed" lines name the CLI before the editor too.
- **Install / change** (no `/x`): "YAKBD CLI" (ticked; locked on while the editor is ticked), "YAKBD Editor" (shown
  by the editor installer, or when the editor is installed; ticked by default; greyed and unticked on 32-bit Windows
  with "The editor needs 64-bit Windows."; an installed editor's box can be unticked and ticked again, ticked keeps
  it, unticked removes it, also in an installer that does not carry the editor or has no editor for this computer),
  "Add YAKBD CLI to PATH" (ticked as §12.3 decides).
- **Words** (`toolsetup.Wizard.Words`, worked out again each time a page shows): the choose page's title is the wizard's kind
  ("Install YAKBD"; "Change YAKBD" when YAKBD is installed; "Remove YAKBD" in the uninstall wizard) and does not
  follow the boxes. The ready page's title, the main button, the progress page's title and the finish page's title
  follow the plan of the boxes as they are:

  | plan of the boxes | ready page | button | progress page | finish page |
  |---|---|---|---|---|
  | nothing installed before | Ready to install | Install | Installing YAKBD | YAKBD is installed |
  | a component installed or removed, or the PATH entry added or removed | Ready to change | Change | Changing YAKBD | YAKBD was changed |
  | nothing left installed (change wizard, every box unticked) | Ready to remove | Remove | Removing YAKBD | YAKBD was removed |
  | else a component upgraded | Ready to upgrade | Upgrade | Upgrading YAKBD | YAKBD was upgraded |
  | else a component repaired (the same version) | Ready to repair | Repair | Repairing YAKBD | YAKBD was repaired |
  | else (only components that stay, the installed ones newer) | Nothing to change, the summary ending "Nothing will change." | Change, disabled | | |
  | uninstall wizard | Ready to remove | Remove | Removing YAKBD | YAKBD was removed; "YAKBD Editor was removed" when the CLI stays |
- **Uninstall** (`/x`, the entry's Uninstall): "YAKBD CLI" and "YAKBD Editor" ticked; the editor box is locked on
  while the CLI box is ticked ("Removed with YAKBD CLI, which it needs."); unticking the CLI removes the editor only.
  "Remove my settings" (unticked) shows only when the starting user has editor settings and the editor goes;
  "Remove YAKBD CLI from PATH" (unticked) only when the CLI stays and a PATH entry exists; with the CLI ticked the
  wizard says its PATH entry goes with it.
- **Update note** (install and change wizard; docs/updates.md): while the choose page shows, the wizard fetches its
  own product's `release.json` once in the background (`yakbd-cli-setup.exe`: yakbd's, compared with its CLI version;
  `yakbd-gui-setup.exe`: the editor's, compared with its editor version; 3 seconds at most, `User-Agent:
  yakbd-setup/<version>`). A newer release shows "YAKBD 0.4.1 is available. This installer has 0.4.0." at the foot of
  the choose page, in a fixed place (nothing moves when it appears), with a Download button at its right that opens
  `https://github.com/yakbd/<repo>/releases/latest/download/<this installer's file name>` in the browser
  (ShellExecute "open" on that constant address, never one from the downloaded file or `YAKBD_UPDATE_URL`). The
  wizard goes on as without it, and the installer downloads and runs nothing itself. No check: in the uninstall wizard,
  with `/q*` (no wizard), in the elevated copy, when the installer was started with administrator rights (it opens no
  browser as administrator), with `YAKBD_NO_UPDATE_CHECK` set (any value but `0`), and in a development or rehearsal
  installer unless `YAKBD_UPDATE_URL` is set. Each run logs its outcome (`update check: …`). The layout installers
  never check anything (their program has no network code; a test keeps it so).
- **Files in use** (§12.2): the main button of the ready page first asks Restart Manager; when a program
  uses the files, a message box owned by the wizard (title "YAKBD Setup", warning icon, Retry and Cancel: the
  system's ids 4 and 2) says "Close YAKBD Editor to continue." with the programs, one per line. Retry asks again
  (and goes on when they are closed); Cancel leaves the wizard on the ready page. When the elevated copy still finds
  one (another account's program), the finish page shows its message and the exit code is 1603.
- **Control ids** (a contract with the guest checkers): 1 the main button, 2 Cancel, 3 Back; check boxes 101 editor,
  102 CLI, 103 PATH, 104 settings, 105 remove from PATH; texts 201 title, 202 what is installed, 203/204 the notes of
  the editor and CLI boxes, 205 the summary, 206 progress, 207 finish, 208 the update note; 4 its Download button;
  301 the progress bar.

Sources: Microsoft Learn (Enabling Visual Styles, IsDialogMessageW, WM_DPICHANGED, GetDpiForWindow) and, for
signatures and constants (ShellExecuteW among them), Microsoft's `windows` and `windows-sys` crates; CLEAN-ROOM.md lists
them.

### 12.6 Tested

The state table of `installer/toolsetup` (`table_test.go`): nothing, the CLI (with and without PATH, older, newer),
CLI + editor × both installers × `ADDLOCAL`, `REMOVE`, `ADDTOPATH`, `/x`, `/f` × x86, x64, arm64, each refusal
leaving the machine unchanged and each success followed by `/x` leaving nothing; the wizard's boxes as they start
give the command line's plan in every state; the words of the table above in each of its rows (`TestWizardWords`); rollbacks at each step of a first installation; the shortcut read-back;
the settings rules; the payload by `FuzzDecode`. Files in use (`TestFilesInUse`): an upgrade with the editor or
`yakbd.exe` in use, an uninstall and the editor's removal with the editor open each refuse with 1603 and leave the
machine unchanged, with the message naming the editor or the CLI; once closed, the same run succeeds; a first
installation asks nothing; when Restart Manager cannot tell, a file in use fails the run with nothing scheduled for
the restart.

Files in use on Windows 11 25H2 x64 (2026-12-01, installers built from this checkout, an editor build of the
editor's main branch): the installed editor's "Download and install" downloaded `yakbd-gui-setup.exe` from a
`release.json` served on 127.0.0.1 (download mark `ZoneId=3` present, no `.part` left), Install now closed the editor
and started the setup; with the editor opened again, the wizard's Install asked "Close YAKBD Editor to continue."
(Retry with the editor still open asked again), and after it was closed, Retry went on: exit 0, the new version
installed, no pending restart operation. `/f /quiet /norestart` and `/x /quiet /norestart` with the editor open: 1603,
"files in use: YAKBD Editor (process N)" in the log, nothing changed; closed: `/x` 0. The whole chain ran with
administrator rights (the test task is elevated), so the unelevated wizard with its permission prompt was not run.

Windows test: `go run ./tools/instbundle -guest w11suite -assets DIR [-version V] -o OUT` (the release draft's
files): the clean-machine checks of docs/release.md §3, a silent subset of the state table, and the wizard in 14
states, each read control by control and photographed; states 9 to 14 are the update note, against a `release.json`
the checker serves on 127.0.0.1 (newer, the same, never answering, the editor's, `YAKBD_NO_UPDATE_CHECK=1`, the
uninstall wizard). **Not yet run on Windows** as a whole when written. States 5 and 9 to 14 were run on Windows 11 x64 (2026-11-30, 100 %
scaling; 9 and 12 also at 150 %), with installers of version 0.4.0 built from this checkout: all passed, the note
appeared about 2 seconds after the window, Download opened the browser at the CLI installer's address.
The wizard window itself was driven on Windows 11 25H2 x64 (2026-11-29, commit bba7737, 100 % and 150 % scaling):
every page of yakbd-cli-setup.exe and yakbd-gui-setup.exe (a test editor payload) through install, change,
uninstall and cancel, 12 of 12 flows with the expected exit codes, and the look checked on screen grabs; the fallback font path (Windows without Segoe UI Variable) was
not run. The words (§12.5) on Windows 11 x64 (2026-12-13, the released `yakbd-gui-setup.exe` 0.12.1 over 0.12.0):
"Ready to upgrade" and Upgrade, with the editor unticked "Ready to change" and Change while the choose page kept
"Change YAKBD", "YAKBD was upgraded" after the run, and the same setup again "Ready to repair", Repair and "YAKBD was
repaired"; the CLI installer's "Ready to change" and "YAKBD was changed" for the editor's removal. The released
`yakbd-cli-setup.exe` 0.12.2 over the editor installer 0.12.1 (2026-12-13): the installed editor's box unticked
("Ready to change", the editor "will be removed"), ticked again (enabled, the CLI box locked on again, "Ready to
upgrade", the editor "stays as it is"), then Upgrade: "YAKBD was upgraded" and the editor still installed.

Windows test of the command line: `go run ./tools/clibundle -o DIR` writes the bundle (a layout installer and
`yakbd-cli-setup.exe`, three versions each, and `tools/clicheck`) that runs every switch combination of this contract
a deployment tool sends, in a disposable w11x64 guest; scenarios in its README. Its tool scenarios were written for
the earlier one-folder `yakbd-setup.exe` and only renamed since. They are to be brought to the new layout before the
bundle is run again.

**Verified on Windows** (2026-11-26, tool commit 3db00a5, Windows 11 x64, the layout installer and the earlier
`yakbd-setup.exe`): 24 of 24. Layout

installer: 1639, 1635, 1624, 1605, 1622, a quiet install with the entry values of §9, `/l*v` replaced and `/l*v+`
appended, 1618 with the mutex held, 1638 for the older version, 3010 for an upgrade with the layout file held open,
repairs through `ModifyPath` + `/quiet /norestart`, `REINSTALL=ALL` and `/fvomus`, uninstall through
`QuietUninstallString`, `/uninstall <other file of the product>`, `/X{code}`, 1619 for a foreign file, winget's
switches, `ENABLE=1`/`ENABLE=0`. `yakbd-setup.exe`: the x64 build into Program Files, `yakbd version` through the
machine Path in a new `cmd.exe`, 1638, 1618, repair, 3010 with `yakbd.exe` held, uninstall removing the Path entry,
`/x {code}`, 1605, 1639 for `INSTALLDIR=`. `/quiet` without `/norestart` with a file in use restarted Windows by
itself (log line before `InitiateShutdownW`, exit 1641), and the delayed replacement (through System32, fdfa2cc) had
landed after the restart. Run 1 (92877ac) had 23 of 24: `/bogus` without `/q` waited at the usage dialog (the
checker now sends `/quiet`), and the delayed replacement was registered through Sysnative (fixed by fdfa2cc).
Not run in the VM: 740 (the checker runs elevated), the full-UI dialogs, `/forcerestart`.

## 13. Examples (tested)

`installer/cmdline`'s test parses every row: the command line (split like Windows' argv, `"` quoting) and the
expected parse, or `exit <code>`. Result words: the action, then `op=`, `ui=`, `end`, `reboot=`, `prompt=`,
`log=`, `flags=`, `append`, `mode=`, `enable=`, `signin=`, `force`, `langid=`, `locale=`, `langsource=` for what differs from
the default.

| command line | result |
|---|---|
| `` | install |
| `/quiet /norestart` | install ui=none reboot=suppress |
| `/passive /norestart` | install ui=basic reboot=suppress prompt=suppress |
| `/log "C:\a b\x.log"` | install log=C:\a b\x.log flags=* |
| `/i /qn /l*v x.log` | install ui=none log=x.log flags=*v |
| `-I -QN -L*V+ x.log` | install ui=none log=x.log flags=*v append |
| `/l*vx! x.log` | install log=x.log flags=*vx |
| `/l x.log` | install log=x.log |
| `/package {01234567-89AB-CDEF-0123-456789ABCDEF} /quiet` | install op={01234567-89AB-CDEF-0123-456789ABCDEF} ui=none |
| `/x` | uninstall |
| `/x {01234567-89AB-CDEF-0123-456789ABCDEF} /quiet /norestart` | uninstall op={01234567-89AB-CDEF-0123-456789ABCDEF} ui=none reboot=suppress |
| `/X{01234567-89AB-CDEF-0123-456789ABCDEF}` | uninstall op={01234567-89AB-CDEF-0123-456789ABCDEF} |
| `/uninstall C:\x\kbdtst-setup.exe /passive` | uninstall op=C:\x\kbdtst-setup.exe ui=basic prompt=suppress |
| `/uninstall FORCE=1 /quiet` | uninstall ui=none force |
| `/f` | repair |
| `/fvomus {01234567-89AB-CDEF-0123-456789ABCDEF}` | repair op={01234567-89AB-CDEF-0123-456789ABCDEF} mode=vomus |
| `/famus{01234567-89AB-CDEF-0123-456789ABCDEF} /qb` | repair op={01234567-89AB-CDEF-0123-456789ABCDEF} ui=basic mode=amus |
| `/f {01234567-89AB-CDEF-0123-456789ABCDEF} /f /quiet /norestart` | repair op={01234567-89AB-CDEF-0123-456789ABCDEF} ui=none reboot=suppress |
| `/i REINSTALL=ALL REINSTALLMODE=vomus` | repair mode=vomus |
| `REMOVE=ALL /qn` | uninstall ui=none |
| `/qn+` | install ui=none end |
| `/qb+!` | install ui=basic end |
| `/qb!-` | install ui=basic |
| `/qr` | install ui=reduced |
| `/qf` | install |
| `/q` | install ui=none |
| `/forcerestart /qn` | install ui=none reboot=force |
| `/promptrestart` | install prompt=always |
| `REBOOT=ReallySuppress` | install reboot=suppress |
| `REBOOT=s` | install reboot=suppress |
| `REBOOT=Force` | install reboot=force |
| `REBOOT=Maybe` | install |
| `REBOOTPROMPT=S` | install prompt=suppress |
| `ENABLE=0 /quiet` | install ui=none enable=0 |
| `enable=1` | install enable=1 |
| `LANGID=0438 /quiet` | install ui=none langid=0438 |
| `langid=0c00` | install langid=0C00 |
| `/f LANGID=0407 /quiet` | repair ui=none langid=0407 |
| `LOCALE=qaa-Latn LANGSOURCE=keyboard` | install |
| `/elevated /qn LANGID=0C00 LOCALE=qaa-Latn LANGSOURCE=keyboard` | install ui=none langid=0C00 locale=qaa-Latn langsource=keyboard |
| `SIGNIN=1 /quiet /norestart` | install ui=none reboot=suppress signin=1 |
| `/f SIGNIN=0 /quiet` | repair ui=none signin=0 |
| `/x signin=1` | uninstall signin=1 |
| `ALLUSERS=1 MSIRESTARTMANAGERCONTROL=Disable MSIFASTINSTALL=7` | install |
| `ALLUSERS=2` | install |
| `ADDLOCAL=ALL` | install |
| `/?` | help |
| `/help` | help |
| `/quiet /qf` | install |
| `/x /i` | exit 1639 |
| `/f /x` | exit 1639 |
| `/x REINSTALL=ALL` | exit 1639 |
| `/fz` | exit 1639 |
| `/qb+-` | exit 1639 |
| `/qn-` | exit 1639 |
| `/qr+` | exit 1639 |
| `/qx` | exit 1639 |
| `/l*q x.log` | exit 1639 |
| `/log` | exit 1639 |
| `/l*v` | exit 1639 |
| `/norestart /forcerestart` | exit 1639 |
| `/norestart REBOOT=Force` | exit 1639 |
| `/quiet /promptrestart` | exit 1639 |
| `/a` | exit 1639 |
| `/ju` | exit 1639 |
| `/n {01234567-89AB-CDEF-0123-456789ABCDEF}` | exit 1639 |
| `/y x.dll` | exit 1639 |
| `/m mif` | exit 1639 |
| `/p patch.msp` | exit 1635 |
| `/update patch.msp` | exit 1635 |
| `PATCH=x.msp` | exit 1635 |
| `MSIPATCHREMOVE={01234567-89AB-CDEF-0123-456789ABCDEF}` | exit 1635 |
| `/t x.mst` | exit 1624 |
| `TRANSFORMS=x.mst` | exit 1624 |
| `ALLUSERS=""` | exit 1639 |
| `ALLUSERS=2 MSIINSTALLPERUSER=1` | exit 1639 |
| `ALLUSERS=3` | exit 1639 |
| `ENABLE=yes` | exit 1639 |
| `LANGID=xyz` | exit 1639 |
| `LANGID=12` | exit 1639 |
| `/elevated LANGSOURCE=registry` | exit 1639 |
| `SIGNIN=2` | exit 1639 |
| `REINSTALL=Feature1` | exit 1639 |
| `REINSTALLMODE=vomusz` | exit 1639 |
| `REMOVE=Feature1` | exit 1639 |
| `TARGETDIR=C:\x` | exit 1639 |
| `INSTALLDIR=C:\x` | exit 1639 |
| `/install` | exit 1639 |
| `/silent` | exit 1639 |
| `/s` | exit 1639 |
| `/repair` | exit 1639 |
| `/enable` | exit 1639 |
| `/force` | exit 1639 |
| `stray` | exit 1639 |
| `/x a.exe b.exe` | exit 1639 |

## 14. Our choices (not stated by the sources)

1. `-` accepted like `/` (§1).
2. Operands optional; operand rules (§1).
3. `/f` letters: one full repair for every combination (§2); properties honoured with `/f` (§3).
4. Unknown properties accepted and logged; the install-location properties refused (§3).
5. 740 for "no UI, not elevated" (§4); 0 for an enabling skipped by design, 1603 for an enabling that failed.
6. 1602 for a declined elevation prompt (§4).
7. Conflicting restart options refused (§2); no `SHUTDOWN_FORCE_OTHERS` (§5). The YAKBD installers ask to close
   programs that use their files and, without the wizard, refuse with 1603 instead of shutting them down (§12.2).
8. Versions compared by three fields and a downgrade refused on every run (§6).
9. One log level; default log under a fixed name (§7).
10. Our own mutex, `_MSIExecute` not used (§8).
11. `NoModify`/`NoRepair`/`WindowsInstaller` not written; `DisplayIcon` written (§9).
