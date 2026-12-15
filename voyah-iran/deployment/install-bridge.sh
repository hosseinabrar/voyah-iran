#!/system/bin/sh
set -eu
# Fixed, app-owned bridge destinations only.
# No changes to OEM boot scripts or load.bin.
stage="$1"
expected="$2"
case "$stage" in /data/local/tmp/voyahiran-stage-*) ;; *) exit 10 ;; esac
[ "$(id -u)" = 0 ] || exit 11
package=com.abrar.voyahiran
dest=/data/local/tmp/voyahiran-bridge
rc=/system/etc/init/voyahiran-bridge.rc
apk=$(pm path "$package" | sed -n 's/^package://p' | head -n 1)
[ -n "$apk" ] || { echo 'App is not installed'; exit 12; }
actual=$(sha256sum "$apk" | cut -d ' ' -f 1)
[ "$actual" = "$expected" ] || { echo 'Installed APK does not match selected APK'; exit 13; }
[ "$(wc -c < "$stage.token" | tr -d ' ')" = 64 ] || exit 16
grep -Eq '^[0-9a-f]{64}$' "$stage.token" || exit 17
grep -q 'service voyahiran_bridge ' "$stage.rc" || exit 18

# Apply only permissions used by Voyah Iran, for the head unit's Android user 0.
# Both Windows and PowerShell installers execute this same script as root.
echo 'VOYAH_PERMISSIONS: granting microphone, overlay and background execution'
pm grant --user 0 "$package" android.permission.RECORD_AUDIO
microphone=$(dumpsys package "$package" | awk '
    /^[[:space:]]*User [0-9]+:/ { user0=($0 ~ /^[[:space:]]*User 0:/) }
    user0 && /android[.]permission[.]RECORD_AUDIO: granted=true/ { print "granted"; exit }
')
[ "$microphone" = granted ] || { echo 'ERROR: microphone permission was not granted for user 0'; exit 24; }
echo 'VOYAH_PERMISSION_OK: RECORD_AUDIO user=0'
for op in RECORD_AUDIO SYSTEM_ALERT_WINDOW RUN_IN_BACKGROUND RUN_ANY_IN_BACKGROUND; do
    cmd appops set --user 0 "$package" "$op" allow
    result=$(cmd appops get --user 0 "$package" "$op")
    echo "$result"
    echo "$result" | grep -Eq "$op: *allow([;[:space:]]|$)" ||
        { echo "ERROR: app-op verification failed: $op"; exit 25; }
    echo "VOYAH_PERMISSION_OK: $op user=0"
done
dumpsys deviceidle whitelist "+$package"
idle=$(dumpsys deviceidle whitelist "=$package" | tr -d '\r\n ')
[ "$idle" = true ] || { echo 'ERROR: background battery exemption was not confirmed'; exit 26; }
echo 'VOYAH_PERMISSION_OK: battery exemption'
# Preserve all other enabled accessibility services; this host only draws Raha.
overlay_service="$package/com.abrar.raha.feedback.RahaOverlayService"
accessibility_services=$(settings --user 0 get secure enabled_accessibility_services)
case "$accessibility_services" in null) accessibility_services='' ;; esac
# Rebind only our own host after APK replacement; preserve every other service.
other_services=$(printf '%s' "$accessibility_services" | tr ':' '\n' | awk -v own="$overlay_service" 'length && $0 != own { if(n++) printf ":"; printf "%s", $0 }')
settings --user 0 put secure enabled_accessibility_services "$other_services"
sleep 1
settings --user 0 put secure enabled_accessibility_services "${other_services:+$other_services:}$overlay_service"
settings --user 0 put secure accessibility_enabled 1
echo 'VOYAH_PERMISSION_OK: Raha overlay host enabled'

# Observe only the central OEM app-list button when launcher attachment is unavailable.
drawer_service="$package/com.abrar.voyahiran.feature.launcher.LauncherDrawerService"
current_services=$(settings --user 0 get secure enabled_accessibility_services)
case "$current_services" in null) current_services='' ;; esac
case ":$current_services:" in
    *":$drawer_service:"*) ;;
    *) settings --user 0 put secure enabled_accessibility_services "${current_services:+$current_services:}$drawer_service" ;;
esac
settings --user 0 put secure accessibility_enabled 1
drawer_actual=$(settings --user 0 get secure enabled_accessibility_services)
case ":$drawer_actual:" in
    *":$drawer_service:"*) ;;
    *) echo 'ERROR: launcher drawer service was not enabled'; exit 27 ;;
esac
echo 'VOYAH_PERMISSION_OK: launcher drawer fallback host enabled'
echo 'VOYAH_PERMISSIONS_VERIFIED' 

# Check the complete ROA runtime before changing installation files.
[ "$(getprop ro.product.cpu.abi)" = arm64-v8a ] || { echo 'ROA runtime requires arm64-v8a'; exit 22; }
for item in inject hook; do
    expected_roa=$(cat "$stage.roa-$item.sha256")
    actual_roa=$(sha256sum "$stage.roa-$item" | cut -d ' ' -f 1)
    [ "$expected_roa" = "$actual_roa" ] || { echo "ROA payload mismatch: $item"; exit 23; }
done
# Stop here if the partition cannot be remounted. Never disable verity.
# H97A scoped-policy installation below has its own bounded, trapped maintenance transaction.
mountpoint=/
while read -r mount_device mount_path mount_rest; do
    if [ "$mount_path" = /system ]; then mountpoint=/system; break; fi
done < /proc/mounts
mount -o remount,rw "$mountpoint" || { echo 'System is read-only. No boot files changed.'; exit 20; }
backup="/data/local/tmp/voyahiran-backup-$(date +%s)"
mkdir "$backup"
chmod 700 "$backup"
if [ -d "$dest" ]; then cp -pR "$dest" "$backup/bridge"; fi
if [ -f "$rc" ]; then cp -p "$rc" "$backup/service.rc"; fi
echo "Backup: $backup"
# H97A: prepare the verified one-label IME fix; init owns the protected write.
# Never change compiled policy, app packages or SELinux enforcement.
if [ "$(getprop ro.build.version.sdk)" = 28 ] &&
    { getprop ro.build.fingerprint; getprop ro.vendor.build.fingerprint; } | grep -Eiq '(^|[^a-z0-9])h97a([^a-z0-9]|$)|^qti/f0506h/f0506h:9/'; then
    ime=/system/etc/selinux/plat_service_contexts
    ime_dir=/system/etc/vi-passenger-ime
    ime_rc=/system/etc/init/vi-passenger-ime-stage.rc
    ime_original=5857c40c8bdc6e325149a5c92be0c5b9ff93796ad449a5550b224d05e5594668
    ime_fixed=c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7
    ime_hash=$(sha256sum "$ime" | cut -d ' ' -f 1)
    case "$ime_hash" in
      "$ime_fixed") echo 'VOYAH_PASSENGER_IME: already installed' ;;
      "$ime_original")
        mkdir -p "$ime_dir"
        chmod 755 "$ime_dir"
        [ -f "$ime_dir/plat_service_contexts.old" ] || cp "$ime" "$ime_dir/plat_service_contexts.old"
        [ "$(sha256sum "$ime_dir/plat_service_contexts.old" | cut -d ' ' -f 1)" = "$ime_original" ] || exit 28
        base64 -d > "$ime_dir/plat_service_contexts.new" <<'VI_PASSENGER_IME_BASE64'
