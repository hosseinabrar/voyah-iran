#!/bin/sh
set -eu
xml=/mnt/hirain_app/usr/etc/software_versions.xml
[ -f "$xml" ] || xml=/mnt/hirain_app/etc/software_versions.xml
field() {
    sed -n "s/.*name=\"$1\"[[:space:]]*value=\"\([^\"]*\)\".*/\1/p" "$xml"
}
key=TBOX_Software_Version
grep -q 'name="TBOX_Software_Version_orig"' "$xml" && key=TBOX_Software_Version_orig
version=$(field "$key")
oem=$(field OEM_Software_Version_orig)
grep -q 'name="OEM_Software_Version_orig"' "$xml" || oem=$(field OEM_Software_Version)
case "$version:$oem" in
    2.0.7:H97X*) echo X207 ;;
    2.2.2:H97C*) echo C222 ;;
    *) echo "Unsupported T-box: $version ($oem)" >&2; exit 1 ;;
esac
