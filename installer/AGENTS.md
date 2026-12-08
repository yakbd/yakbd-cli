# installer: agent rules

Layout installers (`yakbd installer`) and the YAKBD installers `yakbd-cli-setup.exe` and `yakbd-gui-setup.exe`. The contract is `docs/installer.md`
(design, payload, resources) and `docs/installer-cli.md` (command line, exit codes); the spec repo's
`targets/windows-install.md` and the reference spec's `installation` text are the normative sources.

    go test ./installer/...
    go run ./tools/buildstub      # after any change to a package compiled into the stub (root AGENTS.md)
    go run ./tools/toolsetup -o DIR/yakbd-cli-setup.exe   # without -o it writes into the repository root;
                                                          # -editor BUILD=DIR -editor-json FILE: yakbd-gui-setup.exe
                                                          # (docs/installer-cli.md §12.1); reproducible; releases:
                                                          # go run ./tools/release (docs/release.md)

- The YAKBD installers' decisions (components, versions, PATH, settings) are one function,
  `toolsetup.Decide`, for the command line and the wizard; the wizard's rules are `toolsetup.Wizard`; the Win32
  window (`installer/toolstub/wizard_windows.go`) only draws it. Its window class and control ids are a contract
  with `tools/instcheck` (docs/installer-cli.md §12.5).
- Put every install decision (files per machine, KLID and Layout Id, value order, rollback, upgrade, repair,
  uninstall) in `installer/setup` behind the `System` interface and test it against the in-memory Windows of
  `installer/setup/fake_test.go`. `installer/stub`, `installer/toolstub` and `installer/winhost` only map calls to
  the Windows API, with plain `syscall`.
- The stub is one `windows/386` program for x86, x64 and ARM64 machines. Build it only through `tools/buildstub`
  (`installer/stubbuild` holds the fixed flags); a hand-made `go build` gives different bytes.
- `installer/exeres` is added when `yakbd installer` writes the file and is not compiled into the stub; changing it
  needs no stub rebuild.
- The layout installers never use the network: no `net`, `crypto/tls` or `internal/update` in `installer/stub`
  (`TestStubStaysOffline`). The YAKBD setup wizard's update check (`toolstub` `updateCheck`, the note in
  `toolsetup.Wizard.Update`) only opens a constant release address in the browser; it never downloads or runs a file
  (the editor's "Download and install" downloads through `yakbd version -check -download`, docs/updates.md).
- Files in use: the YAKBD installers ask Restart Manager before they change anything (`toolsetup.FilesInUse`, the
  syscalls in `installer/toolstub/rm_windows.go`, kept out of `winhost`, which the layout stub compiles) and never
  replace a file at the next restart (docs/installer-cli.md §12.2). The layout installers rename a loaded file aside and
  restart ctfmon (docs/installer.md §2.2), with the restart path as the fallback.
- Installers are unsigned on purpose and there is no `.msi` (owner decisions). Keep the payload findable from the
  section table, so that a signature can be appended later (`docs/installer.md` §5).
- The command line follows `msiexec` switches and exit codes. A change there is a change to `docs/installer-cli.md`
  first; its tables drive the `installer/cmdline` tests.
