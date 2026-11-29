#!/bin/bash
# iOS keyboard check, target mode (README.md, "Target mode"): for every case of target-cases/, yakbd compiles the
# layout with -target ios on a YAKBD iOS runtime source folder; the generated Xcode project is built unsigned; the
# check's own host app (text field, UI test, hosted unit test with the runtime's sources) is built next to it. Then
# for every iOS simulator runtime: a fresh simulator, both apps installed, the hosted unit test (weaker level), the
# keyboard enabled through the AppleKeyboards default, a reboot and the UI test that types with it. Cases run one
# after another, each keyboard enabled alone. Writes OUTDIR/summary.txt: PASS|FAIL|INFO <check> [: detail].
#
# Environment: YAKBD               the yakbd binary (required)
#              IOS_CHECK_RUNTIME_DIR the runtime source folder given to -runtime (required)
#              IOS_CHECK_XCODE    Xcode version or prefix, or "latest" (default)
#              IOS_CHECK_SIGNING  "none" (default) or "adhoc"
#              IOS_CHECK_RUNTIMES "all" (default) or iOS versions separated by spaces
#              IOS_CHECK_CASES    "all" (default) or case folders separated by spaces
#              IOS_CHECK_ONLY     "all" (default) or the names of expect.tsv lines to keep, separated by spaces
set -uo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
out="${1:?usage: run-target.sh OUTDIR}"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
summary="$out/summary.txt"
: >"$summary"
failed=0
yakbd="${YAKBD:?YAKBD must name the yakbd binary}"
rt="${IOS_CHECK_RUNTIME_DIR:?IOS_CHECK_RUNTIME_DIR must name the runtime source folder}"
rt="$(cd "$rt" && pwd)"

line() {
	echo "$*" | tee -a "$summary"
	case "$1" in FAIL) failed=1 ;; esac
}
now() { date +%s; }
tab=$'\t'
vnum() {
	local a b c
	IFS=. read -r a b c <<<"$1"
	echo $(( ${a:-0} * 10000 + ${b:-0} * 100 + ${c:-0} ))
}
with_timeout() {
	local limit="$1" pid waited=0
	shift
	"$@" &
	pid=$!
	while kill -0 "$pid" 2>/dev/null; do
		if [ "$waited" -ge "$limit" ]; then
			kill "$pid" 2>/dev/null
			sleep 3
			kill -9 "$pid" 2>/dev/null
			wait "$pid" 2>/dev/null
			return 124
		fi
		sleep 5
		waited=$((waited + 5))
	done
	wait "$pid"
}
reboot() {
	with_timeout 120 xcrun simctl shutdown "$1" >/dev/null 2>&1 || true
	with_timeout 120 xcrun simctl boot "$1" && with_timeout 600 xcrun simctl bootstatus "$1" -b >/dev/null
}
collect() {
	local log="$1" prefix="$2" n=0 status rest
	while read -r _ status rest; do
		line "$status" "$prefix/$rest"
		n=$((n + 1))
	done < <(grep '^YAKCASE ' "$log")
	[ "$n" -gt 0 ] || line FAIL "$prefix/results" : "no result lines in $(basename "$log")"
}
errors() {
	grep -E 'error:|\*\* .* FAILED \*\*|Testing failed|Test Case .* failed' "$1" | head -8 | while read -r l; do
		line INFO "$2" : "$l"
	done
}
plist() { plutil -extract "$2" raw -o - "$1" 2>/dev/null; }

line INFO runner : "macOS $(sw_vers -productVersion) $(uname -m)"
line INFO yakbd : "$("$yakbd" version 2>&1 | head -1)"
line INFO runtime : "$(tr -d '\n' <"$rt/yakbd-runtime.json")"
want="${IOS_CHECK_XCODE:-latest}"
pick=""
for x in $(ls -d /Applications/Xcode_*.app 2>/dev/null | grep -viE 'beta|release_candidate|_rc' | sort -V); do
	v="${x#/Applications/Xcode_}"
	v="${v%.app}"
	case "$v" in "$want" | "$want".*) pick="$x" ;; esac
	[ "$want" = latest ] && pick="$x"
