# Passenger navigation bar repair — 2026-09-23

Scope: bridge launcher injection only; center behavior and services.jar bounds unchanged.

OEM source: LauncherModel.handleUpdateSecondNavigationBar compares supplied activity literally to AppUtils.getTopAppInfo(context,1,4); NavigationBarController.dismiss can also run directly (e.g. display movement). The former hook alone does not cover every hide path, and previous refresh skipped an unchanged component without checking real bar geometry.

Repair:
- Prefer OEM passenger top-app API, retain ActivityManager fallback.
- Pass empty activity to the OEM handler, retaining its foreground-package check.
- Guard direct dismiss only for screen 1, acknowledged enabled policy and a current eligible foreground app. Preserve release, screen moves, OEM apps and all center behavior.
- Once per second inspect actual attachment/x position even with unchanged app. Restore only if missing/offscreen; do not interrupt a running animation or display move.
- Keep original hide intent for disabling the checkbox.

29 Node checks exercise the actual injected source, including omitted passenger task, direct hide, stale hidden frame, display moves, release, OEM camera, disabled policy and center isolation. Hardware still needs validation. Publish/install bridge update; an APK-only update does not replace the running root bridge. Existing framework patch need not change.
Logs: VI_NAV_PASSENGER_KEEP, VI_NAV_PASSENGER_RECOVER, VI_NAV_PASSENGER_TOP_ERROR and VI_NAV_PASSENGER_GUARD_ERROR/UNAVAILABLE through VI/Navigation.

## Passenger app drawer (2026-09-23)
Default-on independent setting: `voyah_iran_passenger_apps`; bounded bridge operation `passenger-apps enable|disable`.
Hooks NavigationBarSecond.initAllAppShow temporarily override visibility while preserving the OEM boolean; checkbox changes restore native layout within one second. Only its all-app button opens BaseApplication.expandAllApp(1), which uses AppUtils.openAllApp and the factory passenger AllAppActivity/display-1 launch path.
AllAppDataManager.getAllApps(1) returns a copy of the original list plus launchable user apps from the center list, deduplicated by package. Screen 0 and native lists remain untouched. No APK modification or vehicle-model spoofing.
Test: `node tools/tests/passenger-drawer-test.cjs`; Kotlin release compilation passed. Hardware validation pending: icon visibility, launching Myket/music directly on display 1, and toggle restoration. Install with the updated installer/bridge; an APK-only update does not refresh the running bridge script. Log prefix: VI_PASSENGER_APPS.

## Independent passenger button (2026-09-24; supersedes initial button hooks)
PassengerDrawerScript is appended independently to the launcher injector. It enumerates attached WindowManagerGlobal.mViews on the UI thread once per second (no heap scan), restricted to display 1, narrow navigation windows with passenger-navigation class or home resource evidence. It creates one tagged ImageButton in a free vertical slot of the FrameLayout, draws its own grid icon, and launches the factory passenger AllAppActivity with explicit display 1. Existing native all-app icons are hidden. Disabled means remove our button AND hide the native icon, per user request. Center windows are not modified. No isShowScreenAllApp/initAllAppShow/onClick dependencies remain. List enrichment is independent, and still uses OEM AllAppDataManager. Thus this is independent of native visibility conditions, not a promise of compatibility with every possible launcher/list implementation.
Logs: VI_PASSENGER_APPS_UI shown/waiting-passenger-bar/no-free-slot/unsupported-container plus CLICK_ERROR. If no safe space is found the button is not drawn over existing controls. UI repair tests use the actual update function: missing/native hidden/native reappearing, no duplicates, checkbox off, no safe slot. Physical layout and unknown tester firmware need vehicle testing. Requires updated installer/root bridge, no APK patch or server config change.

## Button construction failure (tester log 2026-09-24 15:26)
VI_PASSENGER_APPS_UI_ERROR identifies setContentDescription(CharSequence) argument mismatch, while UI disabled confirms checkbox delivery. Use explicit java.lang.String wrappers for content description and tag/findViewWithTag(Object), and cast generic findViewWithTag result to View. Constructor regression test now executes actual makeButton with Java argument checks rather than stubbing that function. Hardware confirmation still pending; update root bridge through installer.

## H97A Android 9 — passenger bar after ordinary app transfer (2026-12-05)

The tested OTA7 H97A launcher owns `SecondScreenNavigationBar` (145 × 720,
window type 2110). An ordinary Neshan activity on display 1 did not create this
window. This was not an immersive-mode setting. Its factory method is
`LauncherModel.updateSecondNavigationBar`, not the C script's
`handleUpdateSecondNavigationBar`.