YWNjZXNzaWJpbGl0eSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphY2Nlc3NpYmlsaXR5X3NlcnZpY2U6czAKYWNjb3VudCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphY2NvdW50X3NlcnZpY2U6czAKYWN0aXZpdHkgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphY3Rpdml0eV9zZXJ2aWNlOnMwCmFsYXJtICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YWxhcm1fc2VydmljZTpzMAphbmRyb2lkLm9zLlVwZGF0ZUVuZ2luZVNlcnZpY2UgICAgICAgICAgICB1Om9iamVjdF9yOnVwZGF0ZV9lbmdpbmVfc2VydmljZTpzMAphbmRyb2lkLnNlY3VyaXR5LmtleXN0b3JlICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmtleXN0b3JlX3NlcnZpY2U6czAKYW5kcm9pZC5zZXJ2aWNlLmdhdGVrZWVwZXIuSUdhdGVLZWVwZXJTZXJ2aWNlICAgIHU6b2JqZWN0X3I6Z2F0ZWtlZXBlcl9zZXJ2aWNlOnMwCmFwcG9wcyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YXBwb3BzX3NlcnZpY2U6czAKYXBwd2lkZ2V0ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphcHB3aWRnZXRfc2VydmljZTpzMAphc3NldGF0bGFzICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmFzc2V0YXRsYXNfc2VydmljZTpzMAphdWRpbyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmF1ZGlvX3NlcnZpY2U6czAKYXV0b2ZpbGwgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphdXRvZmlsbF9zZXJ2aWNlOnMwCmJhY2t1cCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YmFja3VwX3NlcnZpY2U6czAKYmF0dGVyeXByb3BlcnRpZXMgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpiYXR0ZXJ5cHJvcGVydGllc19zZXJ2aWNlOnMwCmJhdHRlcnlzdGF0cyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YmF0dGVyeXN0YXRzX3NlcnZpY2U6czAKYmF0dGVyeSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpiYXR0ZXJ5X3NlcnZpY2U6czAKYmluZGVyX2NhbGxzX3N0YXRzICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpiaW5kZXJfY2FsbHNfc3RhdHNfc2VydmljZTpzMApibHVldG9vdGhfbWFuYWdlciAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmJsdWV0b290aF9tYW5hZ2VyX3NlcnZpY2U6czAKYmx1ZXRvb3RoICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpibHVldG9vdGhfc2VydmljZTpzMApicm9hZGNhc3RyYWRpbyAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmJyb2FkY2FzdHJhZGlvX3NlcnZpY2U6czAKY2Fycmllcl9jb25maWcgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCmNsaXBib2FyZCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Y2xpcGJvYXJkX3NlcnZpY2U6czAKY29tLmFuZHJvaWQubmV0LklQcm94eVNlcnZpY2UgICAgICAgICAgICAgdTpvYmplY3RfcjpJUHJveHlTZXJ2aWNlX3NlcnZpY2U6czAKY29tbW9udGltZV9tYW5hZ2VtZW50ICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpjb21tb250aW1lX21hbmFnZW1lbnRfc2VydmljZTpzMApjb21tb25fdGltZS5jbG9jayAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1lZGlhc2VydmVyX3NlcnZpY2U6czAKY29tbW9uX3RpbWUuY29uZmlnICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYXNlcnZlcl9zZXJ2aWNlOnMwCmNvbXBhbmlvbmRldmljZSAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Y29tcGFuaW9uX2RldmljZV9zZXJ2aWNlOnMwCmNvbm5lY3Rpdml0eSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Y29ubmVjdGl2aXR5X3NlcnZpY2U6czAKY29ubm1ldHJpY3MgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpjb25ubWV0cmljc19zZXJ2aWNlOnMwCmNvbnN1bWVyX2lyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Y29uc3VtZXJfaXJfc2VydmljZTpzMApjb250ZW50ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNvbnRlbnRfc2VydmljZTpzMApjb250ZXh0aHViICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNvbnRleHRodWJfc2VydmljZTpzMApjb3VudHJ5X2RldGVjdG9yICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNvdW50cnlfZGV0ZWN0b3Jfc2VydmljZTpzMApjb3ZlcmFnZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNvdmVyYWdlX3NlcnZpY2U6czAKY3B1aW5mbyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpjcHVpbmZvX3NlcnZpY2U6czAKY3Jvc3Nwcm9maWxlYXBwcyAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpjcm9zc3Byb2ZpbGVhcHBzX3NlcnZpY2U6czAKZGJpbmZvICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpkYmluZm9fc2VydmljZTpzMApkZXZpY2VfcG9saWN5ICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRldmljZV9wb2xpY3lfc2VydmljZTpzMApkZXZpY2VfaWRlbnRpZmllcnMgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRldmljZV9pZGVudGlmaWVyc19zZXJ2aWNlOnMwCmRldmljZWlkbGUgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6ZGV2aWNlaWRsZV9zZXJ2aWNlOnMwCmRldmljZXN0b3JhZ2Vtb25pdG9yICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6ZGV2aWNlc3RvcmFnZW1vbml0b3Jfc2VydmljZTpzMApkaXNrc3RhdHMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRpc2tzdGF0c19zZXJ2aWNlOnMwCmRpc3BsYXkgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6ZGlzcGxheV9zZXJ2aWNlOnMwCm5ldGRfbGlzdGVuZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bmV0ZF9saXN0ZW5lcl9zZXJ2aWNlOnMwCm5ldHdvcmtfd2F0Y2hsaXN0ICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bmV0d29ya193YXRjaGxpc3Rfc2VydmljZTpzMApEb2NrT2JzZXJ2ZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOkRvY2tPYnNlcnZlcl9zZXJ2aWNlOnMwCmRyZWFtcyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6ZHJlYW1zX3NlcnZpY2U6czAKZHJtLmRybU1hbmFnZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpkcm1zZXJ2ZXJfc2VydmljZTpzMApkcm9wYm94ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRyb3Bib3hfc2VydmljZTpzMApkdW1wc3RhdGUgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmR1bXBzdGF0ZV9zZXJ2aWNlOnMwCmVjb250cm9sbGVyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMApldWljY19jYXJkX2NvbnRyb2xsZXIgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKbG93cGFuICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpsb3dwYW5fc2VydmljZTpzMApldGhlcm5ldCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmV0aGVybmV0X3NlcnZpY2U6czAKZmluZ2VycHJpbnQgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpmaW5nZXJwcmludF9zZXJ2aWNlOnMwCmZvbnQgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Zm9udF9zZXJ2aWNlOnMwCmFuZHJvaWQuaGFyZHdhcmUuZmluZ2VycHJpbnQuSUZpbmdlcnByaW50RGFlbW9uIHU6b2JqZWN0X3I6ZmluZ2VycHJpbnRkX3NlcnZpY2U6czAKZ2Z4aW5mbyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpnZnhpbmZvX3NlcnZpY2U6czAKZ3JhcGhpY3NzdGF0cyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpncmFwaGljc3N0YXRzX3NlcnZpY2U6czAKZ3B1ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpncHVfc2VydmljZTpzMApoYXJkd2FyZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmhhcmR3YXJlX3NlcnZpY2U6czAKaGFyZHdhcmVfcHJvcGVydGllcyAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpoYXJkd2FyZV9wcm9wZXJ0aWVzX3NlcnZpY2U6czAKaGRtaV9jb250cm9sICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpoZG1pX2NvbnRyb2xfc2VydmljZTpzMAppbmNpZGVudCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmluY2lkZW50X3NlcnZpY2U6czAKaW5wdXRmbGluZ2VyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjppbnB1dGZsaW5nZXJfc2VydmljZTpzMAppbnB1dF9tZXRob2QgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmlucHV0X21ldGhvZF9zZXJ2aWNlOnMwCmlucHV0ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6aW5wdXRfc2VydmljZTpzMAppbnN0YWxsZCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmluc3RhbGxkX3NlcnZpY2U6czAKaXBob25lc3ViaW5mb19tc2ltICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCmlwaG9uZXN1YmluZm8yICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMAppcGhvbmVzdWJpbmZvICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKaW1zICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCmltbXMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6aW1tc19zZXJ2aWNlOnMwCmlwc2VjICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6aXBzZWNfc2VydmljZTpzMAppc21zX21zaW0gICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKaXNtczIgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCmlzbXMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMAppc3ViICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKam9ic2NoZWR1bGVyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpqb2JzY2hlZHVsZXJfc2VydmljZTpzMApsYXVuY2hlcmFwcHMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmxhdW5jaGVyYXBwc19zZXJ2aWNlOnMwCmxvY2F0aW9uICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bG9jYXRpb25fc2VydmljZTpzMApsb2NrX3NldHRpbmdzICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmxvY2tfc2V0dGluZ3Nfc2VydmljZTpzMAptZWRpYS5hYXVkaW8gICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmF1ZGlvc2VydmVyX3NlcnZpY2U6czAKbWVkaWEuYXVkaW9fZmxpbmdlciAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjphdWRpb3NlcnZlcl9zZXJ2aWNlOnMwCm1lZGlhLmF1ZGlvX3BvbGljeSAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YXVkaW9zZXJ2ZXJfc2VydmljZTpzMAptZWRpYS5jYW1lcmEgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNhbWVyYXNlcnZlcl9zZXJ2aWNlOnMwCm1lZGlhLmNhbWVyYS5wcm94eSAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Y2FtZXJhcHJveHlfc2VydmljZTpzMAptZWRpYS5sb2cgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmF1ZGlvc2VydmVyX3NlcnZpY2U6czAKbWVkaWEucGxheWVyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYXNlcnZlcl9zZXJ2aWNlOnMwCm1lZGlhLm1ldHJpY3MgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bWVkaWFtZXRyaWNzX3NlcnZpY2U6czAKbWVkaWEuZXh0cmFjdG9yICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYWV4dHJhY3Rvcl9zZXJ2aWNlOnMwCm1lZGlhLmV4dHJhY3Rvci51cGRhdGUgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bWVkaWFleHRyYWN0b3JfdXBkYXRlX3NlcnZpY2U6czAKbWVkaWEuY29kZWMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYWNvZGVjX3NlcnZpY2U6czAKbWVkaWEucmVzb3VyY2VfbWFuYWdlciAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYXNlcnZlcl9zZXJ2aWNlOnMwCm1lZGlhLnNvdW5kX3RyaWdnZXJfaHcgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6YXVkaW9zZXJ2ZXJfc2VydmljZTpzMAptZWRpYS5kcm0gICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1lZGlhZHJtc2VydmVyX3NlcnZpY2U6czAKbWVkaWFfcHJvamVjdGlvbiAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYV9wcm9qZWN0aW9uX3NlcnZpY2U6czAKbWVkaWFfcmVzb3VyY2VfbW9uaXRvciAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYV9zZXNzaW9uX3NlcnZpY2U6czAKbWVkaWFfcm91dGVyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjptZWRpYV9yb3V0ZXJfc2VydmljZTpzMAptZWRpYV9zZXNzaW9uICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1lZGlhX3Nlc3Npb25fc2VydmljZTpzMAptZW1pbmZvICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1lbWluZm9fc2VydmljZTpzMAptaWRpICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1pZGlfc2VydmljZTpzMAptb3VudCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm1vdW50X3NlcnZpY2U6czAKbmV0ZCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpuZXRkX3NlcnZpY2U6czAKbmV0cG9saWN5ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpuZXRwb2xpY3lfc2VydmljZTpzMApuZXRzdGF0cyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm5ldHN0YXRzX3NlcnZpY2U6czAKbmV0d29ya19tYW5hZ2VtZW50ICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpuZXR3b3JrX21hbmFnZW1lbnRfc2VydmljZTpzMApuZXR3b3JrX3Njb3JlICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm5ldHdvcmtfc2NvcmVfc2VydmljZTpzMApuZXR3b3JrX3RpbWVfdXBkYXRlX3NlcnZpY2UgICAgICAgICAgICAgICB1Om9iamVjdF9yOm5ldHdvcmtfdGltZV91cGRhdGVfc2VydmljZTpzMApuZmMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm5mY19zZXJ2aWNlOnMwCm5vdGlmaWNhdGlvbiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bm90aWZpY2F0aW9uX3NlcnZpY2U6czAKb2VtX2xvY2sgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpvZW1fbG9ja19zZXJ2aWNlOnMwCm90YWRleG9wdCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6b3RhZGV4b3B0X3NlcnZpY2U6czAKb3ZlcmxheSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpvdmVybGF5X3NlcnZpY2U6czAKcGFja2FnZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwYWNrYWdlX3NlcnZpY2U6czAKcGFja2FnZV9uYXRpdmUgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwYWNrYWdlX25hdGl2ZV9zZXJ2aWNlOnMwCnBlcmZwcm9mZCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cGVyZnByb2ZkX3NlcnZpY2U6czAKcGVybWlzc2lvbiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwZXJtaXNzaW9uX3NlcnZpY2U6czAKcGVyc2lzdGVudF9kYXRhX2Jsb2NrICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwZXJzaXN0ZW50X2RhdGFfYmxvY2tfc2VydmljZTpzMApwaG9uZV9tc2ltICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKcGhvbmUxICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCnBob25lMiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMApwaG9uZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKcGlubmVyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwaW5uZXJfc2VydmljZTpzMApwb3dlciAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnBvd2VyX3NlcnZpY2U6czAKcHJpbnQgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpwcmludF9zZXJ2aWNlOnMwCnByb2Nlc3NpbmZvICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cHJvY2Vzc2luZm9fc2VydmljZTpzMApwcm9jc3RhdHMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnByb2NzdGF0c19zZXJ2aWNlOnMwCnJhZGlvLnBob25lc3ViaW5mbyAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMApyYWRpby5waG9uZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKcmFkaW8uc21zICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCnJlY292ZXJ5ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmVjb3Zlcnlfc2VydmljZTpzMApyZXN0cmljdGlvbnMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJlc3RyaWN0aW9uc19zZXJ2aWNlOnMwCnJ0dG1hbmFnZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cnR0bWFuYWdlcl9zZXJ2aWNlOnMwCnNhbXBsaW5ncHJvZmlsZXIgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2FtcGxpbmdwcm9maWxlcl9zZXJ2aWNlOnMwCnNjaGVkdWxpbmdfcG9saWN5ICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2NoZWR1bGluZ19wb2xpY3lfc2VydmljZTpzMApzZWFyY2ggICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnNlYXJjaF9zZXJ2aWNlOnMwCnNlY3VyZV9lbGVtZW50ICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2VjdXJlX2VsZW1lbnRfc2VydmljZTpzMApzZWNfa2V5X2F0dF9hcHBfaWRfcHJvdmlkZXIgICAgICAgICAgICAgICB1Om9iamVjdF9yOnNlY19rZXlfYXR0X2FwcF9pZF9wcm92aWRlcl9zZXJ2aWNlOnMwCnNlbnNvcnNlcnZpY2UgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2Vuc29yc2VydmljZV9zZXJ2aWNlOnMwCnNlcmlhbCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2VyaWFsX3NlcnZpY2U6czAKc2VydmljZWRpc2NvdmVyeSAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzZXJ2aWNlZGlzY292ZXJ5X3NlcnZpY2U6czAKc2V0dGluZ3MgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzZXR0aW5nc19zZXJ2aWNlOnMwCnNob3J0Y3V0ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c2hvcnRjdXRfc2VydmljZTpzMApzaW1waG9uZWJvb2tfbXNpbSAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKc2ltcGhvbmVib29rMiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCnNpbXBob25lYm9vayAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmFkaW9fc2VydmljZTpzMApzaXAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnJhZGlvX3NlcnZpY2U6czAKc2xpY2UgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzbGljZV9zZXJ2aWNlOnMwCnN0YXRzICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c3RhdHNfc2VydmljZTpzMApzdGF0c2NvbXBhbmlvbiAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnN0YXRzY29tcGFuaW9uX3NlcnZpY2U6czAKc291bmR0cmlnZ2VyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp2b2ljZWludGVyYWN0aW9uX3NlcnZpY2U6czAKc3RhdHVzYmFyICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzdGF0dXNiYXJfc2VydmljZTpzMApzdG9yYWdlZCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnN0b3JhZ2VkX3NlcnZpY2U6czAKc3RvcmFnZWRfcHJpICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzdG9yYWdlZF9zZXJ2aWNlOnMwCnN0b3JhZ2VzdGF0cyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c3RvcmFnZXN0YXRzX3NlcnZpY2U6czAKU3VyZmFjZUZsaW5nZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpzdXJmYWNlZmxpbmdlcl9zZXJ2aWNlOnMwCnN5c3RlbV91cGRhdGUgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6c3lzdGVtX3VwZGF0ZV9zZXJ2aWNlOnMwCnRhc2sgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dGFza19zZXJ2aWNlOnMwCnRlbGVjb20gICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dGVsZWNvbV9zZXJ2aWNlOnMwCnRlbGVwaG9ueS5yZWdpc3RyeSAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cmVnaXN0cnlfc2VydmljZTpzMAp0ZXh0Y2xhc3NpZmljYXRpb24gICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnRleHRjbGFzc2lmaWNhdGlvbl9zZXJ2aWNlOnMwCnRleHRzZXJ2aWNlcyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dGV4dHNlcnZpY2VzX3NlcnZpY2U6czAKdGltZXpvbmUgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp0aW1lem9uZV9zZXJ2aWNlOnMwCnRoZXJtYWxzZXJ2aWNlICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dGhlcm1hbF9zZXJ2aWNlOnMwCnRydXN0ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dHJ1c3Rfc2VydmljZTpzMAp0dl9pbnB1dCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnR2X2lucHV0X3NlcnZpY2U6czAKdWltb2RlICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp1aW1vZGVfc2VydmljZTpzMAp1cGRhdGVsb2NrICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnVwZGF0ZWxvY2tfc2VydmljZTpzMAp1c2FnZXN0YXRzICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnVzYWdlc3RhdHNfc2VydmljZTpzMAp1c2IgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnVzYl9zZXJ2aWNlOnMwCnVzZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dXNlcl9zZXJ2aWNlOnMwCnZpYnJhdG9yICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dmlicmF0b3Jfc2VydmljZTpzMAp2aXJ0dWFsX3RvdWNocGFkICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnZpcnR1YWxfdG91Y2hwYWRfc2VydmljZTpzMAp2b2ljZWludGVyYWN0aW9uICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnZvaWNlaW50ZXJhY3Rpb25fc2VydmljZTpzMAp2b2xkICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnZvbGRfc2VydmljZTpzMAp2cl9od2MgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnZyX2h3Y19zZXJ2aWNlOnMwCnZybWFuYWdlciAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dnJfbWFuYWdlcl9zZXJ2aWNlOnMwCndhbGxwYXBlciAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6d2FsbHBhcGVyX3NlcnZpY2U6czAKd2Vidmlld3VwZGF0ZSAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp3ZWJ2aWV3dXBkYXRlX3NlcnZpY2U6czAKd2lmaXAycCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp3aWZpcDJwX3NlcnZpY2U6czAKd2lmaXNjYW5uZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjp3aWZpc2Nhbm5lcl9zZXJ2aWNlOnMwCndpZmkgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6d2lmaV9zZXJ2aWNlOnMwCndpZmljb25kICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6d2lmaWNvbmRfc2VydmljZTpzMAp3aWZpYXdhcmUgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOndpZmlhd2FyZV9zZXJ2aWNlOnMwCndpZmlydHQgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cnR0bWFuYWdlcl9zZXJ2aWNlOnMwCndpbmRvdyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6d2luZG93X3NlcnZpY2U6czAKKiAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpkZWZhdWx0X2FuZHJvaWRfc2VydmljZTpzMApjYXJfc2VydmljZSAgdTpvYmplY3RfcjpjYXJzZXJ2aWNlX3NlcnZpY2U6czAKY29tLmFuZHJvaWQuY2FyLnByb2Nmc2luc3BlY3RvciB1Om9iamVjdF9yOnByb2Nmc2luc3BlY3Rvcl9zZXJ2aWNlOnMwCnF0aS5pbXMuZXh0ICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyYWRpb19zZXJ2aWNlOnMwCmNuZXNlcnZpY2UgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpjbmVfc2VydmljZTpzMAp1Y2UgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dWNlX3NlcnZpY2U6czAKY29tLnF1YWxjb21tLmxvY2F0aW9uLml6YXQuSXphdFNlcnZpY2UgICAgICAgICAgICAgICB1Om9iamVjdF9yOml6YXRfc2VydmljZTpzMApNaW5rQmluZGVyU3ZjICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6TWlua0JpbmRlclN2YzpzMApxZy5jYW5idXMgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmNhbmJ1c19zZXJ2aWNlOnMwCmJvb3Rjb250cm9sICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6Ym9vdGNvbnRyb2xfc2VydmljZTpzMApkbHNfdmVoaWNsZV9zaWduYWxfc2VydmljZSAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRsc192ZWhpY2xlX3NpZ25hbF9zZXJ2aWNlOnMwCnZlaGljbGVfc3RhY2tfc2VydmljZSAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6dmVoaWNsZV9zdGFja19zZXJ2aWNlOnMwCm5hdGl2ZXNlcnZpY2UgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6bmF0aXZlX3NlcnZpY2U6czAKcmVjb3ZlcnlkICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpyZWNvdmVyeWRfc2VydmljZTpzMAppbnB1dF9tZXRob2RfZXh0ICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmlucHV0X21ldGhvZF9zZXJ2aWNlOnMwCnFnLnFnYnVzX3NlcnZpY2UgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfYnVzX3NlcnZpY2U6czAKcWcuYXVkaW9fcG9saWN5ICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19hdWRpb19wb2xpY3lfc2VydmljZTpzMAptdWx0aWRpc3BsYXkgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm11bHRpZGlzcGxheV9zZXJ2aWNlOnMwCnFnLmNhcnNpZ25hbCAgICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfY2Fyc2lnbmFsX3NlcnZpY2U6czAKcWcucG93ZXJfbWFuYWdlciAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19wb3dlcl9tYW5hZ2VyX3NlcnZpY2U6czAKcWcudHVuZXJfc2VydmljZSAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ190dW5lcl9zZXJ2aWNlOnMwCnFnLmFwcF9sYXVuY2ggICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfYXBwX2xhdW5jaF9zZXJ2aWNlOnMwCmRsc190Ym94X3NlcnZpY2UgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6ZGxzX3Rib3hfc2VydmljZTpzMApxZy5zeXN0ZW1fcG9saWN5ICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOnFnX3N5c3RlbV9wb2xpY3lfc2VydmljZTpzMAptdWx0aXdpbmRvdyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOm11bHRpd2luZG93X3NlcnZpY2U6czAKcWcua2V5X21hbmFnZXIgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19rZXlfbWFuYWdlcl9zZXJ2aWNlOnMwCnFnLmxhc3RfbWVtb3J5ICAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfbGFzdF9tZW1vcnlfc2VydmljZTpzMApkcG1zZXJ2aWNlICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICB1Om9iamVjdF9yOmRwbV9zZXJ2aWNlOnMwCnFnLmRpc3BsYXlfbWFuYWdlciAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfZGlzcGxheV9tYW5hZ2VyX3NlcnZpY2U6czAKcWcuZG9pcF9zZXJ2aWNlICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19kb2lwX3NlcnZpY2U6czAKcWcubXVzaWNfc2VydmljZSAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19tdXNpY19zZXJ2aWNlOnMwCmNvbS5xaW5nZ2FuLnJlY29nbml0aW9uLmFjdGlvbi5NVVNJQ19SRUNPR05JVElPTl9TRVJWSUNFICB1Om9iamVjdF9yOnFnX211c2ljX3JlY29nbml0aW9uX3NlcnZpY2U6czAKc291bG1hdGVzZXJ2aWNlICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3Rfcjpzb3VsbWF0ZV9zZXJ2aWNlOnMwCnFnLnZpZGVvX3BvbGljeSAgICAgICAgICAgICAgICAgICAgICAgICAgIHU6b2JqZWN0X3I6cWdfdmlkZW9fcG9saWN5X3NlcnZpY2U6czAKcWcuc2V0dGluZyAgICAgICAgICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19zZXR0aW5nX3NlcnZpY2U6czAKcWcuY2x1c3Rlci5zZXJ2aWNlICAgICAgICAgICAgICAgICAgICAgICAgdTpvYmplY3RfcjpxZ19jbHVzdGVyX3NlcnZpY2U6czAK
VI_PASSENGER_IME_BASE64
        [ "$(sha256sum "$ime_dir/plat_service_contexts.new" | cut -d ' ' -f 1)" = "$ime_fixed" ] || exit 29
        chown 0:0 "$ime_dir/plat_service_contexts.new"
        chmod 644 "$ime_dir/plat_service_contexts.new"
        mv "$ime_dir/plat_service_contexts.new" "$ime_dir/plat_service_contexts"
        cat > "$ime_rc.new" <<'VI_PASSENGER_IME_INIT'
