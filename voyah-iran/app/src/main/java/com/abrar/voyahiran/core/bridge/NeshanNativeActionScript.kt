package com.abrar.voyahiran.core.bridge

/** Dispatch the existing, visible control's native callback; never synthesize input or alter guards. */
internal object NeshanNativeActionScript {
    val source = """
function nativeUiAction(action,display,token,deadline){
    function result(value){console.log('VI_NESHAN_ACTION_RESULT '+token+' '+value);}
    const cfg=NESHAN_PROFILE.driving.nativeActions&&NESHAN_PROFILE.driving.nativeActions[action];
    if(!cfg)return result('unsupported');
    Java.perform(function(){Java.scheduleOnMainThread(function(){try{
        if(!enabled||Date.now()-heartbeat>15000||Date.now()>=deadline)return result('expired');
        const rs=NESHAN_PROFILE.hook.routeState,raw=Java.use(rs.ownerClass)[rs.instanceField].value;
        if(action==='follow'&&raw!==null&&Java.cast(raw,Java.use(rs.stateClass))[rs.activeMethod]())return result('active_route');
        const V=Java.use('android.view.View'),G=Java.use('android.view.ViewGroup'),T=Java.use('android.widget.TextView');
        const wm=Java.use('android.view.WindowManagerGlobal').getInstance();
        const f=wm.getClass().getDeclaredField('mViews');f.setAccessible(true);
        const roots=Java.cast(f.get(wm),Java.use('java.util.List')),matches=[];
        let count=0;
        const started=Date.now();
        function visit(v,id){
            if(++count>4000||Date.now()-started>100)throw Error('view_budget');
            if(!v.isShown()||!v.isAttachedToWindow())return;
            if(Number(v.getId())===id){
                if(cfg.label&&(!T.class.isInstance(v)||String(Java.cast(v,T).getText()).trim()!==cfg.label))return;
                let target=v;
                for(let n=0;n<cfg.ancestorLevels;n++){
                    const parent=target.getParent();if(parent===null||!V.class.isInstance(parent))return;
                    target=Java.cast(parent,V);
                }
                if(!target.isShown()||!target.isEnabled()||!target.isAttachedToWindow())return;
                const field=V.class.getDeclaredField('mListenerInfo');field.setAccessible(true);
                const info=field.get(target);if(info===null)return;
                const lf=info.getClass().getDeclaredField('mOnClickListener');lf.setAccessible(true);
                const listener=lf.get(info);if(listener===null||String(listener.getClass().getName())!==cfg.listenerClass)return;
                matches.push({view:target,listener:listener});return;
            }
            if(G.class.isInstance(v)){
                const g=Java.cast(v,G);for(let n=0;n<g.getChildCount();n++)visit(g.getChildAt(n),id);
            }
        }
        for(let i=0;i<roots.size();i++){
            const root=Java.cast(roots.get(i),V),d=root.getDisplay();
            if(d===null||Number(d.getDisplayId())!==display||!root.isShown()||
                (display!==0&&String(d.getName())!=='VoyahIran.MapPreview'))continue;
            const res=root.getResources(),pkg=String(root.getContext().getPackageName());
            if(pkg!==NESHAN_PACKAGE_NAME)continue;
            if(action==='follow'&&!NESHAN_PROFILE.driving.activeIds.some(function(name){
                const id=res.getIdentifier(name,'id',pkg),v=id?root.findViewById(id):null;
                return v!==null&&Java.cast(v,V).isShown();
            }))continue;
            const id=res.getIdentifier(cfg.viewId,'id',pkg);
            if(id){
                const targetId=cfg.scopeId?res.getIdentifier(cfg.scopeId,'id',pkg):id;
                const target=targetId?root.findViewById(targetId):null;
                if(target!==null)visit(Java.cast(target,V),Number(id));
            }
        }
        if(matches.length!==1)return result(matches.length?'ambiguous_control':'control_missing');
        if(Date.now()>=deadline)return result('expired');
        Java.cast(matches[0].listener,Java.use('android.view.View${'$'}OnClickListener')).onClick(matches[0].view);
        result('invoked');
    }catch(e){result('failed');console.log('VI_NESHAN_ACTION_ERROR '+action+' '+String(e));}});});
}
""".trimIndent()
}
