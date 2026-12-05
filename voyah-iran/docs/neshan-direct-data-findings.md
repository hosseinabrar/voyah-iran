# Implementation status: direct model hook added

2026-09-21: NeshanHookManager owns a separate private copy of the verified existing injector. Source script is deployment/neshan/direct-navigation.js, embedded in NeshanHookScript.kt so the bridge update carries the exact script. `neshan-direct enable/disable/status` is authenticated through BridgePolicy. Enabled state persists in the bridge directory; subscription expiry suspends it. Disabling or missing/new process clears owned display and detaches; restart reattaches with backoff.

Hook: o10.i.b(int,double,List), after original invocation. Reads l10.b at current index; computes max(0, step.a()-travelled), same formula as t10.d.a, and reads f()/g()/h()/i() for maneuver/road. m10.b.b(List) clears snapshot on route replacement. No original args/results changed. No UI, notifications, resource screenshots, heap scans or periodic reading of stale objects. One-second output carries true source age; 5-second stale source clears. Unknown/roundabout/arrival icons remain text-only rather than abusing LEFT/RIGHT modifiers. OEM icon values remain experimental.

The previous accessibility publisher was removed; accessibility is now solely for free-driving menu entry. Script captures typed values whether or not an Activity is visible, but only hardware testing can establish whether this Neshan callback continues in background. Logs must compare foreground and Home with an active route. If source events cease, move upstream; do not substitute stale polling.

Build/update: publish Windows installer normally and reinstall with it, because bridge code changed. Injector is already bundled for ROA; no extra download. Prepare-Payload rejects APKs missing the embedded direct hook marker. No release APK/publish was generated during implementation.

Validation: compileDebugKotlin; Node syntax check and mocked hook tests cover source age, exact distance, semantic modifier, route reset, invalid index, preserving original return/exception, disable, and embedded-script parity. Run `node deployment/neshan/direct-navigation.test.js` after editing script; keep embedded source synchronized. Test on real car still needed (attach permissions, current Neshan profile, background updates, OEM glyphs/icons).

Logs: VI/NeshanDirect (attach/profile/errors), VI/NeshanDirectData (actual source fields), VI/NeshanDirectRuntime (injector diagnostics), VI/NeshanClusterBridge (OEM dispatch). An ATTACHED/ready marker is not proof of received navigation data.

---

## Static research preceding implementation

# Neshan direct in-process navigation data (2026-09-21)

## Decision
No notification input, screenshots, OCR or silhouette classification for the target integration. The screenshot reader and its capability have been removed. Existing accessibility text publishing is legacy and is not the desired background solution.

APK inspected: Neshan 14.12.0.3 / 70789, org.rajman.neshan.traffic.tehran.navigator. Obfuscated names are version-specific. All findings below are static, not proof of runtime/background success.

## Confirmed data model
- l10.c = UpcomingStepInfo. a(): int distanceToStart; d()/e(): namePrefix/nameSuffix; c(): t10.k maneuverIcon; f(): destination flag.
- t10.k: b(): drawable resource ID; a(): maneuver icon index. Resources.getResourceEntryName(b()) identifies the actual selected asset; no screen pixels needed.
- t10.b.a(int, java.util.List, boolean): constructs UpcomingStepInfo from selected l10.b.
- l10.b = StepInfo. a(): distanceToStart; c(): route step index; f(): rx.h maneuver type; g(): rx.d modifier (LEFT/RIGHT/STRAIGHT etc); h()/i(): name prefix/suffix; j(): turn index. Prefer these semantic enum values to asset filenames when possible.
- t10.g.e(rx.h, Integer, rx.d, boolean) selects icon; c(rx.d) handles ordinary turns. Neshan icon indices are not OEM cluster icon indices: map explicitly.
- m10.b implements m10.a; h(int, double) updates current index/distance and feeds o10.g and o10.i, unless backing store l() blocks updates. c() returns list of StepInfo. b(List<rx.q>) sets/replaces route.
- u10.t.u(int,double) forwards to m10.a.h. u10.t.u2(int) constructs next-step model and updates StateFlow v10.d; H0() clears subscriptions. Therefore do not assume this UI consumer stays active in background.
- vl0.a is Android Auto state: c() currentStepRemainingDistance, l() StepInfoModel; hl0.b.c() name, b() drawable ID. jl0.i.a() builds Car App Trip/Step from these. Android Auto state alone may not be instantiated during standalone usage.