done
if [ -z "$pick" ]; then
	line FAIL xcode-select : "no /Applications/Xcode_$want*.app"
	exit 1
fi
export DEVELOPER_DIR="$pick/Contents/Developer"
sdk="$(xcrun --sdk iphonesimulator --show-sdk-version)"
line INFO xcode-selected : "$(basename "$pick"), $(xcodebuild -version | tr '\n' ' '), simulator SDK $sdk"
command -v xcodegen >/dev/null || { line FAIL xcodegen : "xcodegen not installed"; exit 1; }

runtimes="$out/runtimes.txt"
xcrun simctl list runtimes -j >"$out/runtimes.json"
jq -r '.runtimes[] | select((.platform // "") == "iOS" or (.identifier | contains("iOS"))) |
	"\(.version)\t\(.identifier)\t\(.isAvailable)"' "$out/runtimes.json" | sort -V >"$out/runtimes-all.txt"
: >"$runtimes"
while IFS=$'\t' read -r v id avail; do
	[ "$avail" = true ] || continue
	[ "$(vnum "$v")" -le "$(vnum "$sdk")" ] || continue
	if [ "${IOS_CHECK_RUNTIMES:-all}" != all ]; then
		case " $IOS_CHECK_RUNTIMES " in *" $v "*) ;; *) continue ;; esac
	fi
	printf '%s\t%s\n' "$v" "$id" >>"$runtimes"
done <"$out/runtimes-all.txt"
[ -s "$runtimes" ] || { line FAIL runtimes : "no usable iOS runtime for SDK $sdk (${IOS_CHECK_RUNTIMES:-all})"; exit 1; }

case "${IOS_CHECK_SIGNING:-none}" in
none) signing=(CODE_SIGNING_ALLOWED=NO) ;;
adhoc) signing=(CODE_SIGN_IDENTITY=- CODE_SIGN_STYLE=Manual CODE_SIGNING_REQUIRED=NO DEVELOPMENT_TEAM=) ;;
*) line FAIL signing : "unknown IOS_CHECK_SIGNING ${IOS_CHECK_SIGNING}"; exit 1 ;;
esac
line INFO signing : "${signing[*]}"
defaults write com.apple.iphonesimulator ConnectHardwareKeyboard -bool false

# Builds a generated project for the simulator; $1 folder, $2 log.
build_gen() {
	xcodebuild build -project "$1/Yakbd.xcodeproj" -scheme YakbdApp -destination 'generic/platform=iOS Simulator' \
		-derivedDataPath "$1/dd" ARCHS=arm64 ONLY_ACTIVE_ARCH=NO "${signing[@]}" >"$2" 2>&1
}

