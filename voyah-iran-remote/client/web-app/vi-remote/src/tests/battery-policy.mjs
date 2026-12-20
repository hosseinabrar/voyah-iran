import assert from 'node:assert/strict';
import {readFile} from 'node:fs/promises';
const {batteryChargePower,batteryPolicy,batteryArtworkState,chargingPresentation,displayedBatteryCurrent}=await import('data:text/javascript;base64,'+Buffer.from((await readFile(new URL('../battery.js',import.meta.url),'utf8')).replace(/^import .*;\n/gm, '')).toString('base64'));
const now=100000;
const values={chargeAcState:0,chargeDcState:0,chargeBmsState:1,charging:false,chargeComplete:false,chargeConnected:false,chargeLimit:80,chargeScheduled:false,chargeLimitControl:true,chargeScheduleControl:true};
const make=(extra={},age=0)=>({observedAt:now,values:{...values,...extra},fieldTimes:Object.fromEntries(Object.keys(values).map(k=>[k,now-age]))});
assert.deepEqual(batteryPolicy(make(),now),{limit:'',schedule:''});
assert.equal(batteryPolicy(make({charging:true,chargeConnected:true}),now).limit,'');
assert.equal(batteryPolicy(make({chargeConnected:true}),now).schedule,'');
assert.equal(batteryPolicy(make({chargeConnected:true}),now).limit,'');
assert(batteryPolicy(make({},30001),now).limit);
assert(batteryPolicy(make({chargeLimitControl:false}),now).limit);
assert(batteryPolicy(make({chargeScheduled:undefined}),now).schedule);
assert(batteryPolicy(make(),now,true).limit);
console.log('PASS battery policy: charging, connected, stale, unknown, unsupported, pending');

for(const [percent,cells] of [[0,0],[1,1],[25,1],[25.9,1],[26,2],[50,2],[50.9,2],[51,3],[75,3],[75.9,3],[76,4],[100,4]])assert.equal(batteryArtworkState(percent,false).cells,cells);
assert.equal(batteryArtworkState(25,false).color,'red');
assert.equal(batteryArtworkState(25,true).color,'red');
assert.equal(batteryArtworkState(68,false).color,'green');
assert.equal(batteryArtworkState(undefined,false).known,false);
console.log('PASS battery PNG cell thresholds and charging priority');

assert.equal(chargingPresentation({chargeConnected:false,chargeScheduled:true}).label,'شارژر وصل نیست');
assert.equal(chargingPresentation({chargeConnected:true,chargeScheduled:true,chargeNextStartAt:180000},60000).eta,'2 دقیقه تا شروع');
assert.equal(chargingPresentation({chargeConnected:true,charging:true}).charging,true);
assert.equal(chargingPresentation({chargeConnected:true,chargeComplete:true}).charging,false);
assert.equal(chargingPresentation({chargeConnected:true,chargeComplete:true}).color,'green');
console.log('PASS four charging states and absolute-time countdown');

assert.equal(batteryPolicy(make({chargeComplete:true,chargeConnected:true}),now).limit,'');
assert.equal(batteryPolicy(make({chargeComplete:undefined}),now).limit,'');

assert.equal(batteryPolicy(make({charging:true,chargeConnected:false}),now).limit,'');
assert.equal(chargingPresentation({chargeConnected:false,charging:true}).charging,false);

// Every value in the OEM binding domain; no inferred connector/full gates.
for(let ac=0;ac<=7;ac++)for(let dc=0;dc<=7;dc++)for(let bms=0;bms<=9;bms++)for(const connected of [false,true])for(const charging of [false,true])for(const complete of [false,true]){
 const p=batteryPolicy(make({chargeAcState:ac,chargeDcState:dc,chargeBmsState:bms,chargeConnected:connected,charging,chargeComplete:complete}),now);
 assert.equal(!!p.limit,false);
 assert.equal(!!p.schedule,ac===3||dc===3||bms===9);
}
for(const k of ['chargeAcState','chargeDcState','chargeBmsState']){
 for(const bad of [undefined,NaN,-1,10,1.5])assert(batteryPolicy(make({[k]:bad}),now).schedule);
 const s=make();s.fieldTimes[k]=now-30001;assert(batteryPolicy(s,now).schedule);
}
console.log('PASS 5120 OEM state combinations, connector-independent policy and stale/invalid raw states');

