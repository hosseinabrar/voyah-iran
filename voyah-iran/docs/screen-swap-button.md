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

## H97A custom launcher first live rendering — 2026-12-05

Enabled the existing custom-launcher settings control on SDK28 H97A (kept the
existing Android11 C/X gate). Signed release 3.0.3 installed in-place. Activated
through the normal VIP-gated settings flow; no subscription bypass, factory
HOME replacement or SELinux mode change. Started VoyahLauncherActivity on display
0 and PassengerLauncherActivity on display 1 explicitly; both remained resumed
without a new crash. Passenger climate displayed the current 26°C values.

First activation reported `Cannot restore Neshan preference label` from
NeshanThemeBridge after writing its theme preference. A second activation passed
its existing unchanged-value path. This does NOT establish correct label repair;
review atomic preference replacement and restorecon on H97A before calling that
path complete. Map rendering worked but retained Neshan's full side panel instead
of the cleaned map UI. Passenger weather and music artwork showed drawing
artifacts; visible labels were English. Factory sidebar remained visible. These
are next compatibility checks; automatic Home routing on both screens has not
been established by explicit activity launch.

Screenshots: external Voyah `work/h97a-passenger-20261205/launcher-central.png`
and `launcher-passenger.png`. Current display launch is a rendering baseline for
incremental on-car fixes, not a claim that every control has been validated.

### H97A weather after manual APK updates (2026-12-05)

The connected unit had only RECORD_AUDIO granted to Voyah Iran; neither coarse
nor fine location runtime permission was granted. GPS had a current valid fix,
but LauncherWeather could not subscribe and therefore made no forecast request.
Granted ACCESS_COARSE_LOCATION and ACCESS_FINE_LOCATION to user 0 using the same
permissions already present in the shared Windows/macOS VoyahPermissions installer
step; FINE_LOCATION app-op default was allow. Restarted the app, verified GPS and
passive subscriptions and a fresh Open-Meteo response (Tehran, 8 C, code 0). Both
launcher screens rendered weather. No weather protocol or ROM-specific code change
was needed. Manual APK push/install does not replace the installer's permission
provisioning. Captures: work/h97a-passenger-20261205/weather-working-{main,passenger}.png.

### H97A persistent music/weather render corruption (2026-12-05)

On the connected Android 9 H97A, both music covers and the passenger weather contents were clipped/dithered, while adjacent artwork rendered normally. These three paths retained a `Canvas.saveLayerAlpha` offscreen target even after their fade reached full opacity. Drawing the opaque endpoint directly with ordinary `save`/`restore` fixes the actual device output without changing geometry, assets or the crossfade timing. Intermediate fade frames retain the existing alpha layer.

Changed `LauncherDashboard`, `PassengerMusicView`, and `PassengerWeatherView`. Signed release installed on the head unit. Before/after display captures are under the parent Voyah archive `work/h97a-passenger-20261205/render-{defect,fixed}-{main,passenger}.png`; the final captures show the central cover and passenger cover/hourly forecast fully rendered. This verifies the settled display state; it is not a GPU-driver fix or a claim that every intermediate animation frame was captured.


### Full launcher rendering audit following the H97A fix

Reviewed all explicit offscreen-layer call sites, Canvas clipping/restoration, shared immutable artwork ownership, and vehicle-page hardware-layer lifetime. Remaining `saveLayerAlpha` calls in seats, favorites, fragrance and `LauncherMotion` are conditional intermediate transitions; opaque endpoints draw directly. Fragrance grayscale endpoints use baked assets. The vehicle-page hardware cache is removed after page movement/preload. PixelCopy and GL-upload bitmap recycling is confined to disposable buffers, not shared card artwork.

Live H97A review includes both central pages (music/map/clock/weather/energy, drive energy/compass/suspension) and the passenger climate, fragrance, favorites, seats, music and hourly weather cards. `work/h97a-passenger-20261205/audit-page-two.png` and `audit-passenger.png` under the parent Voyah archive record the additional device review. No further instance of the persistent opaque-layer defect was found. Automated native-canvas renders cover both themes and selected animation states; they do not substitute for every intermediate frame on the OEM GPU. No vehicle-control commands were issued for this visual audit.

Validation: the broad render run selected 58 tests: 54 passed, one skipped, three failed during asynchronous artwork preparation (two waiting for `air_bg_operation.png`, one waiting for fragrance `artReady`). Each of those three was then rerun individually in a fresh Gradle test invocation and passed, including the moving airflow/fragrance sequence in both themes. The combined-suite preparation instability remains distinct from production GPU rendering; no production workaround was added for it. Logs: parent archive `work/h97a-passenger-20261205/whole-launcher-render-tests.log` and `Passenger{ClimateRender,FragranceRender,CardAnimation}Test-isolated.log`.

### H97A fragrance transition follow-up

