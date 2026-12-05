#!/bin/sh
# Scoped no-network inhibition only. Do not stop vnsd/procmond/kernel watchdog.
set -eu
D=/mnt/ota/vi-c-flash
G=/run/vi-c-flash-guard
case "${1:-}" in
 start)
  test ! -e "$G" || { echo 'Existing guard; inspect before retry'; exit 1; }
  mkdir -m700 "$G"
  nohup setsid sh "$D/hold.sh" hold >"$G/log" 2>&1 </dev/null &
  n=0
  while [ "$n" -lt 45 ]; do
   test ! -f "$G/failed" || exit 1
   test ! -f "$G/ready" || exit 0
   sleep 1;n=$((n+1))
  done
  exit 1 ;;
 check)
  test -f "$G/ready";kill -0 "$(cat "$G/pid")"
  /run/vi-flash-tools/guard-check "$(pidof modemanager)"
  test "$(cat /proc/sys/kernel/random/boot_id)" = "$(cat "$G/boot")"
  test -f "$G/receipt"
  test "$(( $(date +%s) - $(cat "$G/receipt") ))" -lt 30
  ;;
 stop) test ! -f "$G/pid" || kill -TERM "$(cat "$G/pid")" ;;
 hold)
  echo $$ >"$G/pid";cat /proc/sys/kernel/random/boot_id >"$G/boot"
  target=/mnt/hirain_app/usr/etc/modemanager/modemanager.xml
  test -f "$target" || target=/mnt/hirain_app/etc/modemanager/modemanager.xml
  mounted=0
  cleanup(){
   trap - EXIT INT TERM
   if [ "$mounted" = 1 ]; then
    if umount "$target"; then kill -TERM $(pidof modemanager) || true; else touch "$G/failed";return;fi
   fi
   rm -f "$G/ready" "$G/pid"
  }
  trap cleanup EXIT
  trap 'exit 0' INT TERM
  test -f "$target" || { touch "$G/failed";exit 1; }
  printf '%s\n' '<config><key name="last_reboot_mday">0</key><key name="enable_no_net_reboot">0</key></config>' >"$G/config.xml"
  mount --bind "$G/config.xml" "$target" || { touch "$G/failed";exit 1; };mounted=1
  old=$(pidof modemanager);test -n "$old"
  kill -TERM $old
  n=0
  while [ "$n" -lt 30 ]; do
   sleep 1;n=$((n+1));new=$(pidof modemanager || true)
   case "$new" in ''|*' '*) continue;; esac
   test "$new" != "$old" || continue
   if /run/vi-flash-tools/guard-check "$new"; then touch "$G/ready";break;fi
  done
  test -f "$G/ready" || { touch "$G/failed";exit 1; }
  # Heartbeat from the host/job extends a bounded lease. Disconnection does not
  # expire it during a running write: flash-job.sh owns the lease while active.
  date +%s >"$G/lease"
  count=0
  while :; do
   sleep 5
   next=$(grep -c 'MCU received  Linux Heart' "$D/mcu-live.log" 2>/dev/null || true)
   if [ -n "$next" ] && [ "$next" -gt "$count" ]; then date +%s >"$G/receipt";count=$next;fi
   age=$(( $(date +%s) - $(cat "$G/lease") ))
   test "$age" -lt 120 || exit 0
  done
  ;;
 *) exit 2;;
esac
