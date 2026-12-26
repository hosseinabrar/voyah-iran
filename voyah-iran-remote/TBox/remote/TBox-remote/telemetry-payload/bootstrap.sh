#!/bin/sh
set -eu
HOME_BASE=/usr/local/lib/vi-remote
BASE=/data/vi-remote
mode=${1:-boot}
if [ "$mode" = boot ]; then
 [ -f "$HOME_BASE/enabled" ] || exit 0
fi

# Check both device and inode. A different bind must never hide user state.
bind_private() {
 [ -d "$1" ] && [ ! -L "$1" ] && [ ! -L "$2" ] || exit 1
 mkdir -p "$2"
 if mountpoint -q "$2"; then
  [ "$(stat -c '%d:%i' "$1")" = "$(stat -c '%d:%i' "$2")" ] || exit 1
 else
  mount --bind "$1" "$2"
  if ! mount -o remount,bind,rw,exec,nosuid,nodev "$2"; then
   umount "$2"
   exit 1
  fi
 fi
}
[ ! -L "$BASE" ] || exit 1
if [ -f "$HOME_BASE/storage" ]; then
 storage=$(cat "$HOME_BASE/storage")
 [ "$storage" = /mnt/hirain_data/vi-remote ] || exit 1
 mountpoint -q /mnt/hirain_data
 bind_private "$storage" "$BASE"
fi
if [ "$mode" = --state ]; then exit 0; fi
if [ "$mode" = --activate ] || [ -f "$HOME_BASE/bin-storage" ]; then
 if [ "$mode" = --activate ]; then
  code=$2
 else
  code=$(cat "$HOME_BASE/bin-storage")
 fi
 case "$code" in
  /mnt/hirain_extdata/vi-remote-2.0.7/bin|/mnt/hirain_extdata/vi-remote-2.2.2/bin) ;;
  *) exit 1 ;;
 esac
 mountpoint -q /mnt/hirain_extdata
 [ -d "$BASE" ] && [ ! -L "${code%/bin}" ] || exit 1
 bind_private "$code" "$BASE/bin"
 if [ "$mode" != --activate ] && [ -f "$HOME_BASE/enabled" ] && [ -f "$HOME_BASE/log-retention.sh" ]; then
  versions=/mnt/hirain_app/usr/etc/software_versions.xml
  [ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
  oem=$("$BASE/bin/r7" r11 "$versions") || oem=
  /bin/sh "$HOME_BASE/log-retention.sh" boot "$oem" || echo 'ERROR: I135 syslog retention not applied' >&2
 fi
elif [ ! -x "$BASE/bin/r7" ]; then
 exit 1
fi
[ "$mode" = boot ] || exit 0
/bin/sh /data/vi-remote/bin/no-network-reboot.sh apply || echo 'ERROR: I134 no-network reboot policy not applied' >&2
for unit in /data/vi-remote/units/*.service; do cp "$unit" /run/systemd/system/; done
systemctl daemon-reload
systemctl start --no-block vi-remote-agent.service vi-remote-collector.service
