#!/bin/sh
# Exact OEM cloud names only. Do not block a parent domain or shared CDN IP.
set -eu
BASE=/data/vi-remote
STATE=$BASE/factory-network
HOSTS=/etc/hosts
mkdir -p "$STATE"
exec 9>"$STATE/lock"
flock -x 9
case "${1:-apply}" in
 restore)
  if mountpoint -q "$HOSTS" && grep -q '^# VI OEM cloud policy$' "$HOSTS"; then umount "$HOSTS"; fi
  ip route del blackhole 192.0.2.1/32 metric 719 2>/dev/null || true
  ip -6 route del blackhole 100::1/128 metric 719 2>/dev/null || true
  exit 0;;
 apply) ;;
 *) exit 2;;
esac
# One original copy for inspection; never overwrite it on update/reboot.
[ -f "$STATE/hosts.old" ] || cp "$HOSTS" "$STATE/hosts.old"
# Filter only exact listed names, preserving other aliases on the same line.
awk 'NR==FNR {blocked[$1]=1;next}
 /^# VI OEM cloud policy$/ {next}
 /^[[:space:]]*#/ {print;next}
 NF<2 {print;next}
 {out=$1;count=0;for(i=2;i<=NF;i++){if(substr($i,1,1)=="#")break;if(!blocked[tolower($i)]){out=out " " $i;count++}}if(count)print out}' "$BASE/bin/factory-domains.txt" "$HOSTS" > "$STATE/hosts.new"
printf '# VI OEM cloud policy\n' >> "$STATE/hosts.new"
# Reserved sink destinations never reach another local service or the network.
ip route replace blackhole 192.0.2.1/32 metric 719
# IPv6 may be disabled in the factory kernel.
if [ -e /proc/net/if_inet6 ]; then ip -6 route replace blackhole 100::1/128 metric 719; fi
while IFS= read -r domain; do
 case "$domain" in ''|*[!a-z0-9.-]*) echo 'Invalid OEM domain policy' >&2; exit 1;; esac
 printf '192.0.2.1 %s\n100::1 %s\n' "$domain" "$domain" >> "$STATE/hosts.new"
done < "$BASE/bin/factory-domains.txt"
chmod 644 "$STATE/hosts.new"
if cmp -s "$STATE/hosts.new" "$HOSTS"; then rm -f "$STATE/hosts.new"; exit 0; fi
# Replace only our own mount, never unmount another component's hosts file.
if mountpoint -q "$HOSTS"; then
 grep -q '^# VI OEM cloud policy$' "$HOSTS" || { echo 'Foreign hosts mount: no changes made' >&2; exit 1; }
 umount "$HOSTS"
fi
mv "$STATE/hosts.new" "$STATE/hosts"
mount --bind "$STATE/hosts" "$HOSTS"
# Do not restart OEM services (remote commands, SMS and emergency services share them).
echo 'OEM cloud domain policy applied'
