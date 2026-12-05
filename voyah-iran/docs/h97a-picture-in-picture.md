# H97A: disable picture-in-picture

The owner requested PiP be unavailable to every app on the Android 9 H97A headunit, including future installations. This is separate from passenger-display support, virtual map displays and ordinary multiwindow.

Observed on the device: Neshan task 8514 was in pinned stack 15 with 210×263 bounds. Set its PICTURE_IN_PICTURE app-op to ignore and moved the existing task into the existing fullscreen standard stack (4), preserving the app process/route. No app data was cleared. The active pinned stack disappeared and Neshan became the resumed fullscreen activity.

Immediate protection: PICTURE_IN_PICTURE ignore was applied successfully to all 162 packages for Android user 0. No other app-op was modified.

Permanent system capability override: `/system/etc/permissions/voyahiran-no-pip.xml` contains only `<unavailable-feature name="android.software.picture_in_picture" />`. The original firmware declares PiP in `/vendor/etc/permissions/handheld_core_hardware.xml`; this vendor file is unchanged. The actual framework VDEX contains SystemConfig's unavailable-feature handling. ActivityManagerService's retrieved system capability comes directly from PackageManager's PiP feature. No framework DEX, multiwindow flag or secondary-display feature is changed.

Source: `deployment/neshan/h97a/disable-picture-in-picture.xml`, embedded in the H97A-only block in shared `deployment/install-bridge.sh`; Windows/macOS/PowerShell use that same installer source. No APK change is necessary for this system configuration. Activation requires a headunit reboot.

Rollback, only when requested: remove the app-owned XML and reboot; explicitly reset the PiP app-op on any apps meant to regain it. The user-requested bulk PiP block does not preserve prior per-package modes, so do not claim a reset reconstructs those previous individual choices.

## Post-reboot verification, 2026-12-05

USB/ADB returned. Boot ID changed to `6214ad38-1b09-427b-a9f5-e5b41ed00543`, boot_completed=1. PackageManager no longer advertises `android.software.picture_in_picture`; `android.software.activities_on_secondary_displays` remains present. The app-owned XML persisted, Neshan PiP app-op remains ignore, and ActivityManager has no pinned stack. Neshan and both display activities remain running. ADB is UID 2000 shell and SELinux is Enforcing. This verifies the system-wide capability block after reboot, not only a per-app temporary restriction.