# Temporary one-time H97A IME installation; host removes after verified reboot.
on early-init
    mount ext4 /dev/root / remount rw
    mount rootfs rootfs / remount bind rw
    copy /system/etc/vi-passenger-ime/plat_service_contexts /system/etc/selinux/plat_service_contexts
    chmod 0644 /system/etc/selinux/plat_service_contexts
    chown root root /system/etc/selinux/plat_service_contexts
VI_PASSENGER_IME_INIT
        chown 0:0 "$ime_rc.new"
        chmod 644 "$ime_rc.new"
        mv "$ime_rc.new" "$ime_rc"
        restorecon -RF "$ime_dir" "$ime_rc"
        echo 'VOYAH_PASSENGER_IME: prepared; verified after reboot'
        ;;
      *) echo 'VOYAH_PASSENGER_IME: unknown firmware file; left unchanged' ;;
    esac
fi

# BEGIN H97A_DISABLE_PIP
# Hide PiP system capability for current and future apps; keep secondary displays/multiwindow.
if [ "$(getprop ro.build.version.sdk)" = 28 ] &&
    { getprop ro.build.fingerprint; getprop ro.vendor.build.fingerprint; } | grep -Eiq '(^|[^a-z0-9])h97a([^a-z0-9]|$)|^qti/f0506h/f0506h:9/'; then
    cat > /system/etc/permissions/voyahiran-no-pip.xml.new <<'VI_NO_PIP_XML'
