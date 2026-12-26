#!/bin/sh
# Only the VI drop-in is temporary. Never edit the factory service or defaults.
set -eu
unit=busybox-syslog.service
dir=/run/systemd/system/$unit.d
drop=$dir/90-vi-remote-retention.conf
envfile=/run/vi-remote-syslog.env
root=/mnt/hirain_extdata

restore() {
 if [ -f "$drop" ]; then
  rm "$drop"
  systemctl daemon-reload
  systemctl restart "$unit"
 fi
 if [ -f "$envfile" ]; then rm "$envfile"; fi
}

running_with_limit() {
 pid=$(systemctl show -p MainPID --value "$unit") || return 1
 case "$pid" in ''|0|*[!0-9]*) return 1;; esac
 tr '\000' '\n' < "/proc/$pid/cmdline" | grep -Fxq -- '-s10240' || return 1
 tr '\000' '\n' < "/proc/$pid/cmdline" | grep -Fxq -- '-b2'
}

case "$1" in
 restore) restore; exit 0;;
 install|boot) ;;
 *) exit 1;;
esac
case "$2" in
 H97X*) logs=$root/logs; last=29;;
 H97C*) logs=$root; last=22;;
 *) exit 1;;
esac
mountpoint -q "$root"
[ ! -L "$root" ] && [ ! -L "$logs" ] || exit 1
# Preserve the OEM ring buffer, filtering, timestamp and duplicate options.
options=$(sed -n 's/^OPTIONS="\(.*\)"$/\1/p' /etc/default/busybox-syslog)
case "$options" in
 '-s30720 -b30 -C128 -f /etc/syslog/syslog.conf -S -D'|'-s30720 -b23 -C10000 -f /etc/syslog/syslog.conf') ;;
 *) echo 'Unrecognized factory syslog options' >&2; exit 1;;
esac
if [ "$1" = install ]; then
 # Never truncate the active file. Boot only reapplies the limit.
 i=$last
 while [ "$i" -ge 0 ]; do
  archive=$logs/messages.$i
  if [ -f "$archive" ] && [ ! -L "$archive" ]; then rm "$archive"; fi
  i=$((i-1))
 done
 sync
fi
if [ -f "$drop" ] && [ -f "$envfile" ] && running_with_limit; then exit 0; fi
mkdir -p "$dir"
printf 'OPTIONS="-s10240 -b2 %s"\n' "${options#* -b?? }" > "$envfile.new"
mv "$envfile.new" "$envfile"
printf '[Service]\nEnvironmentFile=%s\n' "$envfile" > "$drop.new"
mv "$drop.new" "$drop"
if systemctl daemon-reload && systemctl restart "$unit"; then
 for attempt in 1 2 3 4 5; do
  if running_with_limit; then exit 0; fi
  sleep 1
 done
fi
restore
exit 1