Verified factory IPC: bind `com.qinggan.QGBus.QGBusService` in package
`com.qinggan.QGBus` from a real Android application context, send Messenger
message `what=3`, with `obj` Bundle containing Parcelable `event` from the
installed launcher's `com.qinggan.bus.QGBusEvent`. Event type
`navigation_bar_visibility`, data `package=<passenger app>`, `activity=""`,
`extra_navigation_bar_visible_type=3`, `visible=true`. The launcher verifies
the actual passenger top package and handles screen-move/animation deferral.
A synthetic root app_process context cannot bind this service on this ROM
(`Unable to find app for caller`), so do not route this through the root bridge.

Live result: factory bar visible, surface drawn on display 1; owner confirmed
Home exits Neshan successfully. SELinux remained Enforcing. Temporary diagnostic
APK and device probe files removed. Evidence is under the external Voyah work
folder `work/h97a-passenger-20261205/passenger-bar-restored.png`.

`H97aPassengerNavigation` now subscribes to OEM top-activity broadcasts in the
application process. Only SDK28 H97A, display 1, ordinary installed user apps
qualify. Factory apps/camera/home retain OEM policy. Pending requests are
invalidated by newer foreground events; service binding has a 3-second timeout
and is released after delivery. No global immersive setting, launcher patch,
process injection or SELinux weakening is needed. Android Kotlin compilation
passed. The integrated APK has not been built/installed in this step; live
validation above exercised the same event using a temporary diagnostic app.

Follow-up device validation: signed release 3.0.3 (versionCode 24) installed as
an in-place update with the existing release key; bridge APK updated atomically
and its init-managed process restarted without reboot. Factory launcher logs
confirmed automatic passenger-only visibility events for Neshan at 11:54:07 and
11:54:31 device time, with an empty activity selector and visible=true. The bar
surface was visible on display 1; SELinux remained Enforcing. Retained app data
and bridge credential. ADB streaming install was slow; push plus local
`pm install -r -S <size> < staged.apk` completed without changing SELinux labels
or requiring the package manager to read shell_data_file by pathname.

### H97A passenger Home fullscreen

The app now sends `visible=false` for the exact passenger Home component on
display 1, and `visible=true` for ordinary user activities (including our settings).
The exact activity selector prevents a delayed hide request from hiding the bar
above another activity in our package. OEM factory apps retain their own policy.

Hiding the bar alone left the old 145px inset. The installed framework was an
older supported helper (SHA256 9217af3f98d2ad095887a4ba9c8f4013eb3255af34b31df7dbecfdba6ee02dee).
The current Android9 patcher already contains the passenger-Home-only `leftInset=0`
exception. Verified upgrade produced SHA256
27104fee699cee251e5801ac1c27c4e6ff9c1153e06b1af7af839f9aad53e791,
with all 4718 classes compared. Deployed with the standard verified framework
installer and its rollback backup. Owner authorized the stationary head-unit
reboot. Fullscreen requires this framework update as well as the app update;
an APK-only upgrade of this older installation is insufficient.

### H97A passenger Home routing

The display-1 foreground event for the exact OEM
`com.qinggan.secondlauncher.activity.SecondMainActivity` now opens our passenger
Home after a 100ms deferral only while the launcher preference and VIP entitlement
remain enabled. Any newer foreground event cancels the pending launch, including
camera/navigation to a different app. OEM AllAppActivity is routed separately to our passenger app list; other
factory pages are not redirected. Disabled launcher keeps the original Home.

Signed APK installed and verified on vehicle: opened Via on display 1, brought
OEM SecondMainActivity forward, and observed automatic transition to
PassengerLauncherActivity. Screenshot `work/h97a-passenger-20261205/home-return.png`
confirms the updated framework now fills the former left margin and hides the
OEM sidebar. This test used the OEM Home activity destination; physical Home
button interaction remains for the owner's immediate check.

### H97A All Apps routing and catalog

On Android 9 H97A, LauncherAppsCache uses H97aLauncherCatalog for the supported
factory entries and applies the same LauncherAppsPolicy as X/C. Factory labels
and artwork come from the installed OEM launcher's resources, mapped from
AppUtils.generateApp; the package manager's system-app placeholder icons are
not used. Ordinary installed apps retain the original non-system/non-updated-
system filter. Do not include all system CATEGORY_LAUNCHER activities: it leaks
factory-hidden service/folder children into the approved list. X/C injection
behavior is unchanged.

