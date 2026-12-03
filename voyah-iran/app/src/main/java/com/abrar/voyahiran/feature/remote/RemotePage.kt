package com.abrar.voyahiran.feature.remote

import android.graphics.Bitmap
import android.graphics.Color
import android.view.View
import android.widget.*
import android.view.Gravity
import androidx.activity.ComponentActivity
import androidx.lifecycle.lifecycleScope
import com.abrar.voyahiran.VoyahIranApplication
import kotlinx.coroutines.*
import com.abrar.voyahiran.feature.remote.install.*
import org.json.JSONArray
import org.json.JSONObject

class RemotePage(private val activity: ComponentActivity, private val root: LinearLayout, private val onExit:()->Unit = {}) {
    private var job: Job? = null
    private var qrDialog: android.app.Dialog? = null
    private var invitationId: String? = null
    private data class Draft(val name:String,val numbers:JSONArray)
    private var visible = false
    private val allowed get() = (activity.application as VoyahIranApplication).subscriptions.remoteAllowed
    fun close() { RemoteMotion.stop(root);val id=invitationId;invitationId=null;if(id!=null) activity.lifecycleScope.launch { runCatching { request(JSONObject().put("action","cancel-invite").put("id",id)) } }; visible=false; qrDialog?.setOnDismissListener(null);qrDialog?.dismiss();qrDialog=null;job?.cancel(); job = null }
    fun open() { close(); visible=true; job = activity.lifecycleScope.launch { refresh() } }
    private suspend fun request(body: JSONObject) = withContext(Dispatchers.IO) { RemoteApi.call(body) }
    private fun text(value: String) = TextView(activity).apply { text=value; textSize=24f; setPadding(20,20,20,20) }
    private suspend fun refresh() {
        if (!allowed) { showWelcome(false); return }
        // Cover the entire asynchronous installation/state lookup with the map loader.
        RemoteMotion.replace(root, remoteLoadingView(activity))
        try {
            if (!installationReady()) return
            val state=JSONObject(request(JSONObject().put("action","notice-state")))
            val devices = state.getJSONArray("devices")
            if (!allowed) { showWelcome(false); return }
            if (devices.length() == 0) { showWelcome(true); return }
            RemoteMotion.replace(root,RemoteDevicesView(activity,devices,
                onAdd={ index -> if(allowed) withVehicleKey { addPhone("گوشی ${index+1}") } },
                onEdit={ device -> if(allowed) withVehicleKey { edit(device) } },
                onDelete={ device -> if(allowed) withVehicleKey { confirmDelete(device) } },
                onRenew={device -> if(allowed) renew(device)},
                nowSeconds=state.getLong("now")
            ))
        } catch(e: CancellationException) { throw e }
        catch(e: Exception) { connectionError(e) { open() } }
    }
    private suspend fun installationReady():Boolean {
        if(TBoxInstallJob.state.value.running) { watchInstallation(true);return false }
        val info=withContext(Dispatchers.IO) {
            try {JSONObject(RemoteApi.call(JSONObject().put("action","installation-info")))}
            catch(e:Exception) {TBoxTransport(activity).use {it.connect();it.provision();it.info()}}
        }
        val action=TBoxVersionPolicy.action(if(info.optBoolean("installed",info.has("versionCode"))) info.optInt("versionCode") else null,info.optBoolean("complete"),TBoxPayload.requiredVersion())
        if(action==TBoxVersionPolicy.Action.READY)return true
        if(action==TBoxVersionPolicy.Action.INSTALL) {
            val welcome=RemoteEmptyView(activity,true,"نصب برنامه تی‌باکس") {if(allowed)showInstallDialog(false)}
            welcome.loadArtwork();RemoteMotion.replace(root,welcome)
        } else showInstallDialog(true)
        return false
    }
    private fun showInstallDialog(update:Boolean,progress:Int?=null,complete:Boolean=false,error:String?=null,stage:TBoxInstallStage=TBoxInstallStage.CONNECTING) {
        val existing=qrDialog?.takeIf {it.isShowing}
        val dialog=existing ?: android.app.Dialog(activity)
        val panel=RemoteInstallView(activity,update,progress,complete,error,stage=stage,onStart={
            dialog.dismiss()
            if(complete) open() else if(allowed) {TBoxInstallJob.start(activity);watchInstallation(update)}
        },onCancel={dialog.dismiss();onExit()})
        dialog.setContentView(panel)
        dialog.setCanceledOnTouchOutside(false)
        dialog.setCancelable(progress==null || complete || error!=null)
        dialog.setOnCancelListener {onExit()}
        dialog.window?.setBackgroundDrawableResource(android.R.color.transparent)
        dialog.window?.setWindowAnimations(com.abrar.voyahiran.R.style.RemoteDialogMotion)
        if(existing==null) dialog.show()
        val visibleBounds=android.graphics.Rect().also {root.getWindowVisibleDisplayFrame(it)}
        val availableWidth=minOf(root.rootView.width.takeIf {it>0} ?: visibleBounds.width(),visibleBounds.width())
        val availableHeight=minOf(root.rootView.height.takeIf {it>0} ?: visibleBounds.height(),visibleBounds.height())
        val designHeight=if(progress!=null && !complete && error==null)340f else 310f
        val scale=minOf(availableWidth*0.58f/570f,availableHeight*0.84f/designHeight)
        dialog.window?.decorView?.setPadding(0,0,0,0)
        dialog.window?.setLayout((570f*scale).toInt(),(designHeight*scale).toInt())
        qrDialog=dialog
    }
    private fun watchInstallation(update:Boolean) {
        job?.cancel()
        job=activity.lifecycleScope.launch {
            var displayed: TBoxInstallJob.State?=null
            TBoxInstallJob.state.collect { state ->
                if(visible && state!=displayed) {
                    displayed=state
                    showInstallDialog(update,if(state.running)state.progress else null,state.complete,state.error,state.stage)
                }
            }
        }
    }
    private suspend fun showWelcome(hasAccess: Boolean) {
        val welcome = RemoteEmptyView(activity, hasAccess) {
            if (allowed) withVehicleKey { addPhone("گوشی ۱") }
        }
        welcome.loadArtwork()
        RemoteMotion.replace(root,welcome)
    }
    private fun edit(device: JSONObject) = phoneForm(
        device.getString("name"),
        Draft(device.getString("name"),device.optJSONArray("wakeNumbers") ?: JSONArray()),
        device
    )
    private fun normalizeWakeNumber(raw:String):String? {
        var v=raw.map { c -> when(c) {
            in '۰'..'۹' -> '0'+(c-'۰')
            in '٠'..'٩' -> '0'+(c-'٠')
            else -> c
        } }.filterNot { it.isWhitespace() || it=='-' || it=='(' || it==')' }.joinToString("")
        if(v.startsWith("00")) v="+"+v.drop(2)
        if(v.length==11 && v.startsWith("09")) v="+98"+v.drop(1)
        if(v.length==12 && v.startsWith("989")) v="+"+v
        if(!Regex("\\+[1-9][0-9]{7,14}").matches(v)) return null
        if(v.startsWith("+98") && !Regex("\\+989[0-9]{9}").matches(v)) return null
        return v
    }
    private fun surface(title:String,panelArtwork:Int?=null,panelTop:Float=173f): RemoteFlowView {
        return RemoteFlowView(activity,title,panelArtwork,panelTop).also { RemoteMotion.replace(root,it) }
    }
    private fun addPhone(default:String, draft:Draft?=null) = phoneForm(default,draft)
    private fun phoneForm(default:String,draft:Draft?=null,device:JSONObject?=null) {
        job?.cancel()
        val page=surface(if(device==null) "افزودن گوشی" else "ویرایش گوشی")
        val nameInput=page.input(draft?.name ?: default,"نام گوشی")
        val first=page.input(draft?.numbers?.optString(0,"") ?: "","شماره اول",true)
        val second=page.input(draft?.numbers?.optString(1,"") ?: "","اختیاری",true)
        val formRight=1560f
        page.place(page.label("شماره‌های بیدارباش",true).apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL },620f,190f,formRight-620f,65f,39f)
        page.place(page.label("پیامک بیدارباش و لوکیشن فقط از این شماره‌ها پذیرفته می‌شود.").apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL },560f,255f,formRight-560f,55f,28f)
        listOf("نام گوشی","شماره اول","شماره دوم").forEachIndexed { n,label -> page.place(page.label(label).apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL },1325f,330f+n*90f,formRight-1325f,68f,31f) }
        listOf(nameInput,first,second).forEachIndexed { n,input -> page.place(input,565f,330f+n*90f,730f,68f,32f) }
        val phone=ImageView(activity).apply { scaleType=ImageView.ScaleType.FIT_CENTER }
        job=activity.lifecycleScope.launch {
            val bitmap=withContext(Dispatchers.IO) {
                RemoteArtwork.load(activity,"pairing-phone.webp")
            }
            phone.setImageBitmap(bitmap)
        }
        page.place(phone,50f,177f,575f,525f)
        page.place(page.button("بیخیال",false) { open() },560f,610f,430f,76f,34f)
        lateinit var submit:Button
        submit=page.button(if(device==null) "نمایش کد اتصال" else "ذخیره") {
            val value=nameInput.text.toString().trim()
            if(value.isEmpty()) { nameInput.error="نام گوشی را وارد کنید";return@button }
            val numbers=JSONArray();var valid=true
            listOf(first,second).forEachIndexed { n,input ->
                val raw=input.text.toString().trim();val normalized=normalizeWakeNumber(raw)
                val invalid=(device==null && n==0 && raw.isEmpty()) || (raw.isNotEmpty() && normalized==null)
                input.error=if(invalid) "شماره تلفن معتبر وارد کنید" else null
                if(invalid) valid=false
                numbers.put(normalized ?: "")
            }
            if(valid && allowed) {
                if(device==null) startPairing(Draft(value,numbers))
                else {
                    submit.isEnabled=false
                    job?.cancel();job=activity.lifecycleScope.launch {
                        try {
                            if(allowed) request(JSONObject().put("action","edit").put("id",device.getString("id")).put("name",value).put("wakeNumbers",numbers))
                            refresh()
                        } catch(e:CancellationException) { throw e }
                        catch(e:Exception) { error(e);submit.isEnabled=true }
                    }
                }
            }
        }
        page.place(submit,1030f,610f,530f,76f,34f)
    }
    private fun startPairing(draft:Draft) {
        job?.cancel()
        val creating=surface("اتصال گوشی")
        creating.place(creating.label("در حال ساخت کد اتصال…",true),600f,330f,950f,100f,40f)
        creating.place(creating.button("بیخیال",false) { open() },1020f,580f,530f,76f,34f)
        job=activity.lifecycleScope.launch {
            try {
                if(!allowed) { refresh();return@launch }
                val old=invitationId
                if(old!=null) { request(JSONObject().put("action","cancel-invite").put("id",old));invitationId=null }
                val data=request(JSONObject().put("action","invite").put("name",draft.name).put("wakeNumbers",draft.numbers))
                val response=JSONObject(data)
                invitationId=response.getString("invitation")
                val validity=response.optInt("validForSeconds",60).coerceIn(1,60)
                val deadline=android.os.SystemClock.elapsedRealtime()+validity*1000L
                val bitmap=withContext(Dispatchers.Default) {
                    val matrix=com.google.zxing.qrcode.QRCodeWriter().encode(data,com.google.zxing.BarcodeFormat.QR_CODE,440,440,mapOf(com.google.zxing.EncodeHintType.CHARACTER_SET to "UTF-8",com.google.zxing.EncodeHintType.MARGIN to 2))
                    val bounds=requireNotNull(matrix.enclosingRectangle)
                    val left=bounds[0];val top=bounds[1];val width=bounds[2];val height=bounds[3]
                    Bitmap.createBitmap(IntArray(width*height) { if(matrix[left+it%width,top+it/width]) Color.BLACK else Color.WHITE },width,height,Bitmap.Config.ARGB_8888)
                }
                val page=surface("اتصال گوشی")
                val right=1560f
                fun aligned(value:String,bold:Boolean=false)=page.label(value,bold).apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL }
                page.place(RemoteQrView(activity,bitmap),185.5f,230.5f,389f,389f)
                page.place(aligned("کد را با برنامه ریموت اسکن کنید",true),690f,195f,right-690f,65f,42f)
                page.place(page.icon(com.abrar.voyahiran.R.drawable.ic_remote_phone,page.ink),1490f,295f,60f,70f)
                page.place(aligned(draft.name,true),740f,300.7f,753f,65f,38f)
                listOf(380f,455f,530f).forEach { y ->
                    page.place(View(activity).apply { setBackgroundColor(0xFF8490A1.toInt()) },740f,y,800f,1.5f)
                }
                page.place(aligned("در انتظار اتصال گوشی"),740f,390f,800f,55f,31f)
                page.place(aligned("اعتبار کد"),1370f,465f,170f,55f,29f)
                val countdown=aligned("",true)
                page.place(countdown,1157f,465f,210f,55f,39f)
                page.place(aligned("ریموت را روی گوشی باز کنید و افزودن خودرو را بزنید."),690f,545f,850f,50f,27f)
                page.place(page.button("بیخیال",false) { open() },1135f,615f,425f,76f,36f)
                val ticker=launch {
                    while(isActive) {
                        val seconds=((deadline-android.os.SystemClock.elapsedRealtime()+999)/1000).coerceAtLeast(0)
                        countdown.text="%02d:%02d".format(seconds/60,seconds%60)
                        delay(250)
                    }
                }
                try {
                    while(android.os.SystemClock.elapsedRealtime()<deadline) {
                        if(!allowed) { invitationId=null;refresh();return@launch }
                        val devices=JSONArray(request(JSONObject().put("action","list")))
                        val paired=(0 until devices.length()).map { devices.getJSONObject(it) }.firstOrNull { it.optString("invitationId")==invitationId }
                        if(paired!=null) { invitationId=null;success(draft.name);return@launch }
                        delay(1500)
                    }
                } finally { ticker.cancel() }
                qrDialog=page.modal("مهلت اتصال تمام شد","برای ادامه، کد جدید بسازید.","◷","ساخت کد جدید",onCancel={open()},onConfirm={ startPairing(draft) })
            } catch(e:CancellationException) { throw e }
            catch(e:Exception) { connectionError(e,cancel={addPhone(draft.name,draft)}) { startPairing(draft) } }
        }
    }
    private fun success(name:String) {
        val page=surface("اتصال گوشی",com.abrar.voyahiran.R.drawable.remote_success_panel,161f)
        page.place(page.icon(com.abrar.voyahiran.R.drawable.ic_remote_success,0xFF72E652.toInt()),776.7f,213.7f,156.6f,156.6f)
        page.place(page.label("گوشی با موفقیت متصل شد",true),280f,381f,1150f,85f,54.9f)
        page.place(page.label(name),380f,477f,950f,55f,40f)
        page.place(page.button("تمام") { open() },563f,583f,584f,95f,44f)
    }
    private fun withVehicleKey(action:()->Unit) {
        activity.lifecycleScope.launch {
            try {
                request(JSONObject().put("action","management-check"))
                if(visible && allowed) action()
            } catch(e:CancellationException) {throw e}
            catch(e:Exception) {error(e)}
        }
    }
    private fun connectionError(e:Exception,cancel:()->Unit={},retry:()->Unit) {
        if(e is RemoteKeyRequiredException) {qrDialog=RemoteKeyRequiredView.show(activity);return}
        com.abrar.voyahiran.core.logging.AppLog.error("Remote","Remote operation failed",e)
        val page=RemoteFlowView(activity,"ریموت کنترل")
        qrDialog=page.modal("ارتباط برقرار نشد","ارتباط با تی‌باکس برقرار نشد. دوباره تلاش کنید.","⚠","تلاش دوباره",onCancel=cancel,onConfirm=retry)
    }
    private fun renew(device:JSONObject) {
        if(!allowed)return
        val id=device.getString("id")
        val page=root.getChildAt(0) as? RemoteDevicesView ?: return
        page.setRenewing(id,true)
        job?.cancel();job=activity.lifecycleScope.launch {
            try {
                request(JSONObject().put("action","renew").put("id",id))
                if(visible && allowed)refresh()
            } catch(e:CancellationException){throw e}
            catch(e:Exception){error(e)}
            finally {page.setRenewing(id,false)}
        }
    }
    private fun confirmDelete(device:JSONObject) {
        val page=RemoteFlowView(activity,"ریموت کنترل")
        qrDialog=page.modal("لغو دسترسی گوشی","دسترسی «${device.getString("name")}» و شماره‌های بیدارباش آن لغو می‌شود.","×","لغو دسترسی",true,onCancel={},onConfirm={
            job?.cancel();job=activity.lifecycleScope.launch {
                try {
                    if(allowed) request(JSONObject().put("action","delete").put("id",device.getString("id")))
                    refresh()
                } catch(e:CancellationException) { throw e }
                catch(e:Exception) { connectionError(e) { confirmDelete(device) } }
            }
        })
    }
    private fun error(e: Exception) { if(e is RemoteKeyRequiredException) {qrDialog=RemoteKeyRequiredView.show(activity);return}; com.abrar.voyahiran.core.logging.AppLog.error("Remote","Remote operation failed",e); Toast.makeText(activity,"ارتباط با خودرو برقرار نشد؛ دوباره تلاش کنید.",Toast.LENGTH_LONG).show() }
}
