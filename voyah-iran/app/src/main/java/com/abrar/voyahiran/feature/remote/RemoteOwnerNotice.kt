package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.PixelFormat
import android.os.SystemClock
import android.view.Gravity
import android.view.WindowManager
import android.view.ViewGroup
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import android.widget.FrameLayout
import com.abrar.raha.feedback.RahaOverlayService
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import com.abrar.voyahiran.feature.drivememory.data.CanDriveGateway
import com.abrar.voyahiran.feature.drivememory.data.CanField
import com.abrar.voyahiran.feature.launcher.LauncherAvmVisibility
import com.abrar.voyahiran.ui.MainActivity
import kotlinx.coroutines.*
import org.json.JSONArray
import org.json.JSONObject

/** Owned by the always-on subscription service, independent of launcher and Raha switches. */
internal class RemoteOwnerNotice(private val context:Context,private val allowed:()->Boolean) {
    private val scope=CoroutineScope(SupervisorJob()+Dispatchers.Main.immediate)
    // Local CAN/camera can veto display, but cannot approve remote access.
    // The TBox's independently observed READY session owns that decision.
    private val policy=RemoteNoticePolicy()
    private val camera=LauncherAvmVisibility(context)
    private var cameraState:Boolean?=null
    private var cameraAt=0L
    private var readyAt=0L
    private var devices=JSONArray()
    private var devicesAt=0L
    private var challenge=""
    private var digest=""
    private var session=""
    private var reminder=false
    private var serverNow=0L
    private val renewed=mutableSetOf<String>()
    private val requests=Mutex()
    private var keyError:ViewGroup?=null
    private var operationBusy=false
    private var closeRequested=false
    private var serverPending=true
    private var serverReady=false
    private var serverRemaining=5000L
    private var lastDraw=0L
    private var visibleForReceipt=false
    private var manageAfterNotice=false
    private var art:List<Bitmap>?=null
    private var window:FrameLayout?=null
    private var panel:ViewGroup?=null
    private var manager:WindowManager?=null
    private var host:RahaOverlayService?=null
    private val can=CanDriveGateway(context) { signal ->
        scope.launch {
            when(signal.field) {
                CanField.READY -> ready(signal.value)
                CanField.DISCONNECTED -> ready(null)
                else -> Unit
            }
        }
    }
    private fun ready(value:Int?) {policy.observeReady(value);readyAt=SystemClock.elapsedRealtime()}
    fun start() {
        camera.start()
        scope.launch {
            try { art=withContext(Dispatchers.IO) {
                listOf(RemoteArtwork.load(context,"pairing-phone.webp")) + listOf("cap","body").map {
                    context.assets.open("passenger/baked/clock-stack-bar-blue-$it.png").use(BitmapFactory::decodeStream)!!
                }
            } } catch(e:Exception) {AppLog.error("RemoteNotice","Artwork unavailable",e)}
        }
        scope.launch {
            while(isActive) {
                try { if(allowed())ready(withContext(Dispatchers.IO) {can.readReadyState()}) else ready(null) }
                catch(e:CancellationException) {throw e}
                catch(e:Exception) {ready(null);AppLog.changed("RemoteNoticeCAN","READY unavailable: ${e.javaClass.simpleName}")}
                delay(500)
            }
        }
        scope.launch {
            var retryAt=0L
            while(isActive) {
                cameraState=withContext(Dispatchers.IO) {camera.state()}
                cameraAt=SystemClock.elapsedRealtime()
                if(cameraState==null && cameraAt>=retryAt) {camera.stop();camera.start();retryAt=cameraAt+10_000}
                delay(100)
            }
        }
        scope.launch {
            while(isActive) {
                if(allowed()) {
                    try {
                        requests.withLock {
                            val response=withContext(Dispatchers.IO) {RemoteApi.call(JSONObject().put("action","notice-state"))}
                            applyState(JSONObject(response))
                            if(serverPending && challenge.isNotEmpty())sendBeat()
                        }
                    } catch(e:CancellationException) {throw e}
                    catch(e:Exception) {devicesAt=0;visibleForReceipt=false;AppLog.changed("RemoteNoticeList","Authenticated phone list unavailable: ${e.javaClass.simpleName}")}
                } else {devices=JSONArray();devicesAt=0;visibleForReceipt=false}
                delay(250)
            }
        }
        scope.launch {
            var retryAt=0L
            while(isActive) {
                if(allowed() && RahaOverlayService.instance==null && SystemClock.elapsedRealtime()>=retryAt) {
                    // Same high-priority host setup as Raha, without enabling voice capture.
                    retryAt=SystemClock.elapsedRealtime()+30_000
                    withContext(Dispatchers.IO) {runCatching {ProcessCommandRunner().run(listOf("su","0","raha-overlay","enable"),8)} }
                }
                delay(1000)
            }
        }
        scope.launch {
            while(isActive) {
                val now=SystemClock.elapsedRealtime()
                val cameraNow=if(now-cameraAt<500)cameraState else null
                val show=allowed() && serverPending && serverReady && now-readyAt<2000 && now-devicesAt<1500 && devicesAt>0 && art!=null &&
                    RahaOverlayService.instance!=null && policy.eligible(cameraNow,devices.length()>0)
                if(!show || (window!=null && (host!==RahaOverlayService.instance || window?.isAttachedToWindow!=true)))hide()
                if(show && window==null)attach()
                val root=window
                visibleForReceipt=show && root!=null && root.isShown && root.hasWindowFocus() &&
                    root.alpha>=.99f && root.windowVisibility==android.view.View.VISIBLE && now-lastDraw<200 &&
                    context.getSystemService(android.os.PowerManager::class.java).isInteractive &&
                    !context.getSystemService(android.app.KeyguardManager::class.java).isKeyguardLocked &&
                    host?.isUnobscured(panel ?: root)==true
                if(closeRequested && visibleForReceipt && !operationBusy) {
                    closeRequested=false;noticeAction("notice-dismiss")
                }
                root?.postInvalidateOnAnimation()
                (panel as? RemoteNoticeView)?.progress(serverRemaining/5000f)
                if(!serverPending && manageAfterNotice) {manageAfterNotice=false;openManagement()}
                delay(32)
            }
        }
    }
    private fun attach() {
        val service=RahaOverlayService.instance ?: return
        val images=art ?: return
        val wm=service.getSystemService(WindowManager::class.java)
        val root=RemoteNoticeWindow(context,{reminder},{requestClose()}).apply {
            setBackgroundColor(0x99000000.toInt());isClickable=true;filterTouchesWhenObscured=true
            viewTreeObserver.addOnDrawListener {lastDraw=SystemClock.elapsedRealtime()}
        }
        val content=createPanel(images)
        val metrics=context.resources.displayMetrics
        val height=if(reminder)610f else 680f
        val width=minOf(metrics.widthPixels*.68f,metrics.heightPixels*.90f*1208f/height).toInt()
        root.addView(content,FrameLayout.LayoutParams(width,(width*height/1208f).toInt(),Gravity.CENTER))
        val params=WindowManager.LayoutParams(-1,-1,WindowManager.LayoutParams.TYPE_ACCESSIBILITY_OVERLAY,
            WindowManager.LayoutParams.FLAG_SECURE or WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN,
            PixelFormat.TRANSLUCENT).apply {gravity=Gravity.TOP or Gravity.START;setTitle("Voyah remote access notice")}
        try {wm.addView(root,params);window=root;panel=content;manager=wm;host=service
            root.alpha=0f;root.animate().alpha(1f).setDuration(160).start()
        } catch(e:Exception) {AppLog.error("RemoteNotice","Overlay attach failed",e)}
    }
    private fun createPanel(images:List<Bitmap>):ViewGroup {
        // Service configuration can retain day mode while the vehicle UI is dark.
        val config=android.content.res.Configuration(context.resources.configuration)
        config.uiMode=(config.uiMode and android.content.res.Configuration.UI_MODE_NIGHT_MASK.inv()) or
            (if(com.abrar.voyahiran.feature.launcher.LauncherTheme.isLight()) android.content.res.Configuration.UI_MODE_NIGHT_NO else android.content.res.Configuration.UI_MODE_NIGHT_YES)
        val themed=android.view.ContextThemeWrapper(context.createConfigurationContext(config),com.abrar.voyahiran.R.style.Theme_VoyahIran)
        return if(reminder) {
        RemoteRenewalView(themed,devices,serverNow,renewed,operationBusy,
            {noticeAction("notice-renew",it)},{noticeAction("notice-revoke",it)},{requestClose()})
    } else RemoteNoticeView(themed,devices,images[0],images[1],images[2]) {
        if(visibleForReceipt)manageAfterNotice=true
    }
    }
    private fun applyState(state:JSONObject,forceRebuild:Boolean=false) {
        val nextSession=state.getString("session")
        val newSession=session!=nextSession
        if(newSession){session=nextSession;renewed.clear();manageAfterNotice=false;closeRequested=false}
        val nextChallenge=state.getString("challenge")
        val nextDigest=state.getString("digest")
        val nextReminder=state.getBoolean("reminder")
        val nextDevices=state.getJSONArray("devices")
        val nextNow=state.getLong("now")
        val rebuild=forceRebuild || challenge!=nextChallenge || digest!=nextDigest ||
            dayLabels(devices,serverNow)!=dayLabels(nextDevices,nextNow) || accessLabels(devices)!=accessLabels(nextDevices)
        if(newSession || reminder!=nextReminder)hide()
        challenge=nextChallenge;digest=nextDigest;reminder=nextReminder
        devices=nextDevices;check(devices.length()<=3)
        serverNow=nextNow
        serverPending=state.getBoolean("pending");serverReady=state.getBoolean("ready")
        serverRemaining=state.getLong("remainingMs");devicesAt=SystemClock.elapsedRealtime()
        if(rebuild && window!=null && art!=null) {
            val root=window!!;val old=panel!!;val params=old.layoutParams
            root.removeView(old);panel=createPanel(art!!);root.addView(panel,0,params)
            visibleForReceipt=false;lastDraw=0
        }
    }
    private fun accessLabels(list:JSONArray)=(0 until list.length()).map {list.getJSONObject(it).optLong("lastAccessAt")/60}
    private fun dayLabels(list:JSONArray,now:Long)=(0 until list.length()).map {
        val remaining=list.getJSONObject(it).optLong("expiresAt")-now
        if(remaining<=0)0L else (remaining+86399)/86400
    }
    private suspend fun sendBeat() {
        val body=JSONObject().put("action","notice-beat").put("challenge",challenge)
            .put("digest",digest).put("visible",visibleForReceipt)
        withContext(Dispatchers.IO){RemoteApi.call(body)}
    }
    private fun requestClose() {
        if(keyError!=null) {dismissKeyError();return}
        // Back during entrance animation or a pending row write is not lost.
        // Dispatch once the visible-frame proof and authenticated channel are ready.
        if(reminder)closeRequested=true
    }
    private fun noticeAction(action:String,id:String="") {
        if(operationBusy || keyError!=null || !visibleForReceipt || !reminder)return
        operationBusy=true
        scope.launch {
            try {
                requests.withLock {
                    // Explicit Back/close is a user acknowledgement, not an
                    // automatic timer expiry; bind it to a fresh visibility beat.
                    if(!visibleForReceipt)return@withLock
                    sendBeat()
                    val body=JSONObject().put("action",action).put("id",id)
                        .put("challenge",challenge).put("digest",digest)
                    val response=withContext(Dispatchers.IO){RemoteApi.call(body)}
                    if(action=="notice-renew")renewed.add(id)
                    operationBusy=false
                    applyState(JSONObject(response),forceRebuild=true)
                }
            } catch(e:CancellationException){throw e}
            catch(e:Exception){
                AppLog.error("RemoteNotice","Access management failed",e)
                if(e is RemoteKeyRequiredException) showKeyError()
                else android.widget.Toast.makeText(context,"ارتباط با خودرو برقرار نشد؛ دوباره تلاش کنید.",android.widget.Toast.LENGTH_LONG).show()
            } finally {operationBusy=false}
        }
    }
    private fun dismissKeyError() {
        keyError?.let { window?.removeView(it) };keyError=null
    }
    private fun showKeyError() {
        val root=window ?: return
        dismissKeyError()
        val overlay=FrameLayout(context).apply {setBackgroundColor(0x99000000.toInt());isClickable=true;filterTouchesWhenObscured=true}
        val width=(context.resources.displayMetrics.widthPixels*390f/1161f).toInt()
        overlay.addView(RemoteKeyRequiredView(context){dismissKeyError()},FrameLayout.LayoutParams(width,(width*228f/390f).toInt(),Gravity.CENTER))
        keyError=overlay;root.addView(overlay,FrameLayout.LayoutParams(-1,-1))
    }
    private fun openManagement() {
        context.startActivity(Intent(context,MainActivity::class.java)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            .putExtra(OPEN_REMOTE,true))
    }
    private fun hide() {
        dismissKeyError()
        visibleForReceipt=false;lastDraw=0
        val root=window ?: return
        root.animate().cancel()
        // Immediate removal on camera activation; never animate over a camera frame.
        try {manager?.removeViewImmediate(root);window=null;panel=null;manager=null;host=null}
        catch(e:IllegalArgumentException) {window=null;panel=null;manager=null;host=null}
        catch(e:Exception) {root.visibility=android.view.View.GONE;AppLog.error("RemoteNotice","Overlay removal failed",e)}
    }
    fun close() {scope.cancel();hide();camera.stop();can.close()}
    companion object {const val OPEN_REMOTE="com.abrar.voyahiran.OPEN_REMOTE"}
}