The owner subsequently reproduced corruption during fragrance power transitions, clearing at the endpoint. The earlier settled-state audit did not cover this OEM GPU failure: fragrance applies a temporary saturation `saveLayer` plus alpha layers during transitions. On Android 9 H97A only, `PassengerFragranceView` now uses `LAYER_TYPE_SOFTWARE`, containing those compositing operations inside the small card. Existing assets, geometry and animation timing remain unchanged; Android 11 X/C and the surrounding launcher keep their existing rendering path. This adds CPU rasterization during fragrance animation and must be checked for visual smoothness on the physical passenger display.

### H97A music-control transition follow-up

Owner reported playback-control corruption after the fragrance fix. Settled passenger icons remain intact in `music-controls-passenger.png`, but playback/cover transitions still use temporary alpha compositing. Extend the Android 9 H97A software-raster path to `PassengerMusicView` and the central `LauncherDashboard`; the latter is separate from the live map surface, which stays hardware rendered. This preserves existing press/crossfade behavior and leaves Android 11 X/C unchanged. Central dashboard rasterization includes its clock/weather children and costs more CPU during animation; verify responsiveness on hardware. Do not equate static captures with proof of every transitional frame.

Central playback icon edge distortion is a separate issue from GPU alpha corruption: the 40x40 PNGs are drawn into 36x36 destinations (and scaled further during press animation), but the dashboard Paint only enabled ANTI_ALIAS_FLAG, which does not filter bitmap resampling. Enable FILTER_BITMAP_FLAG on the dashboard artwork Paint. Passenger music and static artwork already enable it. Keep the approved assets and control geometry unchanged.

### Rounded icon edges and energy-car source audit

The owner identified static edge artifacts separately from transient layer corruption. `PassengerFavoritesView` and `PassengerAppPickerView` used hard `clipPath` masks around normalized icons. They now use a filtered BitmapShader with antialiased `drawRoundRect` at the final destination. Catalog icons explicitly enable bitmap filtering; the rounded own-app normalization also uses an antialiased shader mask. No full-screen software fallback was added for this issue.

Audited every `drawBitmap`/BitmapShader site in the launcher: dashboard, vehicle dashboard, weather stack, passenger climate/fragrance/music/seats/weather, and static artwork. The remaining bitmap Paints already have FILTER_BITMAP_FLAG. Text-only Paints are intentionally unchanged.

Rebuilt the energy car exports from the original 1860x845 source in Git at `b68c638^:voyah-iran/app/src/main/assets/launcher/ccc/energy_car.png`, preserving the 465x211 packaged dimensions. Resampled with macOS sips; the light export retains the existing 1.08 RGB gain/+3 bias through offline CoreImage. Reproduction inputs/script are in parent archive `work/h97a-passenger-20261205/energy-{original,resampled}.png` and `energy-light.swift`. The two packaged files increase by approximately 27 KB combined. Layout/crop stays unchanged.

Release build and LauncherAppIconTest, PassengerFavoritesRenderTest, LauncherVehicleDashboardTest passed. Installed on the connected H97A for physical edge-quality comparison. Recovery-command diagnosis remains open; a separate observed OEM CAN dispatch did not change feedback, and comparison with the factory UI is pending.

### Follow-up: volume fill and map placeholder edges

The passenger music volume fill also used rounded clipPath. It now draws an antialiased rounded rectangle, clipped only at the moving vertical progress boundary. Geometry, volume mapping, commands, and animation remain unchanged. The central map placeholder now uses a filtered center-crop bitmap shader with antialiased roundRect, rather than a hard rounded clip. This affects missing/loading artwork only; the embedded navigation surface is unchanged.

Validation: signed release build and 18 Dashboard/Music tests passed. Added missing/loading map renders for both themes, with original resources explicitly loaded in the render fixture. Installed successfully on the connected H97A. Physical passenger screenshot captured; transient map startup defect has not been independently reproduced on device. Evidence: ../work/h97a-passenger-20261205/volume-map-build.log and volume-after.png; render outputs in app/build/reports/launcher/map-*.png.

### H97A cluster turn-by-turn probe

Connected Android 9 H97A does not register qg.cluster.service; therefore the existing com.qinggan.cluster.IInstrumentClusterManagerService route cannot work here. The installed VehicleSetting SDK instead exposes com.qinggan.canbus.ICanBusService.updateNaviInfo(com.qinggan.canbus.NaviInfo) via qg.canbus. Live CanBusService forwards it to DongfengCanBusComponentImpl -> InstrumentInteractionComponent -> Processor.handleTBTInfoMsg.

A temporary app_process probe uses the installed SDK reflectively (no guessed Binder transaction), sends GUIDING / turnRoadName=hemmat / nextDistance=30 / tbtIconId=7 for 60 seconds, and sends MAN_STOP in finally. No vehicle actuation or persistent installation changes. Factory log confirms payload contains 30mhemmat and icon 07: 0a 10 00 00 13 68 01 00 07 00 00 02 01 06 00 33 30 6d 68 65 6d 6d 61 74 00 0d. Physical display/direction confirmation pending. Evidence and probe source: ../work/h97a-passenger-20261205/navi-probe/.

