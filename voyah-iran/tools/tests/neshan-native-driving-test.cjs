const fs=require('fs'),vm=require('vm'),assert=require('assert'),path=require('path');
const base=path.resolve(__dirname,'../../..');
const source=fs.readFileSync(path.join(base,'voyah-iran/app/src/main/java/com/abrar/voyahiran/core/bridge/NeshanDrivingScript.kt'),'utf8').split('"""')[1].replaceAll("${'$'}",'$');
function run(o={}){
 let calls=0,held=0,freed=0;const logs=[];
 const profile={driving:{nativeEntry:{activityClass:'Activity',method:'enter'},activeIds:['active']},hook:{routeState:{ownerClass:'Owner',instanceField:'instance',stateClass:'State',activeMethod:'active'}}};
 const root={isShown:()=>true,getDisplay:()=>({getDisplayId:()=>o.display??7,getName:()=>o.displayName??'VoyahIran.MapPreview'}),findViewById:()=>o.driving?{isShown:()=>true}:null};
 const activity={isFinishing:()=>!!o.finishing,isDestroyed:()=>false,getWindow:()=>({getDecorView:()=>root}),getResources:()=>({getIdentifier:()=>1}),getPackageName:()=> 'package',enter:()=>{calls++;if(o.error)throw Error('entry failed');}};
 const context={NESHAN_PROFILE:profile,enabled:!o.disabled,heartbeat:1000,Date:{now:()=>1000},console:{log:s=>logs.push(s)},Java:{perform:f=>f(),scheduleOnMainThread:f=>f(),cast:v=>v,use:n=>n==='Owner'?{instance:{value:{active:()=>!!o.routing}}}:{},choose:(n,c)=>{for(let i=0;i<(o.count??1);i++)c.onMatch(activity);c.onComplete();},retain:v=>{held++;return Object.assign(Object.create(v),{$dispose:()=>freed++});}}};
 vm.createContext(context);vm.runInContext(source,context);context.enterNativeDriving(7,'token',o.expired?999:2200);assert.equal(held,freed);return {calls,result:logs.find(x=>x.startsWith('VI_NESHAN_DRIVING_RESULT'))};
}
for(const [o,want,count] of [[{},'invoked',1],[{routing:true},'active_route',0],[{driving:true},'already_driving',0],[{count:0},'activity_unavailable',0],[{count:2},'activity_unavailable',0],[{display:1},'activity_unavailable',0],[{displayName:'passenger'},'activity_unavailable',0],[{finishing:true},'activity_unavailable',0],[{expired:true},'expired',0],[{disabled:true},'expired',0],[{error:true},'failed',1]]){
 const r=run(o);assert(r.result.endsWith(' '+want));assert.equal(r.calls,count);
}
console.log('11 native driving lifecycle checks passed');