# Phase 1: compile and build every case.
first=1
for casedir in "$here"/target-cases/*/; do
	case="$(basename "$casedir")"
	if [ "${IOS_CHECK_CASES:-all}" != all ]; then
		case " $IOS_CHECK_CASES " in *" $case "*) ;; *) continue ;; esac
	fi
	b="$out/build/$case"
	gen="$b/gen"
	mkdir -p "$b" "$out/$case"
	# A case folder holds layout.kbl.json, or a file "source" naming an input of another format in this repository
	# (a kbdgen bundle, a Keyman .kmn), compiled as it is.
	src="$casedir/layout.kbl.json"
	[ -f "$casedir/source" ] && src="$here/../../$(head -n 1 "$casedir/source")"
	if "$yakbd" compile -target ios -runtime "$rt" -o "$gen" -report "$out/$case-report.json" \
		"$src" >"$out/$case-compile.txt" 2>&1; then
		line PASS "$case/compile"
	else
		line FAIL "$case/compile" : "$(tail -3 "$out/$case-compile.txt" | tr '\n' ' ')"
		continue
	fi
	cp "$gen/Yakbd.xcodeproj/project.pbxproj" "$out/$case-project.pbxproj"
	t0="$(now)"
	if build_gen "$gen" "$out/$case-build.txt"; then
		line PASS "$case/build" : "$(( $(now) - t0 )) s"
	else
		line FAIL "$case/build" : "$(( $(now) - t0 )) s, log $case-build.txt"
		errors "$out/$case-build.txt" "$case/build"
		continue
	fi
	app="$gen/dd/Build/Products/Debug-iphonesimulator/YakbdApp.app"
	appex="$app/PlugIns/YakbdKeyboard.appex"
	if [ ! -f "$appex/Info.plist" ]; then
		line FAIL "$case/embedded" : "no PlugIns/YakbdKeyboard.appex in the app"
		continue
	fi
	ext="$(plist "$appex/Info.plist" CFBundleIdentifier)"
	appid="$(plist "$app/Info.plist" CFBundleIdentifier)"
	line PASS "$case/embedded" : "$(plist "$appex/Info.plist" NSExtension.NSExtensionPointIdentifier), app $appid, extension $ext, name $(plist "$appex/Info.plist" CFBundleDisplayName), language $(plist "$appex/Info.plist" NSExtension.NSExtensionAttributes.PrimaryLanguage)"
	oa="$(plist "$appex/Info.plist" NSExtension.NSExtensionAttributes.RequestsOpenAccess)"
	[ "$oa" = false ] && line PASS "$case/no-full-access" || line FAIL "$case/no-full-access" : "RequestsOpenAccess $oa"
	line INFO "$case/signature" : "$(codesign -dv "$app" 2>&1 | grep -E 'Signature|flags' | tr '\n' ' ')"

	# The check's own app and tests for this case.
	h="$b/check"
	mkdir -p "$h/Case" "$h/Runtime/Keyboard" "$h/Runtime/Engine" "$h/Runtime/HostedTests"
	cp -R "$here/App" "$here/UITests" "$here/Shared" "$here/Plists" "$h/"
	cp "$here/target/project.yml" "$h/"
	cp "$gen/Keyboard/layout.json" "$h/Case/"
	if [ "${IOS_CHECK_ONLY:-all}" = all ]; then
		cp "$casedir/expect.tsv" "$h/Case/"
	else
		awk -F'\t' -v keep=" $IOS_CHECK_ONLY " '/^#/ || index(keep, " " $1 " ")' "$casedir/expect.tsv" >"$h/Case/expect.tsv"
	fi
	find "$gen/Keyboard" -name '*.swift' -exec cp {} "$h/Runtime/Keyboard/" \;
	[ -d "$gen/Engine" ] && find "$gen/Engine" -name '*.swift' -exec cp {} "$h/Runtime/Engine/" \;
	hosted=0
	if [ -d "$rt/HostedTests" ] && ls "$rt"/HostedTests/*.swift >/dev/null 2>&1; then
		cp "$rt"/HostedTests/*.swift "$h/Runtime/HostedTests/"
		hosted=1
	fi
	if ! (cd "$h" && xcodegen generate --spec project.yml) >"$out/$case-xcodegen.txt" 2>&1; then
		line FAIL "$case/check-xcodegen" : "$(tail -3 "$out/$case-xcodegen.txt" | tr '\n' ' ')"
		continue
	fi
	t0="$(now)"
	if xcodebuild build-for-testing -project "$h/YakCheck.xcodeproj" -scheme YakCheck \
		-destination 'generic/platform=iOS Simulator' -derivedDataPath "$h/dd" ARCHS=arm64 ONLY_ACTIVE_ARCH=NO \
		"${signing[@]}" >"$out/$case-check-build.txt" 2>&1; then
		line PASS "$case/check-build" : "$(( $(now) - t0 )) s"
	else
		line FAIL "$case/check-build" : "$(( $(now) - t0 )) s, log $case-check-build.txt"
		errors "$out/$case-check-build.txt" "$case/check-build"
		continue
	fi
	printf '%s\t%s\t%s\t%s\t%s\n' "$case" "$app" "$ext" "$h" "$hosted" >>"$out/ready.txt"

	# Once: an extension whose bundle id does not begin with the app's (targets/ios.md §1, measured here).
	if [ "$first" = 1 ]; then
		first=0
		u="$b/unprefixed"
		cp -R "$gen" "$u"
		rm -rf "$u/dd"
		sed -i '' -e "s/PRODUCT_BUNDLE_IDENTIFIER = \"\{0,1\}$ext\"\{0,1\};/PRODUCT_BUNDLE_IDENTIFIER = org.yakbd.otherprefix.keyboard;/" \
			-e "s/PRODUCT_BUNDLE_IDENTIFIER = \"\{0,1\}$appid\"\{0,1\};/PRODUCT_BUNDLE_IDENTIFIER = org.yakbd.prefixcheck;/" \
			"$u/Yakbd.xcodeproj/project.pbxproj"
		if build_gen "$u" "$out/unprefixed-build.txt"; then
			line INFO unprefixed/build : "Xcode built an extension id without the app's id as prefix"
			printf '%s\n' "$u/dd/Build/Products/Debug-iphonesimulator/YakbdApp.app" >"$out/unprefixed-app.txt"
		else
			line INFO unprefixed/build : "Xcode refused: $(grep -E '^error:' "$out/unprefixed-build.txt" | head -2 | tr '\n' ' ')"
		fi
	fi
done
[ -s "$out/ready.txt" ] || { line FAIL cases : "no case built"; exit 1; }

# Phase 2: per runtime, the cases one after another on one simulator.
while IFS=$'\t' read -r v rid; do
	tr0="$(now)"
	dt="$(jq -r --arg id "$rid" '.runtimes[] | select(.identifier == $id) | .supportedDeviceTypes[] |
		select(.productFamily == "iPhone") | "\(.name)\t\(.identifier)"' "$out/runtimes.json" |
		grep -E "^iPhone [0-9]+$tab" | tail -1)"
	[ -n "$dt" ] || dt="$(jq -r --arg id "$rid" '.runtimes[] | select(.identifier == $id) |
		.supportedDeviceTypes[] | select(.productFamily == "iPhone") | "\(.name)\t\(.identifier)"' \
		"$out/runtimes.json" | tail -1)"
	[ -n "$dt" ] || { line FAIL "iOS-$v/device" : "no iPhone device type"; continue; }
	udid="$(xcrun simctl create "yakbd-target-$v" "${dt#*$tab}" "$rid" 2>"$out/iOS-$v-create.txt" | tr -d '\n')"
	[ -n "$udid" ] || { line FAIL "iOS-$v/device" : "simctl create failed"; continue; }
	line INFO "iOS-$v/device" : "${dt%%$tab*} $udid"
	if ! reboot "$udid"; then
		line FAIL "iOS-$v/boot" : "no boot within 10 minutes"
		with_timeout 120 xcrun simctl delete "$udid" >/dev/null 2>&1
		continue
	fi
	if [ -s "$out/unprefixed-app.txt" ]; then
		if xcrun simctl install "$udid" "$(cat "$out/unprefixed-app.txt")" >"$out/iOS-$v-unprefixed-install.txt" 2>&1; then
			line INFO "iOS-$v/unprefixed-install" : "installed; pluginkit: $(xcrun simctl spawn "$udid" pluginkit -m -i org.yakbd.otherprefix.keyboard 2>&1 | head -1)"
			xcrun simctl uninstall "$udid" org.yakbd.prefixcheck >/dev/null 2>&1
		else
			line INFO "iOS-$v/unprefixed-install" : "refused: $(head -3 "$out/iOS-$v-unprefixed-install.txt" | tr '\n' ' ')"
		fi
	fi
	while IFS=$'\t' read -r case app ext h hosted; do
		label="$case/iOS-$v"
		mkdir -p "$out/$case"
		if xcrun simctl install "$udid" "$app" >"$out/$label-install.txt" 2>&1 &&
			xcrun simctl install "$udid" "$h/dd/Build/Products/Debug-iphonesimulator/YakCheck.app" >>"$out/$label-install.txt" 2>&1; then
			line PASS "$label/install"
		else
			line FAIL "$label/install" : "$(head -3 "$out/$label-install.txt" | tr '\n' ' ')"
			continue
		fi
		line INFO "$label/pluginkit" : "$(xcrun simctl spawn "$udid" pluginkit -m -i "$ext" 2>&1 | head -2 | tr '\n' ' ')"
		if [ "$hosted" = 1 ]; then
			t0="$(now)"
			with_timeout 1200 xcodebuild test-without-building -project "$h/YakCheck.xcodeproj" -scheme YakCheck \
				-destination "platform=iOS Simulator,id=$udid" -derivedDataPath "$h/dd" \
				-only-testing:YakCheckUnitTests -resultBundlePath "$out/$label-unit.xcresult" >"$out/$label-unit.txt" 2>&1
			st=$?
			collect "$out/$label-unit.txt" "$label"
			[ "$st" -eq 0 ] && line PASS "$label/unit-run" : "$(( $(now) - t0 )) s" ||
				{ line FAIL "$label/unit-run" : "exit $st"; errors "$out/$label-unit.txt" "$label/unit-run"; }
		else
			line INFO "$label/unit-weaker" : "the runtime has no HostedTests/"
		fi
		# This keyboard alone (cases may share key ids).
		xcrun simctl spawn "$udid" defaults write -g AppleKeyboards -array "en_US@sw=QWERTY;hw=Automatic" "$ext"
		xcrun simctl spawn "$udid" defaults write -g AppleKeyboardsExpanded -bool true
		reboot "$udid" || line FAIL "$label/reboot" : "no boot within 10 minutes"
		kb="$(xcrun simctl spawn "$udid" defaults read -g AppleKeyboards 2>&1 | tr -s ' \n' ' ')"
		case "$kb" in *"$ext"*) line PASS "$label/enable-default" : "$kb" ;; *) line FAIL "$label/enable-default" : "$kb" ;; esac
		t0="$(now)"
		with_timeout 1200 xcodebuild test-without-building -project "$h/YakCheck.xcodeproj" -scheme YakCheck \
			-destination "platform=iOS Simulator,id=$udid" -derivedDataPath "$h/dd" \
			-only-testing:YakCheckUITests -resultBundlePath "$out/$label-ui.xcresult" >"$out/$label-ui.txt" 2>&1
		st=$?
		collect "$out/$label-ui.txt" "$label"
		[ "$st" -eq 0 ] && line PASS "$label/ui-run" : "$(( $(now) - t0 )) s" ||
			{ line FAIL "$label/ui-run" : "exit $st"; errors "$out/$label-ui.txt" "$label/ui-run"; }
		with_timeout 180 xcrun simctl spawn "$udid" log show --style compact --last 10m \
			--predicate "process CONTAINS \"Yak\" OR eventMessage CONTAINS \"$ext\"" >"$out/$label-simlog.txt" 2>&1 || true
	done <"$out/ready.txt"
	with_timeout 120 xcrun simctl shutdown "$udid" >/dev/null 2>&1
	with_timeout 120 xcrun simctl delete "$udid" >/dev/null 2>&1
	line INFO "iOS-$v/time" : "$(( $(now) - tr0 )) s for this runtime"
done <"$runtimes"
exit "$failed"
