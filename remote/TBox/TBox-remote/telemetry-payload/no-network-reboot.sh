#!/bin/sh
# Disable only the OEM no-network reboot policy; retain process/MCU watchdogs.
set -eu
base=/data/vi-remote
source="$base/bin/no-network-reboot.xml"
state="$base/no-network-reboot"
run=/run/vi-no-network-reboot
mkdir -p "$state"
target=/mnt/hirain_app/usr/etc/modemanager/modemanager.xml
[ -f "$target" ] || target=/mnt/hirain_app/etc/modemanager/modemanager.xml
[ -f "$target" ] || exit 1
reload_manager() {
 old=$(pidof modemanager || true)
 [ -n "$old" ] || return 0
 case "$old" in *' '*) return 1;; esac
 kill -TERM "$old"
 n=0
 while [ "$n" -lt 30 ]; do
  sleep 1; n=$((n+1))
  new=$(pidof modemanager || true)
  case "$new" in ''|*' '*) continue;; esac
  [ "$new" = "$old" ] || return 0
 done
 return 1
}
case "${1:-}" in
 apply)
  versions=/mnt/hirain_app/usr/etc/software_versions.xml
  [ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
  version=$("$base/bin/r7" r10 "$versions")
  case "$version" in 2.0.7|2.2.2) ;; *) exit 1;; esac
  [ -f "$source" ] || exit 1
  if mountpoint -q "$target"; then
   # Never stack over the temporary installation guard or a foreign overlay.
   [ -f "$run" ] && cmp -s "$source" "$target" || exit 1
   exit 0
  fi
  if [ ! -f "$state/modemanager.xml.old" ]; then
   cp -p "$target" "$state/modemanager.xml.old.new"
   cmp -s "$target" "$state/modemanager.xml.old.new"
   mv "$state/modemanager.xml.old.new" "$state/modemanager.xml.old"
  fi
  # Never bind an installed payload inode: it must remain replaceable on upgrade.
  cp "$source" "$run.xml.new"
  cmp -s "$source" "$run.xml.new"
  mv "$run.xml.new" "$run.xml"
  mount --bind "$run.xml" "$target"
  if ! cmp -s "$source" "$target"; then umount "$target"; exit 1; fi
  touch "$run"
  reload_manager
  ;;
 restore)
  if [ -f "$run" ]; then
   cmp -s "$source" "$target" || exit 1
   umount "$target"
   rm -f "$run"
   reload_manager
  fi
  ;;
 *) exit 2;;
esac
