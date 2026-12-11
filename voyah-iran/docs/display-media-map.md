# Display, music and navigation

- New page owns the existing display correction and steering-media controls. Their original preferences and controllers are unchanged.
- `display_media_map` preferences store musicPlayer, navigator, neshanDriving. Music choice is reserved for later functionality; wheel buttons still use the active media session.
- User app picker reuses the permissions app list and icon adapter. OEM player `com.qinggan.media` is added only when installed (OEM SceenLiftConstants.MEDIA_CONCATE).
- Neshan automation is independent of Raha, subscription-gated and restricted to display 0. Selecting another navigator or disabling its checkbox prevents clicks immediately.
- `neshan-access enable` is a bounded authenticated bridge operation. It appends the service without removing other accessibility services. Update **both APK and bridge with the installer**.

## Neshan evidence and behavior

Inspected Neshan 14.12.0.3 (70789), package `org.rajman.neshan.traffic.tehran.navigator`.
`vd0.k0.R` references `drivingActionExtendedFloatingActionButton`, click calls `ee0.i.g0()`, observed through `qh0.r0.J -> ph0.a.b -> MainActivity.K6`; GPS callback selects CAR and state 2 (free driving).
The automation clicks that exact visible, enabled accessibility node. It does not send an invented Intent, patch the APK, click coordinates, or change GPS/permissions automatically.
Driving controls `closeMaterialCardViewDrivingControl` / `closeImageViewDrivingControl` verify entry. An already active driving screen is left alone. No second click is attempted during the same foreground visit, even after a manual exit or failed verification.
A real transition to another launchable application re-arms the next visit. System overlays/keyboard do not re-arm it. Map loading is allowed 20 seconds; click verification 8 seconds. Transient dialogs are never dismissed automatically.

## Hardware verification still required

Accessibility exposure of the identified resource IDs must be tested on the installed Neshan version. Logcat tag `NeshanDriving` records foreground entry/exit, click acceptance, verification and timeout. Missing GPS or location permission may prompt Neshan instead of entering driving mode; resolve those in Neshan first.
Test first launch, manual exit with no reactivation, switching apps and reopening, already navigating, checkbox off, a different default navigator, subscription expiry, and passenger display isolation.

## Native free-driving entry, APK70799 — 2026-12-11

First tested on the headunit without rebuilding: MainActivity.o7() uses the stock
GPS-checking helper e0.p and its normal callback wc1.x2 -> MainActivity.C0. That
callback selects CAR and camera state2. A transient invocation moved the ordinary
map into free driving; before/invoked captures are in
../../../work/neshan-native-driving-20261211. No permission/GPS flag was forced.
The initial probe required casting findViewById's erased result to android.view.View;
that was a probe type error, not a missing entry method.

Signed catalog revision13 adds driving.nativeEntry.activityClass/method only to
the verified APK70799 profile. The client calls a fixed free-driving bridge command;
classes/methods never come from arbitrary command arguments. VIP authorization,
matching visible display, live activity, no active route, request expiry and existing
free-driving detection remain enforced. The stock entrypoint owns GPS dialogs.
Background discovery and a bounded acknowledgement do not block the launcher UI.
Unmatched older profiles retain their existing menu path, rather than receiving
an unverified obfuscated selector. Config is installed locally, not server-published.

Other automation inventory: return-to-route is native on70799; ad and survey
handling already execute in-process. Starting a selected voice route (Driving/Start)
and the free-driving follow control still use their existing UI actions pending
separate evidence; this change does not claim to make all Neshan flows native.
11 native-entry lifecycle tests, 36 recenter checks, bridge policy/lane tests and
signed release build passed.

Integrated-device verification: after removing transient probe injectors and
restarting only Neshan, the installed app requested native entry on display0.
At 17:50:05.701 the script reported invoked; at 17:50:06.181 the accessibility
observer confirmed free-driving controls. No menu click was used. The observer
is retained for verification and user preferences, not for performing native entry.
Log: ../../../work/neshan-native-driving-20261211/integrated.log.

### Native Follow and voice route controls (2026-12-11)

Neshan 14.14.0.4 / 70799 was tested on the connected H97X headunit before
integration. Direct dispatch of the existing `uz.b` listener on the selected
place's Driving card opened route preview. Dispatch of `cd0.i` on the Start
control, one second later, started guidance before Neshan's ten-second automatic
countdown. The first attempt was inconclusive because the countdown had already
started guidance; only the second paired invocation is counted as a test.
Free-driving Follow uses the live `fd1.e` callback (delegating to `fd1.i.I`), not
a heap-selected controller: eighteen retained controller instances were found.
The owner confirmed following/recentering with no synthetic touch or drag.

Signed profile revision 15 owns `driving.nativeActions`: resource IDs, optional
search scope, label, ancestor depth and exact listener class. The generic engine
calls Android OnClickListener.onClick on one visible, attached, enabled control;
it does not change stock preconditions. Driving searches only the action strip;
Follow/Start use direct ID lookup. A full-window traversal was rejected in the
live trial for exceeding the bounded lookup time. The scoped final Follow
implementation then returned `invoked` on-device.

Actions require a live VIP hook, fresh heartbeat, bounded deadline, matching
display. Follow additionally requires free-driving UI and no active navigation.
Route-start must allow an active internal route: Neshan sets that flag before
its Start countdown finishes. Exact visible control/label/listener matching owns
route-stage validity; an active flag is not completion evidence.
Voice route actions retain the explicit pending voice request and ordered
Driving/Start/Verify lifecycle. Accessibility observes state but does not click
these controls for 70799. Older signed profiles retain their previous path;
unverified native selectors are not copied to them. No production config upload
is part of this device trial. Test artifacts: `../work/neshan-native-actions-20261211`.

Integrated voice testing exposed two distinct pre-start states: routeActive is
already true while Start is visible, and guidance views can be visible even
before Start appears. Neither is completion evidence. Keep DRIVING → START →
VERIFY strictly ordered; do not advance START based only on route flags or early
guidance. Start invokes the exact configured live listener, then visible guidance
is verified. The speculative countdown-completion shortcut was removed.

Final installed-app verification at 18:14 on 2026-12-11: voice destination
dispatched at 18:14:03.628; native DRIVING invoked at 18:14:04.838; native START
invoked at 18:14:06.843; guidance verified at 18:14:07.943. Both callbacks ran
before the stock ten-second countdown. Owner confirmed the final behavior.
Integrated Follow was independently verified at 18:06:17.681. Release build,
bridge/config/route-progress unit checks and 60 JavaScript lifecycle checks
passed. Installed locally; no server publication or commit in this task.
