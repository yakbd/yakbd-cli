# keyd

yakbd writes a keyd configuration file (`.conf`) from a `.kbl.json` file, an installer for it, and reads keyd's
`.conf` files and layout snippets back. keyd is a Linux key remapping daemon: it reads the keys of the keyboard and
sends other keys in their place. It types a character outside ASCII by sending a compose sequence, which the
program on the screen turns into the character through its Compose file. What every choice means is the kbl
specification's `targets/keyd.md` and `coverage/keyd.md`, in [`yakbd/kbl-spec`](https://github.com/yakbd/kbl-spec)
(format 0.13).

## What it needs

- keyd installed and running (the output is written for keyd v2.6.0).
- The compose lines of the layout where the programs read them. The installer adds them to your Compose file; keyd's
  own compose file (`keyd.compose` of keyd's data folder) holds them too.
- US as the display server's keyboard layout: keyd sends US keys.
- A graphical session for characters U+0080 and above: they do not type on the text console.

yakbd checks its output with keyd's own test program (keyd v2.6.0 `test-io`, no device and no running daemon) and
libxkbcommon with the US layout. It has not been measured on a running keyd.

## Build

The layout file must add the target: `"targets": {"keyd": {}}`, `{}` for its default rules
([targets.md](targets.md#add-a-target-to-the-file)). The member is new in format 0.13: a file of
format 0.12 that holds it is refused until its `"kbl"` and `"$schema"` say 0.13 ([commands.md](commands.md#validate)).

    yakbd compile -target keyd layout.kbl.json            # <name>.conf, and <name>.compose for characters U+0080 and above
    yakbd compile -target keyd -o out layout.kbl.json     # into the folder out
    yakbd installer -target keyd layout.kbl.json          # <name>.tar.gz
    yakbd validate -target keyd layout.kbl.json           # the build's report, nothing written
    yakbd pin -target keyd layout.kbl.json                # targets.keyd written into the file
    yakbd convert layout.kbl.json mine.conf               # mine.conf, and mine.compose next to it

`<name>` is `targets.keyd.name`, else made from `metadata.id` (lower case, `_` for other characters, at most 15
characters; rule `name`). It names the layout in `[global] default_layout` and is the prefix of every section.

The `.conf` file:

    # <metadata.name>
    [ids]
    *                                  # targets.keyd.ids: the keyboards it applies to (rule ids: every keyboard)
    [global]
    default_layout = <name>
    [<name>:layout]                    # the base layer; shift, altgr and capslock reach the other sections
    [<name>_shift:S]
    [<name>_altgr:G]
    [<name>_altgr+<name>_shift]        # Shift+AltGr
    [<name>_caps] ...                  # the Caps Lock layers, when the file has its own (rule capsLock)
    [<name>_d1] ...                    # one section per dead key, reached with oneshot()

- Each key of a section types its binding: an ASCII character as the US key, another character as its compose
  sequence, several characters as `macro()`, a dead key as `oneshot()` of its section. A key the Shift or
  AltGr layer leaves unbound is `noop` there, so nothing types. A key the Caps Lock layer leaves out types as
  without Caps Lock (nothing with `settings.capsLockFallback` `false`).
- Key names come from `targets.keyd.keys.<p>.name`, else from the position table (rule `keyName`).
- Caps Lock: with Caps Lock layers in the file, Caps Lock toggles a keyd layer of them (rule `capsLock`); else Caps
  Lock goes to the display server.
- Dead keys: after the dead key, a key with an entry types its result; a key without one types its own output (the
  spacing text is lost), Space types the spacing text when the dead key has an entry for Space, else a space,
  and the dead key again types nothing (`keyd.deadKeyFallback`).
- The `.compose` file holds the lines of keyd's compose file for the characters the layout types, one per character.

What keyd cannot do is reported with the `keyd.*` kinds ([report-file.md](report-file.md)): characters keyd's table
lacks, outputs longer than a macro holds, more than 26 layers or 256 macros, a file over keyd's size limit, the
Unicode note (`keyd.unicodeNeedsCompose`), dead keys under Caps Lock. Transforms, markers and settings are not
compiled.

`pin -target keyd` writes `ids`, `name`, the key name of every position, `capsLock` and the order of the dead keys.

## Installer

`<name>.tar.gz` holds the folder `<name>/` with `<name>.conf`, `<name>.compose` (when the layout has characters
U+0080 and above), `install.sh` and a README.

    tar xzf <name>.tar.gz && ./<name>/install.sh           # install
    ./<name>/install.sh --uninstall                        # remove

`install.sh` (POSIX `sh`) first says what it will do. It stops when the `keyd` command is missing or keyd's
configuration folder does not exist. It also stops, and changes nothing, when `/etc/keyd/<name>.conf` exists
without the line `[<name>:layout]` that every build of the layout holds: that file is not this layout's, for
example your own `default.conf` for a layout named `default`. Move the file away, or give the layout another name
with `targets.keyd.name`. Then it:

- copies `<name>.conf` to `/etc/keyd/` (replacing an earlier build of the layout) and runs `keyd reload`, with
  `sudo` for these two steps only;
- compares the compose lines with keyd's installed compose file and warns when lines differ (another keyd version
  may type other characters);
- adds the compose lines as one marked block to your Compose file, as the XKB installer does ([linux.md](linux.md)):
  the file libxkbcommon and Qt read and the one GTK 4 reads, a new `~/.XCompose` when you have none. It keeps a
  copy of a file it changes as `<file>.yakbd-backup`. Run again, it replaces its block.

`--uninstall` removes `/etc/keyd/<name>.conf` when it holds the line `[<name>:layout]` (with `sudo`, then
`keyd reload` when keyd is installed) and leaves any other file of that name alone. It removes its block from the
Compose files, also when keyd is no longer installed, and a `~/.XCompose` it created when nothing else is left in
it.

`KEYD_CONFIG_DIR` names another configuration folder, `KEYD_COMPOSE` keyd's compose file. Programs read the
Compose file when they start.

## Import

    yakbd convert -from keyd mine.conf mine.kbl.json
    yakbd convert -from keyd /usr/share/keyd/layouts/de de.kbl.json    # a layout snippet of keyd

The import reads the layout section that `[global] default_layout` names, else the first one, with its Shift, AltGr,
Shift+AltGr, Caps Lock and dead-key (`oneshot()`) sections. Keys a section leaves out get what keyd types there
(`coverage/keyd.md` §3): a character key of the US layout that the layout section leaves out gets its US
character in the base layer, and one the Shift section leaves out the US Shift character in `shift`.
It always writes the `.kbl.json` file and adds `targets.keyd`. What it does not take (other actions, keys with
modifiers, `include` lines, other sections and layouts) is in the report by kind (`keyd.entryDropped`,
`keyd.sectionDropped`, `keyd.includeDropped`, `keyd.memberDropped`); comments and the order of lines are not kept
(`keyd.syntaxDetailsIgnored`).

## Checked

Through keyd v2.6.0's `test-io` and libxkbcommon (US layout, the written compose lines): the kbl-spec example and
three test layouts (dead keys, chained dead keys, Caps Lock layers, multi-character outputs, Cyrillic, an ASCII-only
layout) type every binding and dead-key entry of their `.kbl.json` file, and `keyd check` passes. Eleven of keyd's
shipped snippets, imported and written again, type what the snippet types, except where `coverage/keyd.md` §3 leaves
a key unbound: AltGr or Shift+AltGr on a key whose base or Shift character is outside ASCII and that the section
leaves out (keyd sends that character's sequence with Alt held). `install.sh` and `--uninstall` ran as a non-root
user with stand-ins for `sudo` and `keyd`. Not checked on a running keyd.
