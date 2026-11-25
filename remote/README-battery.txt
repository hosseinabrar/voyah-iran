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
