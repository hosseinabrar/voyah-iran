const fs=require('fs'),path=require('path'),vm=require('vm'),assert=require('assert');
const base=path.resolve(__dirname,'../../..');
const profiles=JSON.parse(fs.readFileSync(path.join(base,'voyah-iran-subscription-server/configs/neshan.source.json'))).profiles;
const source=fs.readFileSync(path.join(base,'voyah-iran/app/src/main/java/com/abrar/voyahiran/core/bridge/NeshanRecenterScript.kt'),'utf8').split('"""')[1].replaceAll("${'$'}",'$');
let checks=0;
for(const originalProfile of profiles){
 const profile=JSON.parse(JSON.stringify(originalProfile));
 delete profile.cardRecenter.viewport;delete profile.cardRecenter.nativeControllerClass;delete profile.cardRecenter.nativeRecenterMethod;
 function run(o={}){
  let now=1000,held=0,freed=0,clicks=0,ups=0,nativeCalls=0;const queue=[],logs=[],events=[];
  const display={getDisplayId:()=>o.leave&&now>=1040?0:7,getName:()=> 'VoyahIran.MapPreview'};
  const button={isShown:()=>ups>=(o.after??1),getVisibility:()=>ups>=(o.after??1)?0:8,isAttachedToWindow:()=>true,isEnabled:()=>!o.disabled,isClickable:()=>!o.notClickable,hasOnClickListeners:()=>!o.noListener,performClick:()=>{clicks++;return !o.rejectClick;}};
  const root={getDisplay:()=>display,isShown:()=>true,isAttachedToWindow:()=>true,isLayoutRequested:()=>false,
   getWidth:()=>o.width||871,getHeight:()=>654,getContext:()=>({getPackageName:()=>"org.rajman.neshan.traffic.tehran.navigator"}),getResources:()=>({getDisplayMetrics:()=>({density:{value:o.density||1}}),getIdentifier:name=>{if(name==='fragment_container_view_tag')return 2;assert.equal(name,'back_to_navigation_button');return o.noId?0:1;}}),findViewById:()=>o.missing?null:button,
   dispatchTouchEvent:e=>{events.push({action:e.action,at:now,x:e.x,y:e.y});if(e.action===1)ups++;return true;}};
  const rs=profile.hook.routeState,route={[rs.activeMethod]:()=>!o.inactive,[rs.engineMethod]:()=>({})};
  const wm={getClass:()=>({getDeclaredField:()=>({setAccessible(){},get:()=>({size:()=>1,get:()=>root})})})};
  const types={
   [rs.ownerClass]:{[rs.instanceField]:{value:route}},'android.view.WindowManagerGlobal':{getInstance:()=>wm},
   'android.view.MotionEvent':{obtain:{overload:()=>({call:(s,d,t,action,x,y)=>({action,x,y,setSource(){},recycle(){}})})}},
   'android.os.SystemClock':{uptimeMillis:()=>now},'android.view.ViewConfiguration':{get:()=>({getScaledTouchSlop:()=>o.slop||8})}
  };
  const spec=profile.cardRecenter.viewport;
  if(spec){
   types.TestController={class:{isInstance:()=>true}};
   types['android.view.ViewGroup']={class:{isInstance:()=>false}};
   const active={center(){events.push('active');nativeCalls++;}};
   const field={getType:()=>({isAssignableFrom:()=>true}),getModifiers:()=>0,setAccessible(){},get:()=>active};
   root.getTag={overload:()=>({call:()=>o.hasActive?{getClass:()=>({getDeclaredFields:()=>[field]})}:null})};
   root.equals=view=>view===root;
  }
  const ctx={dismissCardSurveys:()=>{},NESHAN_PROFILE:profile,enabled:true,heartbeat:1000,Date:{now:()=>now},console:{log:x=>logs.push(x)},
   setTimeout:(f,ms)=>queue.push({f,at:now+ms}),Java:{perform:f=>f(),scheduleOnMainThread:f=>f(),cast:v=>v,use:n=>types[n]||{},
    choose:(name,callbacks)=>{
     if(spec&&name===spec.adapterClass){
       const view={...root,getRootView:()=>o.foreign?{}:root,getWidth:()=>now<(o.readyAt||0)?1775:871};
       callbacks.onMatch({getClass:()=>({getDeclaredField:name=>{assert.equal(name,spec.viewField);return {setAccessible(){},get:()=>view}}}),[spec.refresh]:()=>events.push("refresh")});
       callbacks.onComplete();return;
     }
     for(let i=0;i<(o.controllers??1);i++){
     const controller={[profile.cardRecenter.nativeRecenterMethod]:()=>{nativeCalls++;}};
     if(callbacks.onMatch(controller)==='stop')break;
    }callbacks.onComplete();},
    retain:v=>{held++;return Object.assign(Object.create(v),{$dispose:()=>freed++});}}};
  vm.createContext(ctx);vm.runInContext(source,ctx);ctx.recenterCard(7,'token',11000);
  while(queue.length){queue.sort((a,b)=>a.at-b.at);const t=queue.shift();now=t.at;t.f();assert(now<=11200);}
  assert.equal(held,freed);assert(logs.some(x=>x.endsWith('accepted')));
  return {events,clicks,logs,now,nativeCalls};
 }
 let r=run();assert.equal(r.clicks,1);assert.equal(r.events.length,0);checks++;
 r=run({after:1000});assert.equal(r.clicks,1);assert.equal(r.events.length,0);checks++;
 r=run({inactive:true});assert.equal(r.clicks,0);assert(r.logs.at(-1).endsWith('navigation_inactive'));checks++;
 r=run({notClickable:true});assert.equal(r.clicks,1);assert.equal(r.events.length,0);checks++;
 for(const opts of [{disabled:true},{noListener:true},{noId:true},{missing:true}]){
  r=run(opts);assert.equal(r.clicks,0);assert.equal(r.events.length,0);assert(r.logs.at(-1).endsWith('request_expired'));checks++;
 }
 profile.cardRecenter.nativeControllerClass='TestController';profile.cardRecenter.nativeRecenterMethod='center';
 r=run();assert.equal(r.nativeCalls,1);assert.equal(r.clicks,0);assert.equal(r.events.length,0);checks++;
 for(const count of [0,2]){r=run({controllers:count});assert.equal(r.nativeCalls,0);assert.equal(r.events.length,0);checks++;}
 r=run({inactive:true});assert.equal(r.nativeCalls,0);checks++;
 profile.cardRecenter.viewport=originalProfile.cardRecenter.viewport;
 r=run({controllers:2,hasActive:true,readyAt:1140});assert.deepStrictEqual(r.events,['refresh','active']);assert.equal(r.nativeCalls,1);checks++;
 r=run({controllers:2});assert.equal(r.nativeCalls,0);assert(r.logs.at(-1).endsWith('ambiguous_controller'));checks++;
 r=run({foreign:true});assert.equal(r.nativeCalls,0);assert(r.logs.at(-1).endsWith('viewport_not_ready'));checks++;
 r=run({readyAt:1140,leave:true});assert.equal(r.nativeCalls,0);checks++;
}
console.log(checks+' native recenter checks passed');
