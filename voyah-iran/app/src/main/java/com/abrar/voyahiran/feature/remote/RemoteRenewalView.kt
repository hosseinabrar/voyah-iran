package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import com.abrar.voyahiran.R
import org.json.JSONArray

/** Popup 2: same overlay host as owner notice; actual native controls, no image UI. */
internal class RemoteRenewalView(
    context:Context,devices:JSONArray,nowSeconds:Long,renewed:Set<String>,busy:Boolean,
    onRenew:(String)->Unit,onRevoke:(String)->Unit,onClose:()->Unit
):ViewGroup(context) {
    private data class Part(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float=0f)
    private val parts=mutableListOf<Part>()
    private val style=RemoteFlowView(context,"")
    private var scale=1f
    init {
        setBackgroundResource(R.drawable.remote_renewal_panel)
        fun add(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f){parts.add(Part(v,x,y,w,h,font));addView(v)}
        fun label(text:String,bold:Boolean=false)=style.label(text,bold).apply {isSingleLine=true;ellipsize=android.text.TextUtils.TruncateAt.END}
        add(style.icon(R.drawable.ic_remote_calendar,style.ink),1115f,28f,50f,50f)
        add(label("یادآوری تمدید دسترسی",true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},60f,16f,1033f,74f,46f)
        add(label("این گوشی‌ها می‌توانند خودرو را از راه دور کنترل کنند.").apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},60f,94f,1105f,50f,27f)
        val count=devices.length().coerceAtMost(3)
        val rowHeight=104f
        val dividerOffset=100f
        val phoneWidth=34f
        val phoneHeight=40f
        val top=166f+(3-count)*rowHeight/2
        repeat(count){i ->
            val d=devices.getJSONObject(i);val id=d.getString("id");val y=top+i*rowHeight
            // Keep the existing horizontal center; center vertically between row dividers.
            add(style.icon(R.drawable.ic_remote_phone,style.ink),1135f-phoneWidth/2,y+dividerOffset-rowHeight/2-phoneHeight/2,phoneWidth,phoneHeight)
            add(label(d.optString("name"),true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},919f,y+7f,182f,48f,30f)
            add(label(d.optString("platform").ifBlank {"–"}).apply {textDirection=TEXT_DIRECTION_LTR;gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},945f,y+45f,156f,27f,24f)
            add(label("آخرین دسترسی: ${RemoteDevicePresentation.accessTime(d.optLong("lastAccessAt"))}").apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},690f,y+77f,411f,22f,15f)
            val numbers=d.optJSONArray("wakeNumbers")?:JSONArray()
            repeat(2){n ->
                val number=numbers.optString(n,"")
                add(label(RemoteDevicePresentation.number(number),true).apply {textDirection=TEXT_DIRECTION_LTR},690f,y+9f+n*38,219f,38f,28f)
            }
            val validity=RemoteDevicePresentation.validity(d.optLong("expiresAt"),nowSeconds,style.dark)
            add(label(validity.text,true).apply {setTextColor(validity.color)},437f,y+20f,242f,56f,26f)
            val done=id in renewed
            val renew=style.button(if(done) "تمدید شد" else "تمدید ۳۰ روزه") {onRenew(id)}.apply {
                isEnabled=!done && !busy;alpha=if(busy&&!done).6f else 1f
                if(done){background=style.shape(0xFF307F33.toInt(),0xFF255A2A.toInt());setPadding(0,0,32,0)}
            }
            add(renew,237f,y+20f,197f,58f,26f)
            if(done)add(style.icon(R.drawable.ic_remote_success,style.ink),395f,y+36f,25f,25f)
            add(label("لغو دسترسی",true).apply {setTextColor(if(style.dark)0xFFFF666B.toInt() else 0xFFB3261E.toInt());isEnabled=!busy;setOnClickListener {onRevoke(id)}},48f,y+20f,178f,58f,26f)
            if(i<count-1)add(View(context).apply {setBackgroundColor(if(style.dark)0xFF566477.toInt() else 0xFFC8D0DC.toInt())},35f,y+dividerOffset,1135f,1f)
        }
        add(style.button(if(renewed.isEmpty()) "بعداً" else "بستن",positive=renewed.isNotEmpty(),action=onClose).apply {isEnabled=!busy},164f,510f,880f,72f,34f)
        contentDescription="یادآوری تمدید دسترسی گوشی‌ها"
    }
    override fun onMeasure(ws:Int,hs:Int){
        scale=minOf(MeasureSpec.getSize(ws)/1208f,MeasureSpec.getSize(hs)/610f)
        setMeasuredDimension((1208*scale).toInt(),(610*scale).toInt())
        parts.forEach{p ->
            if(p.font>0)(p.view as TextView).setTextSize(TypedValue.COMPLEX_UNIT_PX,p.font*scale)
            p.view.measure(MeasureSpec.makeMeasureSpec((p.w*scale).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((p.h*scale).toInt().coerceAtLeast(1),MeasureSpec.EXACTLY))
        }
    }
    override fun onLayout(changed:Boolean,l:Int,t:Int,r:Int,b:Int){parts.forEach{p ->val x=(p.x*scale).toInt();val y=(p.y*scale).toInt();p.view.layout(x,y,x+p.view.measuredWidth,y+p.view.measuredHeight)}}
}
