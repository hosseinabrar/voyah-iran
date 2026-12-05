# Screen transfer button — Binder implementation (2026-09-23)

## Failure evidence
`not support log-2026-09-23_12-47-50.txt`: key 3115 reached the original MultiDisplayImpl at 12:47:27–40. At 12:47:46 process 5433 (SystemService) died with SIGSEGV, fault address 0x94, anonymous native frame. The ScreenSwap injector reported connection closed. Service restarted as PID 6610. This establishes failure during attachment, but the short native trace does not establish the exact native instruction responsible.

## Replacement
No injection into SystemService. Removed OemScreenSwapScript and its host startup. ScreenSwapControl uses the existing single QingganStarMapping interceptor (shared registration with star/voice/media; key 3115). It consumes DOWN/UP/SHORT for eligible transfers, executes only SHORT, and queues work outside the Binder callback. Factory key processing remains for ineligible apps or disabled/expired feature.

Every 500ms while enabled/subscribed, the authenticated bridge prepares the current two-display plan. The callback uses a bounded 1200ms eligibility lease. Execution rechecks identities, display, foreground plan, setting, subscription, screen-lift state and 1500ms debounce. It never captures a fixed first-app identity. A changed plan is rejected instead of moving a different app.

The bridge calls Android IActivityTaskManager.getAllStackInfos/moveStackToDisplay via reflection in our own root process. No fake OEM animation registration or stale OEM animation state is created. User apps/our own app can swap with each other or transfer to Home. The passenger factory SecondMainActivity is explicitly treated as Home even if Android marks it as standard activity. Home never moves. Unknown system apps, cameras, recents and multiwindow stay on the OEM route. This conservative version does not add mixed user-app/system-app transfer.

Each Binder move is read back. On failure after a possible mutation, restore only matching pinned stacks and verify; never replay the original swap after partial work. Logs: VI/ScreenSwap plan, key consume/execute, MOVED, ROLLBACK and error details. Polling ends/releases only this listener when disabled/expired; star/voice/media remain registered.

## Validation / deployment
Ten JVM tests cover both directions, two apps, passenger Home typed as standard, changing apps, exclusions and key ownership throughout a press. Targeted Kotlin compilation checks modified bridge/controller/key mapping against local compiled project dependencies. These are not vehicle integration tests.

Publish/install the updated installer to replace both app and root bridge, then reboot once to remove the old injector and restart the previously crashed OEM service. Test Apple Music -> passenger Home, Neshan -> center/return, two apps, physical button followed by three-finger transfers, disabled setting and OEM app pairs. Collect full logcat if needed. No new framework patch is introduced by this change.

## Follow-up log 13:23 (2026-09-23)
The root bridge failed before planning: Settings.Global through a synthetic app_process Context raised `Unable to find app for caller ... when getting content provider settings`. The log repeatedly shows consume=false, so that session did not validate the new Binder transfer at all. Removed synthetic Context entirely. Settings are read via the standard settings CLI (2s bounded cache, fresh on execute); application flags via IPackageManager Binder, not Context.

READY and EMPTY both consume the button. EMPTY is rechecked at execution and produces a Toast explicitly associated with display 0. Missing displays/unsupported windows are not treated as empty. Single-app transfer launches the pinned source Home component after verified movement. Two user apps swap; both Home screens display the no-app message. Unknown system-app restrictions remain. Visible stack metadata is now logged to distinguish OEM Home representations on hardware.

## Follow-up 13:44
Transfer itself succeeds (MOVED), but Home launch used unsupported `--activity-new-task`. ActivityManagerShellCommand rejected it, and our rollback restored the app. Replaced with numeric Intent flag `-f 0x10000000` (FLAG_ACTIVITY_NEW_TASK). The factory runStartActivity implementation also adds this flag. No change to rollback for actual failures. Validate a single app in both directions after updating the bridge.

## Bilateral transfer visual gap
Home is launched only for one-app plans. Two-app plans previously ran two full snapshots and package metadata reads between moves. Prevalidate both identities, send the two pinned moves consecutively, then verify both results together. Rollback still handles partially applied moves. This reduces the exposed Home interval but does not make the two Binder calls an atomic compositor transaction; visual confirmation remains a hardware test.

## Excluded foreground applications as destinations
A non-movable foreground (e.g. Vehicle) no longer blocks the other display's user app. Only movable foreground stacks enter the transfer list; excluded stacks are never moved or closed. One candidate transfers onto the opposite display and opens Home only on its source. Two candidates swap. No candidates on two present displays yields EMPTY (central message); a missing display still does not qualify as EMPTY. This supersedes the earlier mixed user/system-app restriction.

## Android 9 H97A support (2026-09-27)

