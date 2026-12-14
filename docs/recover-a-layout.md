# Getting a layout back from an installed DLL

A Windows keyboard layout is a DLL file in `C:\Windows\System32`. If you have lost the `.klc` or `.kbl.json` source
of a layout that is still installed somewhere, yakbd can read that DLL and write an editable `.kbl.json` file whose
build gives the same key tables again. This works for DLLs built by MSKLC, by yakbd and by other tools that write
the usual layout DLL format.

Only recover layouts you have the right to: your own, or ones whose licence allows it. The layouts that come with
Windows are Microsoft's.

## 1. Find the DLL

On the Windows PC where the layout is installed, open a Command Prompt and search the registered layouts for the
name you see in the language list (here "My Layout"):

    reg query "HKLM\SYSTEM\CurrentControlSet\Control\Keyboard Layouts" /s /f "My Layout" /d

Each match prints a key named after the layout's eight-digit identifier, for example `...\Keyboard Layouts\a0000409`.
Ask that key for its file name:

    reg query "HKLM\SYSTEM\CurrentControlSet\Control\Keyboard Layouts\a0000409" /v "Layout File"

The value, for example `kbdmine.dll`, is a file in `C:\Windows\System32`. Copy it somewhere you can work with it,
for example `copy C:\Windows\System32\kbdmine.dll %USERPROFILE%\Documents\`. On 64-bit Windows this is the 64-bit
build (x64, or ARM64 on an ARM PC); either one is fine.

Note the last four digits of the identifier (`0409` above): they are the layout's language id, which the DLL
itself does not record.

## 2. Convert it

Copy the DLL to a machine with `yakbd` (any operating system) and run:

    yakbd convert kbdmine.dll kbdmine.kbl.json

Set `targets.windows.registration.langId` in the file to the language id from step 1 (`"langId": "0409"`, or
`-langid 0409` on `convert`, which writes the same value). Without it, the file has none: run on the Windows machine where the
layout is installed, `yakbd` takes it from the registry. Otherwise an installer built from the file takes the
language of the user's keyboard when it runs, and a bare DLL build (`compile`) asks for one (`windows.langIdMissing`; `validate -windows` reports it as a warning). The
report says what the import took and what the DLL could not tell. With `-langid 0409`:

    0 error(s), 0 warning(s), 0 accepted, 1 info; 0 loss(es), 0 default(s) used
    kbdmine.dll: info: langId 0409 from -langid [dll.registration]

Without `-langid` (and not on the machine where the layout is installed) it is a warning instead,
`dll.registrationMissing`, which asks for the language id and, when the DLL names no language tag either, for
`metadata.id`. On the machine where it is installed, a DLL that Windows registers under several languages also gets
this warning: the message lists the registrations (KLID and Layout Text; `kbdus.dll` has seven), and the report
file (`-report`) holds them in `detail.registry.candidates` ([report-file.md](report-file.md) §8). Set
`targets.windows.registration.langId` in the file to the one you mean, or convert again with `-langid XXXX`, or with
`-langid auto`, which takes the lowest KLID whose Layout Text is a plain layout name ("US", not "Chinese
(Traditional) - US Keyboard"). The rest of the registration (the identifier and the name Windows shows) lives in the registry, not in
the DLL, so the installer chooses it again by its default rules, as for every layout. Everything else the DLL holds is in the
file: every key on every layer, dead keys, ligatures, Caps Lock behaviour, key names, modifier settings and flags,
and the layout's name and copyright from the DLL's resources (its company name goes to `metadata.attribution`). What the reader accepts and how it maps each
part is in [`dll-import.md`](dll-import.md).

## 3. Check it and go on

    yakbd validate -windows kbdmine.kbl.json     # the file is valid and builds for Windows (with its langId)
    yakbd convert kbdmine.kbl.json kbdmine.klc   # a .klc file again, once the file adds "klc": {} to targets

From here the file is an ordinary `.kbl.json` file: edit it, build it with `yakbd compile`, or make an installer
with `yakbd installer`. To replace the installed layout with the rebuilt one, follow the side-by-side steps in
[`migrating-from-msklc.md`](migrating-from-msklc.md) §4: the installer will not overwrite a DLL it did not install.

The recovered file states what the DLL states, which is more than a `.klc` file usually does: the virtual key of
every scan code, the order of the tables, the flags. Two of these a `.klc` file never holds, and every import pins
them: `useTableA: false` (MSKLC adds its default keys where the DLL has none) and the order of the tables (MSKLC
orders them itself). The `.klc` file is written without them, with the warning `klc.importPinsDropped` (from yakbd
0.9.0; before, the export stopped). The keys of the DLL type as before. `"klc.importPinsDropped": "accept"` in the
file's `onLoss` or `targets.klc.onLoss` or `-accept
klc.importPinsDropped` silences it, `"error"` makes the export stop. Other details a `.klc` cannot hold (unusual
modifier bits or row attributes, scan codes without a key) stop the export with `klc.notRepresentable` errors that
list them. The `.kbl.json` file keeps them. Add `-msklc` to write a `.klc` file meant for MSKLC's editor.

## 4. Limits

- A DLL holds the compiled layout, not your source: comments and the formatting of your `.klc` file are gone.
- The keyboard type stored in the DLL is not kept unless you add `-keep-keyboard-type`.
- Some layout DLLs also export code that picks other layout DLLs (dispatchers). That code is not read
  (`dll.dispatcherNotRead`); the DLL's own table is.
- A file that is not a readable layout DLL is refused with `dll.malformed` and the reason. The reader checks every
  offset and size and never runs code from the DLL.
