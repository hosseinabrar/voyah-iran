#!/bin/sh
set -eu
umask 077
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null
. ./install-files.sh
mkdir /run/vi-remote-install.lock 2>/dev/null || { echo 'ERROR: I105'; exit 1; }
cleanup_install() {
 result=$?
 trap - EXIT
 /bin/sh ./install-guard.sh stop || { echo 'ERROR: I107'; result=1; }
 rmdir /run/vi-remote-install.lock
 exit "$result"
}
trap cleanup_install EXIT
vi_checkpoint I110 5
[ "$(id -u)" = 0 ] || { echo 'ERROR: Root required'; exit 1; }
[ "$(uname -m)" = aarch64 ] || { echo 'ERROR: Unsupported CPU'; exit 1; }
{ [ -f /mnt/hirain_app/etc/software_versions.xml ] || [ -f /mnt/hirain_app/usr/etc/software_versions.xml ]; } || { echo 'ERROR: Not a supported T-box'; exit 1; }
command -v systemctl >/dev/null
{ [ -x /usr/bin/vnsMonitorCan ] || [ -x /mnt/hirain_app/usr/bin/vnsMonitorCan ]; } || { echo 'ERROR: OEM CAN monitor missing'; exit 1; }
[ -r /mnt/hirain_app/etc/vns/dbc/can-in.xml ] || { echo 'ERROR: OEM CAN schema missing'; exit 1; }
versions=/mnt/hirain_app/usr/etc/software_versions.xml
[ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
# vi-setup has authenticated the payload. Transfers need not preserve Unix modes.
chmod 700 ./r7 || { echo 'ERROR: I104'; exit 1; }
version=$(./r7 r10 "$versions") || { echo 'ERROR: I103'; exit 1; }
case "$version" in
  2.0.7|2.2.2) ;;
  *) echo 'ERROR: I103'; exit 1 ;;
esac
/bin/sh ./install-guard.sh start || { echo 'ERROR: I106'; exit 1; }
vi_checkpoint I111 6
# SMS uses a verified reversible OEM process overlay; no modem/MCU flash or subscription changes.
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null
BASE=/data/vi-remote
# Keep executable files in an app-owned bind mount when the small root userdata
# volume cannot fit them. Never remount the factory data partition executable.
mkdir -p /usr/local/lib/vi-remote
if [ ! -d "$BASE/bin" ] && [ "$(df -k /data | awk 'NR==2 {print $4}')" -lt 51200 ]; then
 available=$(df -Pk /mnt/hirain_data | awk 'END {print $4}')
 case "$available" in ''|*[!0-9]*) echo 'ERROR: I113'; exit 1;; esac
 printf 'VI_DIAG storage_available_kib=%s storage_required_kib=51200\n' "$available"
 [ "$available" -ge 51200 ] || { echo 'ERROR: I112'; exit 1; }
 mkdir -p /mnt/hirain_data/vi-remote "$BASE"
 chmod 700 /mnt/hirain_data/vi-remote
 mountpoint -q "$BASE" || mount --bind /mnt/hirain_data/vi-remote "$BASE"
 mount -o remount,bind,rw,exec "$BASE"
 echo /mnt/hirain_data/vi-remote > /usr/local/lib/vi-remote/storage
fi
mkdir -p "$BASE/bin" "$BASE/units"
chmod 700 "$BASE"
# Native payload is verified by the signed installation manifest.
for f in r1 r2 r4 r3 r7 native-check.sh uninstall.sh oem-env.sh r5 run-service install-status.sh factory-network.sh factory-domains.txt no-network-reboot.sh no-network-reboot.xml no-network-sysmonitor.xml; do
 vi_replace "$f" "$BASE/bin/$f" 755
done
# Retire only known files from the pre-native layout. Unknown entries must
# still fail signed inventory verification; never weaken that allowlist.
for legacy in climate_commands.py climate_commands.pyc control-plans.json control_engine.py control_engine.pyc control_parameters.py control_parameters.pyc location-read.py mpu_auth.py mpu_auth.pyc python-runtime sms-pdu.py sms-runtime.py vi-remote-agent vi-remote-collector vns-battery vns-battery.py vns-control vns-control.py x_state.py x_state.pyc; do
 if [ -f "$BASE/bin/$legacy" ]; then
  if [ ! -e "$BASE/bin/$legacy.old" ]; then
   mv "$BASE/bin/$legacy" "$BASE/bin/$legacy.old"
  else
   rm "$BASE/bin/$legacy"
  fi
 fi
done
vi_replace manifest.json "$BASE/package-manifest.json" 600
vi_replace manifest.sig "$BASE/package-manifest.sig" 600
vi_checkpoint I120 40
for f in SECURITY-NOTICE.txt ivi-2.0.7.bin ivi-2.2.2.bin ivi-prebuilt.json sms-2.0.7.bin sms-2.2.2.bin sms-prebuilt.json; do
 vi_replace "$f" "$BASE/bin/$f" 600
done
"$BASE/bin/r5" r00 || { echo 'ERROR: I122'; exit 1; }
# Side-by-side fallback only when the installed native dependency is absent.
if [ ! -r /mnt/hirain_app/usr/lib/libvns.so ] || [ ! -r /mnt/hirain_app/usr/lib/libhcore.so ]; then
 mkdir -p "$BASE/native"
 tar -xzf native-libs.tar.gz -C "$BASE/native"
