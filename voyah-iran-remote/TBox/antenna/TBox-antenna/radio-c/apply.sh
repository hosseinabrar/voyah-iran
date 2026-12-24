#!/bin/sh
set -eu
umask 077
fail() { echo "ERROR: $*" >&2; exit 1; }
size() { stat -c %s "$1"; }
digest() { sha256sum "$1" | awk '{print $1}'; }
cd /tmp/TBox-antenna-c
[ "$(id -u)" = 0 ] || fail "Root ADB required"
[ "$(sh /tmp/TBox-antenna-detect.sh)" = C222 ] || fail "Firmware changed"
exec 9>/tmp/TBox-antenna-radio.lock
flock -n 9 || fail "Antenna operation already running"
for tool in sha256sum cmp mtdimg head awk stat pidof fotainfo; do
    command -v "$tool" >/dev/null || fail "Missing tool: $tool"
done
[ "$(wc -l < SHA256SUMS)" -eq 2 ] || fail "Incomplete checksum list"
for file in md1img.img md1dsp.img; do
    grep -Fq "  $file" SHA256SUMS || fail "Missing checksum: $file"
done
sha256sum -c SHA256SUMS || fail "Image integrity check"
case "$1" in install|uninstall) action=$1 ;; *) fail "Invalid action" ;; esac
case "$(cat /sys/class/ubi/ubi0/mtd_num)" in
    33) suffix=; slot=0; first=17 ;;
    37) suffix=_b; slot=1; first=28 ;;
    *) fail "Unknown active bank" ;;
esac
check_bank() {
    grep -q "^mtd$((33+4*slot)): .* \"system$suffix\"$" /proc/mtd || fail "Unexpected system partition"
    fota=$(fotainfo --get-all)
    for flag in "activeslot:$slot" 'FOTA TYPE:NULL (0)' 'swcount:0'; do
        echo "$fota" | grep -Fxq "$flag" || fail "Pending firmware update or inconsistent bank"
    done
    if pidof mtdimg >/dev/null; then fail "Flash busy"; fi
}
check_bank
grep -q ' /mnt/ota ' /proc/mounts || fail "Missing storage"
free=$(df -k /mnt/ota | awk 'END {print $4}')
[ "$free" -ge 110000 ] || fail "Insufficient backup space"
base=/mnt/ota/TBox-antenna-C222/bank-$slot
mkdir -p "$base"
work=$(mktemp -d "$base/work.XXXXXX")
trap 'rm -r "$work"' EXIT
select_part() {
    part=$1$suffix
    case "$1" in
        md1img) idx=$first; cap=41943040; hex=02800000 ;;
        md1dsp) idx=$((first+1)); cap=10485760; hex=00a00000 ;;
        *) fail "Unknown partition" ;;
    esac
    grep -q "^mtd$idx: $hex [0-9a-f]* \"$part\"$" /proc/mtd || fail "Unexpected partition: $part"
    original=$base/$part.old
    image=$1.img
    [ "$(size "$image")" -le "$cap" ] || fail "Image too large"
}
read_part() {
    mtdimg -n "$cap" --read "$part" "$1" && [ "$(size "$1")" = "$cap" ]
}
matches() {
    if [ -f "$work/check" ]; then unlink "$work/check" || return 1; fi
    mtdimg -n "$(size "$1")" --read "$part" "$work/check" &&
        cmp -s "$work/check" "$1"
}
pending=
for name in md1img md1dsp; do
    select_part "$name"
    echo "Checking $part"
    read_part "$work/$part" || fail "Backup read failed"
    head -c "$(size "$image")" "$work/$part" > "$work/prefix"
    if cmp -s "$work/prefix" "$image"; then
        [ "$action" = uninstall ] || continue
        [ -e "$original" ] || { echo "Leaving pre-existing $part unchanged"; continue; }
    elif [ "$action" = uninstall ] && [ ! -e "$original" ]; then
        continue
    fi
    if [ ! -e "$original" ]; then
        [ "$action" = install ] || fail "No original backup for $part"
        cp "$work/$part" "$original.new"
        cmp -s "$original.new" "$work/$part" || fail "Backup mismatch"
        digest "$original.new" > "$original.sha256"
        mv "$original.new" "$original"
    fi
    hash=$(cat "$original.sha256")
    [ "${#hash}" -eq 64 ] && [ "$(size "$original")" = "$cap" ] &&
        [ "$(digest "$original")" = "$hash" ] || fail "Invalid backup"
    if cmp -s "$work/$part" "$original"; then
        [ "$action" = install ] || continue
    else
        cmp -s "$work/prefix" "$image" || fail "Radio changed since backup"
    fi
    pending="$pending $name"
done
sync
check_bank
changed=
for name in $pending; do
    select_part "$name"
    source=$image
    if [ "$action" = uninstall ]; then source=$original; fi
    changed="$name $changed"
    echo "Writing and verifying $part"
    if mtdimg --flash "$part" "$source" -s 1 && matches "$source"; then continue; fi
    echo "Write failed. Restoring previous images."
    failed=
    for previous in $changed; do
        select_part "$previous"
        mtdimg --flash "$part" "$work/$part" -s 1 && matches "$work/$part" || failed="$failed $part"
    done
    sync
    if [ -n "$failed" ]; then
        trap - EXIT
        fail "Rollback failed:$failed. Keep powered. Recovery files: $work"
    fi
    fail "Previous images restored"
done
sync
if [ -n "$changed" ]; then
    echo "SUCCESS: Radio verified. Reboot the T-box to apply changes."
else
    echo "SUCCESS: Radio already in requested state. No writes."
fi
