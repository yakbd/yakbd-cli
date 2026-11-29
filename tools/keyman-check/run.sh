#!/bin/bash
# keyman-check driver: builds yakbd and the test images, prepares every case of cases.tsv with yakbd, then runs the
# Keyman venues in containers and writes OUTDIR/summary.txt (one line per case and venue) plus OUTDIR/logs/.
#
# usage: tools/keyman-check/run.sh OUTDIR
#
# Venues (README.md): kmc (compile to .kmx and .kmp), core (Keyman Core's LDML unit runner on the CLDR test files),
# ibus (ibus-keyman in Xvfb: install the .kmp, select it, type by key code, read back from a GTK 4 window),
# touch (KeymanWeb in headless Chromium: a .kmn + .keyman-touch-layout compiled to .js, tapped with touch events).
#
# Environment:
#   KEYMAN_CHECK_PREFIX   prefix of every image and container name (default "keyman-check-")
#   KEYMAN_CHECK_VENUES   venues to run (default "kmc core ibus touch"; kmc always runs when a later one does)
#   KEYMAN_CHECK_NO_BUILD set to skip the image builds (reuse the images of an earlier run)
#   KEYMAN_CHECK_MAX      expectations per layout for the ibus venue (default 0: all)
#
# Needs Go (to build yakbd) and Docker (rootless is fine); no root, no KVM. MIT-0.
set -u
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/../.." && pwd)
out=${1:?usage: run.sh OUTDIR}
mkdir -p "$out"; out=$(cd "$out" && pwd)
prefix=${KEYMAN_CHECK_PREFIX:-keyman-check-}
venues=" ${KEYMAN_CHECK_VENUES:-kmc core ibus touch} "
max=${KEYMAN_CHECK_MAX:-0}
w=$out/work
rm -rf "$w" "$out/logs"; mkdir -p "$w/cases" "$out/logs"
summary=$out/summary.txt
: > "$summary"
say() { echo "$*" >> "$summary"; }
# loss codes of a yakbd log, sorted and joined
codes() { grep -o '\[[a-zA-Z]*\.[a-zA-Z.]*\]' "$1" 2>/dev/null | tr -d '[]' | sort -u | tr '\n' ' ' | sed 's/ $//'; }

# 1. yakbd and kmprep (host Go)
if ! (cd "$repo" && CGO_ENABLED=0 go build -o "$w/yakbd" ./cmd/yakbd && go build -o "$w/kmprep" ./tools/keyman-check/kmprep &&
       CGO_ENABLED=0 go build -o "$w/kmwtouch" ./tools/keyman-check/kmwtouch) \
     > "$out/logs/go-build.log" 2>&1; then
  say "prepare - - FAIL go build failed, see logs/go-build.log"; cat "$summary"; exit 1
fi
Y=$w/yakbd

