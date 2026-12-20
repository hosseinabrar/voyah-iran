#!/bin/sh
# Scoped OEM no-network reboot inhibitor. Never stop procmond, vnsd or MCU heartbeat.
set -eu
G=/run/vi-install-radio-guard
case "${1:-}" in
 start)
  if [ -f "$G/failed" ] && [ ! -e "$G/pid" ]; then rm -rf "$G"; fi
  if [ -e "$G" ]; then
   # Adopt only a live, verified guard from the transfer preparation stage.
   [ -f "$G/ready" ] && [ -f "$G/pid" ] && kill -0 "$(cat "$G/pid")" 2>/dev/null || exit 1
   "$(dirname "$0")/vi-setup" --guard-check "$(pidof modemanager)" || exit 1
   exit 0
  fi
  mkdir -m 700 "$G"
  nohup /bin/sh "$0" hold >"$G/log" 2>&1 </dev/null &
  n=0
  while [ "$n" -lt 40 ]; do
   [ ! -f "$G/failed" ] || exit 1
   [ ! -f "$G/ready" ] || exit 0
   sleep 1; n=$((n+1))
  done
  exit 1 ;;
 stop)
  [ -f "$G/pid" ] || { rm -rf "$G"; exit 0; }
  kill -TERM "$(cat "$G/pid")" 2>/dev/null || true
  n=0
  while [ -e "$G/pid" ] && [ "$n" -lt 10 ]; do sleep 1; n=$((n+1)); done
  [ ! -e "$G/pid" ] || exit 1
  rm -rf "$G" ;;
 hold)
  echo $$ >"$G/pid"
  target=/mnt/hirain_app/usr/etc/modemanager/modemanager.xml
  [ -f "$target" ] || target=/mnt/hirain_app/etc/modemanager/modemanager.xml
  mounted=0
  cleanup() {
   trap - EXIT INT TERM
   if [ "$mounted" = 1 ]; then
    if umount "$target"; then
     # OEM monitor restarts this process with the original configuration.
     pids=$(pidof modemanager || true)
     [ -z "$pids" ] || kill -TERM $pids || true
    else
     touch "$G/failed"
     exit 1
    fi
   fi
   rm -f "$G/pid" "$G/ready"
  }
  trap cleanup EXIT
  trap 'exit 0' INT TERM
  [ -f "$target" ] || { touch "$G/failed"; exit 1; }
  # Prepared configuration, temporary bind only; the original is never overwritten.
  cat >"$G/config.xml" <<'XML'
<?xml version="1.0" encoding="UTF-8"?>
<config>
 <key name="last_reboot_mday">0</key>
 <key name="enable_no_net_reboot">0</key>
</config>
XML
  mount --bind "$G/config.xml" "$target" || { touch "$G/failed"; exit 1; }
  mounted=1
  old=$(pidof modemanager || true)
  [ -n "$old" ] || { touch "$G/failed"; exit 1; }
  kill -TERM $old
  n=0
  while [ "$n" -lt 30 ]; do
   sleep 1; n=$((n+1))
   new=$(pidof modemanager || true)
   case "$new" in ''|*' '*) continue;; esac
   [ "$new" != "$old" ] || continue
   if "$(dirname "$0")/vi-setup" --guard-check "$new"; then
    touch "$G/ready"; break
   fi
  done
  [ -f "$G/ready" ] || { touch "$G/failed"; exit 1; }
  # Survives a disconnected installer, but never leaves a permanent inhibitor.
  n=0
  while [ "$n" -lt 1800 ]; do sleep 1; n=$((n+1)); done
  ;;
 *) exit 2 ;;
esac
