#!/usr/bin/env bash
# Emulator driver of the androidime cases (README.md). Runs every case of tools/androidime-check/cases/
# against the one running emulator and writes OUTDIR/summary.txt: one line per case, "PASS name", "FAIL name:
# reason" or "SKIP name: reason", then the API level and timings. It never stops at a failed case, and exits 1
# at the end when any case failed (so the workflow job fails).
#   run.sh OUTDIR APKDIR        APKDIR: the output of build.sh (the input method of app <p> is <p>/.ime.YakbdIme, the short form Android lists)
# Environment: EMU_CASES (case names separated by spaces; empty: all), EMU_T0 (epoch seconds of the job start).
set -uo pipefail
OUT=${1:?usage: run.sh OUTDIR APKDIR}
APKS=${2:?usage: run.sh OUTDIR APKDIR}
HERE=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$OUT/cases"
OUT=$(cd "$OUT" && pwd)
SUMMARY="$OUT/summary.txt"
LOG="$OUT/log.txt"
: > "$SUMMARY"
: > "$LOG"
T1=$(date +%s)
CHECK=org.yakbd.androidcheck
D=/data/local/tmp/yakbd

log() { echo "$(date +%T) $*" >> "$LOG"; }
sh_() { adb shell "$@" 2>&1; }
result() { echo "$1" >> "$SUMMARY"; log "$1"; }
pkg_of() { awk -v n="$1" '$1 == n { print $2 }' "$APKS/packages.txt"; }
wait_boot() {
  local i
  for i in $(seq 1 120); do
    [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && return 0
    sleep 2
  done
  return 1
}

# The keyboard's newest key-rectangle report (the runtime logs one block per layout or layer change when
# log.tag.YakbdKeys is DEBUG): lines "key <layer> <placement> <left> <top> <right> <bottom>".
keys_now() {
  adb logcat -d -v raw -s YakbdKeys:D 2>/dev/null | tr -d '\r' | awk '/^begin /{blk=""} {blk=blk $0 "\n"} END{printf "%s", blk}'
}

clear_field() {
  sh_ am start -W -n "$CHECK/.MainActivity" --ez clear true >> "$LOG"
  sleep 3
}
read_field() { adb shell run-as "$CHECK" cat files/text.txt 2>/dev/null; }

select_ime() { # package
  # With no text field shown, another of the run's keyboards first: a case that selects the keyboard already shown
  # would get no new key report after the log is cleared.
  local other
  sh_ am force-stop "$CHECK" >> "$LOG"
  other=$(awk -v p="$1" '$2 != p { print $2; exit }' "$APKS/packages.txt")
  if [ -n "$other" ]; then
    sh_ ime enable "$other/.ime.YakbdIme" >> "$LOG"
    sh_ ime set "$other/.ime.YakbdIme" >> "$LOG"
    sleep 1
  fi
  sh_ ime enable "$1/.ime.YakbdIme" >> "$LOG"
  sh_ ime set "$1/.ime.YakbdIme" >> "$LOG"
  sh_ logcat -c >> "$LOG"
  sh_ am force-stop "$CHECK" >> "$LOG"
  sh_ am start -W -n "$CHECK/.MainActivity" >> "$LOG"
  sleep 4
}

code() { # Linux input key codes of the key names used in cases
  case $1 in
    Q) echo 16 ;; W) echo 17 ;; E) echo 18 ;; A) echo 30 ;; SPACE) echo 57 ;; 1) echo 2 ;;
    RALT) echo 100 ;; LSHIFT) echo 42 ;;
    *) echo "unknown key $1" >&2; return 1 ;;
  esac
}

