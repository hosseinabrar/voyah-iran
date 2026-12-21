VI Remote — current installation
================================
Run publish-remote.command on macOS or publish-remote.cmd on Windows under voyah-iran-remote/TBox/remote.
1 builds binaries only. It does not update the published ZIPs.
2 builds and signs dist/TBox-remote.zip (USB) and dist/headunit-payload.zip (APK).
3 installs the last published USB archive. 4 uninstalls while preserving user data.
Extracted USB packages use manage-remote.command or manage-remote.cmd (1 install, 2 uninstall).
Keep voyah-iran-remote/TBox/antenna/TBox-antenna available for build inputs and ADB tools.

For another vehicle, provision working TBox SIM/network access first, install
current Voyah Iran on its headunit, grant remote access for its VIN on the
subscription server, then pair that vehicle's phone. Never copy private pairing
files from another car. Installation rejects unknown firmware contracts.

Paths below are relative to remote/:
Installation/telemetry: TBox/remote/TBox-remote/docs/README-telemetry.txt
Feature runbooks: TBox/remote/TBox-remote/SECURITY.txt and SMS.txt, TBox/remote/TBox-remote/docs/README-battery.txt.
Old v1 command-test installer/launchers/build entry were retired2026-11-21.
Historical sources/evidence may remain for protocol research; they are not the
production installation path. Old installer backup: parent work/remote-legacy-installer-20261121.

Storage from 1.0.40 (USB and headunit)
--------------------------------------
On 2.0.7 and 2.2.2, program files live in /mnt/hirain_extdata/vi-remote-<firmware>/bin.
Use the factory mount point, never a fixed partition number. The boot helper
binds just that directory to /data/vi-remote/bin. User state stays in the
original /data/vi-remote tree, including its existing hirain_data bind if used.
Do not erase storage, bin-storage, pairing files or the device key on upgrade.
If extdata is unavailable, restore the mount before retrying installation.
From 1.0.41 the installer probes the new extdata executables before retiring
known old binaries and the matching Python 2.7 runtime. It then measures free
space for manifests, units and receipts. Service may be interrupted until
installation finishes. Retry the same signed package if interrupted.
Hardware acceptance on each ROM: record paired phones and settings, upgrade,
verify the same phones connect without re-pairing, reboot and repeat. Check
df -Pk on /data/vi-remote and /data/vi-remote/bin separately.

1.0.42 storage diagnostics (headunit progress)
43% initial mount and artifact cleanup; 45% extdata preflight; 48% code copy;
54% mount/probe and boot metadata; 56% legacy cleanup; 58% state preflight;
61% state writes. I112 can also mean a write returned ENOSPC. On a low
estimate only, stop active VI agent/collector services and measure again.
Save tbox-install-device-error.txt before retrying an unsuccessful install.

1.0.43 factory syslog retention (USB and headunit)
After signed package, device and mount checks, retire only numbered messages
archives on extdata (C: root, X: logs/). Keep the current log and crash dumps.
Before space preflight, apply a volatile systemd override for busybox-syslog
and verify the running arguments. I135 means retention setup failed.
Boot reapplies the override without deleting archives. Uninstall removes it.
The factory file stays unchanged. Rotation is 10 MiB plus two archives.
An existing oversized current file may temporarily exceed the target until
it rotates out. This budget does not include crash dumps or other OEM logs.
