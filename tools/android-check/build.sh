#!/usr/bin/env bash
# Builds the APKs of the Android check (README.md) into OUTDIR:
#   yakbd-kcm.apk  the TEST-ONLY host app (tools/android-host) around the folder yakbd writes from
#                  kbl/yakbd-kcm.kbl.json (compile -target android; needs Go, or YAKBD naming a yakbd binary);
#   yakbd-spec.apk, yakbd-klc.apk  the same for the 0.3 spec example and a .klc file;
#   kcm-nocode.apk, kcm-nodex.apk  keyboard-layout APKs without code (android:hasCode="false", and without
#                  that attribute), with aapt2, zipalign and apksigner only (no Gradle, no dex);
#   app.apk  the check app (text field, check keyboard, layout tool), with Gradle.
# The aapt2 ones are signed with a key made for this run, the Gradle ones with the debug key. Needs
# ANDROID_HOME, a JDK (keytool) and gradle on PATH.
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

# The layouts yakbd writes (target android: a folder with the .kcm, its resource and a receiver), each built into
# the TEST-ONLY host app of tools/android-host the way the folder's README says: yakbd-kcm from kbl/yakbd-kcm.kbl.json
# (host org.yakbd.androidcheck.yakbd, receiver package the same), then the 0.3 spec example and a .klc read directly
# (default receiver packages, hosts of the same id, so the descriptors are <package>/<package>.Layouts/<layout>).
Y=${YAKBD:-}
if [ -z "$Y" ]; then
  (cd "$HERE/../.." && go build -o "$OUT/yakbd" ./cmd/yakbd)
  Y="$OUT/yakbd"
fi
kcm_apk() { # name, input, host id, -package or ""
  "$Y" compile -target android -q ${4:+-package "$4"} -o "$OUT/$1" "$2"
  "$HERE/../android-host/host.sh" "$OUT/$1-host" "$OUT/$1.apk" "$3" 34 "$OUT/$1" >> "$OUT/build.txt" 2>&1
  {
    echo "== $1 ($2)"
    cat "$OUT/$1/receiver.xml" "$OUT"/$1/src/main/res/xml/*.xml "$OUT"/$1/src/main/res/raw/*.kcm
    echo "== $1.apk manifest"
    "$TOOLS/aapt2" dump xmltree --file AndroidManifest.xml "$OUT/$1.apk"
  } >> "$OUT/build.txt" 2>&1
}
kcm_apk yakbd-kcm "$HERE/kbl/yakbd-kcm.kbl.json" org.yakbd.androidcheck.yakbd org.yakbd.androidcheck.yakbd
kcm_apk yakbd-spec "$HERE/../../testdata/kbl-spec/examples/touch-onscreen-targets.kbl.json" org.yakbd.keyboard.da_t_k0_kbltouch.kcm ""
kcm_apk yakbd-klc "$HERE/../../testdata/klc/msklc-style.klc" org.yakbd.keyboard.en_us.kcm ""

(cd "$HERE/app" && gradle --no-daemon -q assembleDebug) >> "$OUT/build.txt" 2>&1
"$TOOLS/apksigner" sign --ks "$OUT/check.jks" --ks-pass pass:checkpass --ks-key-alias check \
  --out "$OUT/app.apk" "$(ls "$HERE"/app/build/outputs/apk/debug/*.apk | head -n 1)"
echo "built $OUT/kcm-nocode.apk $OUT/kcm-nodex.apk $OUT/yakbd-kcm.apk $OUT/yakbd-spec.apk $OUT/yakbd-klc.apk $OUT/app.apk"
