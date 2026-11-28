#!/bin/bash
# touch venue (runs in the touch image): every case with a KeymanWeb keyboard (build/<pid>.js, compiled by kmc from
# a .kmn with a .keyman-touch-layout) is loaded into headless Chromium under phone emulation and typed by touch
# events at its keys' rectangles (kmwtouch, built by run.sh). Prints:
#   touch CASE osk|SUBCASE PASS | FAIL reason
# MIT-0.
set -u
echo "version touch keymanweb=$(cat /opt/kmw/VERSION) $(chromium --version 2>/dev/null | tr ' ' '-')"
for d in /w/cases/*/; do
  d=${d%/}; case=$(basename "$d"); pid=$(cat "$d/pid")
  [ -f "$d/build/$pid.js" ] || continue
  if [ ! -f "$d/expect.tsv" ]; then echo "touch $case - SKIP no expectations"; continue; fi
  srv=$(mktemp -d); cp -r /opt/kmw/engine "$srv/"; cp "$d/build/$pid.js" "$srv/"
  /w/kmwtouch -dir "$srv" -keyboard "$pid" -chromium /usr/bin/chromium -log "/logs/touch-$case.log" "$d/expect.tsv" |
    sed "s/^touch $pid /touch $case /"
done
