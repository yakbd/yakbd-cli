# Clean-room record

This file says where the content of this repository came from, so that anyone can check that it was written from
public sources and measurements only.

Every fact about Windows keyboard-layout DLLs, Windows' keyboard behaviour, layout installation and the `.klc`
format comes from one clean reference specification: the **YAKBD reference specification, revision 10** (frozen
2026-11-21). It was written from public documents and from black-box measurements of Windows and of Microsoft
Keyboard Layout Creator (MSKLC) 1.4 in disposable virtual machines; every rule in it is tagged with its public
source or with the test that repeats it. The authors of this repository worked from the frozen revision only,
under its clean-room rules. The reference specification is not public. Citations such as "dll §4.2", "inst §10",
"wb" or "OBS D9" name its sections (the last its MSKLC observations: what MSKLC's own tools
were seen to do, from the outside); they record where a fact came from, and publishing the reference
specification is a separate decision. Its owner relicensed it, including its test inputs, to MIT-0 for use in the
yakbd repositories on 2026-11-22.

## Specification used

| item | value |
|---|---|
| specification | the YAKBD reference specification (not public), revision 10 (frozen 2026-11-21) |
| tree hash of `spec/` | `24fb0165bc1ef4c96c0b45c2859a933a9bd39e95` |
| tree hash of its MSKLC observations | `bb4ea4cea00d74aff890e8b27c5ef73d1fb39fe1` |
| tree hash of its notes on public sources | `0bb60d45d5fe5ee0294d26f1e9ba397056f06a22` |
| its MSKLC observations read | **yes**: `README.md`, `NOTICE`, `dll-format.md` (whole), `klc-format.md` (K17 to K28, K33, K34, K44, K45 and the entry list), `tests/klc-format/README.md` and `expected.txt`, `tests/dll-format/README.md`, and the `.klc` inputs of `tests/dll-format/`, `tests/klc-format/`, `tests/vm/kbdtst.klc` and `tests/vm/wbt1.klc` |
| its notes on public sources read | **seen only through search hits** (lines matching "scan code" in its three files); no entry was used as a source |

## Instructions, notes and history

The written instructions each author worked from, the owner decisions given during the work, and the development
notes are kept in the private prototype repository. Commit hashes in this record name commits of that private
history, which the public history does not contain.

## CLDR files

The CLDR release-49 files (`testdata/third_party/cldr-release-49/`, `format/cldr/import/`) were copied unchanged
from the spec repository's `testdata/third_party/`, whose README records them as unmodified copies of
https://github.com/unicode-org/cldr/tree/release-49/keyboards fetched 2026-11-22. The CLDR reader and writer were
written by a second author under the same rules; it fetched nothing from the web and read only the
two yakbd repositories and the reference specification.

2026-11-26: the release list of https://github.com/unicode-org/cldr (GitHub API, releases and
`release-*` tags: `release-49` is the newest release) and the ten further keyboard and test files of `keyboards/3.0`
and `keyboards/test` at that tag were fetched from raw.githubusercontent.com, unchanged; the LDML keyboard and test
formats were read only as the spec repo's `coverage/cldr-keyboard3.md` describes them. Neither the reference specification's MSKLC
observations nor its notes on public sources were read.

## Verification

Every check the repository relies on is a Go test (the tool's own DLL reader, the standard library's `debug/pe`,
golden files). History only: during development the built DLLs were cross-checked once, as black boxes, with the
reference spec's table reader, an external PE-parsing library and `objdump -p`, and the 32-entry Windows-1252 table
of `format/klc/encoding.go` once with an external codec; all agreed. None of these is part of the repository or
its procedures. The WHATWG index cited for Windows-1252 was not fetched.

## What the implementer read

- The reference specification at the tag above, and no private material of its authors.
- The `.kbl.json` specification (yakbd/kbl-spec, up to commit e2a0b7b): SPEC.md, the schema,
  `targets/windows.md`, Table A, `coverage/windows.md`, `coverage/cldr-keyboard3.md`, DECISIONS.md,
  its triage of the tool's notes, the examples and its CLDR test fixtures.