<?xml version="1.0" encoding="utf-8"?>
<permissions>
    <unavailable-feature name="android.software.picture_in_picture" />
</permissions>
VI_NO_PIP_XML
    chown 0:0 /system/etc/permissions/voyahiran-no-pip.xml.new
    chmod 644 /system/etc/permissions/voyahiran-no-pip.xml.new
    mv /system/etc/permissions/voyahiran-no-pip.xml.new /system/etc/permissions/voyahiran-no-pip.xml
    restorecon /system/etc/permissions/voyahiran-no-pip.xml
    echo 'VOYAH_PIP: disabled system-wide after reboot'
fi
# END H97A_DISABLE_PIP

setprop ctl.stop voyahiran_bridge || true
mkdir -p "$dest"
chown 0:0 "$dest"
chmod 700 "$dest"
cp "$apk" "$dest/bridge.apk.new"
cp "$stage.token" "$dest/bridge.token.new"
chown 0:0 "$dest/bridge.apk.new" "$dest/bridge.token.new"
chmod 600 "$dest/bridge.apk.new" "$dest/bridge.token.new"
mv "$dest/bridge.apk.new" "$dest/bridge.apk"
mv "$dest/bridge.token.new" "$dest/bridge.token"
mkdir -p "$dest/roa"
chmod 700 "$dest/roa"
cp "$stage.roa-inject" "$dest/roa/frida-inject.new"
cp "$stage.roa-hook" "$dest/roa/hook_camera_front_roa_switch.js.new"
cp "$stage.roa-inject.sha256" "$dest/roa/frida-inject.sha256.new"
cp "$stage.roa-hook.sha256" "$dest/roa/hook_camera_front_roa_switch.js.sha256.new"
for item in frida-inject hook_camera_front_roa_switch.js frida-inject.sha256 hook_camera_front_roa_switch.js.sha256; do
    chown 0:0 "$dest/roa/$item.new"
    chmod 600 "$dest/roa/$item.new"
    mv "$dest/roa/$item.new" "$dest/roa/$item"
done
chmod 700 "$dest/roa/frida-inject"
restorecon -RF "$dest"






# BEGIN H97A_NESHAN_RUNTIME (generated by neshan/h97a/build.py)
if [ "$(getprop ro.build.version.sdk)" = 28 ] &&
    { getprop ro.build.fingerprint; getprop ro.vendor.build.fingerprint; } | grep -Eiq '(^|[^a-z0-9])h97a([^a-z0-9]|$)|^qti/f0506h/f0506h:9/'; then
    require_h97a_enforcing() {
        mode=$(getenforce) || { echo "H97A SELinux $1: getenforce failed"; exit 65; }
        echo "H97A SELinux $1: $mode"
        if [ "$mode" = Permissive ]; then
            setenforce 1 || { echo "H97A SELinux $1: cannot restore enforcement"; exit 65; }
            mode=$(getenforce) || { echo "H97A SELinux $1: readback failed"; exit 65; }
            echo "H97A SELinux $1 after restore: $mode"
        fi
        [ "$mode" = Enforcing ] || { echo "H97A SELinux $1: enforcement not confirmed"; exit 65; }
    }
    require_h97a_enforcing preflight
    ns=/system/etc/vi-neshan
    mkdir -p "$ns"
    chmod 755 "$ns"
    cil=/system/etc/selinux/plat_sepolicy.cil
    contexts=/system/etc/selinux/plat_file_contexts
    digest=/system/etc/selinux/plat_and_mapping_sepolicy.cil.sha256
    mapping=/system/etc/selinux/mapping/28.0.cil
    vendor_public=/vendor/etc/selinux/plat_pub_versioned.cil
    vendor_policy=/vendor/etc/selinux/vendor_sepolicy.cil
    for path in "$cil" "$contexts" "$digest" "$mapping" "$vendor_public" "$vendor_policy"; do
        [ -s "$path" ] || { echo "H97A policy input missing: $path"; exit 61; }
    done
    [ -x /system/bin/secilc ] || { echo 'H97A policy compiler unavailable'; exit 61; }
    # Use this firmware's live policy, not an old backup from another firmware.
    # Remove only our exact known suffix. Preserve every unrelated OEM rule.
    cat > "$ns/fragment.new" <<'VI_NESHAN_CIL'
