#!/bin/bash
# ibus venue (runs in the ibus image as the user tester): Keyman for Linux end to end. Installs every case's .kmp
# with km-package-install (the user's ~/.local/share/keyman), starts ibus-daemon on the session bus and
# ibus-engine-keyman (which needs a system bus: a private one, with keyman-system-service on it), selects the
# case's engine, opens a GTK 4 window (GTK_IM_MODULE=ibus) and presses the keys of expect.tsv by X key code with
# XTest into Xvfb, one case at a time, each ended by Return; the text a case adds to the window is its result.
# Controls: the engine xkb:us::eng (US through the same path) and the case kmn-control (a hand-written .kmn whose
# keys type what US does not). Prints:
#   ibus CASE SUBCASE PASS | FAIL expected "X" got "Y"
# MIT-0.
set -u
if [ "$(id -un)" != tester ] || [ ! -x /opt/keyman-check/bin/xtestkeys ]; then
  echo "ibus.sh: run it in the ibus image as the user tester (run.sh)" >&2; exit 2
fi
[ -z "${DBUS_SESSION_BUS_ADDRESS:-}" ] && exec dbus-run-session -- bash "$0" "$@"
BIN=/opt/keyman-check/bin
W=$(mktemp -d)
export LANG=en_US.UTF-8 LC_ALL=en_US.UTF-8 XDG_RUNTIME_DIR=$W/rt GTK_A11Y=none
mkdir -p "$XDG_RUNTIME_DIR"; chmod 700 "$XDG_RUNTIME_DIR"
echo "version ibus $(dpkg-query -W -f 'ibus=${Version} ibus-keyman=' ibus)$(dpkg-query -W -f '${Version} libkeymancore=' ibus-keyman)$(dpkg-query -W -f '${Version}' 'libkeymancore*' | head -c 40)"

declare -A CODE
while read -r name code; do
  case $name in ''|'#'*) continue ;; esac
  CODE[$name]=$code
