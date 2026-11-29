#!/usr/bin/env bash
# Builds the APKs of the Android check (README.md) into OUTDIR:
#   yakbd-kcm.apk  the keyboard-layout APK yakbd writes from kbl/yakbd-kcm.kbl.json (needs Go);
#   yakbd-spec.apk, yakbd-klc.apk  the same target on the 0.3 spec example and on a .klc file;
#   kcm-nocode.apk, kcm-nodex.apk  keyboard-layout APKs without code (android:hasCode="false", and without
#                  that attribute), with aapt2, zipalign and apksigner only (no Gradle, no dex);
#   app.apk  the check app (text field, check keyboard, layout tool), with Gradle.
# All are signed with a key made for this run. Needs ANDROID_HOME, a JDK (keytool) and gradle on PATH.
set -euo pipefail
OUT=${1:?usage: build.sh OUTDIR}
HERE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
PLATFORM=android-35
BT=$(ls "$ANDROID_HOME/build-tools" | sort -V | tail -n 1)
TOOLS="$ANDROID_HOME/build-tools/$BT"
JAR="$ANDROID_HOME/platforms/$PLATFORM/android.jar"
if [ ! -f "$JAR" ]; then
  yes | "$ANDROID_HOME/cmdline-tools/latest/bin/sdkmanager" "platforms;$PLATFORM" > "$OUT/sdkmanager.txt"
fi
echo "build-tools $BT, $PLATFORM" > "$OUT/build.txt"

# A key for this run only.
keytool -genkeypair -keystore "$OUT/check.jks" -storepass checkpass -keypass checkpass -alias check \
  -keyalg RSA -keysize 2048 -validity 3650 -dname "CN=yakbd android-check" > /dev/null 2>&1

layout_apk() { # source folder, APK name
  local W="$OUT/$2-build"
  mkdir -p "$W"
  "$TOOLS/aapt2" compile --dir "$HERE/$1/res" -o "$W/res.zip"
  "$TOOLS/aapt2" link -o "$W/unaligned.apk" -I "$JAR" --manifest "$HERE/$1/AndroidManifest.xml" \
    --min-sdk-version 34 --target-sdk-version 35 "$W/res.zip"
  "$TOOLS/zipalign" -p -f 4 "$W/unaligned.apk" "$W/aligned.apk"
  "$TOOLS/apksigner" sign --ks "$OUT/check.jks" --ks-pass pass:checkpass --ks-key-alias check \
    --out "$OUT/$2.apk" "$W/aligned.apk"
  {
    echo "== $2.apk entries"
    unzip -l "$OUT/$2.apk"
    echo "== $2.apk manifest"
    "$TOOLS/aapt2" dump xmltree --file AndroidManifest.xml "$OUT/$2.apk"
    echo "== $2.apk signature"
    "$TOOLS/apksigner" verify --print-certs -v "$OUT/$2.apk"
  } >> "$OUT/build.txt" 2>&1
}
layout_apk kcm-nocode kcm-nocode
layout_apk kcm-nodex kcm-nodex

# The layout APK written by yakbd itself (target android, no Android SDK), checked by the SDK's tools first.
(cd "$HERE/../.." && go run ./cmd/yakbd compile -target android -q -kcm -o "$OUT/yakbd-kcm.apk" tools/android-check/kbl/yakbd-kcm.kbl.json)
{
  echo "== yakbd-kcm.apk entries"
  unzip -l "$OUT/yakbd-kcm.apk"
  echo "== yakbd-kcm.apk manifest"
  "$TOOLS/aapt2" dump xmltree --file AndroidManifest.xml "$OUT/yakbd-kcm.apk"
  "$TOOLS/aapt2" dump xmltree --file res/xml/keyboard_layouts.xml "$OUT/yakbd-kcm.apk"
  echo "== yakbd-kcm.kcm"
  cat "$OUT/yakbd-kcm.kcm"
} >> "$OUT/build.txt" 2>&1
"$TOOLS/apksigner" verify --verbose "$OUT/yakbd-kcm.apk" >> "$OUT/build.txt" 2>&1
"$TOOLS/zipalign" -c -p 4 "$OUT/yakbd-kcm.apk"

# Two more layouts through the same target: the 0.3 spec example (testdata/kbl-spec) and a .klc read directly.
for pair in "yakbd-spec testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json" "yakbd-klc testdata/klc/msklc-style.klc"; do
  set -- $pair
  (cd "$HERE/../.." && go run ./cmd/yakbd compile -target android -q -kcm -o "$OUT/$1.apk" "$2")
  { echo "== $1.kcm ($2)"; cat "$OUT/$1.kcm"; } >> "$OUT/build.txt" 2>&1
  "$TOOLS/apksigner" verify "$OUT/$1.apk" >> "$OUT/build.txt" 2>&1
  "$TOOLS/zipalign" -c -p 4 "$OUT/$1.apk"
done

(cd "$HERE/app" && gradle --no-daemon -q assembleDebug) >> "$OUT/build.txt" 2>&1
"$TOOLS/apksigner" sign --ks "$OUT/check.jks" --ks-pass pass:checkpass --ks-key-alias check \
  --out "$OUT/app.apk" "$(ls "$HERE"/app/build/outputs/apk/debug/*.apk | head -n 1)"
echo "built $OUT/kcm-nocode.apk $OUT/kcm-nodex.apk $OUT/yakbd-kcm.apk $OUT/yakbd-spec.apk $OUT/yakbd-klc.apk $OUT/app.apk"
