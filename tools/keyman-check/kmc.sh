#!/bin/bash
# kmc venue (runs in the kmc image): for every yakbd case in /w/cases, build the sources yakbd's Keyman target wrote
# without kmc (km/<pid>/) with the two kmc commands it printed, then let yakbd run kmc itself (compile -target keyman
# with kmc on PATH); that package goes to build/ for the later venues. Hand-written .kmn cases are compiled to .kmx
# (packaged here, one keyboard per package) or, with a touch layout, to KeymanWeb .js; imported CLDR originals are
# compiled as a control. Prints one line per step:
#   kmc CASE sources|yakbd-compile|kmn|kmn-js|kmp|cldr-original PASS|FAIL <kmc message codes>
# Message codes are severity:code (error:KM01001). MIT-0.
set -u
echo "version kmc $(kmc --version 2>/dev/null) node=$(node --version)"
kmcb() { kmc build --no-error-reporting "$@"; }
msgs() { grep -oE ' (error|warn|hint|fatal) KM[0-9A-F]{5}' "$1" | sed 's/^ //; s/ /:/' | sort -u | tr '\n' ' ' | sed 's/ $//'; }

kps() { # kps PID NAME LANG VERSION: a package with the one keyboard build/PID.kmx (hand-written .kmn cases)
  cat <<EOK
<?xml version="1.0" encoding="utf-8"?>
<Package>
  <System><KeymanDeveloperVersion>18.0</KeymanDeveloperVersion><FileVersion>7.0</FileVersion></System>
  <Info><Name URL="">$2</Name><Version URL="">$4</Version></Info>
  <Files><File><Name>$1.kmx</Name><FileType>.kmx</FileType></File></Files>
  <Keyboards><Keyboard><Name>$2</Name><ID>$1</ID><Version>$4</Version>
    <Languages><Language ID="$3">$3</Language></Languages></Keyboard></Keyboards>
</Package>
EOK
}

for d in /w/cases/*/; do
  d=${d%/}; case=$(basename "$d"); pid=$(cat "$d/pid"); L=/logs/kmc-$case
  mkdir -p "$d/build"
  if [ -d "$d/km/$pid" ]; then
    (cd "$d/km/$pid" && kmcb "source/$pid.xml" --out-file "build/$pid.kmx" && kmcb "source/$pid.kps" --out-file "build/$pid.kmp") > "$L-sources.log" 2>&1
    if [ -f "$d/km/$pid/build/$pid.kmp" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case sources $r $(msgs "$L-sources.log")"
    rm -rf "$d/kmc-run"
    /w/yakbd compile -q -target keyman -route ldml -o "$d/kmc-run" "$d/layout.kbl.json" > "$L-yakbd.log" 2>&1
    if [ -f "$d/kmc-run/$pid/build/$pid.kmp" ]; then
      r=PASS; cp "$d/kmc-run/$pid/build/$pid.kmx" "$d/kmc-run/$pid/build/$pid.kvk" "$d/kmc-run/$pid/build/$pid.kmp" "$d/build/"
    else
      r="FAIL $(grep -m1 'compilerRejected\|error' "$L-yakbd.log" | cut -c1-200)"
    fi
    echo "kmc $case yakbd-compile $r $(msgs "$L-yakbd.log")"
  elif [ -f "$d/$pid.kmn" ] && grep -q "^store(&LAYOUTFILE)" "$d/$pid.kmn"; then
    # a keyboard with a touch layout: KeymanWeb .js (what Keyman for Android, iOS and the web load)
    kmcb "$d/$pid.kmn" --out-file "$d/build/$pid.js" > "$L-kmn.log" 2>&1
    if [ -f "$d/build/$pid.js" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case kmn-js $r $(msgs "$L-kmn.log")"
  elif [ -f "$d/$pid.kmn" ]; then
    kmcb "$d/$pid.kmn" --out-file "$d/build/$pid.kmx" > "$L-kmn.log" 2>&1
    if [ -f "$d/build/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case kmn $r $(msgs "$L-kmn.log")"
    if [ -f "$d/build/$pid.kmx" ]; then
      kps "$pid" "$pid" en 1.0.0 > "$d/build/$pid.kps"
      kmcb "$d/build/$pid.kps" --out-file "$d/build/$pid.kmp" > "$L-kmp.log" 2>&1
      if [ -f "$d/build/$pid.kmp" ]; then r=PASS; else r=FAIL; fi
      echo "kmc $case kmp $r $(msgs "$L-kmp.log")"
    fi
  fi
  if [ -f "$d/orig/$pid.xml" ]; then
    kmcb "$d/orig/$pid.xml" --out-file "$d/orig/$pid.kmx" > "$L-orig.log" 2>&1
    if [ -f "$d/orig/$pid.kmx" ]; then r=PASS; else r=FAIL; fi
    echo "kmc $case cldr-original $r $(msgs "$L-orig.log")"
  fi
done
chmod -R a+rwX /w
