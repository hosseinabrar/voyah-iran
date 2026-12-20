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
