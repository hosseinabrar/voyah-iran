const {readFileSync}=require('fs'),path=require('path'),assert=require('assert/strict');
(async()=>{const {createCommandState,commandPatch}=await import('data:text/javascript;base64,'+readFileSync(path.join(__dirname,'../command-state.js')).toString('base64'));
const cmd={kind:'vehicle-command',action:'start',command:'8:1'};
let clock=1000,raw={values:{windowFL:'closed'},fieldTimes:{windowFL:999}},finish,events=[];
const notify={begin:()=>{events.push('pending');return 1},finish:(_,ok)=>events.push(ok?'success':'error')};
let c=createCommandState({send:()=>new Promise(r=>finish=r),getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock});
let task=c.execute(cmd);assert.equal(c.snapshot().values.windowFL,'open');finish({status:'failed'});await assert.rejects(task);assert.equal(c.snapshot().values.windowFL,'closed');assert.deepEqual(events,['pending','error']);
// Later actual telemetry wins on rollback; optimistic values never enter raw cache.
task=c.execute(cmd);raw.values.windowFL='vent';raw.fieldTimes.windowFL=1001;finish({status:'failed'});await assert.rejects(task);assert.equal(c.snapshot().values.windowFL,'vent');
// Out-of-order replies cannot roll back a newer intent.
let replies=[];c=createCommandState({send:()=>new Promise(r=>replies.push(r)),getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock});let first=c.execute(cmd);let second=c.execute({...cmd,command:'8:0'});replies[0]({status:'failed'});await assert.rejects(first);assert.equal(c.snapshot().values.windowFL,'closed');replies[1]({status:'confirmed'});await second;assert.equal(raw.values.windowFL,'vent');
// Accepted means receipt only. Read-only telemetry polling confirms execution.
let reads=0;c=createCommandState({send:async m=>m.kind==='snapshot'?(reads++,{snapshot:{values:commandPatch(cmd),fieldTimes:Object.fromEntries(Object.keys(commandPatch(cmd)).map(k=>[k,clock]))}}):{status:'accepted'},getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock,sleep:async()=>{clock+=800}});await c.execute(cmd);assert.equal(reads,1);
// A stale matching snapshot cannot confirm execution; bounded timeout rolls back.
clock=1000;c=createCommandState({send:async m=>m.kind==='snapshot'?{snapshot:{values:commandPatch(cmd),fieldTimes:{}}}:{status:'accepted'},getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock,sleep:async()=>{clock+=60000}});await assert.rejects(c.execute(cmd));assert.equal(c.snapshot().values.windowFL,'vent');
// A matching TBox climate-result failure terminates without replaying the mutation.
let writes=0;c=createCommandState({send:async m=>{if(m.action==='climate-send'){writes++;return {status:'accepted',id:'abc'}}return {status:'ok',control:{result:{id:'abc',status:'failed'}}}},getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock});await assert.rejects(c.execute({...cmd,action:'climate-send',command:'900:1',parameters:{temperature:23}}));assert.equal(writes,1);
// A terminal result for this climate request completes even without seat telemetry.
for(const status of ['confirmed','already']){
 const calls=[];
 c=createCommandState({send:async m=>{calls.push(m.action);if(m.action==='climate-send')return {status:'accepted',id:'heat'};assert.equal(m.action,'climate-state');return {status:'ok',control:{result:{id:'heat',status}}}},getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock});
 assert.equal((await c.execute({...cmd,action:'climate-send',command:'900:1',parameters:{temperature:28,driverHeat:0}})).status,status);
 assert.deepEqual(calls,['climate-send','climate-state']);
}
// Confirmed battery replies carry authoritative feedback and must not poll again.
let batteryReads=0,batteryFeedback;
const batteryCommand={kind:'battery-command',action:'schedule',enabled:true,start:'23:05',end:'07:10'};
const batterySnapshot={values:{chargeScheduled:true,chargeStart:'23:05',chargeEnd:'07:10'},fieldTimes:{chargeScheduled:clock,chargeStart:clock,chargeEnd:clock}};
c=createCommandState({send:async m=>{batteryReads++;return {status:'confirmed',snapshot:batterySnapshot}},getSnapshot:()=>raw,onSnapshot:s=>batteryFeedback=s,onChange:()=>{},notify,now:()=>clock});
await c.execute(batteryCommand);assert.equal(batteryReads,1);assert.equal(batteryFeedback,batterySnapshot);
// Older TBox receipts must fail promptly instead of spinning for45s.
clock=1000;let batteryStarted=clock;
c=createCommandState({send:async m=>m.kind==='snapshot'?{snapshot:{values:{chargeScheduled:false},fieldTimes:{}}}:{status:'accepted'},getSnapshot:()=>raw,onChange:()=>{},notify,now:()=>clock,sleep:async()=>{clock+=800}});
await assert.rejects(c.execute(batteryCommand));assert.ok(clock-batteryStarted<=10800);
assert.deepEqual(commandPatch({...cmd,command:'10:0'}),{locked:false});assert.deepEqual(commandPatch({...cmd,command:'11:1'}),{trunk:true});console.log('PASS command state: optimistic/rollback, newer intent, telemetry confirmation, stale timeout, correlated climate failure, no mutation retries');})();