## Integration approach
Use read-only Java method hooks inside the Neshan process via the root injector already used in deployment/roa (Frida inject 16.7.19). Do not scan RAM or hardcode pointers: ART GC/ASLR can move objects. Call originals unchanged and collect immutable values after successful calls. Observe route changes/cancellation and process death, and clear cluster on loss of a fresh source.

First instrument m10.b.h/b and t10.b.a, with logs of actual step, distance, modifier, drawable entry name and update timestamp. Compare foreground versus Home/background while navigation stays active. If m10.b updates stop, move upstream to its navigation-engine producer rather than polling a frozen UI object. Do not refresh freshness merely by reading the same object periodically. This is the remaining research/runtime validation gate.

Root alone does not guarantee attach under every SELinux/ROM policy. Existing injector feasibility is encouraging, not runtime proof for Neshan. Scope attachment to the selected installed Neshan process, supported APK profile and user's cluster setting; keep no public network listener. Retain app subscription checks. A future bridge owner should publish at most once per second and own cleanup/watchdog.

CPU: reading existing typed objects at update points avoids continuous screen capture and heap scans. Attach and Java instrumentation have overhead; measure rather than promise zero load.

Persian cluster rendering is a separate issue: full Persian name was received and sent in the test, but tester saw digits/hyphen only. Latin fallback currently exists. Direct source data does not itself add missing cluster glyphs.

## 2026-09-21 09:14 Unicode transport correction
Hardware log neshan_nav3 shows `NeshanDirectData road=????? ???? ???????` before OEM dispatch; other Persian accessibility lines remain intact. Thus this instance is upstream of cluster rendering, most likely frida-inject console/locale conversion. Script now JSON-escapes every non-ASCII UTF-16 code unit before stdout; bridge JSONObject restores Unicode, then existing Latin fallback runs. Pipe decoding explicitly UTF-8. NeshanDirectText logs restored original and final Latin text. Node tests verify Persian survives an ASCII-only channel and surrogate pairs round-trip; embedded-script parity also passes. Actual vehicle confirmation remains needed. Full installer/bridge update required (script embedded in DEX); replacing APK alone will not refresh the running bridge.

## 2026-12-05 H97A Android 9: live route-to-cluster verification

On the connected f0506h H97A, SELinux Enforcing, Neshan 14.14.0.4 / 70799, the scoped `vi_neshan` injector successfully reported READY and captured real route data after restarting navigation while attached: **علامه طباطبایی جنوبی**, **157 m**, **TURN / RIGHT**. Source events refreshed during the stationary test. A bounded host probe forwarded those captured values through the authenticated existing BridgeServer `cluster-navigation show` route (Latin label `allameh tabatabaei`, verified right-turn icon 3). The owner visually confirmed the street, distance and right arrow displayed correctly and steadily. This proves extraction plus the actual OEM cluster output path, not autonomous production integration.

Evidence is under parent Voyah `work/h97a-passenger-20261205/neshan-policy/`: `vi.cil`, complete candidate policy, `live-hook.log`, `capture-hook.py`, `forward-live.py`, original OEM CIL inputs and original policy. Probe labels/maps are intentionally sample-specific and must not become production Neshan selectors. Existing signed APK-matched profile supplied the real hook contract.

Observed security requirements: dedicated root-owned 0700 injector at `/system/bin/vi-neshan-inject`, labeled `vi_neshan_exec`; `/data` nosuid prevents this domain transition. Add only the dedicated domain's ptrace/proc read permissions, read-only DAC capability, private memfd permissions and agent-local Unix socket/received-fd permissions. The private memfd needs `mlstrustedobject` because app MLS categories differ. Full OEM secilc compilation retained neverallow checks. No shell ptrace grant and no persistent permissive mode; runtime test itself stayed Enforcing. Temporary ADB root was restored to UID 2000 shell. The domain can inspect untrusted app processes, so production manager must still enforce exact package/PID/profile checks; do not describe it as kernel package-specific confinement.