(type vi_neshan)
(roletype r vi_neshan)
(typeattributeset domain (vi_neshan))
(typeattributeset coredomain (vi_neshan))
(typeattributeset mlstrustedsubject (vi_neshan))
(type vi_neshan_exec)
(roletype object_r vi_neshan_exec)
(typeattributeset file_type (vi_neshan_exec))
(typetransition shell vi_neshan_exec process vi_neshan)
(allow shell vi_neshan (process (transition)))
(allow shell vi_neshan_exec (file (read open getattr execute map relabelfrom relabelto)))
(allow vi_neshan vi_neshan_exec (file (entrypoint read open getattr execute map)))
(allow vi_neshan shell (fd (use)))
(allow vi_neshan shell (fifo_file (read write getattr ioctl)))
(allow vi_neshan shell (process (sigchld)))
(allow vi_neshan self (capability (sys_ptrace)))
(allow vi_neshan self (process (execmem)))
(allow vi_neshan self (unix_stream_socket (create read write getattr getopt setopt connect shutdown bind listen accept)))
(allow vi_neshan self (unix_dgram_socket (create read write getattr getopt setopt connect shutdown)))
(allow vi_neshan self (fifo_file (create read write getattr open ioctl)))
(allow vi_neshan untrusted_app_all (process (ptrace signal sigstop)))
(allow vi_neshan untrusted_app_all (dir (search read open getattr)))
(allow vi_neshan untrusted_app_all (file (read write open getattr map)))
(allow vi_neshan untrusted_app_all (lnk_file (read getattr)))
(allow vi_neshan system_file (dir (search read open getattr)))
(allow vi_neshan system_file (file (read open getattr execute map)))
(allow vi_neshan system_file (lnk_file (read getattr)))
(allow vi_neshan shell_data_file (dir (search read open getattr)))
(allow vi_neshan shell_data_file (file (read open getattr)))
(allow vi_neshan proc (dir (search read open getattr)))
(allow vi_neshan proc (file (read open getattr)))
(allow vi_neshan proc (lnk_file (read getattr)))
(allow vi_neshan proc_meminfo (file (read open getattr)))
(allow vi_neshan proc_version (file (read open getattr)))
(allow vi_neshan selinuxfs (dir (search)))
(allow vi_neshan selinuxfs (file (read open getattr)))
(allow vi_neshan kernel (security (read_policy)))
(typeattributeset sys_ptrace_violators (vi_neshan))
(typeattributeset proc_file_rw_voilators (vi_neshan))
(typeattributeset shell_data_file_rw_violators (vi_neshan))
(typeattributeset file_entrypoint_violators (vi_neshan_exec))

; Read-only DAC access required by /proc/<neshan-pid>/auxv.
(allow vi_neshan self (capability (dac_read_search)))
(typeattributeset dac_read_search_violators (vi_neshan))

; Standard domain transition inheritance; AT_SECURE remains enforced.
(dontaudit shell vi_neshan (process (noatsecure)))
(allow shell vi_neshan (process (siginh rlimitinh)))
(allow vi_neshan adbd (fd (use)))
; Private anonymous memory for injector/agent, never general shared tmpfs.
(type vi_neshan_tmpfs)
(roletype object_r vi_neshan_tmpfs)
(typeattributeset file_type (vi_neshan_tmpfs))
(typetransition vi_neshan tmpfs file vi_neshan_tmpfs)
(allow vi_neshan vi_neshan_tmpfs (file (create read write open getattr setattr map execute)))
(allow untrusted_app_all vi_neshan_tmpfs (file (read write open getattr map execute)))

; Agent replies over the injector's private local Unix socket.
(allow untrusted_app_all vi_neshan (unix_stream_socket (connectto read write getattr getopt setopt shutdown)))
(allow vi_neshan adbd (unix_stream_socket (read write)))

; Agent receives only descriptors explicitly passed by our injector.
(allow untrusted_app_all vi_neshan (fd (use)))

; Cross-category access is restricted to the private agent memfd type.
(typeattributeset mlstrustedobject (vi_neshan_tmpfs))

; Supervisor owns, reaps and terminates only its native child in this domain.
(allow vi_neshan self (process (fork signal sigkill)))
(allow vi_neshan self (dir (search read open getattr)))
(allow vi_neshan self (file (read open getattr)))
(allow vi_neshan self (lnk_file (read getattr)))
(allow vi_neshan vi_neshan_exec (file (execute_no_trans)))

VI_NESHAN_CIL
    cat "$cil" > "$ns/base.new"
    if grep -q vi_neshan "$cil"; then
        previous="$ns/fragment.new"
        [ ! -s "$ns/installed-fragment.cil" ] || previous="$ns/installed-fragment.cil"
        lines=$(wc -l < "$previous" | tr -d ' ')
        tail -n "$lines" "$cil" > "$ns/suffix.new"
        cmp -s "$previous" "$ns/suffix.new" || { echo 'H97A existing VI policy is not a recognized suffix; policy unchanged'; exit 61; }
        total=$(wc -l < "$cil" | tr -d ' ')
        head -n "$((total-lines))" "$cil" > "$ns/base.new"
        if grep -q vi_neshan "$ns/base.new"; then
            echo 'H97A conflicting VI policy definitions; policy unchanged'; exit 61
        fi
    fi
    policy_version=$(cat /sys/fs/selinux/policyvers)
    case "$policy_version" in ''|*[!0-9]*) echo 'Invalid SELinux policy version'; exit 61;; esac
    compile_policy() {
        /system/bin/secilc -m -M true -G -c "$policy_version" "$1" "$mapping" "$vendor_public" "$vendor_policy" -o "$ns/validated.policy" -f "$ns/validated.contexts" > "$ns/validation.log" 2>&1
    }
    # Validate both the firmware baseline and our additions with neverallow ON.
    echo 'H97A validating baseline policy'
    if ! compile_policy "$ns/base.new"; then
        echo 'H97A baseline policy validation failed; policy unchanged'; cat "$ns/validation.log"; exit 61
    fi
    cat "$ns/base.new" "$ns/fragment.new" > "$ns/plat.new"
    echo 'H97A validating scoped policy'
    if ! compile_policy "$ns/plat.new"; then
        echo 'H97A scoped policy validation failed; policy unchanged'; cat "$ns/validation.log"; exit 61
    fi
    # Replace only the two exact entries owned by this installer.
    inject_context='/system/bin/vi-neshan-inject u:object_r:vi_neshan_exec:s0'
    run_context='/system/bin/vi-neshan-run u:object_r:vi_neshan_exec:s0'
    grep -Fvx -e "$inject_context" -e "$run_context" "$contexts" > "$ns/contexts.new" || [ "$?" = 1 ]
    if grep -q vi_neshan "$ns/contexts.new"; then
        echo 'H97A conflicting VI file contexts; policy unchanged'; exit 62
    fi
    printf '\n%s\n%s\n' "$inject_context" "$run_context" >> "$ns/contexts.new"
    { cat "$ns/plat.new"; cat "$mapping"; } | sha256sum | cut -d ' ' -f 1 > "$ns/digest.new"
    base64 -d > "$ns/supervisor.new" <<'VI_NESHAN_NATIVE'
