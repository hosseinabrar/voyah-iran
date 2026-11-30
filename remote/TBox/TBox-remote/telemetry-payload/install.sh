#!/bin/sh
set -eu
umask 077
export PYTHONDONTWRITEBYTECODE=1
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null
. ./install-files.sh
mkdir /run/vi-remote-install.lock 2>/dev/null || { echo 'ERROR: I105'; exit 1; }
trap 'rmdir /run/vi-remote-install.lock' EXIT
vi_checkpoint I110 5
[ "$(id -u)" = 0 ] || { echo 'ERROR: Root required'; exit 1; }
[ "$(uname -m)" = aarch64 ] || { echo 'ERROR: Unsupported CPU'; exit 1; }
{ [ -f /mnt/hirain_app/etc/software_versions.xml ] || [ -f /mnt/hirain_app/usr/etc/software_versions.xml ]; } || { echo 'ERROR: Not a supported T-box'; exit 1; }
command -v systemctl >/dev/null
{ [ -x /usr/bin/vnsMonitorCan ] || [ -x /mnt/hirain_app/usr/bin/vnsMonitorCan ]; } || { echo 'ERROR: OEM CAN monitor missing'; exit 1; }
[ -r /mnt/hirain_app/etc/vns/dbc/can-in.xml ] || { echo 'ERROR: OEM CAN schema missing'; exit 1; }
versions=/mnt/hirain_app/usr/etc/software_versions.xml
[ -f "$versions" ] || versions=/mnt/hirain_app/etc/software_versions.xml
version=$(sed -n 's/.*name="TBOX_Software_Version"[[:space:]]*value="\([^"]*\)".*/\1/p' "$versions")
case "$version" in
  2.0.7|2.2.2) ;;
  *) echo 'ERROR: I103'; exit 1 ;;
esac
# SMS uses a verified reversible OEM process overlay; no modem/MCU flash or subscription changes.
cd "${VI_INSTALL_STAGE:-/tmp/vi-remote-install}"
sha256sum -c SHA256SUMS >/dev/null
BASE=/data/vi-remote
# Keep executable files in an app-owned bind mount when the small root userdata
# volume cannot fit them. Never remount the factory data partition executable.
mkdir -p /usr/local/lib/vi-remote
if [ ! -d "$BASE/bin" ] && [ "$(df -k /data | awk 'NR==2 {print $4}')" -lt 51200 ]; then
 [ "$(df -k /mnt/hirain_data | awk 'NR==2 {print $4}')" -ge 51200 ] || { echo 'ERROR: Insufficient application storage'; exit 1; }
 mkdir -p /mnt/hirain_data/vi-remote "$BASE"
 chmod 700 /mnt/hirain_data/vi-remote
 mountpoint -q "$BASE" || mount --bind /mnt/hirain_data/vi-remote "$BASE"
 mount -o remount,bind,rw,exec "$BASE"
 echo /mnt/hirain_data/vi-remote > /usr/local/lib/vi-remote/storage
fi
mkdir -p "$BASE/bin" "$BASE/units"
chmod 700 "$BASE"
# Discard generated Python caches; executable sources are verified by signature.
rm -rf "$BASE/bin/__pycache__"
rm -f "$BASE"/bin/*.pyc "$BASE"/bin/*.pyo
for f in vi-remote-agent vi-remote-collector vns-battery vns-battery.py vns-control vns-control.py mpu_auth.py x_state.py control_engine.py control_parameters.py climate_commands.py control-plans.json native-check.sh sms-runtime.py uninstall.sh oem-env.sh python-runtime run-service location-read.py sms-pdu.py install-status.sh radio-apply.py; do
 vi_replace "$f" "$BASE/bin/$f" 755
done
vi_replace manifest.json "$BASE/package-manifest.json" 600
vi_replace manifest.sig "$BASE/package-manifest.sig" 600
vi_checkpoint I120 40
for f in sms-2.0.7.bin sms-2.2.2.bin sms-prebuilt.json; do
 vi_replace "$f" "$BASE/bin/$f" 600
done
if ! /usr/bin/python -c "import ctypes,json,hashlib,fcntl,subprocess,threading" >/dev/null 2>&1; then
 mkdir -p "$BASE/python"
 tar -xzf python-runtime.tar.gz -C "$BASE/python"
fi
# Fail before service startup if a command engine dependency was omitted.
"$BASE/bin/python-runtime" -c "import sys; sys.path.insert(0, '/data/vi-remote/bin'); import control_engine, control_parameters, climate_commands, mpu_auth, x_state" || { echo 'ERROR: Command runtime import check failed'; exit 1; }
# Side-by-side fallback only when the installed native dependency is absent.
if [ ! -r /mnt/hirain_app/usr/lib/libvns.so ] || [ ! -r /mnt/hirain_app/usr/lib/libhcore.so ]; then
 mkdir -p "$BASE/native"
 tar -xzf native-libs.tar.gz -C "$BASE/native"
fi
/bin/sh "$BASE/bin/native-check.sh" || { echo 'ERROR: Native VNS session probe failed; see /data/vi-remote/native-probe.log'; exit 1; }
# Shared by Windows/macOS installers. Integrate with an existing antenna helper
# before installing the SMS overlay, preserving its original scripts for rollback.
"$BASE/bin/python-runtime" "$BASE/bin/sms-runtime.py" --antenna-hooks
touch "$BASE/sms-enabled"
cat > "vi-remote-sms.service.new" <<'UNIT'
[Unit]
Description=VI Remote OEM SMS initialization
After=network.target hirain-boot.service TBox-antenna.service TBox-remote.service
Before=vi-remote-agent.service
[Service]
Type=oneshot
ExecStart=/data/vi-remote/bin/run-service sms
RemainAfterExit=yes
TimeoutStartSec=60
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
cat > "vi-remote-agent.service.new" <<'UNIT'
[Unit]
Description=VI Remote encrypted telemetry
After=network.target vi-remote-sms.service
Wants=vi-remote-sms.service
[Service]
ExecStartPre=/bin/sh /data/vi-remote/bin/native-check.sh
ExecStart=/data/vi-remote/bin/run-service agent
Restart=always
RestartSec=5
UMask=0077
[Install]
WantedBy=multi-user.target
UNIT
cat > "vi-remote-collector.service.new" <<'UNIT'
[Unit]
Description=VI Remote OEM telemetry collector
After=network.target
[Service]
ExecStart=/data/vi-remote/bin/run-service collector
Restart=always
RestartSec=5
UMask=0077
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
"$BASE/bin/python-runtime" "$BASE/bin/radio-apply.py" "$PWD" "$version"
VI_INSTALL_FINISH=1 /bin/sh "$BASE/bin/install-status.sh"
vi_checkpoint I199 100
echo 'SUCCESS: Installation complete; enable Remote Access on the subscription, then open Voyah Iran'
