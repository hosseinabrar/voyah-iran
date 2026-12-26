#!/bin/sh
set -eu
[ "$(id -u)" = 0 ] || { echo 'ERROR: Root ADB required'; exit 1; }
versions=/mnt/hirain_app/usr/etc/software_versions.xml
[ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
version_key=TBOX_Software_Version
if grep -q 'name="TBOX_Software_Version_orig"' "$versions"; then version_key=TBOX_Software_Version_orig; fi
version=$(sed -n "s/.*name=\"$version_key\"[[:space:]]*value=\"\([^\"]*\)\".*/\1/p" "$versions")
oem_key=OEM_Software_Version
if grep -q 'name="OEM_Software_Version_orig"' "$versions"; then oem_key=OEM_Software_Version_orig; fi
oem=$(sed -n "s/.*name=\"$oem_key\"[[:space:]]*value=\"\([^\"]*\)\".*/\1/p" "$versions")
case "$oem" in H97X*) ;; *) exit 1;; esac
[ "$version" = 2.0.7 ] || { echo 'ERROR: T-box version must be 2.0.7'; exit 1; }
for tool in busctl systemctl mount umount sha256sum ip iptables pidof; do
 command -v "$tool" >/dev/null || { echo "ERROR: Missing device tool: $tool"; exit 1; }
done
# Existing research installations need explicit migration; never stack two boot helpers.
[ ! -f /usr/local/lib/voyah-tbox/enabled ] || { echo 'ERROR: Previous research patch is enabled; migrate it before installing this kit'; exit 1; }
systemctl cat serial-getty@ttyS0.service | grep -Eq -- '(--autologin[ =]+root|-a[ ]+root)'  || { echo 'ERROR: Expected factory boot hook unavailable'; exit 1; }
echo 'DONE: T-box 2.0.7 detected'
