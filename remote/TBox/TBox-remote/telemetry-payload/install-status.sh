#!/bin/sh
# Same checkpoint probe for either transport. Connectivity is not installation.
set -eu
BASE=/data/vi-remote
fail() { printf 'VI_INSTALL_STATUS incomplete %s\n' "$1"; exit 1; }
[ -f "$BASE/installed.sha256" ] || fail I201
[ -f "$BASE/install-release" ] || fail I201
if [ -n "${1:-}" ]; then
 [ "$(cat "$BASE/install-release")" = "$1" ] || fail I206
fi
sha256sum -c "$BASE/installed.sha256" >/dev/null 2>&1 || fail I202
[ -f /usr/local/lib/vi-remote/enabled ] || fail I203
[ -f /usr/local/lib/vi-remote/headunit.key ] || fail I204
[ "$(wc -c < /usr/local/lib/vi-remote/headunit.key)" -eq 64 ] || fail I204
for name in sms agent collector; do
 systemctl is-active --quiet "vi-remote-$name.service" || fail I205
done
[ -f "$BASE/radio/ready" ] || fail I207
if [ -f "$BASE/radio/reboot-from" ] && [ "${VI_INSTALL_FINISH:-}" != 1 ]; then
 [ "$(cat "$BASE/radio/reboot-from")" != "$(cat /proc/sys/kernel/random/boot_id)" ] || fail I208
fi
printf 'VI_INSTALL_STATUS complete I299\n'
