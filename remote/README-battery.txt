VI Remote battery page — 2026-11-17

Implemented: selectable vehicle/battery tabs, refresh-on-entry, shared two-arrow PNG
refresh/loading icon, Persian labels / ASCII numbers, battery summary, limit slider,
schedule dialog, health and 12V cards. No generated concept numbers in production.
Collector accepts inspected X/C/VT schema hashes; X signal suffixes are normalized.

Source audit (paths relative to parent Voyah directory):
Car Versions/voyah h97x/system/priv-app/VehicleSetting-release-signed/VehicleSetting-release-signed.apk
SHA256: b61e44456bdf15039fcde5c2ab070e640eef37a788d0e11b2520b2a90abf47b6
Decoded source: work/launcher-control-oem-x/smali_classes2/com/qinggan/
- app/vehiclesetting/databinding/FragmentChargeBindingImpl.smali:
  AC state==3 OR DC state==3 OR BMS state==9 disables schedule controls
  (lines 1759-1800, 2558-2580, 2870-2920, 3010-3130, 3580-3615).
- app/vehiclesetting/fragments/charge/ChargeFragment.smali:
  MAX_CHARGE_SOC_SET and HUM_CHARGEMODE writes temporarily disable the
  limit slider and schedule controls; callbacks re-enable after 2500 ms.
  No permanent charging inhibition of the limit slider was located here.
- aapt2 dump xmltree, res/layout/fragment_charge.xml line 246:
  charge target start_value=60, end_value=100, step=5.
- Schedule mode: HUM_CHARGEMODE=2 scheduled, =1 immediate.
These findings do NOT prove the live TBox has the same write API.

Current policy (owner clarification 2026-11-25): use OEM rules, not the older
conservative connected/charging/complete product restrictions. See final audit below.

Native dispatch integration — 2026-11-17:
Encrypted battery-command -> agent entitlement/replay/state gates -> JSON stdin
of vns-battery -> installed OEM libvns VnsProxy.vnsSendCanData -> CAN 0x7e.
This is the charging-settings CAN API, not the BCM remote-auth command path.
The general remoteControl handler inspected in cached X only queues 0x58/0xa8;
using it for 0x7e would yield a misleading receipt. No BCM auth is bypassed.
The installed libvns/libhcore pair is preferred. If absent, the installer unpacks
24 vendor/Boost dependencies from the owner-confirmed mpu.zip into the app's
private native/lib directory. No factory file, MCU or radio service is replaced.
A read-only VNS session/symbol probe runs during installation and service start.
Unknown library hashes fail the probe, rather than guessing native ABI layouts.
The fallback package is recreated by native/package-battery-runtime.py from the
verified private extraction under parent work/tbox-x-remote-runtime-20261117.
Both Mac/Windows installers use the same installer core and device scripts.

Native ABI evidence: archived libvns DWARF __can_data__ size24, header size16,
fields id@0 time@4 millisecond@8 channel(uint16)@12 length(uint16)@14 data*@16.
SendCanData disassembly returns the serializer's error code (zero on submission).
X and archived library exports/disassembly inspected; the native transport has
NOT been executed on a vehicle in this implementation turn.
Charging frame positions come from the matching X/C can-in.xml. Hour encoding
1..12 plus half-day follows HU ChargeFragment.twentyFourHourTime (12AM=00).
Changing limit preserves current limit/form/schedule; changing schedule preserves
SOC/current/form. Missing or stale settings block submission instead of defaulting
the AC current to 5A. Noncharging controls in the same CAN frame remain zero.
The charge-settings validity/acceptance and physical effect still need the owner's
vehicle test. Native submission returns accepted, never confirmed. No synthetic
settings are written into the telemetry snapshot. Real BMS/IVI feedback drives UI.
Native command timeout is6s, below the8s phone timeout; no automatic command retry.

Read mappings added from work/tbox-russian-x-c-auth-audit/C/etc/vns/dbc/can-in.xml:
bms_vPackBms -> batteryVoltage; bms_iPack -> batteryCurrent (signed as decoded);
bms_packTempAvg -> batteryTemperature; bms_SOH -> batteryHealth;
bms_maxChargeSOC -> chargeLimit; bcm_ebs_U_BATT -> auxVoltage;
bcm_12VBatterySOC -> auxSOC. OEM XML factor/offset are already applied by decoder.
Unverified power direction / remaining-time units / schedule feedback are NOT
invented or derived from TBOX/IVI request echoes. UI displays dashes until supplied
by a verified collector profile. No extra wake/actuation during these local tests.

