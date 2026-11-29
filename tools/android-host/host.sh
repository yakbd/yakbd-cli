#!/usr/bin/env bash
# Builds the TEST-ONLY host app (build.gradle.kts) around folders yakbd wrote, from a copy in WORK (outside the
# repository), and copies its debug APK to OUTAPK. With TESTS it runs the JVM tests instead (no APK).
#   host.sh WORK OUTAPK APPID MINSDK DIR[,DIR...] [TESTS]
# Needs gradle (8.11), a JDK 17 and ANDROID_HOME (platform 35).
set -euo pipefail
WORK=${1:?usage: host.sh WORK OUTAPK APPID MINSDK DIRS [TESTS]}
OUTAPK=${2:?} APPID=${3:?} MINSDK=${4:?} DIRS=${5:?} TESTS=${6:-}
HERE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$WORK"
cp "$HERE/settings.gradle.kts" "$HERE/build.gradle.kts" "$HERE/gradle.properties" "$WORK/"
props=(-PhostId="$APPID" -PhostDirs="$DIRS" -PhostMinSdk="$MINSDK")
if [ -n "$TESTS" ]; then
  gradle -q -p "$WORK" "${props[@]}" -PhostTests="$TESTS" testDebugUnitTest
else
  gradle -q -p "$WORK" "${props[@]}" assembleDebug
  cp "$(ls "$WORK"/build/outputs/apk/debug/*.apk | head -n 1)" "$OUTAPK"
fi
