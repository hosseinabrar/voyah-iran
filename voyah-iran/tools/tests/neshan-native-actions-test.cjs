const fs=require('fs'),vm=require('vm'),assert=require('assert'),path=require('path');
const source=fs.readFileSync(path.resolve(__dirname,'../../app/src/main/java/com/abrar/voyahiran/core/bridge/NeshanNativeActionScript.kt'),'utf8').split('"""')[1].replaceAll("${'$'}",'$');
function run(o={}){
 let calls=0;const logs=[];
 const field=value=>({setAccessible(){},get(){return value}});
 const listener={getClass:()=>({getName:()=>o.wrongListener?'Other':'Listener'}),onClick:()=>calls++};
 const info={getClass:()=>({getDeclaredField:()=>field(listener)})};
 const res={getIdentifier:()=>1};
 const display={getDisplayId:()=>o.display??0,getName:()=>o.name??'VoyahIran.MapPreview'};
 const view={isShown:()=>!o.hidden,isAttachedToWindow:()=>true,isEnabled:()=>!o.disabled,getId:()=>1,getText:()=>o.text??'Start',getParent:()=>null};
 const root={...view,getId:()=>0,getDisplay:()=>display,getContext:()=>({getPackageName:()=> 'package'}),getResources:()=>res,getChildCount:()=>1,getChildAt:()=>view,findViewById:()=>view};
 const roots={size:()=>o.duplicate?2:1,get:()=>root};
 const type={class:{isInstance:()=>true,getDeclaredField:()=>field(info)}};
 const Java={perform:f=>f(),scheduleOnMainThread:f=>f(),cast:v=>v,use:n=>{
 if(n==='Owner')return {instance:{value:{active:()=>!!o.routing}}};
 if(n==='android.view.WindowManagerGlobal')return {getInstance:()=>({getClass:()=>({getDeclaredField:()=>field(roots)})})};
 if(n==='android.view.ViewGroup')return {class:{isInstance:v=>v===root}};
 return type;
 }};
 const context={Java,console:{log:s=>logs.push(s)},enabled:!o.inactive,heartbeat:o.stale?-20000:1000,Date:{now:()=>1000},NESHAN_PACKAGE_NAME:'package',NESHAN_PROFILE:{hook:{routeState:{ownerClass:'Owner',instanceField:'instance',stateClass:'State',activeMethod:'active'}},driving:{nativeActions:{'route-start':{viewId:'start',label:'Start',ancestorLevels:0,listenerClass:'Listener'},follow:{viewId:'follow',ancestorLevels:0,listenerClass:'Listener'}},activeIds:['active']}}};
 vm.createContext(context);vm.runInContext(source,context);context.nativeUiAction(o.action??'route-start',0,'token',o.expired?999:2200);
 return {calls,result:logs.find(x=>x.startsWith('VI_NESHAN_ACTION_RESULT'))};
}
for(const [o,want,count] of [[{action:'follow',routing:true},'active_route',0],[{action:'follow'},'invoked',1],[{},'invoked',1],[{routing:true},'invoked',1],[{hidden:true},'control_missing',0],[{disabled:true},'control_missing',0],[{display:1},'control_missing',0],[{text:'Cancel'},'control_missing',0],[{wrongListener:true},'control_missing',0],[{duplicate:true},'ambiguous_control',0],[{inactive:true},'expired',0],[{stale:true},'expired',0],[{expired:true},'expired',0]]){const r=run(o);assert(r.result.endsWith(' '+want),JSON.stringify(r));assert.equal(r.calls,count);}
console.log('13 native action lifecycle checks passed');