Validation:
Go telemetry-agent / collector / crypto tests; JS policy tests; browser encrypted
snapshot rendering, charging/unsupported disabled controls, navigation and bottom
layout. Screenshots use explicit test fixtures, not connected-vehicle measurements.
Rebuilt Linux ARM64 agent/collector, macOS ARM64/AMD64 and Windows AMD64 installers,
server and PWA staging output. Payload checksums verified. No deployment, device
installation or live actuator test performed in this turn.

2026-11-25 — Battery UI polish and failed-command audit (NOT a vehicle fix claim).
Header now padding-top20 vs48, same top band as shared online indicator; panels remain in document flow and move up. No blue cell state: <=25% red, >25% green, unknown/zero no filled cells. Neutral grayscale shell. Bolt visible only chargeConnected && charging, static; only highest filled cell pulses. Charge-complete and regeneration do not pulse/show bolt. Same connected guard applied to limit eligibility on browser/agent.
Schedule dialog reuses numberWheel and climate action/heading styles, four independent bounded00..23/00..59 wheels for start/end. RTL groups, LTR time inside each group. Set sends existing battery-command contract, cancel sends nothing. Browser seven-scenario checks passed, wheel boundary payload00:59->23:00 verified. No build/install/deploy; actual charging commands NOT tested.
Command audit: executeBattery still requires fresh chargeLimit,chargeScheduled,chargeCurrentLimit,chargeForm, plus times when preserving a schedule. Those include IVI request signals, so their absence/age can block even with fresh battery SOC. vns-battery.py sends a SINGLE0x7e frame via vnsSendCanData and returns accepted on serializer zero. It does not update reservecontrol persistent config or arm its RTC. Therefore native receipt is not vehicle acceptance. Added detailed missing-field/age/frame/helper failure logs; did not blindly relax guards or replace missing values with defaults.
VT-C archive reservecontrol parseRemoteControlCmd0x27c58 decodes OEM request: action1 creates MessageAppSetImmediateCharge, action2 MessageAppSetTimingCharge,0x11 stop,0x12 cancel; application runtime includes ConfigManager, ChargeSetting, TimingCharge and RTC path. send_can_signal0x293ec only posts MessageSendOtherSignal, NOT equivalent to applying a charging schedule. We have not proven the proprietary Tweaks phone/server command route from the available vehtap binaries; these primarily expose telemetry. Do not claim exact Tweaks parity, confirmed root cause, or working schedule based on this static audit. Need capture of successful Tweaks limit/schedule request and our helper result on car, then implement verified OEM reservecontrol entry point. Evidence outside Git: parent work/remote-charge-audit-20261125/{audit_charge.py,reserve.asm}; VT binaries parent work/tbox-firmware-audit/voyah-tweaks-2.2.2vtr1.9/extracted/appfwk.ubi/usr/bin/reservecontrol. Renders parent work/remote-battery-polish-20261125.

2026-11-25: Battery artwork thresholds explicitly use <26, <51, <76, otherwise four cells (including fractional SOC). Zero remains empty; unknown remains unknown.

