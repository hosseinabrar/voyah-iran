package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.graphics.Bitmap
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.ImageView
import android.widget.TextView
import com.abrar.voyahiran.R
import org.json.JSONArray

/** Native labels and button over shared panel artwork; no screenshot-as-UI. */
internal class RemoteNoticeView(context:Context, devices:JSONArray, phone:Bitmap, cap:Bitmap, body:Bitmap,
    onManage:()->Unit):ViewGroup(context) {
    private data class Part(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float=0f)
    private val parts=mutableListOf<Part>()
    private val style=RemoteFlowView(context,"")
    private val bar=NoticeBar(context,cap,body)
    private var scale=1f
    init {
        setBackgroundResource(R.drawable.remote_notice_panel)
        fun add(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f) {parts.add(Part(v,x,y,w,h,font));addView(v)}
        fun label(s:String,bold:Boolean=false)=style.label(s,bold).apply { isSingleLine=true;ellipsize=android.text.TextUtils.TruncateAt.END }
        add(label("دسترسی ریموت فعال است",true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},54f,22f,1100f,72f,46f)
        add(label("این گوشی‌ها می‌توانند خودرو را از راه دور کنترل کنند.").apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},54f,98f,1100f,48f,27f)
        add(ImageView(context).apply {setImageBitmap(phone);scaleType=ImageView.ScaleType.FIT_CENTER},-28f,65f,470f,564f)
        add(ImageView(context).apply {setImageResource(R.drawable.ic_remote_connection)},205f,415f,126f,126f)
        // Equal fixed slots prevent a missing second number shifting any other column.
        val count=devices.length().coerceAtMost(3)
        val rowHeight=98f
        val top=156f+(3-count)*rowHeight/2
        repeat(count) { i ->
            val d=devices.getJSONObject(i);val y=top+i*rowHeight
            add(style.icon(R.drawable.ic_remote_phone,style.ink),1110f,y+27f,34f,40f)
            add(label(d.optString("name"),true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},914f,y+14f,181f,48f,30f)
            add(label(d.optString("platform").ifBlank { "–" },true).apply {textDirection=TEXT_DIRECTION_LTR;gravity=Gravity.CENTER},704f,y+(rowHeight-48f)/2,180f,48f,28f)
            add(label("آخرین دسترسی: ${RemoteDevicePresentation.accessTime(d.optLong("lastAccessAt"))}").apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},704f,y+56f,391f,27f,15f)
            val numbers=d.optJSONArray("wakeNumbers") ?: JSONArray()
            repeat(2) { n ->
                val raw=numbers.optString(n,"")
                val display=if(raw.startsWith("+98") && raw.length==13) "0"+raw.drop(3) else raw
                add(label(display.ifBlank { "–" },true).apply {textDirection=TEXT_DIRECTION_LTR},382f,y+5f+n*40,285f,40f,32f)
            }
            add(View(context).apply {setBackgroundColor(if(style.dark)0xFF566477.toInt() else 0xFFC8D0DC.toInt())},370f,y+97f,784f,1f)
        }
        add(style.button("مدیریت دسترسی",action=onManage),480f,492f,520f,76f,34f)
        add(bar,75f,622f,1060f,10f)
        contentDescription="گوشی‌های دارای دسترسی ریموت"
    }
    fun progress(fraction:Float) {bar.animateProgress(fraction)}
    override fun onMeasure(ws:Int,hs:Int) {
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs)
        scale=minOf(w/1208f,h/680f)
        setMeasuredDimension((1208*scale).toInt(),(680*scale).toInt())
        parts.forEach { p ->
            if(p.font>0)(p.view as TextView).setTextSize(TypedValue.COMPLEX_UNIT_PX,p.font*scale)
            p.view.measure(MeasureSpec.makeMeasureSpec((p.w*scale).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((p.h*scale).toInt().coerceAtLeast(1),MeasureSpec.EXACTLY))
        }
    }
    override fun onLayout(changed:Boolean,l:Int,t:Int,r:Int,b:Int) {parts.forEach { p ->
        val x=(p.x*scale).toInt();val y=(p.y*scale).toInt();p.view.layout(x,y,x+p.view.measuredWidth,y+p.view.measuredHeight)
    } }
}

/** Same baked cap/body as LauncherClockStack's battery/fuel bar; only fill width changes. */
internal class NoticeBar(context:Context,cap:Bitmap,body:Bitmap):ViewGroup(context) {
    private val left=ImageView(context).apply {setImageBitmap(cap);scaleType=ImageView.ScaleType.FIT_XY}
    private val middle=ImageView(context).apply {setImageBitmap(body);scaleType=ImageView.ScaleType.FIT_XY}
    private val right=ImageView(context).apply {setImageBitmap(cap);scaleType=ImageView.ScaleType.FIT_XY}
    var fraction=1f
        set(value) {val next=value.coerceIn(0f,1f);if(field==next)return;field=next;requestLayout()}
    private var target=1f
    private var animator:android.animation.ValueAnimator?=null
    fun animateProgress(value:Float) {
        val next=value.coerceIn(0f,1f)
        // The owner loop repeats the same server sample. Never restart animation
        // for that repeated value; ValueAnimator follows display vsync, not polling.
        if(next==target)return
        target=next
        animator?.cancel()
        animator=android.animation.ValueAnimator.ofFloat(fraction,next).apply {
            duration=250L
            interpolator=android.view.animation.LinearInterpolator()
            addUpdateListener {fraction=it.animatedValue as Float}
            start()
        }
    }
    override fun onDetachedFromWindow() {animator?.cancel();animator=null;super.onDetachedFromWindow()}
    init {addView(left);addView(middle);addView(right);importantForAccessibility=IMPORTANT_FOR_ACCESSIBILITY_NO}
    override fun onMeasure(ws:Int,hs:Int) {
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs);setMeasuredDimension(w,h)
        val fill=(w*fraction).toInt();val cap=minOf(h,fill)
        listOf(left to cap,middle to (fill-cap).coerceAtLeast(0),right to cap).forEach { (v,x) ->v.measure(MeasureSpec.makeMeasureSpec(x,MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(h,MeasureSpec.EXACTLY)) }
    }
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int) {
        val fill=(width*fraction).toInt();val cap=minOf(height,fill)
        val start=(width-fill)/2
        left.layout(start,0,start+cap,height);middle.layout(start+cap/2,0,start+fill-cap/2,height);right.layout(start+fill-cap,0,start+fill,height)
        visibility=if(fill>0) VISIBLE else INVISIBLE
    }
}
