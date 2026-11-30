package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.ProgressBar
import android.widget.TextView
import com.abrar.voyahiran.R

/** Actual popup content, shared by install, mandatory update and repair. */
internal class RemoteInstallView(context:Context,update:Boolean,progress:Int?=null,complete:Boolean=false,error:String?=null,onStart:()->Unit,onCancel:()->Unit):ViewGroup(context) {
    private data class Item(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float)
    private val items=mutableListOf<Item>()
    init {
        setBackgroundResource(R.drawable.remote_timeout_panel)
        val style=RemoteFlowView(context,"")
        fun add(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f){items.add(Item(v,x,y,w,h,font));addView(v)}
        val title=when {complete->"تی‌باکس آماده است";error!=null->"فرآیند تکمیل نشد";progress!=null->if(update)"در حال به‌روزرسانی تی‌باکس" else "در حال نصب برنامه تی‌باکس";update->"تی‌باکس باید به‌روزرسانی شود";else->"نصب برنامه تی‌باکس"}
        add(style.icon(if(error!=null)R.drawable.ic_remote_warning else R.drawable.ic_remote_phone,style.ink),506f,24f,36f,46f)
        add(style.label(title,true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},30f,24f,464f,46f,27f)
        val message=when {complete->"اکنون می‌توانید گوشی خود را متصل کنید.";error!=null->"دوباره تلاش کنید. کد پیگیری: $error";else->"تا پایان فرآیند نصب، خودرو ثابت و در حالت P باشد. از خاموش‌کردن یا قطع برق خودرو اجتناب کنید."}
        add(style.label(message).apply {gravity=if(complete || error!=null) Gravity.CENTER else Gravity.RIGHT or Gravity.CENTER_VERTICAL},32f,90f,506f,110f,21f)
        if(progress!=null && !complete && error==null) {
            add(ProgressBar(context,null,android.R.attr.progressBarStyleHorizontal).apply {max=100;setProgress(progress);progressTintList=android.content.res.ColorStateList.valueOf(0xFF149CFB.toInt())},32f,222f,506f,10f)
            add(style.label(progress.toString().map { if(it in '0'..'9') '۰'+(it-'0') else it }.joinToString("")+"٪",true),220f,245f,130f,40f,24f)
        } else if(complete) {
            add(style.button("تمام",true){onStart()},32f,231f,506f,50f,25f)
        } else {
            add(style.button("بی‌خیال",false){onCancel()},32f,231f,244f,50f,25f)
            add(style.button(if(error==null)"شروع" else "تلاش دوباره",true){onStart()},294f,231f,244f,50f,25f)
        }
    }
    override fun onMeasure(w:Int,h:Int){val width=MeasureSpec.getSize(w);val scale=width/570f;setMeasuredDimension(width,(310f*scale).toInt());items.forEach{if(it.font>0)(it.view as TextView).setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,it.font*scale);it.view.measure(MeasureSpec.makeMeasureSpec((it.w*scale).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((it.h*scale).toInt(),MeasureSpec.EXACTLY))}}
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int){val scale=width/570f;items.forEach{val x=(it.x*scale).toInt();val y=(it.y*scale).toInt();it.view.layout(x,y,x+it.view.measuredWidth,y+it.view.measuredHeight)}}
}