2026-11-25 — OEM eligibility audit (supersedes earlier conservative product guards).
Verified ChargeFragment, FragmentChargeBindingImpl, ChargeAdjustProgressView and
ChargeFragment$10/$11/$14 callbacks in the decoded X HU APK referenced above.
Steady-state SOC slider: no gun, charging, charge-complete, AC/DC or preheat gate.
Schedule switch/editor: disabled iff BMS_AC_CHARGE_STAT==3 OR BMS_DC_CHARGE_STAT==3
OR BMS_STATE==9 (PREHEAT per DFVehicleState). Connector alone, waiting and complete
are NOT inhibitors. Other raw values do not introduce extra inferred restrictions.
ChargeFragment writes temporarily disable settings for2500ms (0x9c4); frontend now
keeps this minimum cooldown plus any outstanding network request. Re-evaluate live
OEM states afterward rather than blindly restoring schedule controls.
Collector publishes chargeAcState/chargeDcState/chargeBmsState from bms_acChargeState,
bms_dcChargeState,bms_state in CAN0x114 (custom C dbc lines426-429; identical signal
names in C H97 schema). These are separate from aggregate charging and regen state.
Phone and TBox schedule guards use the same raw predicate. Removed prior gun/full
limits on BOTH sides. Unknown/stale raw schedule data stays unavailable as a remote
transport validity gate; SOC adjustment does not require these unrelated raw fields.
Grey disabled visuals now reflect disabled attributes; before, CSS forced opacity1
and retained enabled blue styling. Editor rechecks eligibility on open/save/state
updates. During active AC/DC charging the SOC slider is intentionally enabled, as OEM.
JS matrix checks5120 combinations, browser AC/DC/preheat/waiting/full/disconnected/
regeneration plus in-dialog state transition and2500ms cooldown. Matching Go matrix
added; no APK/native build or vehicle test in this change. This is eligibility work;
the previously documented unverified charging command executor remains unresolved.

2026-11-27 live diagnosis (supersedes archive native return-code interpretation):
Owner's connected VT/C TBox log20:41:05 reports nativeCode1 -> helper exit1.
Installed libvns SHA193d4f... / libhcore920d73... match archived ABI. Disassembly
of vnsSendCanData0x2074c returns TerminalSession::sendCANData0x27c44 boolean:
zero path invokes error callback, nonzero skips it; terminal sends header/payload
and returns its successful send-header boolean, zero on socket/write failure.
Fixed ONLY this hash-guarded profile to accept1, preserving accepted vs confirmed.
Other X profile semantics unchanged pending separate audit. Backed up installed
helper to vns-battery.py.before-return-fix and installed Python-only correction.
Live snapshot limit90/current67/form1/scheduledfalse, fields under1s old.
Same-limit request reproduced old false failure and after patch returns accepted1.
Test85 returns accepted1 but BMS telemetry remains90 after5s. Thus transport return
fix does NOT fix physical limit application; one-shot0x7e executor remains unproven.
Follow-up90 sent to preserve original intent. No gateway/app/MCU/firmware changes.
Private test script and installed-library evidence ../work/charge-live-20261127.
Need correct OEM charge-setting/reservecontrol path, not treating accepted as applied.

2026-11-27 live fix: maximum SOC via OEM reservecontrol (owner custom C/VT)
Disassembled archived Voyah Tweaks2.2.2vtr1.9 reservecontrol, matching live binary
SHA2564aef11f667aef9ed0541951bcc40d341c5b83fc2e0cbccb54d4fe145abf75307.
Service gdbus.app.reservecontrol, path /gdbus/app/reservecontrol, interface same.
send_can_signal(sd)->i posts MessageSendOtherSignal to ChargeControlBase output map.
Write tbox_MaxChargeSOCSet=target, then tbox_ChargeSetEnable=1. Wait for fresh
collector chargeLimit feedback, clear tbox_ChargeSetEnable=0 in finally. This is
NOT tbox_ChargeEnable: no charge-start/stop or schedule mutation is sent here.
Raw IVI0x7e transport receipt alone was insufficient on this car. Explicit action
and percent now travel from executeBattery to the helper; limit bypasses native
VNS initialization and uses OEM bus discovered by oem-env.sh. Schedule executor is
unchanged and remains a separate unverified vehicle test.
Owner explicitly requests attempting this service contract on ALL ROMs, not a C
hash allowlist. No success claim for other ROMs until tester feedback. Missing bus,
method, service, busy flag, expired request, rejected write or missing fresh BMS
feedback fails the command. No speculative raw-CAN fallback. D-Bus timeout500ms,
independent process kill800ms, helper deadline5500ms, parent timeout6s. Enable flag
clear is attempted even when enabling raises; transient cleanup failure retries
once. A wholly unavailable OEM service can prevent cleanup; errors are surfaced,
not silently reported as success. Shared vehicle-command flock is nonblocking.
Regression tests: native/test_battery_reserve.py (6 cases); encrypted dispatch
contract test; opt-in TestLiveBatteryLimit (never runs in normal go test).
Live encrypted handler test on device0123456789ABCDEF:90 ->85 ->90, PASS5.62s.
Fresh actual collector feedback confirmed both writes; schedule/start/end/current/
form preserved. Initial manual OEM test also persisted85 after flag reset0.
Updated vi-remote-agent and vns-battery.py installed; original limit restored90.
Backups on device: vi-remote-agent.before-charge-fix and prior
vns-battery.py.before-return-fix. No OEM firmware/library patch or server change.
Private evidence ../work/charge-live-20261127; no pairing secrets exported.