H97A Camera and DVR use the OEM CameraService with launcher_app=true,
dest_display_id, and in_type=Camera/DVR. AC and Seat preserve SHOW_AIR/SHOW_SEAT
actions rather than collapsing both into the shared activity's default page.
Factory entries do not expose the user-app edit/uninstall menu.

The central factory All Apps accessibility action opens LauncherAppsActivity
when our launcher and VIP are enabled. The exact passenger OEM AllAppActivity
foreground event opens PassengerAppsActivity with the same entitlement and
foreground-generation checks as Home. Disabled launcher keeps its fallback.

Signed release installed in place on the connected H97A. Both lists rendered
with installed apps. Tapping the central factory All Apps button returned to
LauncherAppsActivity. Starting the OEM passenger AllAppActivity resulted in
PassengerAppsActivity on display 1. Captures: apps-center.png and
apps-passenger.png under work/h97a-passenger-20261205. Physical passenger
button interaction remains for the owner's check. No SELinux relaxation.

Follow-up filter/artwork correction: observed both displays with factory icons
instead of Android placeholders and no CloudApp, HiCar, FreeBaike, calendar,
internal test activities or service-folder children. Screenshots are
catalog-fixed-center.png and catalog-fixed-passenger.png in the same work folder.
A native SIGSEGV occurred during the first post-install app startup (pool thread,
then SoundPoolThread); reopening both lists succeeded. Keep this separate from
catalog correctness and retain the crash evidence for H97A startup follow-up.

Final verification: approved-apps-main.png and approved-apps-passenger.png show
the complete filtered catalog with stock artwork. Owner confirmed the passenger
first row is fully visible. The image-viewing tool displayed repeated regions
as blank; PNG pixel comparison confirms the first-row content is identical and
nonempty in both captures. Do not treat this as a device rendering defect or
disable detached tile preparation. Policy, icon and tile unit tests passed.

### H97A Home latency

Home clicks now use the same accessibility event path as the fast drawer.
The verified H97A screen_up_home_icon is central Home only (on passenger it is
Navigation); screen_down_home_icon is passenger Home. Both reuse their existing
singleTask activity immediately, with NO_ANIMATION, gated by launcher preference
and VIP. Removed the central 250ms delayed callback. Passenger foreground-event
fallback is retained for non-click entry, without its former 100ms Home delay;
AllAppActivity retains its existing drawer behavior and generation cancellation.

Signed release installed in place. Central physical-coordinate click recorded
OEM Home START at 12:42:42.656 and our Home START at 12:42:42.702 (46ms request
interval); our existing Home resumed on display 0 and passenger remained on 1.
This measures routing, not end-to-end frame latency. Owner passenger-button
check requested because Android 9 input tap does not select display 1.

Owner confirmed both Home buttons are now fast. Central All Apps still exposed
the factory page; removed its remaining 250ms fallback timer on H97A and applied
NO_ANIMATION to the H97A drawer start as well. X/C timing is preserved.

Installed and checked central All Apps: OEM START at 12:45:00.040, own drawer
START at 12:45:00.064 (24ms request interval). LauncherAppsActivity resumed on
display 0; passenger Home stayed on display 1.

### Repeated Home entrance

H97A Home uses a short factory-Home round trip even when our Home is already
visible. LauncherEntrance now preserves the presented frame through the exact
OEM Home destination on that display. Cold entry and real app/drawer departures
still arm the usual animation. Non-H97A behavior is unchanged. Android 9 lifecycle
regression test exercises three repeated OEM-Home hops and a real app departure;
policy and entrance tests pass (10 tests). Signed release installed. Repeated
central Home taps retain the existing activity/task; passenger stays on its Home.

### Consecutive drawer clicks

H97A must not debounce the OEM drawer event: the OEM has already opened its
page on every click, so dropping our redirect within 1000ms leaves OEM UI in
front. Respond to every click and reuse the singleTask custom drawer with
CLEAR_TOP instead of MULTIPLE_TASK. Passenger drawer continuity recognizes its
exact OEM AllAppActivity, while passenger Home still recognizes SecondMainActivity.

Installed release and sent six consecutive central drawer taps ~0.5s apart.
All six OEM START requests had corresponding custom drawer START requests
24–36ms later, and display 0 ended on the same custom drawer task (8410).
Passenger Home remained on display 1. Entrance/policy regression tests passed.