Remaining integration gates:
- Current installed NeshanHookManager still uses the old OEM-su probe and reports shell context failure. It does NOT yet launch this scoped system binary automatically.
- EOF after `disable` leaves the native injector process alive; parent shell cannot signal the dedicated non-app domain under OEM neverallow rules. A scoped lifecycle/cleanup mechanism must be implemented rather than weakening global policy. Temporary test process was explicitly terminated after validation and cluster lease cleared.
- Vendor policy replacement reverted to the original after reboot; this is not a persistent installation solution. Live loading with `/system/bin/load_policy` works, but boot persistence and rollback must be completed and tested before installer integration.
- Starting capture after an already-running stationary route initially yielded active-route state with no sample; restarting the route while attached produced real typed data. Initial attachment/re-attachment must account for this without fabricating source freshness.
- Windows/macOS shared installer integration, automatic launch, restart recovery and cleanup remain to be verified. No release/build/commit performed for this policy experiment.

## 2026-12-05 H97A production integration and reboot validation

The temporary host forwarding probe has been replaced by NeshanHookManager's scoped supervisor path, only on Android 9 H97A. Hash/profile/subscription validation stays in force. `vi-neshan-run` is a root-only static ARM64 supervisor with fixed executable/script paths and target-package validation; stdin EOF, parent death and heartbeat timeout terminate/reap the native child. Controlled termination was tested under Enforcing: both old processes disappeared and the manager automatically attached with new PIDs.

Shared `deployment/install-bridge.sh` now embeds the verified supervisor and additional CIL, generated from `deployment/neshan/h97a/`. The Windows installer, macOS installer and standalone PowerShell installer all use this same script. The shared .NET installer timeout is 360 seconds to cover OEM neverallow validation; its build passed on macOS (not a Windows runtime test). Policy changes are H97A/firmware-hash gated, retain original `.vi-old` files and an immediate rollback copy, and restore Enforcing after the bounded protected-write transaction. No vendor firmware file, verity configuration or persistent permissive mode was changed.

Persistence was verified by an actual headunit reboot: boot ID changed from `3b733380-7745-4736-9b87-0c07d48f9eb7` to `e59b722a-37e5-43e3-8f96-e7401c50dc03`; platform CIL and cache-discriminator hashes persisted, both private executables had `vi_neshan_exec` labels, bridge started automatically, and authenticated status returned ATTACHED. ADB remained UID 2000 shell and SELinux Enforcing. After starting a route, the owner confirmed correct name, distance and arrow on the cluster from the app itself, without a host forwarding process. The previous missing initial sample did not require a fake/stale fallback: fresh route callbacks supplied the data.

The deployed JavaScript source was synchronized with the existing embedded script (route epoch, survey restoration and recenter handling were already embedded). Its route/source-age, original-result/error preservation, watchdog, Unicode and lifecycle harness passes. Release APK build and shared installer core build pass. The native supervisor also rejects invalid targets and supports cleanup after atomic executable replacement. Final native refinements only harden SIGCHLD/reaping and deleted-inode cleanup; policy/boot path is unchanged.

An independent Neshan SettingsActivity crash was observed during testing (`l50.d.c`, ArrayIndexOutOfBounds length=3 index=3). Route reconnection recovered automatically; this settings-screen fault has not been diagnosed and must not be attributed to the hook without a controlled comparison.


### H97A map card: free-driving recovery and producer dimensions (2026-12-05)