Verified factory ActivityManagerService exposes getAllStackInfos() and moveStackToDisplay(II); ActivityStackSupervisor supplies configuration/topActivity/visible/displayId/stackId. AndroidSource maps physical key 287 to 3115. Select IActivityManager via ActivityManager.getService() on API 28; keep IActivityTaskManager on API 30. The capability gate is separate from OEM launcher hooks. Existing plan/debounce/subscription/source Home/rollback behavior remains shared. 23 JVM tests cover API selection, key codec, press handling and transfer planning. Deploy app and bridge together via installer; hardware validation pending.

## H97A app crash after successful transfer

app switch log-2026-09-27_16-05-33: at 16:05:27.714 untrusted_app lookup of input_method_ext is denied; Neshan crashes in InputMethodManager.getInstance during ViewRootImpl.moveWindowToDisplay. MOVED/DONE only confirmed stack movement, not app survival. Vendor CIL permits untrusted_app_27 but not modern untrusted_app to find this service.

install-bridge.sh now recognizes the exact factory plat_service_contexts SHA256 5857c40c8bdc6e325149a5c92be0c5b9ff93796ad449a5550b224d05e5594668 on API28. It backs up and changes only input_method_ext to the existing input_method_service label (the standard primary IME app API classification). Patched hash c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7. Compiled policy and enforcing mode remain unchanged; system_server already has add/find for this label. No permission to other OEM services is added. Unknown files are skipped and logged. Reboot is required because servicemanager loads these labels at startup.

Backup location is printed as VOYAH_PASSENGER_IME_ACCESS. To revert, restore that verified original file to /system/etc/selinux/plat_service_contexts using root while system is writable, preserve root:root mode0644, run restorecon and reboot. Verify original/patched hashes before restoration. Static transform/hash/idempotency checks passed; hardware validation pending.

## Supersedes the service-context replacement above (16:17 failure)
The actual install rejected rename over plat_service_contexts. Firmware vendor CIL grants su_28_0 service_contexts_file_28_0 read/getattr/open only, unlike system_file. Removed the entire attempted context-file mutation from install-bridge.sh; do not try in-place writes or disable SELinux. Original file was not replaced by the failed mv; the backup remains. API28 transfer gated off to prevent the confirmed modern-app passenger IME crash. Android11 transfer remains enabled. A supported API28 passenger IME access solution is still unresolved.

## Live H97A confirmation (2026-12-05)
Android9 f0506h, passenger Display1 (factory SecondMainActivity), center0,
cluster2. Installed Neshan14.14.0.4 resolves its launcher via PackageManager.
Direct am start --display1 reaches ActivityThread on display1 but crashes during
ViewRootImpl creation: ServiceNotFoundException input_method_ext. Center0 launch
works. Service exists in service list; factory plat_service_contexts hash remains
5857c40c8bdc6e325149a5c92be0c5b9ff93796ad449a5550b224d05e5594668.
A temporary process-only ServiceManager fallback probe could not be injected:
shell-domain root reports ptrace seize denied; factory adb root changes to su
domain, which cannot access the target process. No hook ran. Restored adb unroot
and removed the device probe. SELinux remains enforcing; no ROM/APK/policy changes.
Evidence: ../work/h97a-passenger-20261205/crash.txt (relative to repository parent).
Passenger launch is NOT solved; retain API28 transfer guard pending a supported
IME access path. Do not equate am start acceptance with visible app success.

### Continued live probe: identical privileged APK (2026-12-05)
Owner explicitly approved headunit restart while stationary. Factory vendor CIL
allows priv_app to find input_method_ext_service. Neshan70799/14.14.0.4 has no
Android privileged permissions in its requested list. Recorded UID10027 and
original data-app path before copying. Ordinary mount remount failed; factory
adb remount succeeded. Copied the existing APK byte-for-byte to
/system/priv-app/ViNeshanPassenger/base.apk, root:root0644, parent0755, restorecon.
Both SHA256: 7e17451029594040eeccedfbeb4ae97ea29eb5f035a88fef3dc44e6ebb095330.
No APK resigning, app-data deletion or SELinux policy modification. Requested
reboot; owner reports display booted, USB reconnection pending. This is a scoped
on-device experiment, not yet integrated into the product or confirmed successful.

### Passenger launch verified after reconnection (2026-12-05)
USB returned as serial1234567. PackageManager now reports SYSTEM,
UPDATED_SYSTEM_APP and PRIVILEGED, same UID10027, same version14.14.0.4;
active APK remains the existing data-app copy. Process domain is priv_app.
The same explicit am start --user0 --display1 launch now succeeds: repeated
activity snapshots show Neshan MainActivity resumed on Display1 while factory
MainActivity remains resumed on Display0. Crash buffer is empty. Screenshot
../work/h97a-passenger-20261205/neshan-passenger.png visibly shows Neshan map/UI.
getenforce still Enforcing. No keyboard typing or bilateral transfer test yet.
This verifies the scoped Neshan system-app workaround on this vehicle; it does
not yet implement automatic preparation of arbitrary apps or enable API28
ScreenSwapContract. Production integration must account for limited system
space, identical signatures, app updates, preserving data and broader priv_app
service access; do not silently promote every third-party app.