- Public pages: the CLDR keyboard specification (UTS #35 Part 7) and CLDR's `keyboards/` folder, Microsoft Learn
  "About Keyboard Input" (scan-code table) and "Virtual-Key Codes", the public PE
  format specification and the resource-format pages cited in the source, the Go documentation, the CC0 legal
  code.
- No Windows SDK or WDK header (including `kbd.h`), no leaked source, no Wine or ReactOS source, no decompiled or
  disassembled code of any Microsoft program.

Facts that the specification lacks are not filled in from memory of Windows internals: they are asked in
the spec repository's `OPEN-QUESTIONS.md` with the behaviour the tool chose, and answered in its `DECISIONS.md`.

## The installer (2026-11-22)

Written from the same specification tag. Read: `spec/installation/README.md` (whole; the rules used are §1 to §6
and §10, with §7 and §8 for the requirements they state), the written instructions and the kbl spec's
`targets/windows.md` §2 and §9 and its schema's `registration`. the MSKLC observations and the notes on public sources were
**not** read; OBS pointers in the installation text were not followed.

Public pages read on 2026-11-22 for facts the reference spec does not hold (facts only, own words):

- https://learn.microsoft.com/en-us/windows/win32/msi/uninstall-registry-key : the Uninstall key and its value
  names (`DisplayName`, `DisplayVersion`, `Publisher`, `InstallLocation`, `UninstallString`, `EstimatedSize`).
- https://learn.microsoft.com/en-us/windows/win32/winprog64/shared-registry-keys : `HKLM\SOFTWARE` is redirected
  for 32-bit processes, `HKLM\SYSTEM` shared.
- https://learn.microsoft.com/en-us/windows/win32/winprog64/file-system-redirector : the `Sysnative` alias.
- The names, prototypes and constants of the general Win32 functions the installer program calls (registry,
  files, `MoveFileExW`, tokens, `ShellExecuteExW` with `runas`, `MessageBoxW`, `SHGetKnownFolderPath`,
  `GetKeyboardLayoutList`) as Microsoft Learn documents them. The keyboard-layout functions and their flags
  (`InstallLayoutOrTip`, `InstallLayoutOrTipUserReg`, `ILOT_UNINSTALL`) are taken from the reference spec (inst §4.3).
- Go documentation (`syscall`, `debug/pe`, `embed`, `go build` flags).

## ARM64X builds and the Windows on ARM runner (2026-11-22)

Written from the same specification tag. Read: `spec/dll-format/README.md` §1.4, §1.7, §9.1 ("ARM64"), §11 item 9;
`spec/installation/README.md` §2.4; `spec/installation/tests/vm/arm64/README.md` (procedure, "Traps", results);
`spec/windows-behaviour/README.md` §11 (right Shift and KLLF_LRM_RLM). the MSKLC observations and the notes on public sources
were **not** read in this round. Also the kbl spec's `targets/windows-vm-tests.md` (VM-4) and `targets/windows.md` §3.

Public sources for the ARM64X file format (facts only, own words; `docs/arm64x.md` cites each fact):

- Microsoft Learn, read 2026-11-22: "Arm64X PE Files" (https://learn.microsoft.com/en-us/windows/arm/arm64x-pe),
  "Understanding Arm64EC ABI and assembly code" (https://learn.microsoft.com/en-us/windows/arm/arm64ec-abi), the
  "PE Format" page (load configuration layout).
- The LLVM project (Apache-2.0 with LLVM exception), a sparse clone of https://github.com/llvm/llvm-project at
  commit f1afebcbe1c627a3a18d7b3a7b3fce4baff45223 (2026-11-22) (a local copy). Read for structure layouts and encodings only: `llvm/include/llvm/Object/COFF.h`,
  `llvm/include/llvm/BinaryFormat/COFF.h`, `llvm/lib/Object/COFFObjectFile.cpp` (the ARM64X and CHPE parts),
  `lld/COFF/Chunks.cpp`, `lld/COFF/Chunks.h`, `lld/COFF/Writer.cpp` (hybrid images, load configurations, dynamic
  relocations, code map), and the lld tests `arm64x-export.test`, `arm64ec-entry-thunk.s`,
  `Inputs/loadconfig-arm64ec.s`, `Inputs/loadconfig-arm64.s`. No LLVM code was copied into this repository.
- Released LLVM tools: llvm-mingw 20261104 (LLD 23.1.5; https://github.com/mstorsjo/llvm-mingw/releases/tag/20261104,
  `llvm-mingw-20261104-ucrt-ubuntu-22.04-x86_64.tar.xz`) (a local copy). Used to assemble and link
  two small ARM64X DLLs from assembly written for this purpose with no runtime library (not in this repository:
  `native.s`, `ec.s`, `x64.s`), and to dump them and the tool's own ARM64X files with `llvm-readobj` and
  `llvm-objdump` while developing. These LLVM-made files are a comparison only: none is a test fixture, and every
  check the repository relies on is a Go test with the tool's own reader (`pe/arm64x.go`).
- the spec repository's `targets/windows-install.md`, the triage of the installer notes and D46 to D57 at
  commit 40b1e6b, and D61, D62 at 027a7fc; the installer follows them.
- https://learn.microsoft.com/en-us/windows/security/application-security/application-control/user-account-control/how-it-works
  and `.../settings-and-configuration`: UAC's installer detection policy and its defaults.
- RFC 9562 (UUID version 5, and its appendix A.4 test vector) for rule `productCode`.
- `WTSQuerySessionInformationW` (session user and domain) as Microsoft Learn documents it.
## DLL import (2026-11-22)

Written from the reference specification, revision 10 (`spec/dll-format/README.md` whole; its MSKLC observations (`dll-format.md`) D8 to D29 and its summary, for the shapes of files other tools write), the kbl specification
(coverage/windows.md, targets/windows.md) and the written instructions of that work. The descriptor
shapes other compilers emit (jump thunks, frame-pointer prologue, `mov rax, imm64`) are general x86 instruction
encodings, not taken from any Microsoft or third-party layout file. Test fixtures are only DLLs the tool builds
and DLLs the tests construct (`convert/dllkbl/foreign_test.go`, a second encoder written for the tests); no
Microsoft-built or MSKLC-built DLL was read, copied or used. Windows' own layout files are read only inside the
disposable guest of the import bundle (`tools/importbundle`), and only counts leave it.

## Installer hardening (2026-11-22)

Written from the reference specification, revision 10 (`spec/installation/README.md` §2.4, §3, §4, §5, §7, §10 and
§11 T7, T13) and the spec repository's `targets/windows-install.md` at commit 006c4d3. its MSKLC observations (`installation.md`) I15 to I20 were read (the shape of `User Profile`, `Preload`/`Substitutes` and the CTF profile
entry that holds the HKL, I19), as the installation text points to them; nothing else of the MSKLC observations and
nothing of the notes on public sources. The shape check reuses the tool's own readers (`target/windows`, `pe`); no other
source was used.

## Unicode normalisation (2026-11-25)

`internal/unicode/norm` (NFD, NFC) is written from UAX #15 (https://www.unicode.org/reports/tr15/, the
composition and decomposition algorithms and their definitions) and the Hangul algorithm of the Unicode core
specification section 3.12; its tables are generated by `tools/genucd` from the Unicode 18.0.0 UCD files
`UnicodeData.txt` and `DerivedNormalizationProps.txt` (UAX #44 for their format), and it is tested against the
release's `NormalizationTest.txt`. The UCD files were fetched from https://www.unicode.org/Public/18.0.0/ucd/ into a local folder. No other normalisation library (including `golang.org/x/text`) was
read or used; the version follows CLDR release-49 (its release note: Unicode 18). Nothing of the reference
specification's MSKLC observations or the notes on public sources was read for this work.

## Installer for real users (2026-11-25)

Written from the reference specification, revision 10 (`spec/installation/README.md` §4.3 "over the shoulder", §5,
§7, §10 and its `tests/vm` READMEs for methods) and the spec repository's `targets/windows-install.md` at 9f2de64.
the MSKLC observations (`installation.md`) I10 to I45 were skimmed for anything on the elevation prompt (nothing beyond
I42/I45); nothing of the notes on public sources. Public Microsoft pages, read 2026-11-25:
- https://learn.microsoft.com/en-us/windows/win32/sbscs/application-manifests (requestedExecutionLevel values,
  supportedOS ids, dpiAware/dpiAwareness, Common Controls dependency, namespaces);
- https://learn.microsoft.com/en-us/windows/security/application-security/application-control/user-account-control/how-it-works
  (consent and credential prompts, secure desktop, unsigned programs) and `.../settings-and-configuration`
  (policy registry values `ConsentPromptBehaviorAdmin`, `ConsentPromptBehaviorUser`, `EnableInstallerDetection`,
  `PromptOnSecureDesktop` and their defaults);
- https://learn.microsoft.com/en-us/cpp/security/how-user-account-control-uac-affects-your-application and the
  archived policy page "User Account Control: Detect application installations and prompt for elevation" (neither
  says whether a manifest's level turns installer detection off: left to a VM test);
- the PE format page (section table, resource directory), resource types, VS_VERSIONINFO / VS_FIXEDFILEINFO and the
  icon resource pages (GRPICONDIR) on learn.microsoft.com. The icon is drawn by `installer/exeres`' own code.
## MSKLC comparison (2026-11-25)

Written from the reference specification, revision 10: the MSKLC observations (`README.md`), `dll-format.md` (whole),
`windows-behaviour.md` W1 to W6, `klc-format.md` K13 to K16 and the tables of its first part,
`installation.md` I40 to I43, `tests/vm/README.md`, `tests/vm/wb-t1.ps1` (how kbdutool is run: switches, folder,
input encoding), `tests/dll-format/README.md`, `tests/klc-format/README.md`, `tests/vm/arm64/README.md`; and
the spec repository's `coverage/windows.md` §7, §10, §11 at 9f2de64. Public pages: the MSKLC 1.4 page of Microsoft's
download centre (https://www.microsoft.com/en-us/download/details.aspx?id=102134: file name and URL only) and
KbdEdit's site (https://kbdedit.com/demo.html, https://www.kbdedit.com/manual/editions.html; local copies kept), read 2026-11-25 to decide whether a free edition
can build layouts (docs/dll-import.md §6.4). MSKLC was not run, installed or downloaded by the author; no MSKLC-
or Microsoft-built file was read. The MSKLC-shaped test files are written by the tests' own encoder from the
observations' descriptions.

## The msiexec-compatible installer command line and the tool installer (2026-11-26)

Written from public Microsoft documentation only, read 2026-11-26 (each page listed with what it gave in
`docs/installer-cli.md` §0): the Windows Installer pages Command-Line Options, Standard Installer Command-Line
Options, MsiExec.exe and InstMsi.exe error messages (`/msi/error-codes`), REBOOT, System Reboots,
MSIRESTARTMANAGERCONTROL, _MSIExecute Mutex, MsiLogging, Normal Logging, Logging (policy), Windows Installer
Logging, ALLUSERS, REINSTALL, REINSTALLMODE, Applying Small Updates by Reinstalling the Product, Major Upgrades,
Minor Upgrades, Small Updates, Preventing an Old Package from Installing Over a Newer Version, Uninstall Registry
Key, ARPNOMODIFY, ARPNOREPAIR, ARPNOREMOVE; the system error code pages (500–999, 1000–1299, 1300–1699,
1700–3999); InitiateShutdownW and System Shutdown Reason Codes; Environment Variables, WM_SETTINGCHANGE, WOW64
Implementation Details; winget's "Create your package manifest" and "uninstall command" pages; Intune "Add a Win32
app"; Configuration Manager "Create applications". Public repositories: microsoft/winget-pkgs
`doc/manifest/schema/1.12.0/installer.md`, and microsoft/winget-cli at master (2026-11-26) `ManifestCommon.cpp`,
`UninstallFlow.cpp`, `RepairFlow.cpp`, `ARPHelper.cpp`, read for which switches, return codes and uninstall-entry
values winget uses (facts only, no code copied). Nothing of the reference specification's MSKLC observations or
the notes on public sources was read for this work.

## AGENTS.md files (2026-11-26)

`AGENTS.md` files written from this repository, the kbl spec repository (`SPEC.md` opening, `README.md`,
`STATUS.md`, `OPEN-QUESTIONS.md` heading) and two public agent-instruction skills: Microsoft's `wiki-agents-md`
(https://github.com/microsoft/skills, deep-wiki plugin) and mblode's `agents-md`
(https://github.com/mblode/agent-skills). No text of the reference specification was read beyond its folder
names; nothing of the MSKLC observations or the notes on public sources. To check `tools/genucd`, `UnicodeData.txt` and
`DerivedNormalizationProps.txt` were fetched again from https://www.unicode.org/Public/18.0.0/ucd/; their SHA-256
match the header of `internal/unicode/norm/tables.go`, and the regenerated file was identical.

## Sign-in screen and new users (2026-11-26)

Rules from the kbl spec repository at 737e1a7 (`targets/windows-install.md` §7.1, §9, §10; D87; VM-18 to VM-23)
and the reference specification, revision 10: `spec/installation/README.md` §4.2, §4.3 (`InstallLayoutOrTipUserReg`
measured), §4.7, §10, §11 T8, and `spec/installation/tests/vm/README.md` (the T8 results). Nothing of
the MSKLC observations or the notes on public sources was read. Public Microsoft Learn pages, read 2026-11-26, facts only:
RegLoadKeyW (https://learn.microsoft.com/en-us/windows/win32/api/winreg/nf-winreg-regloadkeyw: HKEY_USERS, both
privileges, the file is created when missing), RegUnLoadKeyW (.../nf-winreg-regunloadkeyw), RegLoadAppKeyW
(.../nf-winreg-regloadappkeyw: read and not used, it needs one security descriptor for every key of the hive; the
checker instead loads a copy of the Default profile with RegLoadKeyW, so the original file is never written), GetDefaultUserProfileDirectoryW
(https://learn.microsoft.com/en-us/windows/win32/api/userenv/nf-userenv-getdefaultuserprofiledirectoryw: size in
characters with the terminating null, NULL buffer gives the size), AdjustTokenPrivileges
(https://learn.microsoft.com/en-us/windows/win32/api/securitybaseapi/nf-securitybaseapi-adjusttokenprivileges:
ERROR_NOT_ALL_ASSIGNED on success when the token lacks a privilege), Privilege Constants
(https://learn.microsoft.com/en-us/windows/win32/secauthz/privilege-constants: SeBackupPrivilege,
SeRestorePrivilege).

## Fuzzing (2026-11-26)

Fuzz targets and fixes written from this repository, the kbl spec repository's schema copy (Vk pattern, touch
layer and locale rules) and the reference specification, revision 10: `spec/klc-format/README.md` §4.6 (cell
grammar; surrogate values only in LIGATURE lines). Nothing of the MSKLC observations or the notes on public sources was read.
Public: the Go documentation of `testing` fuzzing (`go help testflag`: `-fuzz`, `-fuzztime`, `-fuzzminimizetime`,
`-parallel`) and of `runtime/metrics` (`/gc/heap/allocs:bytes`). That CLDR's keyboard3 `<layers>` holds one or
more `<layer>` is the schema's `minItems: 1` here, not a reading of the DTD.

## Sign-in screen per D97 (2026-11-26)

kbl spec b893f2e (D97, §7.1, §9, Q14); Microsoft Learn: LCIDToLocaleName
(https://learn.microsoft.com/en-us/windows/win32/api/winnls/nf-winnls-lcidtolocalename), ResolveLocaleName
(.../nf-winnls-resolvelocalename), and for the host driver Hyper-V WMI: Msvm_SyntheticMouse, its SetAbsolutePosition
(pixels) and ClickButton (1-based), GetVirtualSystemThumbnailImage (raw RGB 565)
(https://learn.microsoft.com/en-us/windows/win32/hyperv_v2/msvm-syntheticmouse and the method pages beside it).

## Release pipeline and DLL planting (2026-11-27)

Nothing of the reference specification was needed; its MSKLC observation and public source folders were not
read. Public sources, read 2026-11-27:
- Microsoft Learn, Dynamic-link library search order
  (https://learn.microsoft.com/en-us/windows/win32/dlls/dynamic-link-library-search-order): the application's
  folder is searched after Known DLLs and before the system folder; dependents are searched for by module name.
- Microsoft Learn, SetDefaultDllDirectories
  (https://learn.microsoft.com/en-us/windows/win32/api/libloaderapi/nf-libloaderapi-setdefaultdlldirectories):
  signature, `LOAD_LIBRARY_SEARCH_SYSTEM32` = 0x800, used for loads without search flags and for dependents of a
  DLL loaded by full path, Windows 8 and later.
- Go source (`syscall/dll_windows.go` `LoadDLL`, `internal/syscall/windows/sysdll`, `syscall/zsyscall_windows.go`):
  the DLL names Go's `syscall` package loads from System32 only.
- PE Format (already listed): import directory, import lookup and address tables, hint/name entries, the
  AddressOfEntryPoint field, for the marker DLL of `tools/instbundle/plant.go`; the x86 instruction encodings of its
  entry point are standard IA-32 encodings (ModRM/SIB), written by hand.
- SignPath: https://github.com/signpath/github-action-submit-signing-request (`action.yml` inputs, tag v3).
- GitHub Docs: artifact attestations (permissions `id-token`/`attestations: write`, `gh attestation verify -R`),
  managing releases; https://github.com/actions/attest-build-provenance (tag v4).

## Public documentation for the 0.1 preview (2026-11-27)

The README, the MSKLC migration page, the layout-recovery page, the Windows security prompts page and the code
signing policy were written from this repository, the spec repository, and the reference specification's
`spec/installation/README.md` §3, §7 M1 to M8 and T12, and `spec/installation/tests/vm/README.md` (T12). Neither
its MSKLC observations nor its notes on public sources were opened. Public sources, read 2026-11-27, facts only:
SignPath Foundation's terms (https://signpath.org/terms); Microsoft's pages on Smart App Control (support FAQ,
overview, and its code-signing guidance), SmartScreen reputation, User Account Control, and the `Unblock-File`,
`Get-FileHash` and `Get-AuthenticodeSignature` cmdlets and SignTool.

## Extra payload of yakbd-setup.exe and the report file (2026-11-27)

The extra payload (docs/installer-cli.md §12.1) uses only facts §12 already used: files written into the install
folder, delayed replacement and deletion at restart, the uninstall entry. The reference specification (revision 10)
was searched for facts on Start-menu shortcuts and shortcut files: its specification documents have none, and the
only matches, three lines of its notes on public sources, are about the Ctrl shortcuts a layout's virtual keys
trigger, not about shortcut files; nothing was taken, and no shortcut is made. The report file
(docs/report-file.md) locates entries by JSON Pointer, RFC 6901 (https://www.rfc-editor.org/rfc/rfc6901: the
`/` syntax and the `~0`/`~1` escapes, which the schema validator already used). The release workflow's `--latest`
publish step is from the GitHub CLI's own help (`gh release create --help`, `gh release edit --help`).

## Start-menu shortcuts of yakbd-setup.exe (2026-11-27)

The reference specification has no facts on shortcut files (see the entry above), so docs/installer-cli.md §12.2
and `installer/winhost/shortcut_windows.go` rest on public sources only, read 2026-11-27, facts only:
- Microsoft Learn: "Shell Links" (https://learn.microsoft.com/en-us/windows/win32/shell/links: a shortcut is made
  with CoCreateInstance of CLSID_ShellLink in process for IShellLink, its Set methods, then QueryInterface for
  IPersistFile and Save; COM must be initialized first; the shortcut's name is its file name, `.lnk`);
  IShellLinkW (https://learn.microsoft.com/en-us/windows/win32/api/shobjidl_core/nn-shobjidl_core-ishelllinkw) and
  IShellLinkW::SetIconLocation (`.../nf-shobjidl_core-ishelllinkw-seticonlocation`) and GetPath
  (`.../nf-shobjidl_core-ishelllinkw-getpath`: flags, MAX_PATH, S_FALSE for no path); IPersistFile::Load
  (https://learn.microsoft.com/en-us/windows/win32/api/objidl/nf-objidl-ipersistfile-load); IPersistFile::Save
  (https://learn.microsoft.com/en-us/windows/win32/api/objidl/nf-objidl-ipersistfile-save: absolute path,
  fRemember); CoInitializeEx (https://learn.microsoft.com/en-us/windows/win32/api/combaseapi/nf-combaseapi-coinitializeex:
  S_FALSE, RPC_E_CHANGED_MODE, balancing CoUninitialize); CoCreateInstance
  (https://learn.microsoft.com/en-us/windows/win32/api/combaseapi/nf-combaseapi-cocreateinstance); SHGetKnownFolderPath
  (https://learn.microsoft.com/en-us/windows/win32/api/shlobj_core/nf-shlobj_core-shgetknownfolderpath: flags 0,
  CoTaskMemFree in every case); KNOWNFOLDERID (https://learn.microsoft.com/en-us/windows/win32/shell/knownfolderid:
  FOLDERID_CommonPrograms, its GUID and default path); Application User Model IDs
  (https://learn.microsoft.com/en-us/windows/win32/shell/appids: optional, set through IPropertyStore; not used).
- Learn lists an interface's methods by name, not in the order of its method table, and does not give the ids of
  CLSID_ShellLink, IID_IShellLinkW and IID_IPersistFile. Those ids and the method order of IUnknown, IShellLinkW,
  IPersist and IPersistFile are from Microsoft's own generated Rust bindings: the `windows` crate 0.61.3
  (`src/Windows/Win32/UI/Shell/mod.rs`: `IShellLinkW_Vtbl`, `define_interface!(IShellLinkW, ...)`, `ShellLink`;
  `src/Windows/Win32/System/Com/mod.rs`: `IPersist_Vtbl`, `IPersistFile_Vtbl`, `define_interface!(IPersistFile, ...)`,
  `CLSCTX_INPROC_SERVER`, `COINIT_APARTMENTTHREADED`, `COINIT_DISABLE_OLE1DDE`, `STGM_READ`; `Foundation`:
  `MAX_PATH`) and `windows-core` 0.61.2
  (`src/unknown.rs`: `IUnknown_Vtbl`), downloaded from crates.io (MIT OR Apache-2.0; NOTICE §1). Only those ids,
  positions and constants were taken; no code.
- Go: the standard library's `syscall` package (`SyscallN`, and `LazyProc.Call`'s `//go:uintptrescapes`, the
  pattern `comCall` follows) and `runtime.LockOSThread`, from general knowledge of Go, no page read for them.

## Release archives and the universal macOS binary (2026-11-27)

`tools/release/macho.go` writes the universal ("fat") Mach-O layout as Go's own reader expects it: Go 1.26.8
`src/debug/macho/fat.go` (`NewFatFile`, `FatArchHeader`: big-endian magic `MagicFat`, slice count, five uint32
fields per slice), read 2026-11-27. The 16 KiB slice alignment is our choice; that the result is accepted by
Apple's tools and runs was measured on a GitHub `macos-15` arm64 runner, release workflow run 46021005907
(rehearsal) and 46021784416 (0.1.0-preview.3): `lipo -archs`/`-verify_arch` name both slices, `codesign --verify`
accepts the arm64 slice (the Go linker's ad-hoc signature, kept unchanged in the slice), and `yakbd version` ran.
The tar and gzip archives use Go's `archive/tar` and `compress/gzip` only.

## The two YAKBD installers and their wizard (2026-11-27)

The components, the decisions, the earlier layout's takeover and the settings rules (docs/installer-cli.md §12) use
only facts the earlier installer already used (files, delayed replacement, the uninstall entry, the machine PATH),
the shortcut facts above, and the earlier installer's own record and the three published installers' payloads
(read with this repository's reader). Public sources read 2026-11-27, facts only:
- Microsoft Learn: Enabling Visual Styles (https://learn.microsoft.com/en-us/windows/win32/controls/cookbook-overview:
  the Common Controls 6 manifest dependency, which the installers' manifest already had); IsDialogMessageW
  (https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-isdialogmessagew: keyboard selection in any
  window with controls, DM_GETDEFID); WM_DPICHANGED (https://learn.microsoft.com/en-us/windows/win32/hidpi/wm-dpichanged:
  the suggested rectangle, SetWindowPos, scaling by DPI/96); GetDpiForWindow
  (https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getdpiforwindow: Windows 10 1607 and later,
  so the wizard falls back to 96 DPI before it); RegDeleteTreeW
  (https://learn.microsoft.com/en-us/windows/win32/api/winreg/nf-winreg-regdeletetreew: subkeys and values of the
  named key; whether the key itself goes is not said, so RegDeleteKeyW follows and a missing key counts as done);
  semantic version precedence, https://semver.org §11.
- The other functions the wizard and the settings removal call (window class and window creation, the message
  loop, control messages, fonts, InitCommonControlsEx, AdjustWindowRectEx(ForDpi), SystemParametersInfoW,
  RtlMoveMemory, RegOpenKeyExW, RegQueryInfoKeyW, RegDeleteKeyW): their signatures, the constants' values (DC_HASDEFID
  among them) and the structures' field order from Microsoft's `windows` crate 0.61.3 (already downloaded for the
  shortcut work; NOTICE §1); their Learn pages were not read for this work. No code was taken.
- Go documentation: `compress/flate` (DEFLATE, RFC 1951) for the payload's compression.
- The icon: the .ico file layout (ICONDIR, ICONDIRENTRY) from Microsoft Learn's archived article "Icons"
  (https://learn.microsoft.com/en-us/previous-versions/ms997538(v=msdn.10), read 2026-11-27), which also says
  LoadImage loads an icon of a given size from an EXE; the icon itself is the project's own drawing (yakbd-gui,
  MIT-0). LoadImageW, GetSystemMetrics and their constants: the `windows` crate.

### The wizard's look (2026-11-29)

Public sources read 2026-11-29, facts only:
- Microsoft Learn: Typography in Windows
  (https://learn.microsoft.com/en-us/windows/apps/design/signature-experiences/typography: Segoe UI Variable is the
  Windows 11 system font; the type ramp, body 14/20 px "Text", subtitle 20/28 px "Display semibold"; regular for
  text, semibold for titles); WM_CTLCOLORSTATIC (https://learn.microsoft.com/en-us/windows/win32/controls/wm-ctlcolorstatic:
  the parent sets the text and background colours on the DC and returns the background brush; a system brush from
  GetSysColorBrush needs no freeing); GetTextFaceW (https://learn.microsoft.com/en-us/windows/win32/api/wingdi/nf-wingdi-gettextfacew:
  the face name of the font selected into a DC); DrawThemeParentBackground
  (https://learn.microsoft.com/en-us/windows/win32/api/uxtheme/nf-uxtheme-drawthemeparentbackground: themed controls
  draws the part of a parent that a partly transparent child control covers).
- Signatures, constants (WM_ERASEBKGND, WM_PRINTCLIENT, WM_CTLCOLORBTN, WM_CTLCOLORSTATIC, WM_SYSCOLORCHANGE, the
  COLOR_* indexes, SPI_GETNONCLIENTMETRICS, SPI_GETHIGHCONTRAST, HCF_HIGHCONTRASTON) and the field order of
  NONCLIENTMETRICSW, LOGFONTW and HIGHCONTRASTW: Microsoft's `windows-sys` crate 0.61.2 (NOTICE).
- Measured on a Windows 11 25H2 guest (our own test program): GDI lists Segoe UI Variable as the families "Segoe UI
  Variable Text", "Display" and "Small" (regular and bold) plus separate light, semilight and semibold families; a font
  asked for as "Segoe UI Variable Display" at weight 600 draws the semibold; a missing face is substituted (Arial for
  "Segoe UI Variable") and GetTextFaceW then names the substitute; the message font is Segoe UI, 9 pt; with the page and
  band painted on WM_ERASEBKGND and WM_PRINTCLIENT and the WM_CTLCOLORSTATIC and WM_CTLCOLORBTN brushes set, check
  boxes, texts and push buttons show no seams at 100 and 150 %; the wizard keeps its light look in dark app mode.

## macOS

### The macOS layout check (2026-11-28)

`tools/macos-check/` (test layouts, bundles, `check.swift`, `run.sh`) and `.github/workflows/macos-layout-check.yml`
are our own text and code. The two test layouts were written for this check, and no layout was copied. Public
sources read 2026-11-28, facts only:
- Apple Technical Note TN2056, "Installing and using keyboard layouts"
  (https://developer.apple.com/library/archive/technotes/tn2056/_index.html, Apple's archived documentation): the
  `.keylayout` elements and attributes (`keyboard` group/id/name/maxout, `layouts`, `modifierMap`/`keyMapSelect`/
  `modifier` and its key words with `?`, later matches winning, `keyMapSet`/`keyMap`/`key`, `actions`/`when`,
  `terminators`), numeric entities for C0 controls, group 126 and negative ids for Unicode layouts, the install
  folders and the bundle shape, and the advice to sign out after installing.
- Kiimo (https://github.com/Manoonchai/kiimo, MIT), `generator/generateMacBundle.ts` and one generated
  `output/*/*.bundle/Contents/info.plist`: the `Info.plist` keys of a layout bundle (`KLInfo_<layout name>` holding
  `TISInputSourceID` and `TISIntendedLanguage`), a source id that extends the bundle id, and `Resources/` holding
  the `.keylayout`. Only key names were taken; no code or text.
- The runner-images README (https://github.com/actions/runner-images, MIT): the `macos-15` and `macos-26` arm64 labels.
- Web search result snippets only, no page opened: a Ukelele users' thread and a Keyman issue saying that
  `TISIntendedLanguage` holds a BCP 47 tag.
- The Text Input Sources and Unicode Utilities calls (`TISRegisterInputSource`, `TISEnableInputSource`,
  `TISSelectInputSource`, `TISCreateInputSourceList`, `TISCopyCurrentKeyboardInputSource`,
  `kTISPropertyUnicodeKeyLayoutData`, `UCKeyTranslate`, `LMGetKbdType`, Carbon modifier bits), `CGEvent` keyboard
  events, `AXIsProcessTrusted`, `CGPreflightPostEventAccess`, AppKit, the System Events `key code` command, `xattr`,
  `spctl`, `com.apple.quarantine` and the `AppleEnabledInputSources` entry of the `com.apple.HIToolbox` preferences
  (`InputSourceKind`, `KeyboardLayout ID`, `KeyboardLayout Name`): from general knowledge of the public macOS SDK, as Swift imports it. No header
  file or page was read for them, and the runner's compiler checks every call.

Measured on GitHub's `macos-15` (15.8.2) and `macos-26` (26.7.2) arm64 runners, workflow runs 46102612485,
46102900903, 46103925085, 46104372309, 46104797718 and 46105185134 (2026-11-28; results in `tools/macos-check/README.md`): that
`TISEnableInputSource` alone did not enable a bundle in `~/Library/Keyboard Layouts`; the shape of an
`AppleEnabledInputSources` entry, from the runners' own entry for U.S. in a `defaults read com.apple.HIToolbox`
dump; that the entry, written after registration, makes a new process find the layout enabled; and that `spctl`
rejects an unsigned layout bundle while the system still lists, compiles and selects it.

### The .keylayout reader and writer, the macOS conversion and target (2026-11-28)

`format/keylayout`, `convert/keylayoutkbl` and `target/macos` are our own code, written from these public sources
(read 2026-11-28, facts only, no code or prose copied):
- Apple Technical Note TN2056 (https://developer.apple.com/library/archive/technotes/tn2056/_index.html, Apple's
  archived documentation), read again for the reader and writer: every element and attribute with its required and
  optional parts, the `?` suffix and the "any" modifier words, later `keyMapSelect` matches winning,
  `baseMapSet`/`baseIndex` copying, inline and named actions, `when` single and range forms, `terminators`, that
  named entities are not supported in outputs and that a supplementary character is one numeric reference, UTF-8
  or UTF-16 files.
- The test layouts of `tools/macos-check/cases/` (this repository) and the measurements recorded in its README: XML
  1.1 with C0 controls as references compiles on macOS 15 and 26; a plain output key in a dead-key state gives the
  terminator followed by the key's output (case `dead-terminator`).
- The fixtures of `testdata/third_party/keylayout/` (NOTICE section 6, all MIT), read as data to test
  the reader: their XML shapes (XML 1.0 and 1.1, `DOCTYPE ... PUBLIC ""`, comments, attribute orders, key codes
  above 127).
- Read as reader test data only, not committed: every `.keylayout` file of https://github.com/ysoftwareab/xkb-for-macos
  (Unlicense, generated from xkeyboard-config data; parsed by the reader and written again to check stability,
  then left out of the fixtures because of the notices of the data it was generated from), and
  `tests/us_test.keylayout` of https://github.com/adobe-type-tools/keyboard-layouts (its header says it is a
  `kluchrtoxml` dump of an installed layout, so it was parsed in that run and its header read, then excluded).
- CLDR `keyboards/osx/da-t-k0-osx.xml` at release 43 (https://github.com/unicode-org/cldr, Unicode licence): only its
  first lines, to see the format. It is LDML keyboard XML (`ldmlKeyboard.dtd`, `keyMap`/`map iso=`), not a
  `.keylayout`, so the CLDR osx data is not a corpus for this reader.
- The kbl specification's `targets/macos.md`, `coverage/macos.md` and `targets/macos-default-keycode.tsv` (branch
  `spec-0.2`, this project's own repository) for every build and import rule.

### Cases for the unmeasured macOS rules (2026-11-28)

The cases `sides`, `gen-pending`, `gen-lproj-hyphen`, `gen-lproj-utf8`, `gen-klc`, `gen-cldr`, `gen-specg` and the
`extra.tsv` line of `gen-demo` in `tools/macos-check/cases/` and the `+rshift`/`+roption` strokes and the
`localized-name` check of `check.swift` are our own text and code. `sides` was written from a yakbd build of a layout
of our own and edited by hand (TN2056 for the left- and right-hand modifier words `shift`, `option`, `rightShift`,
`rightOption`). `gen-klc` is this repository's own `testdata/klc/msklc-style.klc`, `gen-cldr` CLDR release 49
`keyboards/3.0/mt.xml` (Unicode License v3, from `testdata/third_party/cldr-release-49/`, its `LICENSE` beside the case),
`gen-specg` the kbl spec's example (g) (MIT-0), each converted or copied by yakbd and given names of its own. The
right-hand modifier values come from general knowledge of the public macOS SDK as Swift imports it, no header read:
`rightShiftKey` and `rightOptionKey` (Carbon), `kVK_RightShift` and `kVK_RightOption`, and the device bits
`NX_DEVICERSHIFTKEYMASK` (0x04) and `NX_DEVICERALTKEYMASK` (0x40) of IOKit's event flags.

### Empty dead-key outputs and the measured macOS rules (2026-11-28)

The change from `next="none"` to `output=""` in `target/macos/build`, rule `maxout` per output, the emulator's
handling of a key code without a key, and the cases `gen-spacing`, `twin-empty-output` and the `extra.tsv` lines of
`gen-pending` and `gen-maxout` are our own code and text, written from the results of this repository's own runs
46117765009, 46119172899 and 46126097229. Read for them: TN2056 (as above), its `<when>` and `<terminators>`
sections (a `when` needs `output` or `next`; `next` defaults to the base state); and, for the fact that layouts in use
write an empty `output=""`, Kiimo's generated `Manoonchai.keylayout` (MIT, as above),
`Deutsch (Programmieren).keylayout` of https://github.com/bitboxer/de-coding.keylayout (MIT) and
`old/AndreiRomanian.keylayout` of https://github.com/ysoftwareab/xkb-for-macos (Unlicense), read only, nothing
copied. `twin-empty-output` (and the two twins of run 46126097229 that were removed) was written from a yakbd build of
a layout of our own and edited by hand in one `<when>`.

## Linux / XKB

### The Linux layout check (2026-11-28)

`tools/xkb-check/` (test layouts, Compose files, case table, the C helpers, `inside.sh`, `run.sh`, Dockerfiles) is
our own text and code. The two test layouts and the Compose files were written for this check; no layout was
copied, and no protocol file is committed (KWin's is generated from the distribution's copy when the image is
built). Public sources read 2026-11-28, facts only, no code or prose taken:
- libxkbcommon (https://github.com/xkbcommon/libxkbcommon, MIT): `NEWS.md` (UTF-8 strings as keysyms from 1.9,
  the text format V2 from 1.11, the extension directories from 1.13, the ß to ẞ upper-case mapping),
  `doc/custom-configuration.md` (the user path `$XDG_CONFIG_HOME/xkb`, a user `rules/evdev.xml` for the settings
  apps, "does not work in X11 sessions"), `doc/compatibility.md` (several keysyms per level: parsing only in X11),
  `doc/keymap-text-format-v1-v2.md` (the four-level key types and their Lock handling), `src/compose/paths.c` (the
  Compose file order `$XCOMPOSEFILE`, `$XDG_CONFIG_HOME/XCompose`, `~/.XCompose`), and the public API in
  `xkbcommon.h` / `xkbcommon-compose.h` as installed by the distributions.
- mutter (https://gitlab.gnome.org/GNOME/mutter, GPL-2.0-or-later): `data/dbus-interfaces/org.gnome.Mutter.RemoteDesktop.xml`,
  for the method names and signatures `CreateSession`, `Start`, `Stop`, `NotifyKeyboardKeycode`, and
  `src/compositor/plugins/default.c` (bare mutter reads its keymap from `org.freedesktop.locale1` `X11Layout`,
  `X11Model`, `X11Variant`, `X11Options` on the system bus).
- weston (https://gitlab.freedesktop.org/wayland/weston, MIT): `libweston/backend-x11/x11.c` (the nested X11
  backend compiles its keymap from the X root property `_XKB_RULES_NAMES` and takes the modifier state from the X
  server).
- wlroots (https://gitlab.freedesktop.org/wlroots/wlroots, MIT): `backend/x11/input_device.c` (the nested X11
  backend passes key codes and takes the modifier state from the X server's events).
- KWin (https://invent.kde.org/plasma/kwin, GPL-2.0-or-later): `src/wayland_server.cpp` (fake input is restricted
  only for sandboxed clients) and `src/backends/fakeinput/fakeinputbackend.cpp` (`authenticate` always succeeds;
  `keyboard_key` feeds a fake keyboard device). plasma-wayland-protocols
  (https://invent.kde.org/libraries/plasma-wayland-protocols, LGPL-2.1-or-later): `src/protocols/fake-input.xml`
  (request names and versions; `keyboard_key` since version 4).
- xkeyboard-config's `types/caps` and `types/extra` as installed in the images (the `FOUR_LEVEL_SEMIALPHABETIC`
  type keeps Lock on level 3).
- Runtime messages of the programs themselves (KWin: the nested X11 backend needs DRI3 1.2; xkbcomp's warnings).

### The XKB reader and writer and the XKB conversion (2026-11-28)

`format/xkb`, `tools/genkeysyms`, `convert/xkbkbl` and `target/xkb/keyname` are our own code, written from these
public sources (read 2026-11-28, facts only, no code or prose copied):
- xorgproto `include/X11/keysymdef.h`, release xorgproto-2026.1 (https://gitlab.freedesktop.org/xorg/proto/xorgproto,
  The Open Group and Digital notices, NOTICE section 7): its header comment (what `U+`, `<U+>` and `(U+)` comments,
  "deprecated", "alias for" and "non-deprecated alias" mean; first name canonical; Unicode keysyms 0x01000000 + code
  point) and its `#define` lines, which `tools/genkeysyms` turns into a data table.
- libxkbcommon at commit 15b2b4e (https://github.com/xkbcommon/libxkbcommon, MIT), read for behaviour:
  `src/xkbcomp/symbols.c` (the automatic key type rule by level count, letter case and keypad keysyms; how two
  definitions of a key merge level by level under override and augment), `src/xkbcomp/parser.c` (keysym literals:
  the digits 0 to 9 are the keysyms 0 to 9, other numbers are raw values, `any`/`NoSymbol` and `none`/`VoidSymbol`,
  a string literal is a keysym per character).
- xkeyboard-config 2.49 (https://gitlab.freedesktop.org/xkeyboard-config/xkeyboard-config, MIT/X11-style notices):
  `types/basic`, `types/extra`, `types/level5`, `types/numpad` (sections `numlock_only_base` and
  `numlock_only_extra`) and `types/complete` (each stock type's modifiers, level map and preserve entries, which
  `format/xkb/types.go` holds as data), `symbols/level3`, `symbols/level5` and `symbols/pc` (the level-shift keys and
  their modifier mapping), `keycodes/evdev` and `keycodes/aliases` (the key-name
  aliases layouts use), and the symbols files of `testdata/third_party/xkeyboard-config-2.49/` (NOTICE section 7)
  as reader and importer test data. Every symbols file of the release was read and written again once, locally, to
  check the reader; only the subset is committed.
- The system Compose file of libX11 (`/usr/share/X11/locale/en_US.UTF-8/Compose`, as installed on the build host)
  was read once, locally, to check the Compose reader on a large file; it is not committed. The Compose test file
  `testdata/xkb/test.XCompose` was written for this repository.

### The XKB target (2026-11-28)

`target/xkb`, `target/xkb/build` and the XKB export of `convert/xkbkbl` are our own code, written from the kbl
specification's `targets/xkb.md`, `coverage/xkb.md`, `targets/xkb-default-keyname.tsv` and the example
`xkb-caps-deadkeys.kbl.json` (branch `spec-0.2` at ab9b0f2, this project's own repository), which cite their Linux
sources, and from the measurements of `tools/xkb-check/` (its README). The install script, its marker blocks and
the selection commands follow `targets/xkb.md` §5; the case-stability exceptions of the type fit (characters whose
full uppercase differs while the simple one does not) are those of Unicode's `SpecialCasing.txt` (Unicode 18.0.0,
https://www.unicode.org/Public/18.0.0/ucd/SpecialCasing.txt, read 2026-11-28, facts only).

### XKB and macOS follow-ups: the X11 section, install blocks per variant, positions without a key (2026-11-28)

Our own code, written from the kbl specification (branch `spec-0.2` at 36aaa7b: `targets/xkb.md` §2, §3, §5,
`targets/macos.md` §2, D143 to D145), which cites its sources; that libxkbcommon's registry merges `layout`
elements of one name was read in libxkbcommon's `src/registry.c` (commit `15b2b4e`, MIT, facts only).
`testdata/klc/msklc-style.klc` is our own file in the shape MSKLC saves (UTF-16, CRLF), MIT-0.

### Cases for the unmeasured XKB rules (2026-11-28)

The generated cases `gen-probe` (with `extra.tsv`), `gen-chars`, `gen-chars-utf8`, `gen-var-a`, `gen-var-b`,
`gen-var-sys`, `gen-klc` and `gen-cldr` in `tools/xkb-check/gen/`, the Compose scenarios `pre-both` and `pre-config`,
the `extra_checks` of `inside.sh` and the `NAME(VARIANT)` form of `xkbtype` are our own text and code. `gen-klc` and
`gen-cldr` hold the same files as the macOS check (sources above; `LICENSE` beside `gen-cldr`). The character sample
of `gen-chars` was chosen by us over the rows of rule `characters` (kbl spec `targets/xkb.md`); the comparison
relies on libxkbcommon turning a UTF-8 string into a keysym with `xkb_utf32_to_keysym`, as the XKB sources above
record. The output format of `xkbcli list` and `xkbcli compile-keymap` was read from the tools' own output in the
test images.

## iOS

### The iOS keyboard check (2026-11-28)

`tools/ios-check/` (the check app, its keyboard extension, the UI and unit tests, the layout and case files,
`project.yml`, `run.sh`) and `.github/workflows/ios-check.yml` are our own code and text; no code was copied. Public
sources read 2026-11-28, facts only:
- TinyKeyboard (https://github.com/trillium/TinyKeyboard, MIT): `scripts/run-tests.sh`, `TESTING.md` and two UI-test
  files. Facts taken: an app with an embedded keyboard extension builds and runs its tests in the simulator with
  `CODE_SIGNING_ALLOWED=NO`; the extension is enabled by the simulator's global `AppleKeyboards` default plus
  `AppleKeyboardsExpanded`, followed by a reboot; the extension's views show up to XCUITest as `app.buttons` by
  accessibility identifier, not as `app.keyboards`; the system next-keyboard key's labels; after the first app launch
  in a boot the simulator may connect the Mac's hardware keyboard, hence one test method per boot; an extension's
  sources can be compiled into a unit-test bundle hosted in the app.
- XcodeGen (https://github.com/yonaskolb/XcodeGen, MIT): the `project.yml` keys for targets, dependencies, embedding,
  build settings and schemes, from general knowledge of its documentation (no page opened). It is installed in the job with Homebrew and is not part of
  this repository.
- The runner-images README (https://github.com/actions/runner-images, MIT): the `macos-15` and `macos-26` labels and
  their Xcode and simulator lists (read during planning).
- Apple's custom keyboard documentation (App Extension Programming Guide, "Custom Keyboard", and the
  `UIInputViewController` / `UITextDocumentProxy` reference, developer.apple.com), from general knowledge, no page
  opened: the `com.apple.keyboard-service`
  extension point and its `NSExtensionAttributes` (`IsASCIICapable`, `PrefersRightToLeft`, `PrimaryLanguage`,
  `RequestsOpenAccess`), `needsInputModeSwitchKey` with `handleInputModeList(from:with:)`, and the proxy calls
  `insertText`, `deleteBackward`, `documentContextBeforeInput`.
- `simctl`, `xcodebuild`, XCTest/XCUITest and UIKit calls: from general knowledge of the public tools and SDK; the
  runner's tools and compiler check every call.

Measured on GitHub's `macos-15` and `macos-26` arm64 runners, workflow runs 46132884885 and 46150978533
(2026-11-28; results in `tools/ios-check/README.md`): that the unsigned app installs and its extension is listed,
that the `AppleKeyboards` default written after the install and a reboot enable it on iOS 18.5 to 26.5, and that
taps on its keys type the expected text into another app's field.

### The ios target and the check's target mode (2026-11-28)

`target/ios/` (rules, the Xcode project and scheme writer, Info.plists), `internal/cli/ios_test.go`, `docs/ios.md`,
`tools/ios-check/run-target.sh`, `target/project.yml`, `target-cases/` and
`.github/workflows/ios-target-check.yml` are our own code and text; no code was copied. Sources, facts only:
- The `project.pbxproj` that XcodeGen 2.48 wrote for the check in run 46132884885 (the job's artifact; a generated
  file, read for its structure): the sections and members of an object-version-77 project with an application
  target that embeds an app-extension target (container item proxy, target dependency, a copy-files phase with
  `dstSubfolderSpec` 13, configuration lists). The writer produces that structure from its own code; the shared
  scheme's elements are the public `.xcscheme` format, from general knowledge.
- kbl-spec `targets/ios.md` and `targets/touch-runtime.md` (this project's own specification).
- The layouts of `target-cases/` are copies of the specification's MIT-0 examples `touch-onscreen-targets` and
  `minimal-qwerty`.

### The iOS keyboard's sources and the keyboard-only output (2026-11-29)

`runtime/ios/` (`Engine/`, `Keyboard/`, `Tests/`, `Package.swift`) and `tools/ios-check/hosted/` are our own code,
written for YAKBD's iOS keyboard and moved here without history from the project's own runtime prototype, whose
clean-room record they keep: facts from kbl-spec `targets/touch-runtime.md`, `targets/ios.md` and SPEC §14 (MIT-0),
from what `tools/ios-check` measured (above), and from Apple's public UIKit documentation from general knowledge,
no page opened (`UIInputViewController`, `needsInputModeSwitchKey`, `handleInputModeList(from:with:)`,
`advanceToNextInputMode()`, `UITextDocumentProxy` with `insertText`, `deleteBackward`, `documentContextBeforeInput`
and `returnKeyType`, `UIReturnKeyType`). giellakbd-ios (https://github.com/divvun/giellakbd-ios) was not read.
The test fixtures `runtime/ios/Tests/EngineTests/Fixtures/*.json` are touch runtime files yakbd compiled from the
specification's MIT-0 examples `touch-onscreen-targets`, `touch-qwerty` and `minimal-qwerty` and from
`tools/ios-check/target-cases/transforms`. The keyboard-only output of `target/ios/keyboard.go` (the extension's
Info.plist with build-setting values, the README's steps for Xcode's Custom Keyboard Extension target) is from the
same general knowledge of Xcode and the extension's plist keys.

## ChromeOS

### The ChromeOS target and its check (2026-11-28)

`target/chromeos` (the build, the runtime `background.js`, the expectations), `transform` (the expansion of CLDR
transforms into literal rules) and `tools/chromeos-check` (the fake of `chrome.input.ime`) are our own code,
written from the kbl specification's `targets/chromeos.md`, `coverage/chromeos.md`,
`targets/chromeos-default-code.tsv` and `targets/touch-runtime.md` §5 (branch `spec-0.3`, this project's own
repository) and from Chrome's public extension documentation, facts only: the `chrome.input.ime` reference
(https://developer.chrome.com/docs/extensions/reference/api/input/ime), the manifest pages `input_components`,
`name`, `version` and `description` (https://developer.chrome.com/docs/extensions/reference/manifest/), the
extension service-worker lifecycle and the `chrome.storage` reference, read 2026-11-28. No extension's code was
read or copied.

## Android

### The Android emulator check (2026-11-28)

`tools/android-check/` (the layout APK sources, the three test `.kcm` files, the check app, `build.sh`, `run.sh`,
the cases) and `.github/workflows/android-check.yml` are our own text and code; no layout and no code was copied.
Public sources read 2026-11-28, facts only (Apache-2.0 unless named):
- AOSP documentation (https://source.android.com/docs/core/interaction/input/key-layout-files,
  `key-character-map-files`, `input-device-configuration-files`; CC BY 4.0 text): the `.kl`, `.kcm` and `.idc`
  search paths, the `.kcm` key properties and the five combining accents that act as dead keys.
- AOSP platform sources (https://android.googlesource.com/platform/frameworks/base): `services/core/java/com/
  android/server/input/KeyboardLayoutManager.java` (how layouts are found through the receiver's meta-data, the
  descriptor `package/receiver/name`, the automatic choice by vendor/product id, keyboard language and keyboard
  subtype language, the keys under which a choice is stored), `PersistentDataStore.java` (the elements of
  `input-manager-state.xml`), `InputManagerService.java`, `InputShellCommand.java` (that `input keyevent` uses the
  virtual keyboard), `core/java/android/hardware/input/InputManager.java` (the hidden `setKeyboardLayoutForInputDevice`,
  `getKeyboardLayoutForInputDevice`, `getKeyboardLayoutListForInputDevice`, `getKeyboardLayouts`),
  `core/res/res/values/attrs.xml` (the `keyboard-layout` attributes), `core/res/AndroidManifest.xml`,
  `packages/Shell/AndroidManifest.xml` (the shell holds `SET_KEYBOARD_LAYOUT`), `core/java/com/android/internal/pm/
  pkg/parsing/ParsingPackageUtils.java` (`hasCode`), the `uinput` command's README (`cmds/uinput/README.md`: the
  JSON commands `register`, `inject`, `delay`), and `services/core/java/com/android/server/inputmethod/
  InputMethodManagerService.java` (the `ime` shell commands).
- AOSP CTS (https://android.googlesource.com/platform/cts): `tests/input/src/android/input/cts/KeyboardLayoutTest.kt`
  and the module's manifest (a receiver that declares layouts; shell permission identity around the hidden calls).
- ExKeyMo (https://github.com/ris58h/exkeymo-web, Unlicense) and Kiimo (https://github.com/Manoonchai/kiimo, MIT):
  one layout APK's manifest and one generated `.kcm` were looked at for the shape of a layout APK; nothing taken.
- `reactivecircus/android-emulator-runner` (https://github.com/ReactiveCircus/android-emulator-runner, Apache-2.0)
  README: its inputs, and the udev rule that gives the runner access to KVM.
- The public Android SDK (`InputMethodService`, `Instrumentation`, `UiAutomation.adoptShellPermissionIdentity`,
  `InputDevice`, `KeyEvent`, the input-method `subtype` attributes) and the `am`, `ime`, `input`, `settings`,
  `run-as`, `abx2xml`/`xml2abx` shell commands: from general knowledge of the public SDK; the compiler and the
  emulator check every call.

### The apk package (removed 2026-11-29), the 0.3 reader and the target interface for on-screen keyboards (2026-11-28)

Rule (c) of the organisation's clean-room record applies: public sources of any licence were read for facts; no
code or long prose was copied. Written from these (all read 2026-11-28):
- AOSP `frameworks/base/libs/androidfw/include/androidfw/ResourceTypes.h`
  (https://android.googlesource.com/platform/frameworks/base, Apache-2.0): the chunk header, the chunk types, the
  string pool (UTF-8 and UTF-16 lengths), the XML node and attribute layouts, `Res_value` types, the resource
  table, package, type spec and type chunks, `ResTable_config`'s size field, the entry layout.
- AOSP `core/res/res/values/public-final.xml` and `public-staging.xml` (same repository, Apache-2.0): the resource ids
  of the platform attributes in `apk/manifest.go`.
- "APK Signature Scheme v2" and "APK Signature Scheme v3" (https://source.android.com/docs/security/features/
  apksigning/v2, .../v3; content Apache-2.0 / CC BY 4.0): the APK Signing Block, the signer structures, the
  signature algorithm ids, the chunked digest, the end record's offset rule, `X-Android-APK-Signed`, v3's SDK range.
- AOSP `platform/tools/apksig` (https://android.googlesource.com/platform/tools/apksig, Apache-2.0),
  `V2SchemeConstants.java` and `V3SchemeConstants.java` only: the block ids and the v2 stripping-protection
  attribute id `0xbeeff00d`.
- The JAR file specification (Oracle, docs.oracle.com, "Signed JAR File"; from general knowledge, not re-read): the
  manifest and signature-file sections, 72-byte lines with continuation, per-section digests; RFC 2315 (PKCS #7
  SignedData) for the signature block file.
- zipalign's behaviour (4-byte alignment of stored entries, page alignment of `.so` files, the `0xd935` padding
  field): from general knowledge of the public build tools; `zipalign -c -p 4` checks it.
- Checked against, not read: Debian's `apksigner` 0.9, `aapt2` and `zipalign` in a container, and the Android SDK's
  build tools in CI; two IME APKs from F-Droid (Simple Keyboard, Apache-2.0; Fossify Keyboard, GPL-3.0) as rewrite
  inputs on the developer machine only, never committed.
- The spec branch `spec-0.3` (be71647): schema 0.3, SPEC §1.1, §8, §9.4, §17.3, §19 for the 0.3 reader.

### The on-screen keyboard target androidime and the touch runtime compiler (2026-11-28)

Written from the specification only: the spec branch `spec-0.3` (243607a and later) `targets/touch-runtime.md`,
`targets/androidime.md`, SPEC §8, §9.3, §9.4, §10 to §14, §16.7, §17.3, the touch runtime schemas (copied unchanged
into `target/touchrt/schema/`), and this repository's `apk` package and `tools/android-check`. Android facts used
(the `<input-method>` / `<subtype>` attributes `languageTag` and `imeSubtypeLocale`, `versionCode` and
`versionName` on `<manifest>`): the public Android developer reference (developer.android.com, "InputMethodSubtype",
"R.attr"; read 2026-11-28), and their resource ids from the table of the `apk` package (public-final.xml, above).
No code of an input method was read for the CLI.

### The physical-keyboard target android and the .kcm format (2026-11-28)

`format/kcm`, `convert/kcmkbl`, `target/android` (with `build` and `keycode`) and the cases 12 to 14 of
`tools/android-check` are our own code, written from the kbl specification (`targets/android.md`,
`coverage/kcm.md`, `targets/android-default-keycode.tsv`, copied unchanged into `target/android/keycode/`) and these
public sources, read 2026-11-28 for facts only (Apache-2.0), no code copied:
- AOSP `frameworks/native` `libs/input/KeyCharacterMap.cpp` and `include/input/KeyCharacterMap.h` at the tag
  `android-15.0.0_r1` and `main` 4f463a6b1de9: the grammar and every refusal of the parser, the lookup of a
  behaviour (last declared first, subset match, Control/Alt/Meta exact with the side rules), overlays replacing
  whole keys; `libs/input/InputEventLabels.cpp` and `include/android/keycodes.h` (same tag): the key code names
  (`format/kcm/labels.go`, names only) and the meta-state bits.
- AOSP `frameworks/base` at `android-15.0.0_r1` and `main` 1cdfff555f4a: `core/java/android/view/KeyCharacterMap.java`
  (the combining accents and their spacing forms, `getDeadChar`, the stroke pairs, `normalizeMetaState`),
  `core/java/android/text/method/QwertyKeyListener.java` (how a text field composes), `data/keyboards/Generic.kl`,
  `Generic.kcm` (the fallbacks the build writes back), `packages/InputDevices/res/raw/*.kcm` (the fixtures) and
  `res/xml/keyboard_layouts.xml`, `core/res/res/values/attrs.xml` (`keyboardLayoutType` values),
  `services/core/java/com/android/server/input/KeyboardLayoutManager.java` (`keyboardLocale` split at `|`).

### The Android keyboards as folders for the developer's app, and the keyboard sources in runtime/android (2026-11-29)

`runtime/android/` holds the YAKBD Android on-screen keyboard (Kotlin: the input method service, its view and the
engine, `res/xml/method.xml`, and the engine's JVM tests with their fixtures), copied without history from the
project's own earlier runtime repository after a provenance pass: every file was written for this project under
MIT-0; its clean-room record named only the YAKBD specification (`targets/touch-runtime.md`, `targets/androidime.md`,
SPEC §13.3, §14, the touch runtime schema and its test cases; `test/resources/spec-androidime-hardware.json` is
copied from those) and this repository's `tools/android-check` (Gradle setup, navigation-bar insets, the
key-rectangle report idea); no other keyboard's code or prose was opened; Android API names come from the platform
SDK (android-35). No private material, internal paths or links. The keyboard depends on nothing but the Kotlin
standard library and the Android framework. `target/androidime/keyboard.go`, `target/android/android.go` (the
folders, the `<service>` and `<receiver>` entries, the keyboard-layouts resource as text), `tools/android-host`
and `tools/androidime-check` are our own: the manifest entries are the ones the earlier runtime APK and the
code-free APK of `target/android` declared (sources above), and the escaping of resource attribute strings
(backslash before `\`, `'`, `"` and a leading `@` or `?`) is the rule of the public Android developer reference
"String resources" (developer.android.com, not re-read for this change). No other source was read.

## Keyman

### The Keyman venues check (2026-11-28)

`tools/keyman-check/` (the case table, the two hand-written Keyman keyboards and their touch layout, the stage
scripts, `run.sh`, the Dockerfiles, and the Go programs `kmprep` and `kmwtouch`) is our own text and code; no code
or prose was copied. The X11 helpers are tools/xkb-check's. Keyman's tools (kmc, Keyman Core, ibus-keyman,
km-package-install, KeymanWeb) run unmodified as outside tools in containers; nothing of them is committed. Public
sources read 2026-11-28, facts only:
- Keyman (https://github.com/keymanapp/keyman, tag `release@18.0.255`, MIT unless named): `core/meson.build`,
  `core/build.sh` (the copied `resources/meson.build`, the `--no-tests` switch), `core/tests/unit/meson.build`
  (node required; the kmx fixtures built with hextobin at configure time), `core/tests/unit/ldml/meson.build`,
  `keyboards/meson.build` (test keyboards and `kmc build ldml-test-data` at configure time), `ldml.cpp` (the
  runner's arguments; the test file `<stem>-test.json` next to the `.kmx`; the two normalisation modes),
  `ldml_test_source.cpp` (the JSON fields; keystrokes go through the keyboard's hardware key map; repertoire tests
  other than `simple` are skipped), `common/schemas/keyman-touch-layout/keyman-touch-layout.spec.json` and one
  test touch layout (`common/test/keyboards/caps_lock_layer_3620`) for the shape of a touch layout,
  `linux/ibus-keyman/tests/README.md` and `tests/scripts/test-helper.inc.sh` (GPL-2.0, ibus-keyman's own test
  set-up: ibus-daemon on a private address with the panel off), `linux/keyman-config/keyman_config/ibus_util.py`
  and `sentry_handling.py` (MIT; the `pkg_resources` import, the `KEYMAN_NOSENTRY` variable), and the installed
  `/usr/share/ibus/component/keyman.xml` (engines listed by `ibus-engine-keyman --xml`).
- kmc 18.0.255 (npm `@keymanapp/kmc`, MIT): `kmc --help` and the messages it prints; the package's
  `package.json` (`main`).
- KeymanWeb 18.0.255 (https://s.keyman.com/kmw/engine/18.0.255/, MIT): run only; the file names it loads were
  taken from its requests, the key elements' ids (`<layer>-<key id>`, class `kmw-key`) from the page at run time;
  the page API (`keyman.init`, `addKeyboards`, `setActiveKeyboard`, `resetContext`) from general knowledge of
  KeymanWeb's public API (https://help.keyman.com/developer/engine/web/, not re-read); the run checks every call.
- Chrome DevTools Protocol (https://chromedevtools.github.io/devtools-protocol/): `Target.attachToTarget`
  (flatten), `Runtime.evaluate`, `Emulation.setDeviceMetricsOverride`, `setTouchEmulationEnabled`,
  `setUserAgentOverride`, `Input.dispatchTouchEvent`, and Chromium's `--remote-debugging-pipe` (file descriptors
  3 and 4, messages ended by a NUL byte): from general knowledge of the public protocol; the run checks every call.
- Debian trixie package metadata (`apt-cache policy`, `dpkg -l`: ibus-keyman, keyman, libkeymancore2 18.0.235).

### The Keyman target (2026-11-28)

`target/keyman` (the Keyman copy of a layout, the package source writer, the kmc runner), the `ImpliedFormPositions`
helper of `format/cldr`, `docs/keyman.md` and the changed `tools/keyman-check/` scripts are our own code and text,
written from kbl-spec `targets/keyman.md` (spec-0.3, D190–D194). No code or prose was copied. Public sources read
2026-11-28, facts only (all at keymanapp/keyman tag `release@18.0.255`, MIT):
- `developer/src/kmc-ldml/src/compiler/ldml-compiler-messages.ts` and `keys.ts`: the LDML compiler's message codes
  (KM0000D version, KM00009 scan codes, KM0000A custom forms, KM00011 keys without output), which keys it checks;
- `common/web/types/src/consts/virtual-key-constants.ts`: the scan codes a CLDR form may hold;
- `developer/src/kmc-package/src/compiler/package-compiler-messages.ts`: the package-name convention (KM0400E);
- the LDML keyboard project template of `developer/src/kmc-generate` (`keyboard.kps`): the members of a package
  source and the `source/` and `build/` folders. Our `.kps` is written from understanding, not from the template.
- kmc 18.0.255 run in the keyman-check image: what it prints (`<file> - <severity> KM<code>: <text>`), that it writes
  a `.kvk` beside every `.kmx` of a CLDR keyboard, and that it refuses every `<special>` element with content.
### The Keyman formats kmn and keymantouch, and the route B check case (2026-11-28)

`format/kmn` (reader and writer of the keyboard language and of a package source's keyboard list),
`format/keymantouch`, `convert/kmnkbl`, the `.kps` conversion in `internal/cli`, the `kmnb` harness kind and the
case `tools/keyman-check/cases/kmnb-touch/` are our own code and text; no code or prose was copied. Public sources
read 2026-11-28, facts only (kbl-spec coverage/kmn.md, D250-D253):
- Keyman's language reference, https://github.com/keymanapp/help.keyman.com folder `developer/language`
  (commit `30cb1e7d056b6b9214d1daa2d79b61ea3496bf71`, MIT): the guides on rules, strings, constants, virtual keys,
  groups, stores and multi-platform keyboards, and the reference page of every statement and system store (syntax,
  rule order, `$keyman:` prefixes, ranges, modifier names, the common virtual-key table and its US characters).
- https://github.com/keymanapp/keyboards (commit `46980ce`, MIT): which statements, stores and touch members the 948
  sources use (counts), the layout of multi-keyboard packages; 23 sources and one package copied unchanged as test
  fixtures (NOTICE §9).
- Measured with the touch venue (kmc 18.0.255, KeymanWeb 18.0.255): a key without a rule types its US character, a
  `T_` key carries its layer's modifiers, a deadkey without a matching rule is passed over, Backspace after a deadkey
  leaves it pending.

## kbdgen

### The kbdgen bundle format (2026-11-28)

`format/kbdgen` (the YAML reader and writer, the bundle files), `convert/kbdgenkbl` and `tools/kbdgen-check` are
our own code, written from the kbl specification (`coverage/kbdgen.md` at spec-0.3 243607a, which pins kbdgen
3.0.0-beta.5 at commit 7a93e952849295a8bd4e9b21f57e6d43028289cf) and these public sources, read 2026-11-28 for facts
only, no code copied:
- divvun/kbdgen at that commit (MIT OR Apache-2.0): `src/bundle/mod.rs`, `project.rs`, `target/mod.rs` and
  `layout/*.rs` (the members kbdgen reads and which are required), `src/util/mod.rs` and `iso_key.rs` (the
  `\u{…}` escapes, whitespace splitting, the ISO key order), `src/build/{windows,macos,chromeos,android,svg}`
  (flat indexing of hardware layers, the .klc writer's refusals, the steps each target runs, `resources/` and
  `resources/macos` being required, the svg step writing nothing). The kbdgen binary is built unmodified from
  that commit for the check only (never shipped).
- divvun/giellakbd-android (Apache-2.0), commit 7ccf0d5d0a59: only checked out for kbdgen's `android generate`.
- The YAML 1.2.2 specification (https://yaml.org/spec/1.2.2/): block and flow collections, scalar styles, block
  scalar headers and folding, double-quoted escapes.
- The 78 giellalt/keyboard-* repositories (MIT): their bundles' shapes and YAML features; twelve are fixtures.

## Update check (2026-11-29)

`internal/update`, `internal/semver` and `docs/updates.md` are our own code and text. The design follows these public
sources, read 2026-11-29 for facts only, no code copied: the GitHub CLI's update notifier (https://github.com/cli/cli,
`internal/update/update.go` and `internal/ghcmd/cmd.go`, MIT: once a day, a state file, skipped in CI and without a
terminal) and its environment page (https://cli.github.com/manual/gh_help_environment); npm's update-notifier
README (https://github.com/yeoman/update-notifier: `NO_UPDATE_NOTIFIER`, skipped in CI); GitHub Docs "Rate limits for
the REST API", "Best practices for using the REST API" and "Get the latest release"
(https://docs.github.com/en/rest); the Go documentation of `net/http` (`ProxyFromEnvironment`, `Client.CheckRedirect`)
and `os.UserCacheDir`; Semantic Versioning 2.0.0 §11 (https://semver.org/). The headers of a
`releases/latest/download/` request were measured with curl (docs/updates.md).

The setup wizard's update note (installer/toolstub, 2026-11-30) uses only the facts above and the wizard's own
window code; ShellExecuteW's signature and `SW_SHOWNORMAL` (1) are from Microsoft's `windows-sys` crate 0.61.2
(NOTICE). The rule that the installer only opens the release address in the browser and never downloads or
runs an installer itself follows the 2025 hijack of Notepad++'s updater
(https://www.helpnetsecurity.com/2026/02/18/notepad-secure-update-download/, read for facts only).

## Known values, LANGID chosen at install time, registry lookup on import (2026-11-30)

`knownvalues/kbl.known-values.json` is the spec's file, copied unchanged (sources in NOTICE item 11). The build
changes (kbl D284: a file without `registration.langId` builds an installer, strings under LANG_NEUTRAL 0000) follow
the kbl specification and the reference specification rev. 10, dll §1.6 (strings 1000/1100/1200). The DLL import's
registry lookup (kbl D286) reads the values that inst §3.1 and §3.2 name (KLID low word = LANGID; `Layout File`,
`Layout Text`, `Layout Locale Name`, `Custom Language Name` under `HKLM\SYSTEM\CurrentControlSet\Control\Keyboard
Layouts\<KLID>`) with the Go standard library's `syscall.RegOpenKeyEx`, `RegEnumKeyEx` and `RegQueryValueEx`
(Go documentation). The value 259 of `ERROR_NO_MORE_ITEMS` is from Microsoft Learn, "System Error Codes (0-499)"
(https://learn.microsoft.com/en-us/windows/win32/debug/system-error-codes--0-499-, "No more data is available."),
read 2026-11-30.

The installer's run-time LANGID (kbl D284, docs/installer.md §2.0; `installer/setup/langid.go`,
`installer/winhost/lang_windows.go`) uses inst §3.1 (KLID low word = LANGID) and §6 (transient LANGIDs 2000-4C00,
`TransientLangId` under `User Profile\<tag>`), and these Microsoft Learn pages, read 2026-11-30 for signatures and
return values: GetForegroundWindow (may return NULL, https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-getforegroundwindow),
GetWindowThreadProcessId (0 for an invalid window, .../nf-winuser-getwindowthreadprocessid), GetKeyboardLayout
(low word of the HKL = the input language's LANGID; thread 0 = the current thread, .../nf-winuser-getkeyboardlayout),
LCIDToLocaleName (https://learn.microsoft.com/en-us/windows/win32/api/winnls/nf-winnls-lcidtolocalename),
GetLocaleInfoEx (.../nf-winnls-getlocaleinfoex) and the LOCALE_SLOCALIZED* constants page
(https://learn.microsoft.com/en-us/windows/win32/intl/locale-slocalized-constants: LOCALE_SLOCALIZEDDISPLAYNAME, the
locale's full name in the user interface language, Windows 7 and later). The value 2 of LOCALE_SLOCALIZEDDISPLAYNAME
is from Microsoft's `windows-sys` crate 0.61.2, module Win32::Globalization (NOTICE).

## Files in use, downloading an update (2026-12-01)

The YAKBD installers' files-in-use check (`installer/toolsetup` `FilesInUse`, `installer/toolstub/rm_windows.go`,
docs/installer-cli.md §12.2) follows these Microsoft Learn pages, read 2026-12-01 for facts and signatures: Using
Restart Manager with a Primary Installer (https://learn.microsoft.com/en-us/windows/win32/rstmgr/using-restart-manager-with-a-primary-installer:
the order RmStartSession, RmRegisterResources, RmGetList, RmEndSession; register all files in one call), the pages of
RmStartSession (flags 0, a key buffer of CCH_RM_SESSION_KEY + 1 characters, at most 64 sessions per user session),
RmRegisterResources, RmGetList (ERROR_MORE_DATA, 234, when the array is too small; pnProcInfoNeeded), RmEndSession,
RM_PROCESS_INFO, RM_UNIQUE_PROCESS and RM_APP_TYPE (https://learn.microsoft.com/en-us/windows/win32/api/restartmanager/),
Using Windows Installer with Restart Manager (https://learn.microsoft.com/en-us/windows/win32/msi/using-windows-installer-with-restart-manager:
silent installs shut applications down), MsiRMFilesInUse Dialog, FilesInUse Dialog, MSIRMSHUTDOWN and System Reboots
(https://learn.microsoft.com/en-us/windows/win32/msi/). The constant values and the member types come from Microsoft's
`windows-sys` crate on docs.rs (NOTICE). MessageBoxW's MB_RETRYCANCEL (5), MB_ICONWARNING (0x30) and IDRETRY (4) are
from Microsoft Learn's MessageBox page (https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-messageboxw).

`yakbd version -check -download` (`internal/update/download.go`, docs/updates.md) writes Windows' download mark as
Microsoft's MS-FSCC "Zone.Identifier Stream Name" describes it
(https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-fscc/6e3f7352-d11c-4d76-8c39-2516a9df36e8: the
stream `<file>:Zone.Identifier`, text `[ZoneTransfer]` / `ZoneId=3`). Other lines that browsers write (the address of
a download) are not documented on the Microsoft pages read and are not written. Go's documentation of `net/http`
and `os` is the source for the rest.

`build.Unpin` (the importers' pins, kbl D296) and the number-pad Shift check (kbl D297) are written from the
reference specification, revision 10: `spec/dll-format/README.md` §4.2 (table order) and
`spec/windows-behaviour/README.md` §3.2 (Num Lock and Shift) and §14 (`VkKeyScanExW` searches tables, rows and
columns in order, which is why an imported column and table order stays pinned; the same §14 is why a pinned
`modNumber` and `tables` grow after their pinned columns and tables, kbl D299, and §4.3 for the column a state selects), and from the kbl specification.

## Layout DLL names Windows ships (2026-12-02)

`target/windows/build/windows-dll-names.txt` lists the base names, in lower case, of the 216 files `kbd*.dll` in
`C:\Windows\System32` of a Windows 11 25H2 (build 26200) x64 test virtual machine of this project, listed on
2026-12-02 by our own test (a directory listing, nothing else read). Names only: a measured fact, like the other
measurements in this file. The reference specification says only that Windows keeps its layout files in System32
(inst §2.3, 218 registry entries) and that an installer never overwrites a file it does not own; it has no list of
names. The check `installer.dllNameTaken` (kbl D300) reads the list. A name not in it may still be taken on another
edition or language of Windows, or by another program.

## Indicator icon: .ico, icon resources, PNG, LayoutIcon (2026-12-08)

- Microsoft Learn, archived "Icons" article (https://learn.microsoft.com/en-us/previous-versions/ms997538(v=msdn.10)),
  the source of (as already for `installer/exeres`): the `.ico` container (ICONDIR, ICONDIRENTRY, 0 meaning 256), the image forms (a DIB with twice the
  height, XOR pixels and AND mask; PNG images), and the icon group of a PE file (GRPICONDIR, GRPICONDIRENTRY with a
  resource id in place of the offset). Microsoft Learn "Resource Types"
  (https://learn.microsoft.com/en-us/windows/win32/menurc/resource-types): RT_ICON 3, RT_GROUP_ICON 14. Used by
  `format/ico`, `format/ico/icoconv` and the DLL's icon resources.
- W3C PNG specification, third edition (https://www.w3.org/TR/png-3/), the source of: chunk layout, IHDR, colour type 6,
  the five filters and the filter-choice heuristic (§12.8). Used by `format/ico/icoconv`'s own PNG writer.
- Lanczos resampling: the windowed sinc kernel with a = 3 (public, textbook definition); no third-party code read.
- The LayoutIcon key, its two values, where explorer reads them and when, the frames it picks, and that an icon group
  in the layout DLL at index 0 works: this project's own guest measurements of 2026-12-08 (kbl
  `targets/windows-vm-tests.md` VM-N1 to VM-N6), black-box only (registry, Procmon, screen grabs); nothing
  disassembled. Microsoft documents none of it (kbl `targets/windows-install.md` §7.2).

## Replacing a loaded layout file, the shown name, Fast Startup (2026-12-08)

- That a layout file the session has loaded (the active layout's file is held by the text input process `ctfmon.exe`;
  a file a 32-bit process maps is held too) cannot be overwritten but can be renamed; that `ctfmon.exe`, ended, is
  started again by Windows within seconds and then shows the new name of the layout (DLL string 1000) in the input
  switcher without a sign-out; that the session keeps typing with the tables it loaded from that file name until
  sign-out, even after `UnloadKeyboardLayout`/`LoadKeyboardLayout`, removing and adding the layout, or a new Layout Id
  (only a new file name with a new Layout Id loaded new tables); that the renamed file is free once `ctfmon.exe` is
  restarted unless another process maps it; and that the shell caches the name under
  `HKU\<SID>_Classes\Local Settings\MuiCache\<n>\<hash>` (value `@%SystemRoot%\system32\<dll>,-1000`): this project's
  own guest measurements of 2026-12-08 on Windows 11 x64, black-box only (files, registry, screen grabs, typing
  through the VM keyboard); nothing disassembled. The name shown is the DLL's string 1000, Layout Text only a fallback:
  guest measurements of 2026-12-07/08. Not measured on ARM64.
- Microsoft Learn "System power states" (https://learn.microsoft.com/en-us/windows/win32/power/system-power-states,
  read 2026-12-08): with fast startup a requested shutdown logs off the sessions and hibernates the kernel session; a
  restart is a full shutdown (S5). Used for the "Restart, not Shut down" wording of the installers' notes.

## Lenient `.klc` reading (2026-12-09)

- The `.klc` reader leaves out, with a warning, the lines MSKLC's compiler only warns about (an unknown virtual key, a
  bad cell of a `LIGATURE` or SGCAP continuation line, a `LIGATURE` column that is no number, a key name or `DEADKEY`
  pair without its second part, a `MODIFIERS` entry without a bit) and reads a number in place of a `MODIFIERS` bit
  name as the constant of that value: the reference specification's MSKLC observations `tests/klc-format/README.md`
  and `expected.txt` (warnings and exit 0) and `tests/dll-format/README.md` (the `mod-number` and `deadkey-order`
  rows), already listed above. Nothing else was read.

## Reloading a layout's tables in the session (2026-12-13)

- Microsoft Learn `LoadKeyboardLayoutW` (https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-loadkeyboardlayoutw)
  and `UnloadKeyboardLayout` (https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-unloadkeyboardlayout),
  read 2026-12-13: the flags (`KLF_REPLACELANG`, `KLF_REORDER`, ...) and that an unload fails for a preloaded layout
  or one in use. The rest is our own guest measurements of 2026-12-13 on Windows 11 x64, black-box only (registry,
  files, typing through the VM keyboard, screen grabs); nothing disassembled. Used for the "Typing" sentence of
  docs/installer.md §2.2.

## VIA and Vial saved layouts (2026-12-13)

- Spec repository: `targets/qmk.md` §6 and §10, `targets/qmk-default-keycode.tsv` (the `via` column), Q22. The file
  shapes and load behaviour come from there; the spec's `CLEAN-ROOM.md` ("QMK, VIA, Vial and Kanata") lists the
  application sources read (VIA github.com/the-via/app, Vial github.com/vial-kb/vial-gui; GPL, facts and names only).
- Our own checks, outside this repository: QMK's `qmk via2json` and host tests on the written files (boards `dz60`
  and `crkbd/rev1`, QMK 0.34.8), and Vial's own loader run unchanged on written `.vil` files against a simulated
  board. No code or table of VIA, Vial or QMK is in `target/qmk/via`.

## `.dof` and akl.gg layout files (2026-12-13)

- The spec repository's `coverage/dof.md`, `coverage/akl.md`, `targets/dof.md`, `targets/akl.md` and their position
  tables at kbl-spec 5d64638, which name their own sources (libdof, akl.gg's import and download).
- libdof (https://github.com/O-X-E-Y/libdof, Apache-2.0) at commit 4868cf5: `src/dofinitions.rs`, the names it reads
  for special keys and fingers (case ignored, `\~`, `\*`, `#`, `\#`, `\@`, `\&` prefixes); read for behaviour, no code
  copied.
- For the measurement of docs/dof-akl.md §3 only, not in the repository: five `.dof` files of
  https://github.com/O-X-E-Y/oxeylyzer-2 (`layouts/`), libdof's `example_dofs/` and five akl.gg layout files the spec
  piece made locally with akl.gg's own converter. No network access to akl.gg or akldb.org by the tool.

## keyd (2026-12-20, format 0.13)

- The spec repository at 27166a4: SPEC §1.1 and §16.20, `targets/keyd.md`, `targets/keyd-default-keyname.tsv`,
  `coverage/keyd.md` and the schema 0.13; its `CLEAN-ROOM.md` ("keyd") lists what of keyd it read. The section shape,
  values, limits and import rules come from there.
- keyd v2.6.0 (https://github.com/rvaiya/keyd, MIT, commit 7c0aecb): `data/unicode.txt` (the input of
  tools/genkeydunicode; its code points, in keyd's order, are `target/keyd/compose/keyd-unicode.txt`, NOTICE item 12),
  `data/keyd.compose` (compared line by line in `TestKeydComposeFile`, not copied), `scripts/generate_xcompose`
  (which code points the table holds), `Makefile` (where `make install` puts the configuration folder and the
  compose file, for install.sh) and `docs/keyd.scdoc` (the compose file's path and the `~/.XCompose` advice). Read for
  facts only; no code copied.
- For the checks of docs/keyd.md, not in the repository: the round's keyd harness (keyd's own `test-io` and
  libxkbcommon in a container) and keyd's shipped layout snippets, read in the work folder only.
