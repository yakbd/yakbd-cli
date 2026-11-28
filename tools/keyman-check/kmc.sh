#!/bin/bash
# kmc venue (runs in the kmc image): for every case in /w/cases, compile yakbd's CLDR keyboard as written, then a
# normalised copy, then package the .kmx in a .kmp (one keyboard per package). Prints one line per step:
#   kmc CASE as-written|normalised|kmp|cldr-original PASS|FAIL <kmc message codes> [steps=...]
# Message codes are severity:code (error:KM01001); the normalising steps say what kmc 18 does not accept.
# MIT-0.
set -u
echo "version kmc $(kmc --version 2>/dev/null) node=$(node --version)"
kmcb() { kmc build --no-error-reporting "$@"; }
msgs() { grep -oE ' (error|warn|hint|fatal) KM[0-9A-F]{5}' "$1" | sed 's/^ //; s/ /:/' | sort -u | tr '\n' ' ' | sed 's/ $//'; }

# normalise IN OUT: what kmc 18.0's LDML schema rejects in yakbd's output, removed; prints the steps that changed it
normalise() {
  local in=$1 o=$2 steps=
  cp "$in" "$o"
  if grep -q '<special xmlns:kbl=' "$o"; then sed -i 's#<special xmlns:kbl=[^>]*>.*</special>##' "$o"; steps="$steps,strip-kbl-special"; fi
  if grep -q '<keyboard3 [^>]* draft="' "$o"; then sed -i '/<keyboard3 /s# draft="[a-z]*"##' "$o"; steps="$steps,strip-draft"; fi
  if grep -q '<info [^>]* attribution="' "$o"; then sed -i '/<info /s# attribution="[^"]*"##' "$o"; steps="$steps,strip-info-attribution"; fi
  if grep -qE '<version number="[0-9]+(\.[0-9]+)?"' "$o"; then
    sed -i -E 's#<version number="([0-9]+)"#<version number="\1.0.0"#; s#<version number="([0-9]+\.[0-9]+)"#<version number="\1.0"#' "$o"
    steps="$steps,semver-version"
  fi
  echo "${steps#,}"
}

kps() { # kps PID NAME LANG VERSION: a package with the one keyboard build/PID.kmx
  cat <<EOF
<?xml version="1.0" encoding="utf-8"?>
<Package>
  <System><KeymanDeveloperVersion>18.0</KeymanDeveloperVersion><FileVersion>7.0</FileVersion></System>
  <Info><Name URL="">$2</Name><Version URL="">$4</Version></Info>
  <Files><File><Name>$1.kmx</Name><FileType>.kmx</FileType></File></Files>
  <Keyboards><Keyboard><Name>$2</Name><ID>$1</ID><Version>$4</Version>
    <Languages><Language ID="$3">$3</Language></Languages></Keyboard></Keyboards>
</Package>
EOF
}

for d in /w/cases/*/; do
  d=${d%/}; case=$(basename "$d"); pid=$(cat "$d/pid"); L=/logs/kmc-$case
  mkdir -p "$d/as-written" "$d/norm" "$d/build"
  if [ -f "$d/$pid.xml" ]; then
    kmcb "$d/$pid.xml" --out-file "$d/as-written/$pid.kmx" > "$L-as-written.log" 2>&1
    if [ -f "$d/as-written/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case as-written $r $(msgs "$L-as-written.log")"
    steps=$(normalise "$d/$pid.xml" "$d/norm/$pid.xml")
    kmcb "$d/norm/$pid.xml" --out-file "$d/build/$pid.kmx" > "$L-normalised.log" 2>&1
    if [ -f "$d/build/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case normalised $r $(msgs "$L-normalised.log") steps=${steps:-none}"
    name=$(grep -o '<info [^>]*name="[^"]*"' "$d/norm/$pid.xml" | sed 's/.*name="//; s/"$//')
    lang=$(grep -o '<keyboard3 [^>]*locale="[^"]*"' "$d/norm/$pid.xml" | sed 's/.*locale="//; s/"$//; s/-t-.*//')
    ver=$(grep -o '<version number="[^"]*"' "$d/norm/$pid.xml" | sed 's/.*number="//; s/"$//')
  elif [ -f "$d/$pid.kmn" ] && grep -q "^store(&LAYOUTFILE)" "$d/$pid.kmn"; then
    # a keyboard with a touch layout: KeymanWeb .js (what Keyman for Android, iOS and the web load)
    kmcb "$d/$pid.kmn" --out-file "$d/build/$pid.js" > "$L-kmn.log" 2>&1
    if [ -f "$d/build/$pid.js" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case kmn-js $r $(msgs "$L-kmn.log")"
    continue
  elif [ -f "$d/$pid.kmn" ]; then
    kmcb "$d/$pid.kmn" --out-file "$d/build/$pid.kmx" > "$L-kmn.log" 2>&1
    if [ -f "$d/build/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case kmn $r $(msgs "$L-kmn.log")"
    name=$pid lang=en ver=1.0.0
  else
    continue
  fi
  if [ -f "$d/build/$pid.kmx" ]; then
    kps "$pid" "${name:-$pid}" "${lang:-und}" "${ver:-1.0.0}" > "$d/build/$pid.kps"
    kmcb "$d/build/$pid.kps" --out-file "$d/build/$pid.kmp" > "$L-kmp.log" 2>&1
    if [ -f "$d/build/$pid.kmp" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case kmp $r $(msgs "$L-kmp.log")"
  fi
  if [ -f "$d/orig/$pid.xml" ]; then
    kmcb "$d/orig/$pid.xml" --out-file "$d/orig/$pid.kmx" > "$L-orig.log" 2>&1
    if [ -f "$d/orig/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case cldr-original $r $(msgs "$L-orig.log")"
  fi
done
chmod -R a+rwX /w
