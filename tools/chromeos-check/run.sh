#!/bin/bash
# chromeos-check driver: builds yakbd, writes each test layout's extension and generated cases, then runs the fake
# of chrome.input.ime (fake.mjs) in a Node container and writes OUTDIR/summary.txt (one line per case and mode).
#
# usage: tools/chromeos-check/run.sh OUTDIR
#
# Environment:
#   CHROMEOS_CHECK_PREFIX  prefix of the container name (default "chromeos-check-")
#   CHROMEOS_CHECK_IMAGE   the Node image (default "node:22-slim")
#   CHROMEOS_CHECK_LOCAL   set to run fake.mjs with the host's node instead of a container
#
# Needs Go, and Docker (rootless is fine) or a local Node 22. MIT-0.
set -u
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
out=${1:?usage: run.sh OUTDIR}
prefix=${CHROMEOS_CHECK_PREFIX:-chromeos-check-}
image=${CHROMEOS_CHECK_IMAGE:-node:22-slim}
mkdir -p "$out/logs"
out=$(cd "$out" && pwd)
gen=$out/gen
rm -rf "$gen"; mkdir -p "$gen"
summary=$out/summary.txt
: > "$summary"

if ! (cd "$root" && go build -o "$out/yakbd" ./cmd/yakbd) 2>"$out/logs/build-yakbd.log"; then
  echo "generate - - FAIL go build failed, see logs/build-yakbd.log" >> "$summary"
  exit 1
fi

# The layouts: every gen/<case>/layout.kbl.json, the spec examples named in examples.txt, and the inputs of other
# formats named in sources.txt.
layouts=()
for c in "$here"/gen/*/layout.kbl.json; do [ -f "$c" ] && layouts+=("$(basename "$(dirname "$c")")=$c"); done
while read -r e; do
  [ -n "$e" ] && layouts+=("$e=$root/testdata/kbl-spec/examples/$e.kbl.json")
done < "$here/examples.txt"
while IFS=$'\t' read -r n src; do
  case $n in ''|'#'*) continue ;; esac
  layouts+=("$n=$root/$src")
done < "$here/sources.txt"

for entry in "${layouts[@]}"; do
  name=${entry%%=*}; file=${entry#*=}; dir=$gen/$name
  mkdir -p "$dir"
  if "$out/yakbd" compile -target chromeos -q -emit-expectations -o "$dir" "$file" >"$out/logs/gen-$name.log" 2>&1 &&
     "$out/yakbd" installer -target chromeos -q -o "$dir/extension.zip" "$file" >>"$out/logs/gen-$name.log" 2>&1; then
    mv "$dir/expect.tsv" "$dir/cases.tsv"
    extra=$here/gen/$name/extra.tsv
    [ -f "$extra" ] && cat "$extra" >> "$dir/cases.tsv"
    echo "generate - $name INFO $(grep -vc '^#' "$dir/cases.tsv") cases" >> "$summary"
  else
    rm -rf "$dir"
    echo "generate - $name FAIL yakbd: $(tr '\n' ' ' < "$out/logs/gen-$name.log" | cut -c1-300)" >> "$summary"
  fi
done
chmod -R a+rX "$gen"

if [ -n "${CHROMEOS_CHECK_LOCAL:-}" ]; then
  node "$here/fake.mjs" "$gen" > "$out/results.txt" 2> "$out/logs/fake.stderr"
else
  docker run --rm --name "${prefix}fake" -v "$here:/check:ro" -v "$gen:/gen:ro" "$image" \
    node /check/fake.mjs /gen > "$out/results.txt" 2> "$out/logs/fake.stderr"
fi
cat "$out/results.txt" >> "$summary"
grep -q '^total ' "$out/results.txt" || echo "total FAIL the fake printed no total, see logs/fake.stderr" >> "$summary"
grep '^total ' "$summary"