# A uinput keyboard: uinput reads a device-side FIFO that a sleeping writer keeps open.
uin_register() { # name vid pid
  local name=$1 vid=$2 pid=$3 keys i
  keys=$(seq -s, 1 127)
  sh_ "mkdir -p $D; rm -f $D/$name.fifo; mkfifo $D/$name.fifo" >> "$LOG"
  adb shell "nohup sh -c 'uinput - < $D/$name.fifo > $D/$name.log 2>&1' > /dev/null 2>&1 &"
  adb shell "nohup sh -c 'sleep 86400 > $D/$name.fifo' > /dev/null 2>&1 &"
  printf '{"id":1,"command":"register","name":"%s","vid":%d,"pid":%d,"bus":"usb","configuration":[{"type":100,"data":[1]},{"type":101,"data":[%s]}]}\n' \
    "$name" "$vid" "$pid" "$keys" > "$OUT/cases/$name.register.json"
  adb push "$OUT/cases/$name.register.json" "$D/$name.register.json" > /dev/null
  sh_ "cat $D/$name.register.json > $D/$name.fifo" >> "$LOG"
  for i in $(seq 1 20); do
    if adb shell dumpsys input 2>/dev/null | grep -qF "$name"; then sleep 2; return 0; fi
    sleep 1
  done
  return 1
}
uin_type() { # name keys...
  local name=$1 ev="" tok k mods m
  shift
  for tok in "$@"; do
    mods="" k=$tok
    if [[ $tok == *+* ]]; then mods=${tok%+*}; k=${tok##*+}; fi
    for m in ${mods//+/ }; do ev+="1,$(code "$m"),1,0,0,0,"; done
    ev+="1,$(code "$k"),1,0,0,0,1,$(code "$k"),0,0,0,0,"
    for m in ${mods//+/ }; do ev+="1,$(code "$m"),0,0,0,0,"; done
  done
  printf '{"id":1,"command":"inject","events":[%s]}\n' "${ev%,}" > "$OUT/cases/$name.inject.json"
  adb push "$OUT/cases/$name.inject.json" "$D/$name.inject.json" > /dev/null
  sh_ "cat $D/$name.inject.json > $D/$name.fifo" >> "$LOG"
  sleep 3
}

snap() { adb exec-out screencap -p > "$OUT/cases/$1.png" 2>/dev/null; sh_ dumpsys input_method > "$OUT/cases/$1.ime.txt"; }

# ---- setup ----
adb wait-for-device
wait_boot || { result "FAIL setup: emulator did not boot"; exit 1; }
T2=$(date +%s)
adb root >> "$LOG" 2>&1
sleep 3
adb wait-for-device
wait_boot
SDK=$(adb shell getprop ro.build.version.sdk | tr -d '\r')
log "sdk $SDK, $(adb shell getprop ro.build.fingerprint | tr -d '\r')"
adb logcat -G 16M >> "$LOG" 2>&1
sh_ settings put secure show_ime_with_hard_keyboard 1 >> "$LOG"
sh_ setprop log.tag.YakbdKeys DEBUG >> "$LOG"
adb install -r -t "$APKS/app.apk" > "$OUT/install-app.txt" 2>&1
log "install app.apk: $(tr '\n' ' ' < "$OUT/install-app.txt")"
while read -r n p; do
  adb install -r "$APKS/$n.apk" < /dev/null > "$OUT/install-$n.txt" 2>&1
  log "install $n.apk ($p): $(tr '\n' ' ' < "$OUT/install-$n.txt")"
done < "$APKS/packages.txt"
for i in $(seq 1 30); do
  all=1
  while read -r n p; do adb shell ime list -a -s < /dev/null 2>/dev/null | tr -d "\r" | grep -qxF "$p/.ime.YakbdIme" || all=0; done < "$APKS/packages.txt"
  [ $all = 1 ] && break
  sleep 2
done
sh_ ime list -a > "$OUT/ime-list.txt"
T3=$(date +%s)

# ---- cases ----
sel="${EMU_CASES:-}"
for cf in "$HERE"/cases/*.case; do
  name=$(basename "$cf" .case)
  if [ -n "$sel" ] && [[ " $sel " != *" $name "* ]]; then continue; fi
  kind="" layout="" layouts="" taps="" keys="" expect="" language="" device="" vid="" pid=""
  while IFS='=' read -r k v; do
    case $k in ''|'#'*) continue ;; esac
    printf -v "$k" '%s' "$v"
  done < "$cf"
  log "== case $name ($kind)"
  reason="" got="" skip=""
  pkg=$(pkg_of "$layout")
  case $kind in
    installed)
      # every layout's APK installed side by side, each its own input method
      for n in $layouts; do
        p=$(pkg_of "$n")
        grep -q Success "$OUT/install-$n.txt" || { reason="$n.apk did not install: $(tr '\n' ' ' < "$OUT/install-$n.txt")"; break; }
        adb shell ime list -a -s | tr -d '\r' | grep -qxF "$p/.ime.YakbdIme" || { reason="$p/.ime.YakbdIme is not an input method"; break; }
      done
      ;;
    subtype)
      # the one subtype has the layout's language (the build rewrote it)
      select_ime "$pkg"
      sh_ dumpsys input_method > "$OUT/cases/$name.ime.txt"
      # the runtime logs its current subtype ("subtype <languageTag> <locale>") when the debug flag is on
      adb logcat -d -v raw -s YakbdKeys:D | tr -d "\r" | grep "^subtype " > "$OUT/cases/$name.subtype.txt"
      tail -n 1 "$OUT/cases/$name.subtype.txt" | grep -qE "^subtype $language " || reason="current subtype: $(tail -n 1 "$OUT/cases/$name.subtype.txt"), expected language $language"
      ;;
    selected)
      select_ime "$pkg"
      cur=$(adb shell settings get secure default_input_method | tr -d '\r')
      [ "$cur" = "$pkg/.ime.YakbdIme" ] || reason="the current input method is $cur"
      [ -n "$reason" ] || [ -n "$(keys_now | grep '^key ')" ] || reason="the keyboard reported no keys (not shown?)"
      keys_now > "$OUT/cases/$name.keys.txt"
      snap "$name"
      ;;
    tap)
      select_ime "$pkg"
      clear_field
      set -f # tokens hold * and ~; no file name expansion
      for t in $taps; do
        # A tap token (README.md): id (tap), N*id (N quick taps in one shell call, inside the multi-tap window),
        # ~id (hold 1 s without moving: the long-press default), ~id=N (hold, move to popup cell N, release),
        # id>DIR (a flick: a 150 ms swipe of 0.8 key heights towards n, e, s or w).
        g=tap n=1 id=$t arg=""
        case $t in
          [2-9]\*?*) g=multi n=${t%%\**} id=${t#*\*} ;;
          \~*=*) g=choose id=${t#\~} arg=${t#*=} id=${id%%=*} ;;
          \~*) g=hold id=${t#\~} ;;
          ?*\>*) g=flick id=${t%%\>*} arg=${t#*\>} ;;
        esac
        blk=$(keys_now)
        line=$(echo "$blk" | awk -v id="$id" '$1 == "key" && $3 == id { print; exit }')
        if [ -z "$line" ]; then
          echo "$blk" > "$OUT/cases/$name.keys.txt"
          reason="key $id not in the keyboard's report (layer $(echo "$blk" | awk '/^begin /{print $3}'))"
          break
        fi
        read -r _ _ _ l tp r b <<< "$line"
        cx=$(( (l + r) / 2 )) cy=$(( (tp + b) / 2 )) kw=$(( r - l )) kh=$(( b - tp ))
        case $g in
          tap) sh_ input tap $cx $cy >> "$LOG" ;;
          multi)
            cmd=""
            for _ in $(seq 1 "$n"); do cmd+="input tap $cx $cy; "; done
            sh_ "$cmd" >> "$LOG"
            ;;
          hold) sh_ input swipe $cx $cy $cx $cy 1000 >> "$LOG" ;;
          choose)
            # The popup (KeyboardView.openPopup): one row of key-wide cells centred over the key, right above it
            # (assumes the choices fit one row and the key is far enough from the keyboard's edges).
            nlp=$(jq -r --arg k "${id%%#*}" '.keys[$k].longPress | length' "$APKS/$layout.json")
            px=$(( cx - kw * nlp / 2 + kw * arg + kw / 2 )) py=$(( tp - kh / 2 ))
            log "popup cell $arg of $id ($nlp choices) at $px $py (key $l $tp $r $b)"
            sh_ "input motionevent DOWN $cx $cy; sleep 1; input motionevent MOVE $(( (cx + px) / 2 )) $(( (cy + py) / 2 )); input motionevent MOVE $px $py; input motionevent UP $px $py" >> "$LOG"
            ;;
          flick)
            d=$(( kh * 8 / 10 )) dx=0 dy=0
            case $arg in n) dy=-$d ;; s) dy=$d ;; e) dx=$d ;; w) dx=-$d ;; *) reason="bad flick $t"; break ;; esac
            sh_ input swipe $cx $cy $(( cx + dx )) $(( cy + dy )) 150 >> "$LOG"
            ;;
        esac
        sleep 0.7
      done
      set +f
      sleep 1
      [ -n "$reason" ] || keys_now > "$OUT/cases/$name.keys.txt"
      adb logcat -d -v raw -s YakbdKeys:D | tr -d "\r" | grep "^press " > "$OUT/cases/$name.press.txt"
      got=$(read_field)
      snap "$name"
      ;;
    hw)
      if ! grep -q '"KEYCODE_' "$APKS/$layout.json"; then
        skip="the layout's touch runtime file has no physical-key map entries (no key codes yet)"
      else
        select_ime "$pkg"
        uin_register "$device" "$vid" "$pid" || reason="uinput keyboard $device did not appear"
        if [ -z "$reason" ]; then
          clear_field
          # shellcheck disable=SC2086
          uin_type "$device" $keys
          got=$(read_field)
          adb logcat -d -v raw -s YakbdKeys:D | grep '^hw ' > "$OUT/cases/$name.hw.txt"
        fi
        snap "$name"
      fi
      ;;
    *) reason="unknown kind $kind" ;;
  esac
  if [ -n "$skip" ]; then result "SKIP $name: $skip"; continue; fi
  if [ -z "$reason" ] && [ -n "$expect" ]; then
    want=$(printf '%b' "$expect")
    [ "$got" = "$want" ] || reason="typed '$got', expected '$want'"
  fi
  if [ -z "$reason" ]; then result "PASS $name"; else result "FAIL $name: $reason"; fi
done

# ---- timing ----
T4=$(date +%s)
T0=${EMU_T0:-$T1}
{
  echo "sdk $SDK"
  echo "time job-start-to-boot $(( T2 - T0 ))s, setup $(( T3 - T2 ))s, cases $(( T4 - T3 ))s, total $(( T4 - T0 ))s"
} >> "$SUMMARY"
adb logcat -d > "$OUT/logcat.txt" 2>&1
adb shell "pkill -f 'sleep 86400'" > /dev/null 2>&1
cat "$SUMMARY"
if grep -q "^FAIL " "$SUMMARY"; then exit 1; fi
exit 0
