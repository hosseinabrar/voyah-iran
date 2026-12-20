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
 name=${1:-modemanager}
 old=$(pidof "$name" || true)
 [ -n "$old" ] || return 0
 case "$old" in *' '*) return 1;; esac
 kill -TERM "$old"
 n=0
 while [ "$n" -lt 30 ]; do
  sleep 1; n=$((n+1))
  new=$(pidof "$name" || true)
  case "$new" in ''|*' '*) continue;; esac
  [ "$new" = "$old" ] || return 0
 done
 return 1
}
sysmonitor_policy() {
 dns_target=/mnt/hirain_app/etc/sysMonitor/sysMonitor.xml
 [ -f "$dns_target" ] || return 1
 dns_source="$base/bin/no-network-sysmonitor.xml"
 dns_run=/run/vi-no-dns-reboot
 if [ "$1" = restore ]; then
  if [ -f "$dns_run" ]; then
   cmp -s "$dns_run.xml" "$dns_target" || return 1
   umount "$dns_target"
   rm -f "$dns_run"
   reload_manager sysmond
  fi
  return 0
 fi
 [ -f "$dns_source" ] || return 1
 if mountpoint -q "$dns_target"; then
  [ -f "$dns_run" ] && cmp -s "$dns_run.xml" "$dns_target" || return 1
  if cmp -s "$dns_source" "$dns_target"; then return 0; fi
  umount "$dns_target"
  rm -f "$dns_run"
 fi
 if [ ! -f "$state/sysMonitor.xml.old" ]; then
  cp -p "$dns_target" "$state/sysMonitor.xml.old.new"
  cmp -s "$dns_target" "$state/sysMonitor.xml.old.new"
  mv "$state/sysMonitor.xml.old.new" "$state/sysMonitor.xml.old"
 fi
 cp "$dns_source" "$dns_run.xml.new"
 cmp -s "$dns_source" "$dns_run.xml.new"
 mv "$dns_run.xml.new" "$dns_run.xml"
 mount --bind "$dns_run.xml" "$dns_target"
 if ! cmp -s "$dns_source" "$dns_target"; then umount "$dns_target"; return 1; fi
 touch "$dns_run"
 reload_manager sysmond
}
case "${1:-}" in
 apply)
  versions=/mnt/hirain_app/usr/etc/software_versions.xml
  [ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
  version=$("$base/bin/r7" r10 "$versions")
  case "$version" in 2.0.7|2.2.2) ;; *) exit 1;; esac
  [ -f "$source" ] || exit 1
  sysmonitor_policy apply
  if mountpoint -q "$target"; then
   # Never stack over the temporary installation guard or a foreign overlay.
   [ -f "$run" ] && cmp -s "$run.xml" "$target" || exit 1
   if cmp -s "$source" "$target"; then exit 0; fi
   # Our old runtime copy can differ after an upgrade (including Windows
   # line endings). Verify that copy before removing only our own overlay.
   umount "$target"
   rm -f "$run"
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
  sysmonitor_policy restore
  if [ -f "$run" ]; then
   cmp -s "$run.xml" "$target" || exit 1
   umount "$target"
   rm -f "$run"
   reload_manager
  fi
  ;;
 *) exit 2;;
esac
