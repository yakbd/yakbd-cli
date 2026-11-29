#!/usr/bin/env bash
# Builds, without an emulator, everything the androidime cases need into OUTDIR (README.md):
#   <layout>/        the keyboard folder yakbd writes for each layouts/*.kbl.json (and each layouts/*.from input):
#                    compile -target androidime -package org.yakbd.check.<layout>.ime
#   <layout>.apk     the TEST-ONLY host app (tools/android-host) around it, applicationId org.yakbd.check.<layout>
#   app.apk          the text field of tools/android-check/app, for read-back
#   packages.txt     "<layout> <applicationId>" per line; build.txt: what was built and checked
# It also runs the keyboard engine's JVM tests (runtime/android/test) on a keyboard folder compiled with
# -package org.yakbd.runtime. Every failure stops the script.
#   build.sh OUTDIR       env YAKBD: a yakbd binary (default: go build from this checkout)
# Needs gradle 8.11, a JDK 17 and ANDROID_HOME (platform and build-tools 35).
set -euo pipefail
OUT=${1:?usage: build.sh OUTDIR}
HERE=$(cd "$(dirname "$0")" && pwd)
CLI=$(cd "$HERE/../.." && pwd)
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
BT=$(ls "$ANDROID_HOME/build-tools" | sort -V | tail -n 1)
TOOLS="$ANDROID_HOME/build-tools/$BT"
LOG="$OUT/build.txt"
HOST="$CLI/tools/android-host/host.sh"
fail() { echo "build: $*" | tee -a "$LOG" >&2; exit 1; }
{ echo "yakbd-cli $(git -C "$CLI" rev-parse HEAD 2>/dev/null || echo unknown)"; echo "build-tools $BT"; } > "$LOG"

Y=${YAKBD:-}
if [ -z "$Y" ]; then
  (cd "$CLI" && go build -o "$OUT/yakbd" ./cmd/yakbd) >> "$LOG" 2>&1 || fail "yakbd build failed"
  Y="$OUT/yakbd"
fi

# A layouts/<name>.from file names an input of another format inside this checkout: a .kps is converted to
# <name>.kbl.json first, every other input (a .kbdgen bundle) is compiled as it is.
mkdir -p "$OUT/inputs"
for f in "$HERE"/layouts/*.from; do
  [ -e "$f" ] || continue
  n=$(basename "$f" .from)
  src="$CLI/$(head -n 1 "$f")"
  case $src in
    *.kps) "$Y" convert -q "$src" "$OUT/inputs/$n.kbl.json" >> "$LOG" 2>&1 || fail "yakbd convert $n failed" ;;
    *) ln -sfn "$src" "$OUT/inputs/$n.${src##*.}" ;;
  esac
done

: > "$OUT/packages.txt"
for f in "$HERE"/layouts/*.kbl.json "$OUT"/inputs/*.kbl.json "$OUT"/inputs/*.kbdgen; do
  [ -e "$f" ] || continue
  n=$(basename "$f"); n=${n%.kbl.json}; n=${n%.kbdgen}
  id=org.yakbd.check.$(echo "$n" | tr -c 'a-z0-9\n' '_')
  "$Y" compile -target androidime -package "$id.ime" -o "$OUT/$n" -touch-file "$OUT/$n.json" \
    -report "$OUT/$n.report.json" "$f" >> "$LOG" 2>&1 || fail "yakbd compile $n failed"
  "$HOST" "$OUT/host/$n" "$OUT/$n.apk" "$id" 35 "$OUT/$n" >> "$LOG" 2>&1 || fail "host app of $n failed"
  {
    echo "== $n.apk"
    "$TOOLS/aapt2" dump badging "$OUT/$n.apk" | head -n 3
    "$TOOLS/aapt2" dump xmltree --file AndroidManifest.xml "$OUT/$n.apk"
  } >> "$LOG" 2>&1 || fail "$n.apk does not dump"
  grep -q "name(0x01010003)=\"$id.ime.YakbdIme\"" "$LOG" || fail "$n.apk has no service $id.ime.YakbdIme"
  echo "$n $id" >> "$OUT/packages.txt"
done

# The engine's JVM tests, on sources compiled with the package the tests are written in.
"$Y" compile -target androidime -q -package org.yakbd.runtime -o "$OUT/unit" "$HERE/layouts/touch-da.kbl.json" >> "$LOG" 2>&1 ||
  fail "yakbd compile unit failed"
"$HOST" "$OUT/host/unit" - org.yakbd.check.unit 35 "$OUT/unit" "$CLI/runtime/android/test" >> "$LOG" 2>&1 ||
  fail "engine tests failed (see $OUT/host/unit/build/reports/tests)"
echo "engine tests: PASS" >> "$LOG"

# The check app's text field writes what it receives to files/text.txt (debug build); built from a copy.
mkdir -p "$OUT/host/check-app" && cp -r "$CLI/tools/android-check/app/." "$OUT/host/check-app/"
gradle -q -p "$OUT/host/check-app" assembleDebug >> "$LOG" 2>&1 || fail "check app build failed"
cp "$(ls "$OUT"/host/check-app/build/outputs/apk/debug/*.apk | head -n 1)" "$OUT/app.apk"

n=$(wc -l < "$OUT/packages.txt")
[ "$(cut -d" " -f2 "$OUT/packages.txt" | sort -u | wc -l)" = "$n" ] || fail "two APKs share a package name"
if grep -q "uses-permission" "$LOG"; then fail "an APK asks for a permission"; fi
echo "built: $(cd "$OUT" && ls ./*.apk | tr '\n' ' ')" | tee -a "$LOG"