2026-11-27 follow-up: schedule commands and battery feedback (supersedes above)
Owner clarified charging schedule is managed by vehicle/BMS; do NOT implement a
second app wake timer or require reservecontrol's local RTC/config to mirror it.
Live tests prove IVI CAN settings echo follows OEM output writes even while the
reservecontrol get_charge_info local config remains old. That config is therefore
not suitable as the app's schedule confirmation source. Charging at the future
scheduled instant still requires a charger-connected end-to-end test.
OEM ChargeControlH97::setupOutputSignals0x2305c sets tbox_ChargeFormSet2 for
scheduled/reserve,1 for immediate; tbox_reservationChargeMode is repeat, not the
schedule enable selector. Collector now derives chargeScheduled from IVI form1/2.
Actual continuous IVI feedback contains correct time components with TimeValid0;
these are transient write strobes. Normalize bounded, fresh hour/minute/halfday
without requiring the strobe to remain1. Remove stale schedule/time fields rather
than retaining invalid prior observations. Verified midnight/noon and overnight.
Schedule helper writes both times (12-hour+halfday), valid strobes, repeat and
form through reservecontrol send_can_signal; pulses ChargeSetEnable, clears in
finally, requires fresh collector confirmation of mode AND both times. Disabling
uses form1/repeat0. No direct charging start/stop, RTC or firmware mutation.
Further live finding: changing maxSOC invokes OEM syncMaxSoc, which rebuilds
outputs from its old local config and can reset an active schedule. Limit helper
now first confirms SOC change, then restores the complete previously observed
schedule/times and confirms those too. Without this second phase the combined
regression test failed; with it ALL cases passed. Agent supplies only relevant
settings in bounded JSON (not the entire telemetry map). Shared OEM contract is
attempted on every ROM as requested by owner, with controlled error handling.
Helper6500ms/parent7s bounds (within socket8s), per-bus call500ms and independent
800ms process kill; staging checks remaining budget, cleanup retry retained.
Helper returns confirmed ONLY after fresh actual feedback. Encrypted reply also
carries battery snapshot, allowing app-wide banner to show success without another
poll. Legacy accepted receipts get10s confirmation budget instead of45s; failure
still rolls back optimistic state and uses the same red app-wide banner.
Live opt-in encrypted battery command test PASS17.14s total:
- Enable23:05-07:10:1.156s; change00:05-12:30:2.064s.
- Change SOC90->85 with active schedule preserved:4.806s.
- Disable:1.168s; restore original00:00-14:00 then disabled:2.047s+0.956s.
- Restore SOC90 with original settings preserved:4.900s.
Charge gun was disconnected. These prove settings accepted/read back, not energy
flow at the scheduled time. Original final state90%, schedule off,00:00-14:00.
Updated agent, collector and helper installed on connected owner's TBox. Shared
payload manifest refreshed for both installers. No commit requested/performed.
PWA command-state+precache+sw published using deploy-static verification; HTTPS
hashes matched; backup /root/vi-remote-sms-web-backup-20261127-130557.

