#!/usr/bin/env bash
set -euo pipefail
cd /opt/voyah-remote
exec 9>.gateway-deploy.lock
flock -n 9
test "$(uname -m)" = x86_64
test -x remote-gateway
test -s /etc/voyah-remote/credentials.json
test "$(sha256sum "$1" | cut -d' ' -f1)" = "$2"
health() {
    systemctl is-active --quiet voyah-remote.service &&
    test "$(curl -fsS --max-time 4 --resolve remote.voyah-iran.ir:443:127.0.0.1 https://remote.voyah-iran.ir/healthz)" = ok
}
health
key() {
    curl -fsS --max-time 5 --resolve remote.voyah-iran.ir:443:127.0.0.1 https://remote.voyah-iran.ir/v2/push/key
}
old_key=$(key)
test -n "$old_key"
if cmp -s remote-gateway "$1"; then
    echo "Gateway already current and healthy."
    exit 0
fi
chmod 755 "$1"
cp -p remote-gateway "$1.previous"
mv -f "$1.previous" remote-gateway.previous
rollback() {
    trap - EXIT HUP INT TERM
    set +e
    mv -f remote-gateway.previous remote-gateway
    systemctl restart voyah-remote.service
    echo "Rollback attempted. Check service status."
    exit 1
}
trap rollback EXIT
trap 'exit 1' HUP INT TERM
mv -f "$1" remote-gateway
systemctl restart voyah-remote.service
for attempt in {1..10}; do
    if health && test "$(key)" = "$old_key"; then
        trap - EXIT HUP INT TERM
        echo "Gateway published and healthy."
        exit 0
    fi
    sleep 1
done
exit 1
