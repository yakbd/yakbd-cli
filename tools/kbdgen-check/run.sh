#!/bin/sh
# kbdgen check (docs/kbdgen.md §5): unmodified kbdgen reads and builds the bundles yakbd exports.
#
#   run.sh <yakbd> <kbdgen> <out> [<giellakbd-android checkout>]
#
# One line per case in <out>/summary.txt, PASS or FAIL with the reason:
#   corpus/<repo>/<tag>/<step>  every layout of testdata/third_party/giellalt-keyboards: yakbd imports it
#       (convert -layout) and exports it as a bundle with that one layout; kbdgen runs <step> (windows,
#       macos-generate, android-generate) on the export and on the original bundle cut down to that layout (its
#       project.yaml, targets, resources and that one layout file). PASS: the export's step exits 0, or exits as
#       the original's does. The line names the output files only one of the two has: they follow from losses the
#       import reports (locales other than the layout's, kbdgen.bundleDataDropped) or from sections the export
#       writes for every hardware target. The export gets the original's resources/ folder (yakbd reports it as
#       dropped), so that the macOS step, which needs it, can run.
#   example/<name>/<step>  every spec example exported: kbdgen's windows step (and android-generate for a layout
#       with touch sets) exits 0. import/<name>/<step>: the same for a .klc, a CLDR keyboard and a Keyman .kmn.
#   svg/keyboard-sme  kbdgen's svg step exits 0 (at the pinned commit it writes no files: reported, not checked).
# android-generate runs only with a giellakbd-android checkout (what kbdgen's own clone step would clone).
set -u
YAKBD=$1 KBDGEN=$2 OUT=$3 ANDROID=${4:-}
ROOT=$(cd "$(dirname "$0")/../.." && pwd)
CORPUS=$ROOT/testdata/third_party/giellalt-keyboards
mkdir -p "$OUT"
SUM=$OUT/summary.txt
: > "$SUM"
line() { echo "$1" >> "$SUM"; echo "$1"; }

# step <bundle> <outdir> <step>: runs kbdgen into <outdir> and prints its exit status; the log is <outdir>.log
step() {
	b=$1 o=$2
	rm -rf "$o"
	mkdir -p "$o"
	case $3 in
	windows) set -- windows ;;
	svg) set -- svg ;;
	macos-generate) set -- macos generate ;;
	android-generate)
		git clone -q --shared "$ANDROID" "$o/repo"
		touch "$o.stamp"
		sleep 1
		set -- android generate
		;;
	esac
	timeout 600 "$KBDGEN" target -b "$b" -o "$o" "$@" > "$o.log" 2>&1
	echo $?
}

# files <outdir>: the files a step wrote (in the android checkout: what generate changed), sorted
files() {
	if [ -d "$1/repo" ]; then
		(cd "$1" && find . -type f -newer "$1.stamp" | grep -v '^\./repo/\.git/' | sort)
	else
		(cd "$1" && find . -type f | sort)
	fi
}

# only <a> <b>: the number of lines only in a
only() { printf '%s\n' "$1" | grep -vxF -e "$(printf '%s\n' "$2")" | grep -c . ; }

steps="windows macos-generate"
[ -n "$ANDROID" ] && steps="$steps android-generate"