## One-time general IME-label fix staged (2026-12-05)
Owner explicitly requested a general fix with SELinux enforcing and no per-app
preparation. Factory CIL gives init base_typeattr_255 file read/write/create/open;
service_contexts_file is included (it is neither exec_type, vendor_file_type nor
system_file). Root shell/adbd cannot write this label directly. An init-owned
copy before servicemanager startup is therefore tested instead of weakening policy.
Prepared exactly one-line replacement with the previously documented hashes:
input_method_ext -> u:object_r:input_method_service:s0.
Original retained once at /system/etc/vi-passenger-ime/plat_service_contexts.old.
Payload at /system/etc/vi-passenger-ime/plat_service_contexts; temporary init action
/system/etc/init/vi-passenger-ime-stage.rc runs on early-init, remounts root writable,
copies payload to the existing labeled inode, preserves root:root0644. Factory
post-fs starts servicemanager and returns root to read-only. Must verify live hash,
SELinux, normal-app domain, input behavior and remove temporary action after success.
Temporary Neshan privileged APK moved out of /system/priv-app into the staging
folder as neshan-system-test.apk.old;
original data-app APK and UID are preserved pending reboot scan. Reboot requested;
awaiting hardware verification. Do not treat this stage as a confirmed general fix.

### General fix verified on the vehicle (2026-12-05)
After the reboot, plat_service_contexts hash is exactly
c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7;
input_method and input_method_ext both use input_method_service. SELinux Enforcing.
Removing the system APK left stale PRIVILEGED/UPDATED_SYSTEM_APP metadata in PMS.
Reinstalling the identical existing data-app APK with pm install -r cleared it,
without uninstall/clear-data. UID10027 and application data were retained.
Neshan now has neither SYSTEM nor PRIVILEGED flags and runs in
untrusted_app:s0:c27,c256,c512,c768. It remains resumed on Display1 with no crashes.
Via (targetSdk36) also launches unchanged in untrusted_app on Display1. Screenshots
in ../work/h97a-passenger-20261205/{via-normal-passenger,neshan-normal-passenger}.png.
Owner confirmed passenger keyboard opens on the correct display and typing works.
Removed /system/etc/init/vi-passenger-ime-stage.rc after hash verification so no
boot-time remount/copy persists. Removed the redundant58MiB temporary system APK.
Retained exactly one16KiB original at
/system/etc/vi-passenger-ime/plat_service_contexts.old for rollback. The modified
file itself is persistent; no per-app preparation, APK editing or signing needed.
No global permissive mode, no policy binary replacement and no permission to
unrelated OEM services. Apps receive the same IME discovery classification as the
primary keyboard; this is broader access to this one passenger IME service only.
This verifies launch and keyboard access, not compatibility of every arbitrary
app, DRM, resizing or generic screen-swap implementation. Automatic Windows/macOS
installer integration is not yet implemented; API28 ScreenSwapContract stays gated
until its own bilateral transfer validation. No APK built or commit made here.
Rollback: stage the verified original as payload and use the same init-owned copy
before servicemanager startup, reboot, verify factory hash and remove the action.
Do not attempt direct shell writes to the protected labeled inode.

## Installer and settings integration (2026-12-05)
Shared install-bridge.sh now embeds the verified prebuilt service-context file.
Only API28 H97A with the exact factory hash is staged; already-fixed files are
idempotent and unknown firmware is unchanged. The original .old is validated and
never overwritten. Init performs the protected write before servicemanager starts.
The shared .NET InstallEngine (Windows/macOS) verifies the resulting hash and
Enforcing after reboot, then removes the one-time rc. Manual PowerShell Status
performs equivalent verification/cleanup. No new packaging inputs are needed:
both platforms already bundle this exact shared install-bridge.sh.
Settings now exposes the screen-transfer control on H97A. Readiness is an actual
ServiceManager.checkService(input_method_ext) binder lookup, not a stored user flag.
The bridge also checks the fixed file hash, since root can have different service
access. H97A uses ActivityManager/IActivityManager; Android11 keeps its existing
ActivityTaskManager route. Unsupported passenger launcher options remain hidden.
Device verification: temporary Java/Dex probe invoked the exact API28
moveStackToDisplay method, moved ordinary Neshan stack7 Display1->0 and 0->1;
resumed-activity readback matched both destinations and crash buffer stayed empty.
Probe removed, Neshan left on Display1. This validates transport, not the physical
button in a newly installed APK (no release APK or installer built in this step).
Validation: Android ScreenSwap*/BridgePolicy tests passed; shared installer286
checks passed; embedded payload/shell staging tests passed for Android11, unknown
input, already-fixed input, repeat install and corrupt original-backup refusal.
No runtime Windows vehicle test; Windows/macOS share the tested installer core.
