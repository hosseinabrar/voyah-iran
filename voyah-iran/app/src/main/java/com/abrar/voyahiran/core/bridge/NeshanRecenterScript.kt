package com.abrar.voyahiran.core.bridge

/** Bounded native button invocation. Never synthesizes a drag or restarts navigation. */
internal object NeshanRecenterScript {
    val source = """
let recenterSession=null;
function cancelRecenterSession(){if(recenterSession)recenterSession.stop('cancelled');}
function recenterCard(display,token,deadline) {
    cancelRecenterSession();
    Java.scheduleOnMainThread(function(){dismissCardSurveys();});
    const received=Date.now();
    let finished=false,root=null,attempt=0,method='setup';
    function call(o,n,...args){method=n;return o[n](...args);}
    function stop(reason){
        if(finished)return;
        finished=true;
        if(root){root.${'$'}dispose();root=null;}
        if(recenterSession===session)recenterSession=null;
        console.log('VI_NESHAN_RECENTER_RESULT '+token+' '+reason);
    }
    const session={stop:stop};recenterSession=session;
    function fail(e){
        console.log('VI_NESHAN_RECENTER_ERROR '+token+' method='+method+' '+String(e));
        String(e.stack||e).split(/\r?\n/).slice(0,16).forEach(function(s){console.log('VI_NESHAN_RECENTER_STACK '+token+' '+s);});
        stop('gesture_exception');
    }
    function valid(){
        if(Date.now()>=deadline)return 'request_expired';
        if(!enabled||Date.now()-heartbeat>15000)return 'hook_inactive';
        const rs=NESHAN_PROFILE.hook.routeState;
        const raw=Java.use(rs.ownerClass)[rs.instanceField].value;
        if(raw===null)return 'navigation_inactive';
        const state=Java.cast(raw,Java.use(rs.stateClass));
        if(!call(state,rs.activeMethod)||call(state,rs.engineMethod)===null)return 'navigation_inactive';
        if(root){
            const d=call(root,'getDisplay');
            if(d===null||Number(d.getDisplayId())!==display||String(d.getName())!=='VoyahIran.MapPreview'||!root.isAttachedToWindow()||!root.isShown())return 'left_card';
        }
        return null;
    }
    function schedule(fn,ms){
        setTimeout(function(){
            if(finished)return;
            const queued=Date.now();
            Java.scheduleOnMainThread(function(){
                if(finished)return;
                try{
                    console.log('VI_NESHAN_RECENTER_TIMING '+token+' queueMs='+(Date.now()-queued)+' elapsedMs='+(Date.now()-received));
                    const reason=valid();if(reason)return stop(reason);fn();
                }catch(e){fail(e);}
            });
        },ms);
    }
    // AndroidX attaches its Fragment to the fragment view. Follow only visible
    // views of this window; stale navigation sessions can survive in the heap.
    function visibleController(native){
        const tag=root.getResources().getIdentifier('fragment_container_view_tag','id',String(root.getContext().getPackageName()));
        if(!tag)return null;
        const C=Java.use(native.nativeControllerClass),Group=Java.use('android.view.ViewGroup');
        const views=[root];
        let found=null;
        while(views.length){
            const v=views.pop();
            if(!v.isShown()||!v.isAttachedToWindow())continue;
            const fragment=v.getTag.overload('int').call(v,tag);
            if(fragment){
                for(const field of fragment.getClass().getDeclaredFields()){
                    if(!field.getType().isAssignableFrom(C.class)||(field.getModifiers()&8))continue;
                    field.setAccessible(true);
                    const value=field.get(fragment);
                    if(value&&C.class.isInstance(value)){
                        if(found&&!found.equals(value))return null;
                        found=Java.cast(value,C);
                    }
                }
            }
            if(Group.class.isInstance(v)){
                const group=Java.cast(v,Group);
                for(let i=group.getChildCount()-1;i>=0;i--)views.push(group.getChildAt(i));
            }
        }
        return found;
    }
    function refreshViewport(spec,adapters){
        const V=Java.use('android.view.View');
        for(const adapter of adapters){
            // Obfuscated fields can share a name with a method. Resolve the field explicitly.
            const field=adapter.getClass().getDeclaredField(spec.viewField);
            field.setAccessible(true);
            const raw=field.get(adapter);
            if(!raw)continue;
            const view=Java.cast(raw,V);
            if(!view.isAttachedToWindow()||!view.isShown()||!root.equals(view.getRootView()))continue;
            console.log('VI_NESHAN_RECENTER_TIMING '+token+' map='+view.getWidth()+'x'+view.getHeight()+' root='+root.getWidth()+'x'+root.getHeight());
            if(view.isLayoutRequested()||root.isLayoutRequested()||view.getWidth()!==root.getWidth()||
                view.getHeight()!==root.getHeight()||!view.getWidth()||!view.getHeight())return false;
            call(adapter,spec.refresh);
            console.log('VI_NESHAN_RECENTER_TIMING '+token+' viewport='+view.getWidth()+'x'+view.getHeight());
            return true;
        }
        return false;
    }
    function tick(){
        const started=Date.now();attempt++;
        if(!root){
            // Only inspect top-level windows. No recursive view traversal or map cache.
            const wm=Java.use('android.view.WindowManagerGlobal').getInstance();
            const f=wm.getClass().getDeclaredField('mViews');f.setAccessible(true);
            const roots=Java.cast(f.get(wm),Java.use('java.util.List')),V=Java.use('android.view.View');
            for(let i=0;i<roots.size();i++){
                const r=Java.cast(roots.get(i),V),d=r.getDisplay();
                if(d!==null&&Number(d.getDisplayId())===display&&String(d.getName())==='VoyahIran.MapPreview'&&r.isShown()){
                    if(root)return stop('multiple_card_windows');
                    root=Java.retain(r);
                }
            }
        }
        if(!root){schedule(tick,200);return;}
        const reason=valid();if(reason)return stop(reason);
        const native=NESHAN_PROFILE.cardRecenter;
        if(native && native.nativeControllerClass && native.nativeRecenterMethod){
            // Locate an existing controller off Main. Never instantiate or alter its fields.
            setTimeout(function(){Java.perform(function(){
                const matches=[],adapters=[],spec=native.viewport;
                function complete(){
                    Java.scheduleOnMainThread(function(){
                        try{
                            if(finished)return;
                            const reason=valid();if(reason)return stop(reason);
                            const controller=matches.length===1?matches[0]:matches.length&&spec?visibleController(native):null;
                            if(!controller)return stop(matches.length?'ambiguous_controller':'controller_missing');
                            if(spec&&!refreshViewport(spec,adapters)){
                                console.log('VI_NESHAN_RECENTER_TIMING '+token+' adapters='+adapters.length);
                                if(attempt<5)return schedule(tick,80);
                                return stop('viewport_not_ready');
                            }
                            call(controller,native.nativeRecenterMethod);
                            stop('native_invoked');
                        }catch(e){fail(e);}finally{matches.concat(adapters).forEach(function(v){v.${'$'}dispose();});}
                    });
                }
                Java.choose(native.nativeControllerClass,{
                    onMatch:function(instance){matches.push(Java.retain(instance));if(matches.length>1)return 'stop';},
                    onComplete:function(){
                        if(!spec||!matches.length)return complete();
                        Java.choose(spec.adapterClass,{
                            onMatch:function(instance){adapters.push(Java.retain(instance));},
                            onComplete:complete
                        });
                    }
                });
            });},0);
            return;
        }
        // followButton belongs to free driving, not active turn-by-turn navigation.
        const name=NESHAN_PROFILE.cardRecenter && NESHAN_PROFILE.cardRecenter.navigationButtonId;
        if(!name)return stop('unsupported_native_recenter');
        const resources=call(root,'getResources');
        const id=call(resources,'getIdentifier',name,'id',String(root.getContext().getPackageName()));
        const raw=id?root.findViewById(id):null;
        const b=raw===null?null:Java.cast(raw,Java.use('android.view.View'));
        console.log('VI_NESHAN_RECENTER_TIMING '+token+' attempt='+attempt+' lookupMs='+(Date.now()-started));
        let blocked=id?'view_missing':'resource_id_missing';
        if(b){
            const shown=call(b,'isShown'),attached=call(b,'isAttachedToWindow'),enabledButton=call(b,'isEnabled');
            const clickable=call(b,'isClickable'),listener=call(b,'hasOnClickListeners');
            blocked=!attached?'detached':!enabledButton?'disabled':!listener?'listener_missing':'none';
            console.log('VI_NESHAN_RECENTER_BUTTON '+token+' attempt='+attempt+' name='+name+' id='+id+' found=true class='+String(b.${'$'}className)+' shown='+shown+' visibility='+call(b,'getVisibility')+' attached='+attached+' enabled='+enabledButton+' clickable='+clickable+' listener='+listener+' blocked='+blocked);
            // performClick invokes the registered listener; isClickable is not its prerequisite.
            if(blocked==='none'){
                const clicked=call(b,'performClick');
                console.log('VI_NESHAN_RECENTER_BUTTON '+token+' performClick='+clicked);
                if(clicked)return stop('applied');
            }
        }else{
            console.log('VI_NESHAN_RECENTER_BUTTON '+token+' attempt='+attempt+' name='+name+' id='+id+' found=false blocked='+blocked);
        }
        // A hidden stock button can still dispatch its registered listener. If
        // it is not attached/enabled yet, retry without changing navigation state.
        schedule(tick,200);
    }
    // Acceptance is separate from completion: do not block the bridge/heartbeat for ten seconds.
    console.log('VI_NESHAN_RECENTER_RESULT '+token+' accepted');
    Java.perform(function(){schedule(tick,0);});
}
""".trimIndent()
}