# 2. cases: OUTDIR/work/cases/<case>/ holds pid (the Keyman keyboard id: the one yakbd's Keyman target chose;
# for the kmn kind the case name, lower case, '_' for '-'), km/<pid>/ (what compile -target keyman -kmc off writes),
# <pid>.xml (its CLDR keyboard source), <pid>-test.xml (the CLDR test file yakbd writes from the layout's tests), orig/ (cldr kind:
# the original pair), <pid>.kmn (kmn kind), expect.tsv (what the layout types, from yakbd compile -target xkb
# -emit-expectations: the model, keyed by position).
while IFS=$'\t' read -r case kind src tests steps; do
  case $case in ''|'#'*) continue ;; esac
  d=$w/cases/$case; mkdir -p "$d"; log=$out/logs/prepare-$case.log
  pid=$(echo "$case" | tr 'A-Z-' 'a-z_'); echo "$pid" > "$d/pid"
  kbl=$d/layout.kbl.json
  case $kind in
    kbl) cp "$repo/$src" "$kbl" ;;
    klc) "$Y" convert -q "$repo/$src" "$kbl" > "$log" 2>&1 ;;
    cldr) "$Y" convert -q -tests "$repo/$tests" "$repo/$src" "$kbl" > "$log" 2>&1
          mkdir -p "$d/orig"; cp "$repo/$src" "$d/orig/original.xml"; cp "$repo/$tests" "$d/orig/original-test.xml" ;;
    kmn) cp "$repo/$src" "$d/$pid.kmn"; cp "$(dirname "$repo/$src")/expect.tsv" "$d/expect.tsv"
         cp "$(dirname "$repo/$src")"/*.keyman-touch-layout "$d/" 2>/dev/null
         say "yakbd $case convert INFO hand-written Keyman source, not from yakbd"; continue ;;
    kmnb) # route B: yakbd writes the .kmn and its touch layout from a .kbl.json (or another input it reads);
         # expectations from cases/<case>/expect.tsv, else beside the source; the steps column holds convert flags
         exp=$here/cases/$case/expect.tsv; [ -f "$exp" ] || exp=$(dirname "$repo/$src")/expect.tsv
         cp "$exp" "$d/expect.tsv"
         flags=(); [ "$steps" != - ] && read -r -a flags <<< "${steps//,/ }"
         if "$Y" convert -q "${flags[@]}" "$repo/$src" "$d/$pid.kmn" > "$log" 2>&1; then
           say "yakbd $case convert-kmn PASS losses: $(codes "$log")"
         else
           say "yakbd $case convert-kmn FAIL $(codes "$log")"
         fi
         continue ;;
  esac
  if [ ! -s "$kbl" ]; then say "yakbd $case import FAIL $(codes "$log")"; continue; fi
  # yakbd's Keyman target without kmc (the sources and the kmc commands); the keyboard id it chose is the pid
  rm -rf "$d/km"
  if "$Y" compile -q -target keyman -route ldml -kmc off -o "$d/km" "$kbl" >> "$log" 2>&1 && [ "$(ls "$d/km" | wc -l)" = 1 ]; then
    pid=$(ls "$d/km"); echo "$pid" > "$d/pid"; cp "$d/km/$pid/source/$pid.xml" "$d/$pid.xml"
    if [ -d "$d/orig" ]; then mv "$d/orig/original.xml" "$d/orig/$pid.xml"; mv "$d/orig/original-test.xml" "$d/orig/$pid-test.xml"; fi
    say "yakbd $case keyman PASS keyboard $pid; losses: $(codes "$log")"
  else
    say "yakbd $case keyman FAIL $(codes "$log")"; continue
  fi
  [ "$tests" != - ] && "$w/kmprep" -tests "$d/$pid-test.xml" "$kbl" >> "$log" 2>&1
  if "$Y" compile -q -target xkb -emit-expectations -max-expectations "$max" -o "$d/xkb" "$kbl" >> "$log" 2>&1; then
    cp "$d/xkb/expect.tsv" "$d/expect.tsv"
  else
    say "yakbd $case expectations FAIL compile -target xkb: $(codes "$log")"
  fi
done < "$here/cases.tsv"
chmod -R a+rwX "$w" "$out/logs"

build() { # build NAME: the image images/NAME.Dockerfile (context tools/, for the shared X11 helpers)
  [ -n "${KEYMAN_CHECK_NO_BUILD:-}" ] && return 0
  docker build -t "$prefix$1" -f "$here/images/$1.Dockerfile" "$here/.." > "$out/logs/build-$1.log" 2>&1 && return 0
  say "build $1 - FAIL see logs/build-$1.log"; return 1
}
stage() { # stage IMAGE USER SCRIPT: one container; its result lines go to the summary
  local img=$1 user=$2 script=$3
  docker run --rm --name "$prefix$script" -u "$user" -v "$w:/w" -v "$out/logs:/logs" -v "$here:/keyman-check:ro" -v "$here/../xkb-check:/xkb-check:ro" \
    -e KEYMAN_NOSENTRY=1 "$prefix$img" bash "/keyman-check/$script.sh" 2> "$out/logs/$script.stderr" |
    grep -E '^(version|kmc|core|ibus|touch) ' | tee -a "$summary" | grep -c . > "$out/logs/$script.count"
  [ "$(cat "$out/logs/$script.count")" -gt 0 ] || say "$script - - FAIL no result lines (see logs/$script.stderr)"
}

# 3. venues. In rootless Docker the container's root is the calling user, so the compiling stages run as root and
# leave files the host user owns; ibus runs as the image's user tester (it needs a home folder of its own).
case $venues in *" kmc "*|*" core "*|*" ibus "*) build kmc && stage kmc root kmc ;; esac
case $venues in *" core "*) build core && stage core root core ;; esac
case $venues in *" ibus "*) build ibus && stage ibus tester ibus ;; esac
case $venues in *" touch "*) build touch && stage touch root touch ;; esac

pass=$(grep -c ' PASS' "$summary"); fail=$(grep -c ' FAIL' "$summary")
say "total PASS=$pass FAIL=$fail"
cat "$summary"