fi
/bin/sh "$BASE/bin/native-check.sh" || { echo 'ERROR: Native VNS session probe failed; see /data/vi-remote/native-probe.log'; exit 1; }
# Shared by Windows/macOS installers. Integrate with an existing antenna helper
# before installing the SMS overlay, preserving its original scripts for rollback.
"$BASE/bin/r5" "r03" --antenna-hooks
touch "$BASE/sms-enabled"
cat > "vi-remote-sms.service.new" <<'UNIT'
[Unit]
StartLimitIntervalSec=0
Description=VI Remote OEM SMS initialization
After=network.target hirain-boot.service TBox-antenna.service TBox-remote.service
Before=vi-remote-agent.service
[Service]
# systemd 239 rejects Restart=on-failure for Type=oneshot.
# ExecStartPre keeps dependent services waiting for successful initialization.
Type=simple
ExecStartPre=/data/vi-remote/bin/run-service sms
ExecStart=/bin/true
RemainAfterExit=yes
TimeoutStartSec=300
TimeoutStopSec=15
Restart=on-failure
RestartSec=10
UMask=0077
LimitCORE=0
NoNewPrivileges=yes
[Install]
WantedBy=multi-user.target
UNIT
cat > "vi-remote-agent.service.new" <<'UNIT'
[Unit]
StartLimitIntervalSec=0
Description=VI Remote encrypted telemetry
After=network.target vi-remote-sms.service
Wants=vi-remote-sms.service
[Service]
ExecStartPre=/bin/sh /data/vi-remote/bin/native-check.sh
WatchdogSec=120
NotifyAccess=main
ExecStart=/data/vi-remote/bin/run-service agent
Restart=always
RestartSec=5
TimeoutStartSec=120
TimeoutStopSec=15
KillMode=control-group
UMask=0077
LimitCORE=0
NoNewPrivileges=yes
[Install]
WantedBy=multi-user.target
UNIT
cat > "vi-remote-collector.service.new" <<'UNIT'
[Unit]
StartLimitIntervalSec=0
Description=VI Remote OEM telemetry collector
After=network.target
[Service]
ExecStart=/data/vi-remote/bin/run-service collector
Restart=always
RestartSec=5
TimeoutStartSec=120
TimeoutStopSec=15
KillMode=control-group
UMask=0077
LimitCORE=0
NoNewPrivileges=yes
[Install]
WantedBy=multi-user.target
UNIT
for unit in sms agent collector; do
 vi_replace "vi-remote-$unit.service.new" "$BASE/units/vi-remote-$unit.service" 644
 rm "vi-remote-$unit.service.new"
done
vi_replace bootstrap.sh /usr/local/lib/vi-remote/bootstrap.sh 700
touch /usr/local/lib/vi-remote/enabled
if [ -w /etc/systemd/system ]; then
 for unit in "$BASE"/units/*.service; do vi_replace "$unit" "/etc/systemd/system/$(basename "$unit")" 644; done
 systemctl daemon-reload
 systemctl enable vi-remote-sms.service vi-remote-agent.service vi-remote-collector.service >/dev/null 2>&1
else
 # Factory serial autologin is the existing persistent startup mechanism.
 [ -f /home/root/.profile.old ] || { [ ! -f /home/root/.profile ] || cp /home/root/.profile /home/root/.profile.old; }
 if ! grep -q '# VI Remote telemetry boot' /home/root/.profile; then
 cat >> /home/root/.profile <<'BOOT'

# VI Remote telemetry boot
case "$(tty 2>/dev/null)" in
 /dev/ttyS0|/dev/ttyGS1) /bin/sh /usr/local/lib/vi-remote/bootstrap.sh >/tmp/vi-remote-bootstrap.log 2>&1 ;;
esac
BOOT
 fi
 cp "$BASE"/units/*.service /run/systemd/system/
 systemctl daemon-reload
fi
"$BASE/bin/r5" r09
vi_checkpoint I130 75
systemctl restart vi-remote-sms.service || { echo 'ERROR: I131'; exit 1; }
systemctl restart vi-remote-agent.service vi-remote-collector.service
sleep 3
systemctl is-active --quiet vi-remote-agent.service || { echo 'ERROR: Remote service did not start'; exit 1; }
systemctl is-active --quiet vi-remote-collector.service || { echo 'ERROR: Telemetry collector did not start'; exit 1; }
echo 'DONE: Remote services started'
echo 'DONE: Pairing data preserved; remote access defaults to disabled'
# Receipt is committed only after all mandatory startup checkpoints succeed.
{
 for f in "$BASE"/bin/*; do
  case "$f" in *.old|*.new) continue;; esac
  [ ! -f "$f" ] || sha256sum "$f"
 done
 sha256sum /usr/local/lib/vi-remote/bootstrap.sh
 sha256sum "$BASE"/units/*.service
} > "$BASE/installed.sha256.new"
mv "$BASE/installed.sha256.new" "$BASE/installed.sha256"
sha256sum SHA256SUMS | cut -d ' ' -f1 > "$BASE/install-release.new"
mv "$BASE/install-release.new" "$BASE/install-release"
vi_checkpoint I140 85
"$BASE/bin/r5" "r06" "$PWD" "$version"
VI_INSTALL_FINISH=1 /bin/sh "$BASE/bin/install-status.sh"
/bin/sh ./install-guard.sh stop || { echo 'ERROR: I107'; exit 1; }
/bin/sh "$BASE/bin/no-network-reboot.sh" apply || { echo 'ERROR: I134'; exit 1; }
vi_checkpoint I199 100
echo 'SUCCESS: Installation complete; enable Remote Access on the subscription, then open Voyah Iran'