f0VMRgIBAQAAAAAAAAAAAAIAtwABAAAA8BYBAQAAAABAAAAAAAAAAFBxAAAAAAAAAAAAAEAAOAAI
AEAADQAMAAYAAAAEAAAAQAAAAAAAAABAAAABAAAAAEAAAAEAAAAAwAEAAAAAAADAAQAAAAAAAAgA
AAAAAAAAAQAAAAQAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAQAAAADwFgAAAAAAAPAWAAAAAAAAAAAB
AAAAAAABAAAABQAAAPAWAAAAAAAA8BYBAQAAAADwFgEBAAAAACRZAAAAAAAAJFkAAAAAAAAAAAEA
AAAAAAEAAAAGAAAAGHAAAAAAAAAYcAIBAAAAABhwAgEAAAAAQAAAAAAAAADoDwAAAAAAAAAAAQAA
AAAAAQAAAAYAAABYcAAAAAAAAFhwAwEAAAAAWHADAQAAAAAQAAAAAAAAAJgCAAAAAAAAAAABAAAA
AABS5XRkBAAAABhwAAAAAAAAGHACAQAAAAAYcAIBAAAAAEAAAAAAAAAA6A8AAAAAAAABAAAAAAAA
AFDldGQEAAAAyBAAAAAAAADIEAABAAAAAMgQAAEAAAAAhAEAAAAAAACEAQAAAAAAAAQAAAAAAAAA
UeV0ZAYAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAw
MTIzNDU2Nzg5QUJDREVGAAAAAAAAAAAAAAAAAAAbQAoAAAABAAAAAQAAAAEAAAAAAAAAAQAAAAIA
AAADAAAAAAAAAAAAAAAAAABQ1twcQAAAAAAAAAAAAAAAAACA/z8AAAAAAAAAAAAAAAAAAP4/AAAA
AAAAAAAAAAAAAABwQAAAAAAAAAAAAAAAAAAAd0AAAAAAAAAAAAAAAAAAAP8/AQAAAAAAAAAAAAAA
AABwQAAAAAAAAAAAAAAAAAAAA0AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAACAsuYOAAAAAAAAAAAA
AAAAAAAAAACA/38kAwAATAUAAEwFAABMBQAATAUAAPgDAABMBQAATAUAAEwFAABMBQAATAUAAEwF
AABMBQAATAUAAHQAAABMBQAAtAIAABAAAAB0AAAAdAAAAHQAAABMBQAAEAAAAEwFAABMBQAATAUA
AGgEAAB8AgAA1AIAAOQDAABMBQAATAUAAJQEAABMBQAAVAQAAEwFAABMBQAA+AMAAABPIgAAACtG
GTQAAAAAAAAQPS0rICAgMFgweAAtMFgrMFggMFgtMHgrMHggMHgAL3Byb2MvJWQvYXR0ci9jdXJy
ZW50AC9zeXN0ZW0vYmluL3ZpLW5lc2hhbi1pbmplY3QAL2RhdGEvbG9jYWwvdG1wL3ZveWFoaXJh
bi1icmlkZ2UvbmVzaGFuL2RpcmVjdC1uYXZpZ2F0aW9uLmpzAC1zAG9yZy5yYWptYW4ubmVzaGFu
LnRyYWZmaWMudGVocmFuLm5hdmlnYXRvcgAtLXN0b3AALXAAbmFuAC9kZXYvbnVsbAAtaQBpbmYA
L3Byb2MvJWQvZXhlAC9wcm9jLyVkL2NtZGxpbmUAX19rZXJuZWxfY2xvY2tfZ2V0dGltZQBOQU4A
SU5GAExJTlVYXzIuNi4zOQAuAChudWxsKQAgKGRlbGV0ZWQpAGRpc2FibGUKAAAAAAAAAAAAAAEA
AAAAAAAAAgAAAAAAAAAAAAAAAAAAAAAAAAD4BAABAAAAAPgEAAEAAAAA+AQAAQAAAAD4BAABAAAA
APgEAAEAAAAA+AQAAQAAAAAwBwABAAAAAPgEAAEAAAAA+AQAAQAAAADAEAABAAAAAP//////////
////f/z///8ZAAsAGRkZAAAAAAUAAAAAAAAJAAAAAAsAAAAAAAAAABkACgoZGRkDCgcAARsJCxgA
AAkGCwAACwAGGQAAABkZGQAAAAAAAAAAAAAAAAAAAAAOAAAAAAAAAAAZAAsNGRkZAA0AAAIACQ4A
AAAJAA4AAA4AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAADAAAAAAAAAAAAAAAEwAAAAATAAAAAAkM
AAAAAAAMAAAMAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABAAAAAAAAAAAAAAAA8AAAAEDwAAAAAJ
EAAAAAAAEAAAEAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAASAAAAAAAAAAAAAAARAAAAABEAAAAA
CRIAAAAAABIAABIAABoAAAAaGhoAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAGgAAABoaGgAAAAAA
AAkAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAABQAAAAAAAAAAAAAABcAAAAAFwAA
AAAJFAAAAAAAFAAAFAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAWAAAAAAAAAAAAAAAVAAAAABUA
AAAACRYAAAAAABYAABYAADhyAwEAAAAATm8gZXJyb3IgaW5mb3JtYXRpb24ASWxsZWdhbCBieXRl
IHNlcXVlbmNlAERvbWFpbiBlcnJvcgBSZXN1bHQgbm90IHJlcHJlc2VudGFibGUATm90IGEgdHR5
AFBlcm1pc3Npb24gZGVuaWVkAE9wZXJhdGlvbiBub3QgcGVybWl0dGVkAE5vIHN1Y2ggZmlsZSBv
ciBkaXJlY3RvcnkATm8gc3VjaCBwcm9jZXNzAEZpbGUgZXhpc3RzAFZhbHVlIHRvbyBsYXJnZSBm
b3IgZGF0YSB0eXBlAE5vIHNwYWNlIGxlZnQgb24gZGV2aWNlAE91dCBvZiBtZW1vcnkAUmVzb3Vy
Y2UgYnVzeQBJbnRlcnJ1cHRlZCBzeXN0ZW0gY2FsbABSZXNvdXJjZSB0ZW1wb3JhcmlseSB1bmF2
YWlsYWJsZQBJbnZhbGlkIHNlZWsAQ3Jvc3MtZGV2aWNlIGxpbmsAUmVhZC1vbmx5IGZpbGUgc3lz
dGVtAERpcmVjdG9yeSBub3QgZW1wdHkAQ29ubmVjdGlvbiByZXNldCBieSBwZWVyAE9wZXJhdGlv
biB0aW1lZCBvdXQAQ29ubmVjdGlvbiByZWZ1c2VkAEhvc3QgaXMgZG93bgBIb3N0IGlzIHVucmVh
Y2hhYmxlAEFkZHJlc3MgaW4gdXNlAEJyb2tlbiBwaXBlAEkvTyBlcnJvcgBObyBzdWNoIGRldmlj
ZSBvciBhZGRyZXNzAEJsb2NrIGRldmljZSByZXF1aXJlZABObyBzdWNoIGRldmljZQBOb3QgYSBk
aXJlY3RvcnkASXMgYSBkaXJlY3RvcnkAVGV4dCBmaWxlIGJ1c3kARXhlYyBmb3JtYXQgZXJyb3IA
SW52YWxpZCBhcmd1bWVudABBcmd1bWVudCBsaXN0IHRvbyBsb25nAFN5bWJvbGljIGxpbmsgbG9v
cABGaWxlbmFtZSB0b28gbG9uZwBUb28gbWFueSBvcGVuIGZpbGVzIGluIHN5c3RlbQBObyBmaWxl
IGRlc2NyaXB0b3JzIGF2YWlsYWJsZQBCYWQgZmlsZSBkZXNjcmlwdG9yAE5vIGNoaWxkIHByb2Nl
c3MAQmFkIGFkZHJlc3MARmlsZSB0b28gbGFyZ2UAVG9vIG1hbnkgbGlua3MATm8gbG9ja3MgYXZh
aWxhYmxlAFJlc291cmNlIGRlYWRsb2NrIHdvdWxkIG9jY3VyAFN0YXRlIG5vdCByZWNvdmVyYWJs
ZQBQcmV2aW91cyBvd25lciBkaWVkAE9wZXJhdGlvbiBjYW5jZWxlZABGdW5jdGlvbiBub3QgaW1w
bGVtZW50ZWQATm8gbWVzc2FnZSBvZiBkZXNpcmVkIHR5cGUASWRlbnRpZmllciByZW1vdmVkAERl
dmljZSBub3QgYSBzdHJlYW0ATm8gZGF0YSBhdmFpbGFibGUARGV2aWNlIHRpbWVvdXQAT3V0IG9m
IHN0cmVhbXMgcmVzb3VyY2VzAExpbmsgaGFzIGJlZW4gc2V2ZXJlZABQcm90b2NvbCBlcnJvcgBC
YWQgbWVzc2FnZQBGaWxlIGRlc2NyaXB0b3IgaW4gYmFkIHN0YXRlAE5vdCBhIHNvY2tldABEZXN0
aW5hdGlvbiBhZGRyZXNzIHJlcXVpcmVkAE1lc3NhZ2UgdG9vIGxhcmdlAFByb3RvY29sIHdyb25n
IHR5cGUgZm9yIHNvY2tldABQcm90b2NvbCBub3QgYXZhaWxhYmxlAFByb3RvY29sIG5vdCBzdXBw
b3J0ZWQAU29ja2V0IHR5cGUgbm90IHN1cHBvcnRlZABOb3Qgc3VwcG9ydGVkAFByb3RvY29sIGZh
bWlseSBub3Qgc3VwcG9ydGVkAEFkZHJlc3MgZmFtaWx5IG5vdCBzdXBwb3J0ZWQgYnkgcHJvdG9j
b2wAQWRkcmVzcyBub3QgYXZhaWxhYmxlAE5ldHdvcmsgaXMgZG93bgBOZXR3b3JrIHVucmVhY2hh
YmxlAENvbm5lY3Rpb24gcmVzZXQgYnkgbmV0d29yawBDb25uZWN0aW9uIGFib3J0ZWQATm8gYnVm
ZmVyIHNwYWNlIGF2YWlsYWJsZQBTb2NrZXQgaXMgY29ubmVjdGVkAFNvY2tldCBub3QgY29ubmVj
dGVkAENhbm5vdCBzZW5kIGFmdGVyIHNvY2tldCBzaHV0ZG93bgBPcGVyYXRpb24gYWxyZWFkeSBp
biBwcm9ncmVzcwBPcGVyYXRpb24gaW4gcHJvZ3Jlc3MAU3RhbGUgZmlsZSBoYW5kbGUAUmVtb3Rl
IEkvTyBlcnJvcgBRdW90YSBleGNlZWRlZABObyBtZWRpdW0gZm91bmQAV3JvbmcgbWVkaXVtIHR5
cGUATXVsdGlob3AgYXR0ZW1wdGVkAFJlcXVpcmVkIGtleSBub3QgYXZhaWxhYmxlAEtleSBoYXMg
ZXhwaXJlZABLZXkgaGFzIGJlZW4gcmV2b2tlZABLZXkgd2FzIHJlamVjdGVkIGJ5IHNlcnZpY2UA
AABtAIUAnwANAQsCFQKlAoICHQMxAyUB8QBbAEIDLwL/AK8AUwFFAlQCZAKUAuEC/wJRAHMCTgPZ
AEYBZQFdA/8BKwA4AH8DzwJsA9oDewG8AgAA8wMOBAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
AAAAAAAAIQQ1BEcEVgQAAAAAAABvBAAAAAAAAIUECwcAAJQEuwAAAKAEAAAAAAAAAAAAAAAAFQAA
AAAAAAC9BMoE5wT5BBgFLwVGBWAFbgWMBfABtQXLBdsF7wULBo8BHgY4BkwGYQYAAKgBvAHPAdwB
gwahBrcGAAAAAAAAAADJBtoG6Qb5BscDHgc5B0kHXgezA50D////////////////////////////
/////////////////////////////////////wABAgMEBQYHCAn/////////CgsMDQ4PEBESExQV
FhcYGRobHB0eHyAhIiP///////8KCwwNDg8QERITFBUWFxgZGhscHR4fICEiI///////////////
////////////////////////////////////////////////////////////////////////////
////////////////////////////////////////////////////////////////////////////
//////////8AAAAAAHhyAwEAAAAAARsDO4QBAAAvAAAAGAkBAJwBAABICQEAsAEAAHQJAQDEAQAA
GAoBAOABAABgCgEA+AEAAKwKAQAQAgAAEAsBACwCAABYCwEARAIAAFwLAQBYAgAA4AsBAGwCAAAU
DAEAgAIAAMwOAQCsAgAAnBEBANgCAACQFAEABAMAAIwVAQAcAwAAkBUBADADAACkFQEARAMAAKwV
AQBYAwAAuBUBAGwDAADQFQEAgAMAAPAVAQCUAwAA+BUBAKgDAAAYFgEAvAMAACAWAQDQAwAALBYB
AOQDAAA0FgEA+AMAAEQWAQAMBAAAVBYBACAEAAB0FgEANAQAAIgWAQBIBAAAlBYBAFwEAACsFgEA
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
AwGAUgEAANQoAIBSSIEIOSgtQjnIACA3KAEAkCoAgFK/OwPVCiUCub87A9UqiYC5KAFA+R8gA9WL
0/4Q9cMAkSEhAJFMAWayXwEecqBiAJHoMwOpHyAD1YjS/hAIAYuaAgGAUugjAPmS9v+XAgAAFPUD
H6p/AgDx6EMAkeADFCriA4iayBCAUuEDFaoDAYBSAQAA1PQDAKpzAQC0iH5AkigBALXoJ0GpYCIA
kQIBgFJoAgD56EMAkQFhAJFpigC5fPb/l4B+QJMf/D+xowAAVOgDFEsAAICSSdA71SjBFbj0T0ap
/ldFqf/DAZHAA1/W/wMC0ekDAarhAwCqYAyAkuIDAJHoCYBSAyCAUgEAANQAAQA0H/w/MYMCAFTo
AwBLAACAEknQO9UowRW4DwAAFOAHQK3oE0D56htA+Sh9AqnoO0C5IAUAreAHQq0ofQcp6DtA+SoZ
APkgBQKt4BvAPSh9B6kgGYA9/wMCkcADX9b9Dxz4/l8BqfZXAqn0TwOp/8MM0egEgJLpAwCR6iMC
kQjw3/IpAQKR4AcArekjDKlIoQCR6cMNkehfAPnoCYBS8wMCquenCqn0AwCq4QMfKuCHRa3gIx6p
4OMDkQIdgFLjkwip5ZsJqfXjA5HiDwGt5BcCreYfA63ghwatlfb/lwDkAG8fIAPVKA0AEOn/DJHo
owD5CACAEumrAPniQwyR4wMJkeiHAbnkgwuR4AMfquADF63hg0at6IsBueiDB5HhAxOq6MsA+Z8C
ADn/gwH54YMYrX4AAJRgCfg36IdBuegB+Dfg4wOR1wcAlOj7QLnpr0D5HwAAcfYXnxoKeRoSFAEb
Eur7ALkpAQC06o9A+fcDH6rKAgC1CwAAFPQDHyroAx8q//sAuTYAgFIJCoBS6sMHkferQPnqJxWp
/5sA+f//Eanqg0G5SwUAUWoBCirqgwG5SAYYN+irQPn/fxCpCQEJi+ibAPnpoxGp4OMDkeJDDJHj
AwmR5IMLkeEDE6pTAACUNwEAtOijQPng4wOR4QMfquIDH6oAAT/W938Vqf//Ean/mwD56PtAuQgB
FCro+wC5lgIAN+jjA5HqAx8qCDECkQn9X4gK/QuIy///NakB8DagMgKRSAyAUiEQgFIiAIBSAQAA
1B+YALHBAABUoDICkUgMgFIhAIBSIgCAUgEAANT/wwyR9E9DqfZXQqn+X0Gp/QdE+MADX9YIARsy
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
AAEAVB8DFOvJAwBUCAaAUgj/HzgfAxTryP//VBkAABToAkA5CAEoN+ADGKohAIBS4gMXqtMBAJTr
5wKyzB6AUquZmfLoR0C5GAcAkWgAADXfBgBxawEAVOgCQDkoASg3QP//8AD4EpEhAIBS4gMXqsQB
AJTr5wKyzB6AUquZmfLpl0D56AJAOTMBGMtIASg36AMWKn9CNuvgAxiqYbKImuIDF6q3AQCU6+cC
sswegFKrmZny6MNA+XsTAJHWAhNLfwMI60IAAFTW9/82wkoAEeADF6oBBoBSQwKAUuQDHyrxAACU
6AJAOcgAKDfoi0D54AMcquIDF6oBARzLoQEAlPRLQLkJAAAU9EtAuegDFioCJQAR4AMXqgEGgFIj
AYBS5AMfKuAAAJT2I0C5hAITUuADF6oBBIBS4gMaKuMDFirZAACU3wIaa+DnArL0PwmR3cKaGqCZ
mfI9PP82EgAAFOgbQfn9Ax8qFQEAudz5/xfoG0H5/QMfKhUBAHnY+f8X6AMfqkoBgFJKCQoLCAUA
kUp5H1MrCcoaa6UKG2v//zSs/v8XaAmAUknQO9UowRW4FQCAEuADFSr/B0CR/wM9kfRPRan2V0Sp
+F9DqfpnQqn8b0Gp/XvGqMADX9b2s0D5t/7/tehvQbkIAgA06F9TqXMAgJI0AIBSFUEAkcF6dLiB
AQA04AMVquIDF6oXAACUlAYAkXMSANG1QgCRnyoA8eH+/1QPAAAU9QMfKuL//xefJgDxaAEAVOgD
E8vJami4yQAANQgRAJE1AIBSH6EA8WH//1TY//8XyAKAUtP//xc1AIBS1P//FygkAFEfRQBxCAMA
VP5Pv6kfIAPV6T/1EPMDAKqKAAAQK2loOEoJC4tAAR/WSBiAuQgB+DYJIQARHyEAMUkYALmIAABU
SQRA+SgBCIsEAAAUSABA+QkhAJFJAAD5CAFA+WgCAPn+T8GowANf1kgcgLnoCPg2CUEAER9BADFJ
HAC5aAgAVEkIQPkoAQiLQwAAFEgYgLmICPg2CSEAER8hADFJGAC5CAgAVEkEQPkoAQiLQAAAFEgY
gLkICPg2CSEAER8hADFJGAC5iAcAVEkEQPkoAQiLPAAAFEgYgLmIB/g2CSEAER8hADFJGAC5CAcA
VEkEQPkoAQiLOAAAFEgYgLkIB/g2CSEAER8hADFJGAC5iAYAVEkEQPkoAQiLNAAAFEgcgLmIBvg2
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
6QMAqgEBoFIBAADU6AMAqh+ZADFhAQBU4AMJqmgHgFLhAx+qAQAA1B/8P7GjAQBU6AMASwAAgBJJ
0DvVBwAAFAB9QJMf/D+xowAAVOgDCEsAAICSSdA71SjBFbjAA1/W4P//NSABgLkoA4BSQQCAUiIA
gFIBAADUKAOAUiAFgLlBAIBSIgCAUgEAANTgAx8qwANf1uADACroB4BS4wMfquQDH6rlAx+qAQAA
1B/8P7GjAABU6AMASwAAgJJJ0DvVKMEVuMADX9biAwGq4QMAqsgJgFJgDICS4x+AUgEAANQIfECT
H/0/saMAAFToAwBLSdA71SjBFbgIAICS4AMIqsADX9b/QwDRCH2AUuEDAJHiAx+qCHwIG+ADAJHj
Ax+q5AMfquUDH6r/IwCpqAyAUgEAANQf/D8xgwAAVOgDAEtJ0DvVKMEVuP9DAJHAA1/WCAiAUuMD
H6rkAx+qAHxAk+UDH6oBAADUH/w/saMAAFToAwBLAACAkknQO9UowRW4wANf1v17v6n9AwCR/XvB
qMADX9b9e7+p/QMAkf17wajAA1/WAAAAAAAAAAAAAAAAFCgBAQAAAAD0bwEBAAAAAARwAQEAAAAA
8BYBAQAAAADwFgEBAAAAAPAWAQEAAAAA8BYBAQAAAAAAAAIAAAAAANRqAQEAAAAATGlua2VyOiBM
TEQgMTguMS42AGNsYW5nIHZlcnNpb24gMTguMS42IChodHRwczovL2dpdGh1Yi5jb20vemlnbGFu
Zy96aWctYm9vdHN0cmFwIDk4YmM2YmY0ZmM0MDA5ODg4ZDMzOTQxZGFmNmI2MDBkMjBhNDJhNTYp
AAAucm9kYXRhAC5laF9mcmFtZV9oZHIALmVoX2ZyYW1lAC50ZXh0AC5pbml0AC5maW5pAC5nb3QA
LnJlbHJvX3BhZGRpbmcALmRhdGEALmJzcwAuY29tbWVudAAuc2hzdHJ0YWIAAAAAAAAAAAAAAAAA
AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA
AAABAAAAAQAAADIAAAAAAAAAAAIAAQAAAAAAAgAAAAAAAMgOAAAAAAAAAAAAAAAAAAAQAAAAAAAA
AAAAAAAAAAAACQAAAAEAAAACAAAAAAAAAMgQAAEAAAAAyBAAAAAAAACEAQAAAAAAAAAAAAAAAAAA
BAAAAAAAAAAAAAAAAAAAABcAAAABAAAAAgAAAAAAAABQEgABAAAAAFASAAAAAAAAoAQAAAAAAAAA
AAAAAAAAAAgAAAAAAAAAAAAAAAAAAAAhAAAAAQAAAAYAAAAAAAAA8BYBAQAAAADwFgAAAAAAAARZ
AAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAAAJwAAAAEAAAAGAAAAAAAAAPRvAQEAAAAA9G8A
AAAAAAAQAAAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAAAC0AAAABAAAABgAAAAAAAAAEcAEB
AAAAAARwAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAAzAAAAAQAAAAMAAAAA
AAAAGHACAQAAAAAYcAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAIAAAAAAAAAAAAAAAAAAAAOAAAAAgA
AAADAAAAAAAAAFhwAgEAAAAAWHAAAAAAAACoDwAAAAAAAAAAAAAAAAAAAQAAAAAAAAAAAAAAAAAA
AEcAAAABAAAAAwAAAAAAAABYcAMBAAAAAFhwAAAAAAAAEAAAAAAAAAAAAAAAAAAAAAgAAAAAAAAA
AAAAAAAAAABNAAAACAAAAAMAAAAAAAAAaHADAQAAAABocAAAAAAAAIgCAAAAAAAAAAAAAAAAAAAI
AAAAAAAAAAAAAAAAAAAAUgAAAAEAAAAwAAAAAAAAAAAAAAAAAAAAaHAAAAAAAAB8AAAAAAAAAAAA
AAAAAAAAAQAAAAAAAAABAAAAAAAAAFsAAAADAAAAAAAAAAAAAAAAAAAAAAAAAORwAAAAAAAAZQAA
AAAAAAAAAAAAAAAAAAEAAAAAAAAAAAAAAAAAAAA=
VI_NESHAN_NATIVE
    [ "$(sha256sum "$ns/supervisor.new" | cut -d ' ' -f 1)" = '54865bb07cdb2570e63473e900175bf904cf712cdce9da5c96dcfed5d5cd0e90' ] || exit 63
    printf '%s\n' '54865bb07cdb2570e63473e900175bf904cf712cdce9da5c96dcfed5d5cd0e90' > "$ns/supervisor.sha256"
    [ "$(sha256sum "$dest/roa/frida-inject" | cut -d ' ' -f 1)" = "$(cat "$dest/roa/frida-inject.sha256")" ] || exit 64
    cat > "$ns/runtime.rc" <<'VI_NESHAN_RC'