2026-11-27 live range-mode comparison (separate from charging commands)
Owner's custom-C TBox/vehicle at SOC23.4%, fuel100%:
Driving-adapted cluster46km EV /578km fuel; NEDC51km EV /740km fuel;
owner switched to NEDC and back, confirming46/578 again. Current phone EV51 is
vcu_remainingMileage (standard), while vcu_remainingMileageReal46 is already
collected as batteryRangeReal; IC_OilRemainingMileage stays578 in BOTH modes.
Do not label this car's standard mode CLTC: owner confirmed UI says NEDC.
Three private snapshots: ../work/charge-live-20261127/range-{driving,nedc,driving2}.json.
No known decoded selector changed;92 captured arbitration IDs in each snapshot.
No stable mode selector established from raw-frame differences. No740 unsigned
10/11/12/16-bit little-endian value found in sampled frames; this is evidence of
absence in these captures only, NOT proof no signal exists anywhere on vehicle.
Archived OEM ChargeFragment.updateOdometer uses ClusterState.REMAIN_MILE_TYPE
(1 real,3 WLTC,otherwise standard) for H97C; other variants use
DFVehicleState.REMAIN_MILE_SWITCH with same branching. Cluster service caches and
persists REMAIN_MILE_TYPE and writes it into mSettingValues_06D byte7; this is an
internal headunit/cluster packet, not proven TBox CAN arbitrationID0x06D (not seen).
Exact mode-following and fuel NEDC therefore remain unresolved. Asked owner whether
to use both driving-adapted ranges temporarily or preserve exact mode-following
requirement. Do not infer a fuel conversion or silently hardcode740/full tank.
Owner decision: REJECTED always-driving-adapted fallback. Exact selected-mode
matching for BOTH fuel and EV is required. No range mapping/display change made.
Further static evidence: BaseInstrumentCluster.saveClusterStateData persists
state.name() via QGSettings.System.putInt; REMAIN_MILE_TYPE is thus an actual OEM
persisted preference. CanBusService DongfengH97C onOdometer payload provides
mCanTravelMileage (bytes14/15) and mCanTravelMileage_real (bytes24/25), alongside
standard/real/WLTC EV values. These offsets refer to MCU-to-Android decoded payload,
not8-byte TBox CAN; do NOT reuse them as CAN bit positions. Existing sources:
../work/cluster-category-audit/smali/com/qinggan/cluster/service/protocol/{base, voyah}
../work/dow-canbus-h97x-audit/smali/com/qinggan/canbus/service/protocol/dongfeng_h97c.
Headunit172.16.104.40 TCP5555/22 both refused from TBox. Requested USB headunit
connection to verify live selected mode and both OEM fuel fields before choosing
an integration path. Operation execution remains TBox-owned; any future preference
sync must not require a sleeping headunit to execute remote commands.

Live headunit verification (USB266b6ae1): provider
content://qinggan.settings/system, name REMAIN_MILE_TYPE changes1(driving-adapted)
to2(NEDC) with owner selection. Reconfirmed2 after owner's latest reply.
Read-only qg.canbus getOdometer(transaction1) simultaneously returns:
mEVCruisingRange51, mEVCruisingRang_real46, mCanTravelMileage578,
mCanTravelMileage_real740. Fuel field suffix is misleading on this installed ROM:
_real is STANDARD fuel here, not driving-adapted. Do not blindly generalize field
names or archived CLTC enum3 to this live NEDC enum2. Both mode captures have same
four range values; selection is separate. No production range patch yet.
Headunit can reach TBox172.16.104.20:22 (SSH-2.0-OpenSSH_7.8); authentication and
remote install not verified. A headunit preference/data sync requires explicit
freshness handling for standard fuel while headunit sleeps, and must not introduce
a headunit dependency for remote commands. Persistent mode alone does not supply
fresh standard fuel range. Do not report the complete bug fixed based only on
these successful read-only headunit measurements.

2026-11-27 focused TBox selector audit, requested before any headunit sync:
Searched archived C,Original-X,Russian-X VNS XML signal/status registries and
printable symbols/strings in their usr binaries/libraries, plus saved live
work/tbox-remote-tools/live-can-in.xml. No REMAIN_MILE_TYPE/REMAIN_MILE_SWITCH,
NEDC/WLTC/CLTC or range/mileage selector contract found. C/Russian-X expose
vcu_remainingMileage, vcu_remainingMileageReal, IC_OilRemainingMileage and
ic_RemainingMileage; Original-X has corresponding suffixed identifiers.
VEH_DRIVING_MILEAGE/drivingMileage is a range value, not a display-mode selector;
H97 veh_common_stat maps it to ic_RemainingMileage (disabled enable=0).
Together with earlier live mode-toggle captures, no supported direct TBox getter
for selected display mode is established. This is NOT proof an undocumented MCU
or raw CAN signal cannot exist. No headunit sync or production change introduced.

