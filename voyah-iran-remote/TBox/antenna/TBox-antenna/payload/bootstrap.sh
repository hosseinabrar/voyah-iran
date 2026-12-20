#!/bin/sh
set -eu
BASE=/usr/local/lib/TBox-antenna
[ -f "$BASE/enabled" ] || exit 0
cp "$BASE/TBox-antenna.service" /run/systemd/system/TBox-antenna.service
cp "$BASE/TBox-network.service" /run/systemd/system/TBox-network.service
cp "$BASE/TBox-network.timer" /run/systemd/system/TBox-network.timer
systemctl daemon-reload
systemctl start --no-block TBox-antenna.service