assert.equal(displayedBatteryCurrent(-12.5),12.5);
assert.equal(displayedBatteryCurrent(8),-8);
assert.equal(displayedBatteryCurrent(0),0);
assert.equal(displayedBatteryCurrent(null),null);

for(const value of [0,-0,0.001,-0.001,0.049,-0.049]){
 assert.equal(displayedBatteryCurrent(value),0);
 assert.equal(displayedBatteryCurrent(value).toFixed(1),'0.0');
}
assert.equal(displayedBatteryCurrent(0.051).toFixed(1),'-0.1');
assert.equal(displayedBatteryCurrent(-0.051).toFixed(1),'0.1');
console.log('PASS current rounding removes negative zero and preserves nonzero signs');

const powerValues={charging:true,chargeConnected:true,batteryVoltage:417.4,batteryCurrent:-12.6};
const powerSnapshot={values:powerValues,fieldTimes:Object.fromEntries(Object.keys(powerValues).map(k=>[k,now]))};
assert.equal(batteryChargePower(powerSnapshot,now).toFixed(1),'5.3');
for(const patch of [{chargeConnected:false},{charging:false},{batteryVoltage:undefined},{batteryCurrent:NaN}])assert.equal(batteryChargePower({...powerSnapshot,values:{...powerValues,...patch}},now),undefined);
for(const k of Object.keys(powerValues))assert.equal(batteryChargePower({...powerSnapshot,fieldTimes:{...powerSnapshot.fieldTimes,[k]:now-30001}},now),undefined);
assert.equal(batteryChargePower({...powerSnapshot,values:{...powerValues,batteryCurrent:12.6}},now),0);
assert.equal(batteryChargePower({...powerSnapshot,values:{...powerValues,batteryCurrent:0}},now),0);
console.log('PASS pack charge power, tester sample, stale/missing data and regeneration gates');

for(const [minutes,expected] of [[0,'کمتر از ۱ دقیقه'],[0.5,'کمتر از ۱ دقیقه'],[1,'1 دقیقه'],[57,'57 دقیقه'],[60,'1 ساعت'],[61,'1 ساعت و 1 دقیقه'],[120,'2 ساعت']]){
 assert.equal(chargingPresentation({chargeConnected:true,charging:true,chargeRemainingMinutes:minutes}).eta,expected+' تا تکمیل');
}
const scheduledCharge={chargeConnected:true,chargeScheduled:true,chargeStart:'22:00'};
const at=time=>Date.parse('2026-12-15T'+time+'+03:30');
assert.equal(chargingPresentation(scheduledCharge,at('20:40:00')).eta,'1 ساعت و 20 دقیقه تا شروع');
assert.equal(chargingPresentation(scheduledCharge,at('21:59:30')).eta,'کمتر از ۱ دقیقه تا شروع');
assert.equal(chargingPresentation(scheduledCharge,at('22:00:10')).eta,'زمان شروع رسیده');
assert.equal(chargingPresentation({...scheduledCharge,chargeStart:'00:10'},at('23:50:00')).eta,'20 دقیقه تا شروع');
assert.equal(chargingPresentation({...scheduledCharge,charging:true,chargeRemainingMinutes:66}).eta,'1 ساعت و 6 دقیقه تا تکمیل');
assert.equal(chargingPresentation({chargeConnected:true,chargeScheduled:true,chargeNextStartAt:90000},60000).eta,'کمتر از ۱ دقیقه تا شروع');