done < /xkb-check/keycodes.tsv 2>/dev/null || true
if [ ${#CODE[@]} -eq 0 ]; then echo "ibus - - FAIL keycodes.tsv of tools/xkb-check not found"; exit 0; fi

events() { # events "TOKENS": d/u lines for xtestkeys (XKB key names, as in tools/xkb-check)
  local t n
  for t in $1; do
    case $t in
      +\<*\>) n=${t#+<}; n=${n%>}; echo "d ${CODE[$n]}" ;;
      -\<*\>) n=${t#-<}; n=${n%>}; echo "u ${CODE[$n]}" ;;
      \<*\>)  n=${t#<}; n=${n%>}; echo "d ${CODE[$n]}"; echo "u ${CODE[$n]}" ;;
    esac
  done
}
wait_for() { local n=$(( $1 * 10 )); shift; while [ $n -gt 0 ]; do "$@" && return 0; sleep 0.1; n=$((n - 1)); done; return 1; }

Xvfb :1 -screen 0 1024x768x24 -nolisten tcp -noreset > /logs/ibus-xvfb.log 2>&1 &
wait_for 10 test -e /tmp/.X11-unix/X1 || { echo "ibus - - FAIL Xvfb did not start"; exit 0; }
export DISPLAY=:1
# ibus-engine-keyman exits at start without a system bus ("Init: Can't get connection").
dbus-daemon --session --address="unix:path=$XDG_RUNTIME_DIR/system_bus" --fork > /dev/null
export DBUS_SYSTEM_BUS_ADDRESS=unix:path=$XDG_RUNTIME_DIR/system_bus
/usr/libexec/keyman-system-service > /logs/ibus-system-service.log 2>&1 &

for d in /w/cases/*/; do
  d=${d%/}; pid=$(cat "$d/pid")
  [ -f "$d/build/$pid.kmp" ] || continue
  km-package-install -f "$d/build/$pid.kmp" >> /logs/ibus-install.log 2>&1 ||
    echo "ibus $(basename "$d") install FAIL km-package-install: $(tail -1 /logs/ibus-install.log | cut -c1-200)"
done
# km-package-install restarts ibus; one daemon of our own from here on, which lists the installed keyboards
ibus exit > /dev/null 2>&1; sleep 1
ibus-daemon --daemonize --panel=disable --replace > /logs/ibus-daemon.log 2>&1
wait_for 20 sh -c 'ibus list-engine --name-only 2>/dev/null | grep -q "^xkb:us::eng$"' ||
  { echo "ibus - - FAIL ibus-daemon did not list engines"; exit 0; }
ibus list-engine --name-only 2>/dev/null | grep -v '^xkb:' > /logs/ibus-engines.txt

# session CASE ENGINE EXPECT: one GTK window, every case of EXPECT typed with ENGINE selected
session() {
  local case=$1 engine=$2 exp=$3 out=$W/out-$1
  rm -f "$out" "$out.ready"
  ibus engine "$engine" 2>> /logs/ibus-$case.log
  if [ "$(ibus engine 2>/dev/null)" != "$engine" ]; then echo "ibus $case select FAIL engine $engine not selected"; return; fi
  GTK_IM_MODULE=ibus GDK_BACKEND=x11 "$BIN/gtkread" "$out" >> /logs/ibus-$case.log 2>&1 & local gpid=$!
  # no window manager: give the window the focus (xtestkeys focus) until GTK reports it active
  if ! wait_for 15 sh -c "\"$BIN/xtestkeys\" focus; test -f \"$out.ready\""; then echo "ibus $case window FAIL the GTK window did not get the focus"; kill $gpid; return; fi
  # the engine is per input context: select it again now that the window's context has the focus
  ibus engine "$engine" 2>> /logs/ibus-$case.log; sleep 0.3
  # one xtestkeys run per case, each ended by Return: what the case added to the text is its result, so a case
  # that types an extra line or swallows Return does not shift the cases after it
  local name keys want got before after
  while IFS=$'\t' read -r name _ _ keys want; do
    case $name in ''|'#'*) continue ;; esac
    before=$(cat "$out" 2>/dev/null); local size; size=$(stat -c %s "$out" 2>/dev/null || echo 0)
    { events "$keys"; events "<RTRN>"; echo "s 150"; } | timeout 15 "$BIN/xtestkeys" 2>> /logs/ibus-$case.log
    wait_for 1 sh -c "[ \"\$(stat -c %s '$out' 2>/dev/null || echo 0)\" != $size ]"; sleep 0.1
    after=$(cat "$out" 2>/dev/null)
    got=${after#"$before"}; got=${got#$'\n'}; got=${got//$'\n'/\\n}
    printf '%s\t%s\n' "$name" "$got" >> "/logs/ibus-$case.typed"
    if [ "$got" = "$want" ]; then echo "ibus $case $name PASS"; else echo "ibus $case $name FAIL expected \"$want\" got \"$got\""; fi
  done < "$exp"
  kill $gpid 2>/dev/null; wait $gpid 2>/dev/null
}

printf '# case\tlayout\tcompose\tkeys\texpected\nus-a\tus\t-\t<AC01>\ta\nus-shift-a\tus\t-\t+<LFSH> <AC01> -<LFSH>\tA\nus-semicolon\tus\t-\t<AC10>\t;\n' > "$W/us.tsv"
session control-us xkb:us::eng "$W/us.tsv"
for d in /w/cases/*/; do
  d=${d%/}; case=$(basename "$d"); pid=$(cat "$d/pid")
  [ -f "$d/build/$pid.kmp" ] || continue
  if [ ! -f "$d/expect.tsv" ]; then echo "ibus $case - SKIP no expectations (see the yakbd lines)"; continue; fi
  engine=$(grep -m1 "/$pid/$pid.kmx\$" /logs/ibus-engines.txt)
  if [ -z "$engine" ]; then echo "ibus $case install FAIL no ibus engine for $pid.kmx after km-package-install"; continue; fi
  session "$case" "$engine" "$d/expect.tsv"
done
