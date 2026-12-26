#!/bin/sh
set -eu
umask 077
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null
. ./install-files.sh
mkdir /run/vi-remote-install.lock 2>/dev/null || { echo 'ERROR: I105'; exit 1; }
vi_paused=
cleanup_install() {
 result=$?
 trap - EXIT
 if [ "$result" -ne 0 ] && [ -n "${vi_paused:-}" ]; then
  systemctl start --no-block $vi_paused || :
 fi
 if [ "$result" -ne 0 ] && [ -n "${step_error:-}" ]; then printf 'VI_STEP_ERROR %s\n' "$step_error"; fi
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
oem=$(./r7 r11 "$versions") || { echo 'ERROR: I103'; exit 1; }
case "$version" in
  2.0.7|2.2.2) ;;
  *) echo 'ERROR: I103'; exit 1 ;;
esac
/bin/sh ./install-guard.sh start || { echo 'ERROR: I106'; exit 1; }
/bin/sh ./log-retention.sh install "$oem" || { echo 'ERROR: I135'; exit 1; }
vi_checkpoint I111 6
# SMS uses a verified reversible OEM process overlay; no modem/MCU flash or subscription changes.
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null || { echo 'ERROR: I102'; exit 1; }
BASE=/data/vi-remote
HOME_BASE=/usr/local/lib/vi-remote
CODE=/mnt/hirain_extdata/vi-remote-$version
step_error=I114
mkdir -p "$HOME_BASE"
mountpoint -q /mnt/hirain_extdata
[ ! -L "$CODE" ] && [ ! -L "$CODE/bin" ] || exit 1
mkdir -p "$CODE/bin"
chmod 700 "$CODE" "$CODE/bin"
if [ -f "$HOME_BASE/bin-storage" ]; then
 [ "$(cat "$HOME_BASE/bin-storage")" = "$CODE/bin" ] || exit 1
fi
# Never move an existing state tree, even if it has no bin directory.
[ ! -L "$BASE" ] || exit 1
if [ ! -f "$HOME_BASE/storage" ] && [ ! -d "$BASE" ] && [ "$(df -Pk /data | awk 'END {print $4}')" -lt 51200 ]; then
 mountpoint -q /mnt/hirain_data
 [ ! -L /mnt/hirain_data/vi-remote ] || exit 1
 mkdir -p /mnt/hirain_data/vi-remote
 chmod 700 /mnt/hirain_data/vi-remote
 vi_write_path /mnt/hirain_data/vi-remote "$HOME_BASE/storage"
fi
/bin/sh ./bootstrap.sh --state
step_error=I115
[ ! -L "$BASE" ] && [ ! -L "$BASE/bin" ] && [ ! -L "$BASE/units" ] || exit 1
mkdir -p "$BASE/bin"
chmod 700 "$BASE"
# Native payload is verified by the signed installation manifest.
programs='r1 r2 r4 r3 r7 native-check.sh uninstall.sh oem-env.sh r5 run-service install-status.sh x-to-c-fixes.sh factory-network.sh factory-domains.txt no-network-reboot.sh no-network-reboot.xml no-network-sysmonitor.xml'
resources='SECURITY-NOTICE.txt ivi-2.0.7.bin ivi-2.2.2.bin ivi-prebuilt.json sms-2.0.7.bin sms-2.2.2.bin sms-prebuilt.json'
step_error=I119
for name in $programs $resources; do
 vi_clean_artifacts "$CODE/bin/$name"
done
legacy_files='climate_commands.py climate_commands.pyc control-plans.json control_engine.py control_engine.pyc control_parameters.py control_parameters.pyc location-read.py mpu_auth.py mpu_auth.pyc python-runtime sms-pdu.py sms-runtime.py vi-remote-agent vi-remote-collector vns-battery vns-battery.py vns-control vns-control.py x_state.py x_state.pyc'
for name in $programs $resources $legacy_files; do
 vi_clean_artifacts "$BASE/bin/$name"
done
vi_clean_artifacts "$BASE/package-manifest.json" "$BASE/package-manifest.sig"
VI_ALLOW_PAUSE=1
vi_checkpoint I111 10
step_error=
vi_check_space "$CODE" $programs $resources
vi_checkpoint I111 15
step_error=I116
for f in $programs; do
 vi_replace "$f" "$CODE/bin/$f" 755
done
for f in $resources; do
 vi_replace "$f" "$CODE/bin/$f" 600
done
vi_checkpoint I111 24
step_error=I117
vi_validate_bin "$CODE/bin" $programs $resources
vi_validate_bin "$BASE/bin" $programs $resources $legacy_files
# Probe the actual executable mount before committing the boot path.
vi_activate_code
# The new native code is running from extdata. Release legacy space before
# measuring the data volume, including on retries after a partial migration.
"$BASE/bin/r5" r00 || { echo 'ERROR: I122'; exit 1; }
vi_checkpoint I111 28
vi_retire_bin $programs $resources $legacy_files
vi_retire_python
vi_clean_artifacts "$BASE/installed.sha256" "$BASE/install-release"
for unit in storage sms agent collector; do
 vi_clean_artifacts "$BASE/units/vi-remote-$unit.service"
done
sync
vi_checkpoint I111 32
step_error=
vi_check_space "$BASE" manifest.json manifest.sig
vi_checkpoint I111 36
step_error=I118
mkdir -p "$BASE/units"
vi_replace manifest.json "$BASE/package-manifest.json" 600
vi_replace manifest.sig "$BASE/package-manifest.sig" 600
step_error=
vi_checkpoint I120 40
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
Requires=vi-remote-storage.service
After=vi-remote-storage.service network.target hirain-boot.service TBox-antenna.service TBox-remote.service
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
Requires=vi-remote-storage.service
After=vi-remote-storage.service network.target vi-remote-sms.service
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
Requires=vi-remote-storage.service
After=vi-remote-storage.service network.target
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
cat > "vi-remote-storage.service.new" <<'UNIT'
[Unit]
Description=VI Remote storage
After=local-fs.target
[Service]
Type=oneshot
ExecStart=/bin/sh /usr/local/lib/vi-remote/bootstrap.sh --mount-only
RemainAfterExit=yes
UNIT
for unit in storage sms agent collector; do
 vi_replace "vi-remote-$unit.service.new" "$BASE/units/vi-remote-$unit.service" 644
 rm "vi-remote-$unit.service.new"
done
vi_replace log-retention.sh "$HOME_BASE/log-retention.sh" 700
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
vi_paused=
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
 sha256sum "$HOME_BASE/log-retention.sh" "$HOME_BASE/bootstrap.sh" "$HOME_BASE/bin-storage"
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