#### Confirmed ownership conflict and application integration

The owner observed alternating hemmat/Current Road. Factory log proves ROAM/Current Road overwrote each probe frame about 300 ms later. A bounded Binder trace (all trace controls restored to their original disabled state) identified SystemPolicy thread 2598 calling CanBus transaction 0x33. Its InfoSyncSource receives TurnByTurnInfo callbacks from SystemService and forwards the stock navigation data. Stopping only com.pateonavi.naviapp eliminated the competing updates; the owner confirmed stable road, distance and left arrow. The stock navigator was restored after the isolated test. The owner explicitly approved closing this unusable-in-Iran navigator for this feature.

OemClusterNavigation now selects qg.canbus/com.qinggan.canbus.NaviInfo only for Android 9 H97A. Android 11 X/C retain qg.cluster.service and their existing SDK. During an active H97A guidance lease, the bridge checks stock navigation processes at most once per second and force-stops only com.pateonavi.naviapp if necessary. SystemPolicy and CanBusService remain running; no SELinux change or persistent package disable. On missing distance H97A uses the existing truthful text fallback, without attempting the unavailable cluster formatter. Existing VIP gating and 3.5-second source lease/clear remain in place.

Signed release and related frame/distance/maneuver/bridge-policy tests passed. Installed both application and bridge APK, restarted our bridge only, and sent the same bounded sample through its authenticated command route. Factory route=canbus logs confirm dispatch; owner again confirmed stable correct physical display. Evidence: navi-probe/binder-sender.txt, app-route-logcat.txt, build.log, BridgeNaviProbe.java. Real Neshan route extraction was not exercised in this synthetic test.


### H97A Neshan feature audit (2026-12-05)
Saved auto-driving, voice navigation and textual cluster guidance settings were enabled. Android 9 lacks the SDK30 windowsOnAllDisplays API; this firmware backports AccessibilityService.getWindows(int). NeshanDrivingService now queries center/passenger/current embedded-map displays through that API and registers relevantDisplay=-1 for OEM accessibility events. Reflection failure is contained and saved preferences/VIP policy remain intact. Bitmap cluster map is masked off on H97A; textual guidance remains enabled.

Hook-dependent features are not operational yet: OEM su invoked by the shell-domain bridge remains u:r:shell:s0, and a direct Frida attach to the actual Neshan PID fails ptrace seize under enforcing SELinux. Removing the SDK/context guard alone does not solve this. No global permissive mode or SELinux policy modification was applied. Do not report ad removal/direct hooks as working. Build/test evidence: ../work/h97a-passenger-20261205/neshan-access-build.log; injection evidence: neshan-inject-denial.txt.


### H97A map card fullscreen rollback (2026-12-05)
Reproduced the exact bridge error: resizeTask not allowed on the Neshan fullscreen TaskRecord. Live ActivityManagerService.resizeTask rejects WindowConfiguration.canResizeTask=false, after moveStackToDisplay already succeeded. Our catch rolled the successful transfer back into the preview.
LauncherMapBridge now keeps Android 11 behavior and, on Android 9 H97A only, lets fullscreen display layout own sizing, verifies destination bounds and focuses the stack without the forbidden resizeTask call. Existing task/package/preview ownership checks and rollback remain. Release build and map transfer/anchor/release tests passed. Installed app and bridge. Authenticated same-path transfer returned Map stack moved to display 0; subsequent status MAP_DISPLAY=0 MAP_VISIBLE=1 MAP_FITTED=1 and screenshot map-fullscreen-fixed.png confirmed visible fullscreen Neshan. Physical card-tap roundtrip remains for owner confirmation (ADB input on this dual-display firmware does not reliably target display0).
Evidence under ../work/h97a-passenger-20261205/: map-fullscreen-build.log and map-fullscreen-fixed.png.


### H97A fullscreen right-edge clipping (2026-12-05)
Owner confirmed fullscreen transfer but saw a black right column. Window/frame and app buffers were correctly 1775x670 at (145,50); SurfaceFlinger showed inherited virtual-display container surfaces only 1742x1742. Live DisplayContent constructor sets mSurfaceSize=2*max(baseWidth,baseHeight); WindowContainer.onDisplayChanged does not resize those surfaces. Original preview 871x654 therefore clips the physical 1920-wide output after reparenting, despite MAP_FITTED=1.
LauncherEmbeddedMapSurface now gives H97A SDK28 previews sufficient initial extent for both physical displays, scaling virtual pixels and density together. On this car: 960x721 at176dpi instead of871x654 at160dpi, with unchanged card geometry/aspect and approximately21% more render pixels. Other firmware retains original sizing. Rebuilt/installed and restarted only Neshan to recreate the old containers. Same bridge card-to-center transfer succeeded; screenshot map-right-edge-fixed.png shows content through the right edge with no black column. No framework patch/reboot or global display change.