- Live device had saved `neshanDriving=true` and Neshan selected, but its accessibility service was missing from enabled services. Enabling the existing bridge `neshan-access enable` immediately clicked the signed-profile menu and confirmed free driving.
- Navigation provisioning now attempts accessibility even if cluster provisioning fails. The visible card retries missing automation service at most once per 15 seconds, respecting existing preferences and VIP entitlement. Live deliberate removal of only this service recovered automatically in 14 seconds and re-entered free driving.
- Card layout 871x654 used a 960x721 virtual display at 176 dpi (existing H97A fullscreen-container workaround). A larger virtual frame on the smaller native producer cropped the bottom/right. Fixed-size SurfaceView scaling also produced corrupt margins on the OEM compositor and was rejected. Create the task at the larger extent, then resize the virtual display to native card pixels at 160 dpi after transfer readiness; retain the initial task-container ceiling for fullscreen. Parked ImageReader follows actual render dimensions.
- During repeated task/display replacement, OEM finishActivity threw a remote NullPointerException from moveHomeStackTaskToTop after a virtual display was already removed. Anchor removal now catches/logs the remote failure; DESTROY_CONTENT_ON_REMOVAL remains responsible for task cleanup.
- Evidence/build logs: Voyah archive `work/h97a-passenger-20261205/card-driving-*.png`, `card-fit-*.png`, `card-driving-build.log`, `card-fit-build.log`.

- Final native-size card verified on vehicle: full right controls and bottom free-driving bar visible, vehicle arrow horizontally centered, no corrupt border. Transfer to physical display 0 also filled the complete 1775x670 app area without the prior right black strip. Captures: `map-fullscreen-final.png` (free-driving card), `map-fullscreen-verified.png` (physical fullscreen).


### H97A cluster bitmap proof — 2026-12-05

- Live ROM exposes `qg.display_manager` / `IDisplayManagerService`; physical Android display 2 (`local:6`, 1920×720) is the Pateo Presentation target.
- OEM Pateo renders both navigation and music views. `syncReadyTypeState(0,1)` changes CanBus `isNaviReady` to true; readiness alone leaves the cluster waiting for a rendered view.
- One-off ordinary Activity on display 2, followed by OEM `pushNaivByNavi(11,0)` and `notifyViewTypeState(11,1,0)`, produced visible “DISPLAY TEST 1” in the navigation region, confirmed by the owner. This proves a bitmap path, not production integration or music metadata success.
- Critical conflict: current H97A TBT ownership calls `am force-stop com.pateonavi.naviapp`. Logs at 16:13:09 show observer death calling `sendIPKNavideath` and resetting `isNaviReady=false`. The previous TBT workaround must be coordinated/replaced before enabling persistent map/music imagery; do not merely add a permanent readiness spam loop.
- Initial music Binder test and view type 15 did not produce visible music. No production cluster-image change has been made from these tests.
- Probe source and logs: `../work/h97a-passenger-20261205/cluster-display-probe/` under the Voyah archive root (sibling of this repository); `handshake.log` captures OEM request/response and the TBT force-stop conflict. At owner request, the last probe has no automatic 45-second dismissal. Cleanup: force-stop `com.abrar.clusterprobe` and request `pushNaivByNavi(10,0)` via the OEM display manager.


### H97A music-page integration — vehicle-confirmed 2026-12-05

Owner policy: **both map imagery and music use the cluster music page, exactly as X/C**. H97A's independent navigation page is not used. Initial navigation-page probe was only diagnostic and was withdrawn.

Confirmed music-page contract: register `IDisplayStateCallback`; `onMusicDisplayState(1,mode,theme)` requests music; after actual output exists, acknowledge `notifyViewTypeState(15,1,0)`. Keep `syncReadyTypeState(0,1)` readiness. Do not send `pushNaivByNavi(11,0)` from production. Theme comes from CAN `DFVehicleState.IPK_THEM_MODE`, not the callback's third argument (observed callback 1 while the actual theme was 2).

Implemented `H97aClusterBridge` and `H97aClusterDisplay`. The root bridge registers OEM callbacks and leases acknowledgement for 3.5 seconds, gated by the existing subscription session. The app creates a native `Presentation` on physical display 2 (`local:6`), never an application-overlay window. This ROM routes APPLICATION_OVERLAY to display 0 even when constructed as a Presentation; that failed trial was immediately stopped and corrected. The existing card EGL relay supplies map pixels, with the existing selector, VIP checks, calibration and fullscreen/card policy; there is no second map instance or screenshot loop. Modern X/C adapters remain on their prior path.

