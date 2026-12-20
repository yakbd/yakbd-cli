package keyd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"strings"
	"time"

	"github.com/yakbd/yakbd-cli/target/keyd/build"
	"github.com/yakbd/yakbd-cli/target/keyd/compose"
)

// File is one file of a build, by its path under the build's folder.
type File struct {
	Path string
	Data []byte
	Exec bool
}

// Archive is the release form (kbl D-R29-5): <name>.tar.gz with <name>.conf, <name>.compose (when the layout sends
// characters U+0080 and above), install.sh and README under <name>/. The archive is deterministic: fixed order,
// times and owners. title is the layout's name for the README (metadata.name).
func Archive(res *build.Result, title string) ([]byte, error) {
	top := LayoutName(res)
	fs := append(Files(res), File{Path: "install.sh", Data: InstallScript(res), Exec: true}, File{Path: "README", Data: Readme(res, title)})
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	gz.ModTime = time.Unix(0, 0)
	tw := tar.NewWriter(gz)
	mtime := time.Unix(0, 0).UTC()
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: top + "/", Mode: 0o755, ModTime: mtime, Format: tar.FormatPAX}); err != nil {
		return nil, err
	}
	for _, f := range fs {
		mode := int64(0o644)
		if f.Exec {
			mode = 0o755
		}
		h := &tar.Header{Typeflag: tar.TypeReg, Name: top + "/" + f.Path, Mode: mode, Size: int64(len(f.Data)), ModTime: mtime, Format: tar.FormatPAX}
		if err := tw.WriteHeader(h); err != nil {
			return nil, err
		}
		if _, err := tw.Write(f.Data); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// shq quotes s for a POSIX shell.
func shq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// InstallScript is install.sh (POSIX sh): it says what it does, checks that keyd is installed and that the layout's
// compose lines match the installed keyd's compose file, copies <name>.conf to keyd's configuration folder and runs
// keyd reload (with sudo, the only two steps that need root), and adds the compose lines to the user's Compose files
// as one marked block, with the file rules and backups of the XKB install script (docs/linux.md). --uninstall
// removes exactly that file and those blocks, also when keyd is no longer installed. A <name>.conf in that folder
// without the line [<name>:layout] is not yakbd's for this layout: install stops and changes nothing, uninstall
// leaves it alone. The name comes from the validated rule name ([a-z0-9_]).
func InstallScript(res *build.Result) []byte {
	n := LayoutName(res)
	comp := ""
	if len(res.Compose) > 0 {
		comp = n + ".compose"
	}
	var s strings.Builder
	s.WriteString(`#!/bin/sh
# Installs the keyd layout below, or removes it with --uninstall. Written by yakbd (docs/keyd.md).
# It changes only:
#   <keyd's configuration folder, /etc/keyd>/<name>.conf: copied with sudo, then sudo keyd reload;
#   for characters U+0080 and above, the Compose file: a new ~/.XCompose, or one marked block in each Compose file
#   you already have (a copy of each such file is kept as <file>.yakbd-backup first).
# KEYD_CONFIG_DIR names another configuration folder, KEYD_COMPOSE keyd's compose file (keyd.compose of keyd's
# data folder, by default /usr/share/keyd or /usr/local/share/keyd).
set -eu
`)
	fmt.Fprintf(&s, "NAME=%s\nCOMPOSE=%s\nKEYD_VERSION=%s\n", shq(n), shq(comp), shq(compose.KeydVersion))
	s.WriteString(`
HERE=$(cd "$(dirname "$0")" && pwd)
CONF=${XDG_CONFIG_HOME:-$HOME/.config}
ETC=${KEYD_CONFIG_DIR:-/etc/keyd}
CB="# yakbd keyd $NAME begin"
CE="# yakbd keyd $NAME end"

# asroot CMD...: run CMD as root, with sudo unless this script already runs as root.
asroot() {
	if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi
}

# strip FILE BEGIN END: remove the lines from BEGIN to END (the marked block) from FILE.
strip() {
	[ -f "$1" ] || return 0
	awk -v b="$2" -v e="$3" '$0 == b { skip = 1; next } $0 == e { skip = 0; next } !skip' "$1" > "$1.yakbd-tmp"
	# written back in place: a symbolic link and the file's mode stay
	cat "$1.yakbd-tmp" > "$1"
	rm -f "$1.yakbd-tmp"
}

# block FILE BEGIN END TEXT: replace the marked block of FILE by TEXT, at the end of the file.
block() {
	strip "$1" "$2" "$3"
	{ printf '%s\n' "$2"; printf '%s\n' "$4"; printf '%s\n' "$3"; } >> "$1"
}

composefiles() {
	for f in "$CONF/XCompose" "$HOME/.XCompose" "$CONF/gtk-4.0/Compose"; do
		[ -f "$f" ] && printf '%s\n' "$f"
	done
	[ -n "${XCOMPOSEFILE:-}" ] && printf '%s\n' "$XCOMPOSEFILE"
	return 0
}

# ours: there is no $ETC/$NAME.conf, or it holds the line [$NAME:layout] (every .conf yakbd writes for
# the layout does; a configuration of the user's own, such as keyd's default.conf, does not).
ours() {
	[ ! -e "$ETC/$NAME.conf" ] || grep -qxF "[$NAME:layout]" "$ETC/$NAME.conf"
}

needkeyd() {
	if ! command -v keyd > /dev/null 2>&1; then
		echo "install.sh: keyd is not installed (no keyd command on PATH); install keyd first: https://github.com/rvaiya/keyd" >&2
		exit 1
	fi
}

uninstall() {
	echo "Removing the keyd layout $NAME:"
	KEEP=
	if [ -e "$ETC/$NAME.conf" ] && [ ! -r "$ETC/$NAME.conf" ]; then
		KEEP="cannot be read, so it is left alone"
	elif ! ours; then
		KEEP="was not written by yakbd for this layout (no [$NAME:layout] line): it is left alone"
	fi
	if [ -n "$KEEP" ]; then
		echo "  $ETC/$NAME.conf $KEEP"
	elif [ -f "$ETC/$NAME.conf" ]; then
		echo "  sudo rm $ETC/$NAME.conf, then sudo keyd reload"
	fi
	[ -n "$COMPOSE" ] && echo "  and its marked block from your Compose files"
	if [ -z "$KEEP" ] && [ -f "$ETC/$NAME.conf" ]; then
		asroot rm -f "$ETC/$NAME.conf"
		if command -v keyd > /dev/null 2>&1; then asroot keyd reload; else echo "  keyd is not installed: no keyd reload"; fi
	fi
	composefiles | while IFS= read -r f; do
		[ -w "$f" ] || continue
		strip "$f" "$CB" "$CE"
		# a file this script created and that now holds nothing else
		if [ "$(head -n 1 "$f")" = "# Created by yakbd" ] && [ -z "$(grep -v '^#' "$f" | grep -v '^include "%L"$' | grep -v '^$' || true)" ]; then
			rm -f "$f"
		fi
	done
	echo "Removed the keyd layout $NAME."
}

install() {
	echo "Installing the keyd layout $NAME:"
	echo "  sudo cp $NAME.conf $ETC/$NAME.conf, then sudo keyd reload (both need root)"
	[ -n "$COMPOSE" ] && echo "  and the layout's compose lines as one marked block in your Compose files (no root)"
	needkeyd
	if [ ! -d "$ETC" ]; then
		echo "install.sh: keyd's configuration folder $ETC does not exist; is keyd installed? (KEYD_CONFIG_DIR names another one)" >&2
		exit 1
	fi
	if [ -n "$COMPOSE" ]; then
		KC=${KEYD_COMPOSE:-}
		if [ -z "$KC" ]; then
			for f in /usr/share/keyd/keyd.compose /usr/local/share/keyd/keyd.compose; do
				[ -f "$f" ] && { KC=$f; break; }
			done
		fi
		if [ -n "$KC" ] && [ -f "$KC" ]; then
			DIFF=$(grep -Fxv -f "$KC" "$HERE/$COMPOSE" || true)
			if [ -n "$DIFF" ]; then
				echo "install.sh: warning: $(printf '%s\n' "$DIFF" | wc -l | tr -d ' ') of the layout's compose lines are not in $KC:" >&2
				echo "  this layout was written for keyd $KEYD_VERSION; with another keyd version its characters U+0080 and above may type other characters." >&2
			fi
		else
			echo "install.sh: keyd's compose file was not found (KEYD_COMPOSE names it); the compose lines are not checked against it." >&2
		fi
	fi
	if [ -e "$ETC/$NAME.conf" ] && [ ! -r "$ETC/$NAME.conf" ]; then
		echo "install.sh: $ETC/$NAME.conf exists and cannot be read, so it is not known whether yakbd wrote it; nothing was changed." >&2
		exit 1
	fi
	if ! ours; then
		echo "install.sh: $ETC/$NAME.conf exists and was not written by yakbd for this layout (it has no [$NAME:layout] line);" >&2
		echo "  nothing was changed. Move that file away, or give the layout another name with targets.keyd.name and build it again." >&2
		exit 1
	fi
	[ -f "$ETC/$NAME.conf" ] && echo "  ($ETC/$NAME.conf, an earlier build of this layout, is replaced)"
	asroot cp "$HERE/$NAME.conf" "$ETC/$NAME.conf"
	asroot keyd reload
	if [ -n "$COMPOSE" ]; then
		SEQ=$(cat "$HERE/$COMPOSE")
		# Two targets, as for an XKB layout (docs/linux.md): the file libxkbcommon and Qt read, and the one GTK 4 reads.
		LXC=
		if [ -n "${XCOMPOSEFILE:-}" ]; then LXC=$XCOMPOSEFILE
		elif [ -f "$CONF/XCompose" ]; then LXC=$CONF/XCompose
		elif [ -f "$HOME/.XCompose" ]; then LXC=$HOME/.XCompose
		fi
		GTK=
		if [ -f "$CONF/gtk-4.0/Compose" ]; then GTK=$CONF/gtk-4.0/Compose
		elif [ -f "$HOME/.XCompose" ]; then GTK=$HOME/.XCompose
		fi
		DONE=
		for f in "$LXC" "$GTK"; do
			[ -n "$f" ] && [ -f "$f" ] || f=$HOME/.XCompose
			# both can name ~/.XCompose: one block
			[ "$f" = "$DONE" ] && continue
			DONE=$f
			if [ ! -f "$f" ]; then
				printf '%s\n' "# Created by yakbd" 'include "%L"' > "$f"
			elif [ ! -w "$f" ]; then
				echo "install.sh: $f cannot be written (keyd's own compose file through a link?); it needs the lines of $HERE/$COMPOSE" >&2
				continue
			elif [ ! -f "$f.yakbd-backup" ] && [ "$(head -n 1 "$f")" != "# Created by yakbd" ]; then
				cp "$f" "$f.yakbd-backup"
			fi
			block "$f" "$CB" "$CE" "$SEQ"
			echo "Compose lines: in $f."
		done
	fi
	echo "Installed the keyd layout $NAME."
	echo "  Characters U+0080 and above type where the display server's layout is US and the program reads the Compose file"
	echo "  (programs read it when they start); they do not type on the text console. Remove it with: $0 --uninstall"
}

case "${1:-}" in
--uninstall) uninstall ;;
"") install ;;
*) echo "usage: $0 [--uninstall]" >&2; exit 2 ;;
esac
`)
	return []byte(s.String())
}

// Readme is the archive's README.
func Readme(res *build.Result, title string) []byte {
	n := LayoutName(res)
	var s strings.Builder
	fmt.Fprintf(&s, "%s: a keyd layout for Linux (keyd %s)\n\n", strings.Join(strings.Fields(title), " "), compose.KeydVersion)
	fmt.Fprintf(&s, "Layout name: %s\n\nInstall:  ./install.sh\nRemove:   ./install.sh --uninstall\n\n", n)
	s.WriteString("Requirements: keyd installed and running (https://github.com/rvaiya/keyd); the display server's keyboard layout\nset to US.\n\n")
	s.WriteString("What install.sh does:\n")
	fmt.Fprintf(&s, "- copies %s.conf to /etc/keyd/ (KEYD_CONFIG_DIR names another folder) and runs keyd reload; these two\n  steps need root, and the script runs them with sudo\n", n)
	if len(res.Compose) > 0 {
		fmt.Fprintf(&s, "- compares %s.compose with keyd's compose file (/usr/share/keyd/keyd.compose or\n  /usr/local/share/keyd/keyd.compose, or KEYD_COMPOSE) and warns when a line differs\n", n)
		s.WriteString("- adds the lines of " + n + ".compose as a marked block to the Compose file libxkbcommon and Qt read\n" +
			"  ($XCOMPOSEFILE, else ~/.config/XCompose or ~/.XCompose) and to the one GTK 4 reads\n" +
			"  (~/.config/gtk-4.0/Compose, else ~/.XCompose), keeping a copy as <file>.yakbd-backup; where no such file\n" +
			"  exists it writes ~/.XCompose. Programs read it when they start.\n")
	}
	s.WriteString("If /etc/keyd/" + n + ".conf exists and is not a build of this layout (it has no line [" + n + ":layout]), such as\n" +
		"your own configuration, install.sh stops and changes nothing: move that file away, or give the layout another\n" +
		"name with targets.keyd.name.\n" +
		"Uninstall removes exactly that file and those blocks, and runs keyd reload.\n\n")
	if len(res.Compose) > 0 {
		s.WriteString("keyd sends characters U+0080 and above as compose sequences. They type where the display server's layout is\n" +
			"US and the program reads the compose lines; they do not type on the text console.\n\n")
	}
	s.WriteString("The layout was checked with keyd's test harness (its configuration and keyboard code), not on a running daemon.\n")
	return []byte(s.String())
}