for bundle in "$CORPUS"/*/*.kbdgen; do
	repo=$(basename "$(dirname "$bundle")")
	name=$(basename "$bundle")
	for lf in "$bundle"/layouts/*.yaml; do
		tag=$(basename "$lf" .yaml)
		c=$OUT/corpus/$repo/$tag
		rm -rf "$c"
		mkdir -p "$c/orig/$name/layouts" "$c/export"
		orig=$c/orig/$name exp=$c/export/$name
		cp "$bundle/project.yaml" "$orig/"
		[ -d "$bundle/targets" ] && cp -R "$bundle/targets" "$orig/"
		if [ -d "$bundle/resources" ]; then cp -R "$bundle/resources" "$orig/"; else mkdir -p "$orig/resources"; fi
		cp "$lf" "$orig/layouts/"
		if ! "$YAKBD" convert -q -layout "$tag" "$bundle" "$c/layout.kbl.json" > "$c/import.log" 2>&1; then
			line "FAIL corpus/$repo/$tag import: $(tail -1 "$c/import.log")"
			continue
		fi
		if ! "$YAKBD" convert -q "$c/layout.kbl.json" "$exp" > "$c/export.log" 2>&1; then
			line "FAIL corpus/$repo/$tag export: $(tail -1 "$c/export.log")"
			continue
		fi
		rm -rf "$exp/resources"
		cp -R "$orig/resources" "$exp/resources"
		etag=$(basename "$exp"/layouts/*.yaml .yaml)
		for n in $steps; do
			a=$(step "$orig" "$c/o-$n" "$n")
			b=$(step "$exp" "$c/e-$n" "$n")
			fa=$(files "$c/o-$n" | sed "s/$tag/TAG/g")
			fb=$(files "$c/e-$n" | sed "s/$etag/TAG/g")
			note="$(printf '%s\n' "$fb" | grep -c .) file(s); only the original's: $(only "$fa" "$fb"), only the export's: $(only "$fb" "$fa")"
			if [ "$b" = 0 ] || [ "$a" != 0 ]; then
				line "PASS corpus/$repo/$tag/$n exit $b (original $a), $note"
			else
				line "FAIL corpus/$repo/$tag/$n exit $b, original $a: $(grep -m1 -E 'panicked|Error|ERROR' "$c/e-$n.log" | cut -c1-160)"
			fi
		done
	done
done

for ex in "$ROOT"/testdata/kbl-spec/examples/*.kbl.json "$ROOT"/testdata/klc/msklc-style.klc \
	"$ROOT"/testdata/third_party/cldr-release-49/keyboards/3.0/fr-t-k0-test.xml \
	"$ROOT"/testdata/third_party/keymanapp-keyboards/basic_kbdfr/basic_kbdfr.kmn; do
	name=$(basename "$ex"); name=${name%%.*}
	kind=example
	case $ex in *.kbl.json) ;; *) kind=import ;; esac
	c=$OUT/$kind/$name
	rm -rf "$c"
	mkdir -p "$c"
	exp=$c/$name.kbdgen
	if ! "$YAKBD" convert -q "$ex" "$exp" > "$c/export.log" 2>&1; then
		line "FAIL $kind/$name export: $(tail -1 "$c/export.log")"
		continue
	fi
	es="windows"
	[ -n "$ANDROID" ] && grep -q '^android:' "$exp"/layouts/*.yaml && es="windows android-generate"
	for n in $es; do
		a=$(step "$exp" "$c/e-$n" "$n")
		if [ "$a" = 0 ]; then
			line "PASS $kind/$name/$n exit 0, $(files "$c/e-$n" | grep -c .) file(s)"
		elif [ "$n" = windows ] && grep -q 'not yet implemented: Recursion' "$c/e-$n.log"; then
			# kbdgen's .klc writer has todo!() for chained dead keys (a transform tree deeper than one level)
			line "PASS $kind/$name/$n exit $a: kbdgen's .klc writer does not implement chained dead keys (todo!), the bundle read"
		else
			line "FAIL $kind/$name/$n exit $a: $(grep -m1 -E 'panicked|Error' "$c/e-$n.log" | cut -c1-160)"
		fi
	done
done

mkdir -p "$OUT/svg"
a=$(step "$CORPUS/keyboard-sme/sme.kbdgen" "$OUT/svg/o" svg)
if [ "$a" = 0 ]; then
	line "PASS svg/keyboard-sme exit 0, $(find "$OUT/svg/o" -type f | grep -c .) file(s) (kbdgen's svg step writes none at the pinned commit)"
else
	line "FAIL svg/keyboard-sme exit $a"
fi
echo "$(grep -c '^PASS' "$SUM") PASS, $(grep -c '^FAIL' "$SUM") FAIL"
! grep -q '^FAIL' "$SUM"