Pateo supplies OEM music layout resources. They are loaded through an independent resource/class loader, not `createPackageContext(CONTEXT_INCLUDE_CODE)`: the latter can register a process dependency and couple Voyah Iran's lifecycle to force-stopping Pateo. While the H97A output lease is live, stock Pateo is stopped to prevent it taking over the physical output; its observer death readiness reset is recovered after that event (not a permanent readiness spam loop). The existing TBT stop path notifies the same recovery handler.

On-device results, owner confirmed:
- A persistent “DISPLAY TEST 1” was visible on **music** page.
- After APK and bridge update, real playing music was visible from the app. Owner explicitly deferred music positioning adjustment.
- The live Neshan card feed was visible on the same music page; owner confirmed **Neshan position is already correct**. Preserve its current geometry.
- Probe was stopped; production output runs in the app. Music-page production callback does not have the probe's 45-second timeout. Screenshots retained under `work/h97a-passenger-20261205/` in the Voyah archive root: `cluster-native-map-active.png`, `cluster-native-current.png`.
- The existing cluster-map checkbox was enabled on this vehicle for the authorized test; both map/music controls are available for H97A. Geometry work remaining is music only. Reboot/page-switch/theme/entitlement lifecycle verification is distinct from the confirmed live map/music rendering above.


### H97A music positioning correction — 2026-12-05

Replaced the provisional 550×506 music box at (0,154) with the exact output-pixel bounds from Pateo `MediaControl.setLeftMargin(theme)`:

| Theme | Left | Top | Width | Height |
| --- | ---: | ---: | ---: | ---: |
| 1 / simple | 66 | 200 | 574 | 464 |
| 2 / classic | 129 | 207 | 466 | 466 |
| 4 / white | 65 | 154 | 477 | 506 |

Only the music view layout parameters change. The map TextureView, its 1920×720 producer, EGL relay and `ClusterMapCalibration` remain untouched; the owner explicitly approved Neshan placement and required preserving it.

### H97A cold-boot cluster session prerequisite — 2026-12-05

After reboot, map pixels were present on physical output `local:6` (ADB screencap display 6, Android display 2), but the cluster stayed at loading/communication failure. Repeating navigation readiness, music readiness (appType 2) and frame acknowledgement (15,1,0) did not recover it. CAN logs explicitly rejected `processEhuInitStatus` with `isUserLogin=false` / `user is NOT login!!!`; subsequent music-page changes did not produce fresh callbacks.

The OEM `DongfengCanBusComponentImpl$6` QGBus handler consumes `com.qinggan.account.logined` and calls the local IpkSyncComponent `setLoginStatus(true)` plus `processThreeAreaByLogout(true)`. The bus dispatcher honors `QGBusEvent.mDestination`: a non-null destination sends only to that subscriber; `setSticky(false)` does not retain the event. A bounded standalone probe sent this event specifically to `com.qinggan.canbus.service`. CAN then logged the accepted local session and fresh ICM exchange, and the owner confirmed the image returned. The probe APK was uninstalled. No account credentials, global login setting, firmware or SELinux policy were changed.

Production `H97aClusterSession` sends that explicitly addressed, nonsticky event once per live root-display/CAN service session, only from the entitled output owner. It binds through the actual app context (standalone root app_process cannot bind an application service), unbinds after sending or after a five-second timeout, and retries failed binding at most every three seconds. The root response supplies a new opaque session identifier if either OEM binder is recreated, including after reboot. Rendering geometry is unchanged. The local CAN display flag is volatile until the OEM process restarts; it is not an account login and does not replace the app's output/subscription lease.

Launcher startup was separately fixed: Android 9 rejects `--activity-new-task`, so launch flags use numeric `-f`. Startup now waits for `sys.boot_completed` and confirms the real launcher remains visible for three seconds before saving the boot as handled. Owner confirmed automatic startup on both displays after reboot.

Owner confirmed map/music output recovered automatically after the final reboot with the local-session fix installed. A separate report then followed: weather did not load after that reboot. This weather report remains open; no causal link to the cluster or startup changes has been established and no weather-data fix was applied in that follow-up.