# The patched platform policy is loaded by Android init before this action.
on post-fs-data
    restorecon /system/bin/vi-neshan-run
    restorecon /system/bin/vi-neshan-inject
VI_NESHAN_RC
    # Only the protected replacement runs in this bounded maintenance window.
    # Normal runtime and every subsequent boot remain Enforcing.
    require_h97a_enforcing before_commit
    mkdir -p "$ns/rollback"
    for path in "$cil" "$contexts" "$digest"; do cp -p "$path" "$ns/rollback/$(basename "$path")"; done
    (
        set -e
        committed=0
        finish() {
            if [ "$committed" != 1 ]; then
                for path in "$cil" "$contexts" "$digest"; do
                    cp -p "$ns/rollback/$(basename "$path")" "$path"
                done
                chcon u:object_r:sepolicy_file:s0 "$cil" "$digest"
                chcon u:object_r:file_contexts_file:s0 "$contexts"
            fi
            setenforce 1
        }
        trap finish EXIT
        trap 'exit 67' HUP INT TERM
        setenforce 0
        for path in "$cil" "$contexts" "$digest"; do
            [ -f "$path.vi-old" ] || cp -p "$path" "$path.vi-old"
        done
        cp "$ns/plat.new" "$cil.new"; chmod 644 "$cil.new"; chown 0:0 "$cil.new"; chcon u:object_r:sepolicy_file:s0 "$cil.new"; mv "$cil.new" "$cil"
        cp "$ns/contexts.new" "$contexts.new"; chmod 644 "$contexts.new"; chown 0:0 "$contexts.new"; chcon u:object_r:file_contexts_file:s0 "$contexts.new"; mv "$contexts.new" "$contexts"
        cp "$dest/roa/frida-inject" /system/bin/vi-neshan-inject.new
        cp "$ns/supervisor.new" /system/bin/vi-neshan-run.new
        chmod 700 /system/bin/vi-neshan-inject.new /system/bin/vi-neshan-run.new
        chown 0:0 /system/bin/vi-neshan-inject.new /system/bin/vi-neshan-run.new
        mv /system/bin/vi-neshan-inject.new /system/bin/vi-neshan-inject
        mv /system/bin/vi-neshan-run.new /system/bin/vi-neshan-run
        cp "$ns/runtime.rc" /system/etc/init/vi-neshan-runtime.rc
        chmod 644 /system/etc/init/vi-neshan-runtime.rc
        chown 0:0 /system/etc/init/vi-neshan-runtime.rc
        chcon u:object_r:system_file:s0 /system/etc/init/vi-neshan-runtime.rc
        # Cache discriminator last: Android compiles the new platform policy at next boot.
        cp "$ns/digest.new" "$digest.new"; chmod 644 "$digest.new"; chown 0:0 "$digest.new"; chcon u:object_r:sepolicy_file:s0 "$digest.new"; mv "$digest.new" "$digest"
        [ "$(sha256sum "$cil" | cut -d ' ' -f 1)" = "$(sha256sum "$ns/plat.new" | cut -d ' ' -f 1)" ]
        [ "$(sha256sum /system/bin/vi-neshan-run | cut -d ' ' -f 1)" = '54865bb07cdb2570e63473e900175bf904cf712cdce9da5c96dcfed5d5cd0e90' ]
        setenforce 1
        [ "$(getenforce)" = Enforcing ]
        committed=1
    )
    [ "$(getenforce)" = Enforcing ] || exit 66
    cp "$ns/fragment.new" "$ns/installed-fragment.cil"
    chmod 644 "$ns/installed-fragment.cil"
    sync
    echo 'VOYAH_NESHAN_RUNTIME: installed; platform policy activates on reboot'
