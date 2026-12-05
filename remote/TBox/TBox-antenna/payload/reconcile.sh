#!/bin/sh
# Repair only the PDP owned by our installer. Never power on/reset the radio.
set -eu
exec >/tmp/vi-network-reconcile.log 2>&1
BASE=/usr/local/lib/TBox-antenna
. "$BASE/common.sh"
[ -f "$BASE/enabled" ] && [ -f "$BASE/owned-context" ] || exit 0
exec 9>/run/vi-network-reconcile.lock
flock -n 9 || exit 0
cid=$(cut -d '|' -f1 "$BASE/owned-context")
apn=$(cut -d '|' -f2 "$BASE/owned-context")
case "$cid" in ''|*[!0-9]*) exit 1;; esac
[ "$cid" -ge 1 ] && [ "$cid" -le 16 ] || exit 1
at 'AT+CFUN?' || exit 1
printf '%s\n' "$reply" | grep -Eq '\+CFUN: *1([^0-9]|$)' || exit 0
at 'AT+CEREG?' || exit 1
printf '%s\n' "$reply" | grep -Eq '\+CEREG: *[0-9]+, *(1|5)([^0-9]|$)' || exit 0
at 'AT+CGDCONT?' || exit 1
found=$(printf '%s\n' "$reply" | awk -F, -v c="$cid" '$1~("\\+CGDCONT: *"c"$"){gsub(/[" ]/,"",$3);print $3;exit}')
[ -n "$found" ] && [ "$found" = "$apn" ] || exit 1
lookup() {
 uplink=''
 if at "AT+CGPADDR=$cid"; then
  addr=$(printf '%s\n' "$reply" | awk -F, -v c="$cid" '$1~("\\+CGPADDR: *"c"$"){gsub(/[" \r]/,"",$2);print $2;exit}')
  if valid_ip "$addr"; then
   uplink=$(ip -o -4 addr show | awk -v a="$addr" '$2~/^ccmni[0-9]+$/{split($4,b,"/");if(b[1]==a){print $2;exit}}')
  fi
 fi
}
lookup
if [ -z "$uplink" ]; then
 at "AT+CGACT=1,$cid" || exit 1
 sleep 2
 lookup
 [ -n "$uplink" ] || exit 1
 echo 'Recovered mobile data session'
fi
case "$uplink" in ccmni[0-9]*) ;; *) exit 1;; esac
at "AT+CGCONTRDP=$cid" || exit 1
dns=$(cat "$BASE/dns-override")
[ -n "$dns" ] || dns=$(printf '%s\n' "$reply" | awk -F, -v c="$cid" '$1~("\\+CGCONTRDP: *"c"$"){gsub(/[" \r]/,"",$6);print $6;exit}')
valid_ip "$dns" || exit 1
# Factory and VI filter chains (including HU Internet disabled) remain untouched.
ip route replace default dev "$uplink" metric 709
iptables -t nat -S VI_KIT_OUT >/dev/null 2>&1 || iptables -t nat -N VI_KIT_OUT
old=$(cat "$BASE/route-added" 2>/dev/null || true)
if [ "$old" != "$uplink" ]; then iptables -t nat -F VI_KIT_OUT; fi
for source in 172.16.104.40 172.16.110.40 172.16.120.40; do
 iptables -t nat -C VI_KIT_OUT -s "$source/32" -o "$uplink" -j MASQUERADE 2>/dev/null || iptables -t nat -A VI_KIT_OUT -s "$source/32" -o "$uplink" -j MASQUERADE
done
iptables -t nat -C POSTROUTING -j VI_KIT_OUT 2>/dev/null || iptables -t nat -A POSTROUTING -j VI_KIT_OUT
iptables -t nat -S VI_KIT_DNS >/dev/null 2>&1 || iptables -t nat -N VI_KIT_DNS
old_dns=$(awk '{print $3}' "$BASE/ready" 2>/dev/null || true)
if [ "$old_dns" != "$dns" ]; then iptables -t nat -F VI_KIT_DNS; fi
for dst in 180.76.76.76 223.5.5.5 114.114.114.114; do
 for proto in udp tcp; do
  iptables -t nat -C VI_KIT_DNS -s 172.16.104.40/32 -d "$dst" -p "$proto" --dport 53 -j DNAT --to-destination "$dns:53" 2>/dev/null || iptables -t nat -A VI_KIT_DNS -s 172.16.104.40/32 -d "$dst" -p "$proto" --dport 53 -j DNAT --to-destination "$dns:53"
 done
done
iptables -t nat -C PREROUTING -i eth2 -j VI_KIT_DNS 2>/dev/null || iptables -t nat -A PREROUTING -i eth2 -j VI_KIT_DNS
echo 1 > /proc/sys/net/ipv4/ip_forward
for resolver in /tmp/ql_lan_resolv.conf /run/connman/resolv.conf; do
 if [ ! -s "$resolver" ] || grep -q '^# VI antenna negotiated DNS fallback$' "$resolver"; then
  mkdir -p "$(dirname "$resolver")"
  printf '# VI antenna negotiated DNS fallback\nnameserver %s\n' "$dns" > "$resolver.vi-new"
  chmod 644 "$resolver.vi-new"
  if cmp -s "$resolver.vi-new" "$resolver"; then rm "$resolver.vi-new"; else mv "$resolver.vi-new" "$resolver"; fi
 fi
done
if [ "$old" != "$uplink" ] || [ "$old_dns" != "$dns" ]; then
 printf '%s\n' "$uplink" > "$BASE/route-added"
 printf '%s\n' "$uplink $cid $dns" > "$BASE/ready"
 echo 'Reconciled mobile route and DNS'
fi