2026-11-27 owner replaced mode-following requirement with simultaneous labels:
EV displays batteryRangeReal(Cond) and batteryRange(NEDC). Fuel displays
fuelRange(Cond); NEDC stays unavailable (em dash) until a verified source exists.
No headunit sync, guessed conversion or fixed740 value. Shared ranges.js formats
both cards LTR on one line; no card geometry changes.

2026-11-27 reconnected TBox USB0123456789ABCDEF, focused fuel-NEDC audit:
Owner confirms cluster NEDC fuel still740. Fresh snapshot range-reconnected.json:
SOC23.1, EVreal45, EVstandard50, fuel578, IC remaining1023 (invalid).
Pulled INSTALLED /mnt/hirain_app/etc/vns to work/charge-live-20261127/live-vns;
H97 and dbc expose fuel IC_OilRemainingMileage on0x482, startbit39,width10 only;
ic_RemainingMileage on0x2fe startbit31,width10 is invalid in this vehicle sample.
92 raw CAN frames: no unsigned740 or7400 in any contiguous10..16bit window in
little OR big endian. This bounded search does not cover arbitrary scaling,
encoding, multiplexed fragments or signals unavailable to the captured bus.
Read installed ivi and vehinfo binaries. vehinfo protobuf setters include
ic_oilremainingmileage,ic_remainingmileage,vcu_remainingmileagereal, not a second
named fuel-range contract. Live D-Bus introspection: ivi exposes ecall_display;
cloudlink exposes transport/send/response interfaces, not a range getter;
vehinfo unique bus name :1.15 has no interface at root. No vehicle write called.
Native VNS still offers common/custom vehicle status; no confirmed additional
fuel-NEDC field found. Result: direct supported second fuel range NOT established,
not proof impossible. Keep NEDC fuel unavailable, never substitute740 as constant.

2026-11-27 FINAL owner decision supersedes mode-following and dual-range requests:
Display ONLY driving-adapted range, with original single-value km appearance and
font size; no Cond/NEDC labels. EV now reads batteryRangeReal, fuel stays fuelRange.
No standard EV fallback when real range is missing. Removed dual formatter and
restored original card markup/styles. Headunit sync no longer needed/requested.

Deployment: reinstalled current shared TBox payload using macOS installer;
installation SUCCESS, agent/collector active and installed SHA256 match payload.
Live driving ranges45km EV/578km fuel. No new TBox logic needed for range UI.
PWA published, complete inventory verified over HTTPS by deploy-static.py; backup
/root/vi-remote-sms-web-backup-20261127-133124. Original font/layout retained.

2026-11-28 owner-approved vehicle-page range fallback: prefer available nonnegative
Condition batteryRangeReal (including a valid zero). When absent, display batteryRange
with explicit NEDC label. No standard value is relabeled Condition. Fuel unchanged.

2026-11-28 follow-up: omitted X batteryRangeReal did not clear merged browser
cache, retaining old zero. X now emits explicit null with fresh fieldTimes.
Condition selection also requires a field timestamp no older than60s. Verified
actual merge/render logic: cached zero -> null ->158km NEDC; fresh141 and real0
remain Condition, stale Condition falls back. Installed X collector updated.

2026-11-28 virgin-X battery telemetry completion:
Missing collector mappings caused blank cards. Added18 OEM X scalar/settings
signals using exact installed can-in.xml factors/offsets and verified generated
groups. Current is unsigned raw*0.2-600 (not a signed integer reinterpretation);
voltage raw*0.05, pack temp raw*0.5-40, SOH raw*0.1,12V voltage raw*0.1.
Same physical bounds as C collector. Schedule uses IVI feedback form1/2 and
12-hour+halfday; validity write strobes are not required to remain high.
Installed collector, then requested encrypted battery snapshot through production
relay using existing paired identity without printing/storing credentials. Result
ok,33ms snapshot age:395.1V,1.6A,19C,SOH100%,aux14.3V/97%,limit90,
current limit67,form1/scheduledfalse,00:00-11:00,AC/DC0,BMS3,gun disconnected.
No setting changed, no charging command sent. This proves data delivery, not
physical limit/schedule execution on X. Charging power/ETA remain unverified
with connector absent; do not invent remaining-time units or power direction.
Tests cover units, midnight/noon schedule, invalid readings; C path unchanged.