fi
# END H97A_NESHAN_RUNTIME

# The app writes its own private credential. No access to app_data_file from shell
# and no global SELinux change is required. Receiver requires INSTALL_PACKAGES.
if [ "${3:-}" = "defer-provision" ]; then
    echo "VOYAH_CREDENTIAL_DEFERRED: installer will provision after reboot and package restoration"
else
provision=$(am broadcast --user 0 --include-stopped-packages -n "$package/.core.bridge.BridgeProvisionReceiver" --es token "$(cat "$stage.token")")
echo "$provision" | grep -q 'result=200' || { echo 'App credential provisioning failed'; exit 21; }
fi
if [ "$(getprop ro.build.version.sdk)" = 28 ] &&
    { getprop ro.build.fingerprint; getprop ro.vendor.build.fingerprint; } | grep -Eiq '(^|[^a-z0-9])h97a([^a-z0-9]|$)|^qti/f0506h/f0506h:9/'; then
    # H97A permits shell_exec as the shell domain entrypoint, but not zygote_exec.
    # Enter through sh, then exec ART in that same domain. Unlike su, shell has
    # the OEM NVRAM library's required read/write-open permission for vdh_device.
    sed 's|^service voyahiran_bridge .*|service voyahiran_bridge /system/bin/sh -c "exec /system/bin/app_process /system/bin com.abrar.voyahiran.core.bridge.BridgeServer"|' "$stage.rc" > "$rc.new"
    echo 'VOYAH_BRIDGE_PROFILE: H97A shell entrypoint; SELinux enforcing unchanged'
else
    cp "$stage.rc" "$rc.new"
fi
chown 0:0 "$rc.new"
chmod 644 "$rc.new"
mv "$rc.new" "$rc"
restorecon "$rc"
sync
echo 'VOYAH_BRIDGE_INSTALLED: reboot once, then use installer -Action Status'
# Return the partition to read-only when supported; failure does not hide install status.
mount -o remount,ro "$mountpoint" || echo 'Partition remains writable until reboot'

