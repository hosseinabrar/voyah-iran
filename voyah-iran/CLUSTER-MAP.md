# Launcher map in the cluster media panel

The VIP launcher child setting is off by default. Saved settings survive entitlement loss.
The selected default map must remain on the launcher's existing virtual display. Card and
cluster share a single SurfaceTexture through an EGL relay, with no second map instance,
PixelCopy loop, CPU image conversion, or second map virtual display. The existing one-off
PixelCopy readiness check for card transfers is unchanged.

The card receives the full frame. The cluster output samples the same frame with independent
map translation/scale, then multiplies its alpha by the grayscale mask. RGB is premultiplied
by the same alpha. Outside the mask is transparent. The asset `cluster_map_mask_11.png` is
an unchanged copy of test asset `cluster_mask_11.png` (the penultimate user mask).

`ClusterMapCalibration.kt` contains independent Speedy Dash and Minimal presets. Initial
values match the test app: panel 490x506 at (90,154), offsets 0, scales 1 (100%). Offsets are
pixels in the 1920x720 output; positive X/Y means right/down. Map scale affects only the
map, mask scale only the mask, both around the panel center. The source dimensions are
the actual launcher card dimensions. Calibrate the two theme presets using the test app.

Starting a card-to-fullscreen transfer or a passenger transfer notification immediately
releases the cluster presentation. Existing task status monitoring catches external moves.
When HOME is covered, a relay already in use continues draining the same source display;
a background ownership check releases it if the map leaves. Disabling the option, disabling
the launcher, or losing VIP also releases it. The bridge expires missing app heartbeats
after 3.5 seconds. The cluster window rejects default/passenger displays and stale sessions.

The OEM MEDIA/ MEDIA_SMALL presentation API matches the cluster test app. While leased,
the custom music adapter is suspended; on release it resumes its latest valid music frame.
Factory music handling and the music checkbox retain their existing behavior. No persistent
cluster page configuration is changed.

Vehicle verification: simultaneous card/cluster orientation and mask, every theme,
switching cluster pages, fullscreen transfers to either display, return to card, setting
off/on, and music restoration. Shader/EGL and OEM firmware behavior require a vehicle test.


### Map transfer isolation and UI stall — 2026-12-11

On the connected X/build659 headunit, an ART sampling profile identified a
1,224 ms synchronous accessibility-tree query in NeshanDrivingService on Main
while moving an active route out of the card. This delayed continuation of the
already-completed destination check; it was not a CAN acknowledgement wait.
Accessibility inspection now uses a dedicated serial HandlerThread with coalesced
events and lifecycle cleanup. Cross-thread route state is published explicitly;
the startup observation gate has short synchronized reads/writes.

Bridge intake/authentication is separate from execution. Display transfers have
their own bounded workers and mutation lock (shared with app-drawer/screen-swap
operations that really touch display focus). Recenter has another execution lane;
its reply wait no longer owns the general vehicle lock or hook supervisor monitor.
The map monitor does not hold the transfer mutex across polling/provisioning or
recenter; generation checks discard status replies from before a new transfer.

Final owner correction: reveal on visible destination ownership and MAP_FITTED
only. Fresh-frame dumpsys, PixelCopy and the 300 ms stability wait are no longer
on the reveal path: they caused an unwanted multi-second black cover. The cover
still precedes the move and retains its 350 ms fade. Drag/recenter run independently
after returning to the card and never gate reveal. No unrelated command queue is
awaited by this path.

Validation: signed release installed in place; bridge APK updated atomically and
service restarted without a headunit reboot or clearing app data. Three card to
fullscreen moves with the existing active route: command 206/117/104 ms; geometry
check 25/11/11 ms; Main continuation 25/37/82 ms from check start (additional
Main delay approximately 0/26/71 ms, previously approximately 1,190 ms).
Two return-to-card cycles confirmed drag and applied recenter; route retained.
Post-fix sampling located long accessibility queries on NeshanAccessibility,
with no >150 ms NeshanDrivingService calls on Main in that capture. This does not
promise zero OS/rendering latency or establish moving-vehicle performance.
Unit tests cover a fully occupied generic command pool/queue while transfer and
recenter still execute, plus existing retry and navigation state tests.
Evidence: ../work/map-fullscreen-20261211 (before/after ART traces, transfer logs,
screenshots and build/test logs). No CAN test commands were used.

Follow-up intermittent cover race: the fullscreen path previously queried task
status before adding the overlay, and the card return relied only on HOME canvas
painting over a separate SurfaceView. Both destinations now get an independent
opaque overlay before the task query/move, with card bounds taken from its screen
location. On hardware-accelerated Android 10+, readiness of the COVER uses a
frame-commit callback (older versions retain the draw/vsync fallback). This is not
a map-frame readiness gate: map reveal still uses destination geometry only.
Build validation does not establish that the intermittent vehicle artifact is
fully eliminated; repeated physical transfers remain the acceptance check.

Cover callback correction: registering frame-commit inside onDraw missed the
current traversal and timed out, blocking Show Map. Registration now occurs in
onPreDraw. Installed signed build: cover drawn=true; fullscreen transfer 159 ms,
geometry confirmation 11 ms. Returning HOME displayed the active route in the
card (show-fixed.png). This verifies recovery, not exhaustive intermittent-flicker
coverage.

Owner-requested minimum cover duration: both card and fullscreen now remain
black for at least 1,500 ms from confirmed cover drawing. Transfer runs under
the cover; a coroutine delay waits out the remainder before geometry checks.
The 350 ms fade remains, and drag/recenter still do not gate reveal.

Owner confirmed the 1,500 ms cover fixes the visible transition. Minimum reduced
to 1,000 ms for the next physical comparison; geometry gate and fade unchanged.

Final owner choice: restore the minimum cover to 1,500 ms in source. The latest
on-device trial remains the 1,000 ms APK until the next build/install.