2026-11-28 X charging command fix, live confirmed:
Agent logs showed two failures: charge settings not confirmed by fresh vehicle
telemetry. Installed X reservecontrol SHA25696e1d6c511c9c1253de9ca3561770c1537f48e334b5895dba13c7fc2598d8a09
contains suffixed tbox_*_0x7E_1 literals, while C uses unsuffixed names.
Generic send_can_signal returnedi0 even for our incorrect unsuffixed names.
Helper resolves exact NUL-delimited signal literals from the installed service,
first unsuffixed then audited0x7E/channel1 suffix. Unknown signals fail before
write; no success inferred from receipt. Same mapping used by busy check/cleanup.
Installed vns-battery.py, backup under/data/vi-remote/backups/x-mpu-20261128/.
Real installed helper test, gun disconnected: limit90->85 confirmed; schedule
23:05-07:10 enabled confirmed; disabled confirmed; limit restored90 confirmed.
Then restored original time00:00-11:00 and disabled, each fresh feedback confirmed.
Final state matches original90%,schedulefalse,00:00-11:00. No MCU/ROM change.
Direct production helper used; no claim this test traversed phone/server.
Future charging at scheduled time still requires charger-connected verification.
10 reserve tests pass including X/C namespace, missing symbol, timeout andcleanup.
Shared payload checksum updated; both installers share this helper.

2026-11-29 — Connector and displayed current:
Collector now prefers bms_acChargeConnection / bms_dcChargeConnection (H97
can-in.xml bits19/20, 0x114) over vcu_chargePortIsConnected. Any fresh connected
BMS port is sufficient; both fresh disconnected ports override VCU. Legacy VCU
fallback retained when the pair is unavailable. Charging remains gated by a
physical connector, never inferred from pack-current sign (regeneration).
X shared-state equivalents verified in work/tbox-virgin-x207-20261128/signal-map.txt
lines268/269: bms_acChargeConnection_0x114_1 and bms_dcChargeConnection_0x114_1,
both group1. Same precedence applied in x_state.py.
Browser reverses batteryCurrent for display only: charge positive, discharge
negative; zero remains zero and missing remains unknown. Raw telemetry untouched.
Go collector suite, X state suite (13 tests), and battery-policy JS tests pass.
No connected ADB device: real AC/DC plug-in/charging validation pending.
Collector source changed; payload binary NOT rebuilt, installed or deployed.

2026-11-29 — Current display rounds to one decimal before zero/sign normalization.
Tiny discharge now displays0.0 A instead of-0.0 A; nonzero discharge remains
negative. Tested both signs near zero and0.051/-0.051. Raw telemetry unchanged.

2026-11-30 missing charge power:
Tester C screenshot has417.4V and12.6A (display sign), active connector charging,
but dash kW. chargePowerKW existed only in client mocks and agent allowlist;
collector never produced it. UI now derives net pack DC input from the existing
fresh batteryVoltage and OEM batteryCurrent: V * max(0,-I) /1000. Both charging
and physical connector must be true; all four timestamps <=30s, no future >1s,
validated ranges. Missing/stale inputs stay unknown; regeneration not charge;
discharge never becomes charge via abs(). Round only for display, one decimal.
Tester sample gives5.25924 ->5.3kW. This is not AC mains/charger input power.
No TBox reinstall needed for this fix; browser logic tests cover these cases.

2026-12-05 — PWA duration display: charging ETA and waiting-for-charge ETA omit zero hour/minute units; under one minute displays «کمتر از ۱ دقیقه». Existing HVAC clock countdown already omits zero hours. Boundary checks (0, fractional minute, 1, 57, 60, 61, 120) and existing battery policy tests passed. PWA-only incremental deployment verified: two files, 13247 uploaded bytes, 5.1 seconds; no TBox/protocol changes.

2026-12-14 — Charge notifications (agent 1.0.26, beta)
See NOTIFICATIONS.fa.txt for signal sources, RTC, freshness, delivery and field checks.
The passive observer in internal/departure/charge.go does not change charging settings.
جزئیات پایش باتری ۱۲ ولت و آستانه‌های نرم‌افزاری در NOTIFICATIONS.fa.txt آمده است.
