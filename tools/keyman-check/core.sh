#!/bin/bash
# core venue (runs in the core image): Keyman Core's LDML unit runner (core/tests/unit/ldml of the pinned Keyman
# release) on every case with a CLDR test file: yakbd's keyboard and test file, and for imported CLDR keyboards the
# original pair beside it. The runner finds <stem>-test.json (kmc build ldml-test-data) next to the .kmx and
# presses each test's keys through the keyboard's hardware key map. Prints:
#   core CASE yakbd|cldr-original PASS|FAIL N of M tests
# MIT-0.
set -u
echo "version core keyman=$(cat /keyman/VERSION.md) commit=$(git -C /keyman rev-parse --short HEAD) kmc=$(kmc --version)"
run() { # run CASE LABEL XML KMX TESTXML
  local case=$1 label=$2 xml=$3 kmx=$4 t=$5 L=/logs/core-$1-$2
  if [ ! -f "$kmx" ]; then echo "core $case $label FAIL no .kmx (see the kmc lines)"; return; fi
  kmc build ldml-test-data --no-error-reporting "$t" --out-file "${kmx%.kmx}-test.json" > "$L-testdata.log" 2>&1
  if [ ! -f "${kmx%.kmx}-test.json" ]; then echo "core $case $label FAIL kmc ldml-test-data: $(grep -m1 -i error "$L-testdata.log" | cut -c1-200)"; return; fi
  ldml "$xml" "$kmx" > "$L.log" 2>&1; local rc=$?
  sed -i 's/\x1b\[[0-9;]*m//g' "$L.log"
  # one "+N of M JSON tests" line per normalisation mode (NFD, then fully normalised)
  local counts; counts=$(grep -oE '[0-9]+ of [0-9]+ JSON tests' "$L.log" | sed 's/ JSON tests//' | tr '\n' ',' | sed 's/,$//')
  local fails; fails=$(grep -oE '^FAIL: [^ ]*' "$L.log" | sed 's/^FAIL: //' | sort -u | tr '\n' ' ')
  if [ $rc -eq 0 ]; then echo "core $case $label PASS ${counts:-?} (NFD,normalised)"
  else echo "core $case $label FAIL ${counts:-no count} ${fails:+failed: $fails}rc=$rc"; fi
}
for d in /w/cases/*/; do
  d=${d%/}; case=$(basename "$d"); pid=$(cat "$d/pid")
  if [ -f "$d/$pid-test.xml" ]; then
    run "$case" yakbd "$d/norm/$pid.xml" "$d/build/$pid.kmx" "$d/$pid-test.xml"
  elif [ -f "$d/$pid.xml" ]; then
    echo "core $case yakbd SKIP the layout has no tests (CLDR test files cannot hold tests by position)"
  fi
  [ -f "$d/orig/$pid-test.xml" ] && run "$case" cldr-original "$d/orig/$pid.xml" "$d/orig/$pid.kmx" "$d/orig/$pid-test.xml"
done
chmod -R a+rwX /w
