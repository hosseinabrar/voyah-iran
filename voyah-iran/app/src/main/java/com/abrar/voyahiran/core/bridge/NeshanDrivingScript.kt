package com.abrar.voyahiran.core.bridge

/** Invoke the version-matched stock entrypoint; GPS/permission dialogs remain owned by Neshan. */
internal object NeshanDrivingScript {
    val source = """
function enterNativeDriving(display,token,deadline){
    const cfg=NESHAN_PROFILE.driving.nativeEntry;
    function result(value){console.log('VI_NESHAN_DRIVING_RESULT '+token+' '+value);}
    if(!cfg)return result('unsupported');
    const matches=[];
    Java.perform(function(){
        try{Java.choose(cfg.activityClass,{
            onMatch:function(o){matches.push(Java.retain(o));},
            onComplete:function(){Java.scheduleOnMainThread(function(){try{
                if(!enabled||Date.now()-heartbeat>15000||Date.now()>=deadline)return result('expired');
                const rs=NESHAN_PROFILE.hook.routeState,raw=Java.use(rs.ownerClass)[rs.instanceField].value;
                if(raw!==null&&Java.cast(raw,Java.use(rs.stateClass))[rs.activeMethod]())return result('active_route');
                const alive=matches.filter(function(a){
                    if(a.isFinishing()||a.isDestroyed())return false;
                    const v=a.getWindow().getDecorView(),d=v.getDisplay();
                    return v.isShown()&&d!==null&&Number(d.getDisplayId())===display&&
                        (display===0||String(d.getName())==='VoyahIran.MapPreview');
                });
                if(alive.length!==1)return result('activity_unavailable');
                const a=alive[0],root=a.getWindow().getDecorView(),V=Java.use('android.view.View');
                const already=NESHAN_PROFILE.driving.activeIds.some(function(n){
                    const id=a.getResources().getIdentifier(n,'id',a.getPackageName()),v=id?root.findViewById(id):null;
                    return v!==null&&Java.cast(v,V).isShown();
                });
                if(already)return result('already_driving');
                a[cfg.method]();result('invoked');
            }catch(e){result('failed');console.log('VI_NESHAN_DRIVING_ERROR '+String(e));}
            finally{matches.forEach(function(a){a.${'$'}dispose();});}});}
        });}catch(e){matches.forEach(function(a){a.${'$'}dispose();});result('failed');}
    });
}
""".trimIndent()
}
