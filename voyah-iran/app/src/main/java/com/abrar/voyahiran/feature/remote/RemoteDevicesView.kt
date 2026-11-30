package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.content.res.ColorStateList
import android.graphics.drawable.RippleDrawable
import android.text.TextUtils
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.TextView
import com.abrar.voyahiran.R
import org.json.JSONArray
import org.json.JSONObject

/** Three equal persistent RTL slots. Each card owns a relative layout. */
internal class RemoteDevicesView(
    context:Context,devices:JSONArray,
    onAdd:(Int)->Unit,onEdit:(JSONObject)->Unit,onDelete:(JSONObject)->Unit,
    onRenew:(JSONObject)->Unit={},nowSeconds:Long=System.currentTimeMillis()/1000
):ViewGroup(context) {
    private val style=RemoteFlowView(context,"")
    private val title=style.label("ریموت کنترل",true).apply {gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL}
    private val cards=mutableListOf<RemoteDeviceCard>()
    init {
        setBackgroundColor(if(style.dark)0xFF141C27.toInt() else 0xFFF1F3F6.toInt())
        addView(title)
        repeat(3){index->
            val device=if(index<devices.length())devices.getJSONObject(index) else null
            cards.add(RemoteDeviceCard(context,device,nowSeconds,{onAdd(index)},
                {device?.let(onEdit)},{device?.let(onDelete)},{device?.let(onRenew)}).also(::addView))
        }
    }
    fun setRenewing(id:String,busy:Boolean){cards.firstOrNull{it.deviceId==id}?.setRenewing(busy)}
    override fun onMeasure(ws:Int,hs:Int){
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs);setMeasuredDimension(w,h)
        val sx=w/1658f;val sy=h/763f
        title.setTextSize(TypedValue.COMPLEX_UNIT_PX,62f*minOf(sx,sy))
        title.measure(MeasureSpec.makeMeasureSpec((440*sx).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((77*sy).toInt(),MeasureSpec.EXACTLY))
        cards.forEach{it.measure(MeasureSpec.makeMeasureSpec((508*sx).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((582*sy).toInt(),MeasureSpec.EXACTLY))}
    }
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int){
        val sx=width/1658f;val sy=height/763f
        val tx=(1160*sx).toInt();val ty=(20*sy).toInt();title.layout(tx,ty,tx+title.measuredWidth,ty+title.measuredHeight)
        cards.forEachIndexed{i,card->val x=((45+(2-i)*530)*sx).toInt();val y=(138*sy).toInt();card.layout(x,y,x+card.measuredWidth,y+card.measuredHeight)}
    }
}

private class RemoteDeviceCard(context:Context,device:JSONObject?,now:Long,onAdd:()->Unit,onEdit:()->Unit,onRevoke:()->Unit,onRenew:()->Unit):ViewGroup(context) {
    private data class Part(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float=0f)
    private val parts=mutableListOf<Part>()
    private val style=RemoteFlowView(context,"")
    val deviceId=device?.optString("id")
    private var renew:Button?=null
    private fun add(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f){parts.add(Part(v,x,y,w,h,font));addView(v)}
    private fun label(value:String,bold:Boolean=false)=style.label(value,bold).apply{isSingleLine=true;ellipsize=TextUtils.TruncateAt.END}
    init {
        setBackgroundResource(R.drawable.remote_device_card)
        if(device==null){
            isClickable=true;isFocusable=true;contentDescription="افزودن گوشی"
            foreground=RippleDrawable(ColorStateList.valueOf(0x334099FF),null,null)
            val blue=if(style.dark)0xFF63B5FF.toInt() else 0xFF247ED4.toInt()
            add(label("+").apply{setTextColor(blue)},40f,195f,428f,90f,82f)
            add(label("افزودن گوشی",true).apply{setTextColor(blue)},40f,290f,428f,60f,31f)
            setOnClickListener{onAdd()}
        } else {
            add(style.icon(R.drawable.ic_remote_phone,style.ink),434f,32f,40f,50f)
            add(label(device.getString("name"),true).apply{gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL;text=RemoteDevicePresentation.nameWithAccess(device.getString("name"),device.optLong("lastAccessAt"));contentDescription="${device.getString("name")}، آخرین دسترسی: ${RemoteDevicePresentation.accessTime(device.optLong("lastAccessAt"))}"},30f,10f,379f,58f,38f)
            add(label(device.optString("platform").ifBlank{"–"}).apply{gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL;textDirection=TEXT_DIRECTION_LTR},30f,67f,379f,36f,24f)
            val validity=RemoteDevicePresentation.validity(device.optLong("expiresAt"),now,style.dark)
            val remaining=device.optLong("expiresAt")-now
            val statusIcon=when { remaining<=0->R.drawable.ic_remote_expired; remaining<7*86400->R.drawable.ic_remote_clock; else->R.drawable.ic_remote_success }
            add(style.icon(statusIcon,validity.color),400f,120f,44f,44f)
            add(label(validity.text,true).apply{setTextColor(validity.color);gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},30f,116f,354f,52f,29f)
            val line=if(style.dark)0xFF657080.toInt() else 0xFFCDD3DC.toInt()
            add(View(context).apply{setBackgroundColor(line)},34f,184f,440f,1f)
            val numbers=device.optJSONArray("wakeNumbers")?:JSONArray()
            add(label("شماره‌های بیدارباش").apply{gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},34f,190f,440f,40f,26f)
            repeat(2){i->
                add(label(if(i==0)"شماره اول" else "شماره دوم").apply{gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL},300f,240f+i*58f,174f,42f,24f)
                add(label(RemoteDevicePresentation.number(numbers.optString(i,"")),true).apply{textDirection=TEXT_DIRECTION_LTR;gravity=Gravity.LEFT or Gravity.CENTER_VERTICAL},44f,240f+i*58f,246f,42f,31f)
            }
            renew=style.button("تمدید ۳۰ روزه",action=onRenew).also{add(it,28f,374f,452f,76f,32f)}
            fun action(text:String,icon:Int,color:Int,x:Float,width:Float,click:()->Unit){
                val group=RemoteCardAction(context,style,text,icon,color,click)
                add(group,x,472f,width,60f)
            }
            action("ویرایش",R.drawable.ic_remote_edit,if(style.dark)0xFF63B5FF.toInt() else 0xFF247ED4.toInt(),276f,202f,onEdit)
            action("لغو دسترسی",R.drawable.ic_remote_delete,if(style.dark)0xFFFF666B.toInt() else 0xFFB3261E.toInt(),30f,212f,onRevoke)
            add(View(context).apply{setBackgroundColor(line)},254f,486f,1f,32f)
        }
    }
    fun setRenewing(busy:Boolean){renew?.isEnabled=!busy;renew?.alpha=if(busy).6f else 1f}
    override fun onMeasure(ws:Int,hs:Int){
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs);setMeasuredDimension(w,h)
        val sx=w/508f;val sy=h/560f
        parts.forEach{p->
            if(p.font>0)(p.view as TextView).setTextSize(TypedValue.COMPLEX_UNIT_PX,p.font*minOf(sx,sy))
            p.view.measure(MeasureSpec.makeMeasureSpec((p.w*sx).toInt().coerceAtLeast(1),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((p.h*sy).toInt().coerceAtLeast(1),MeasureSpec.EXACTLY))
        }
    }
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int){parts.forEach{p->val x=(p.x*width/508f).toInt();val y=(p.y*height/560f).toInt();p.view.layout(x,y,x+p.view.measuredWidth,y+p.view.measuredHeight)}}
}

private class RemoteCardAction(context:Context,style:RemoteFlowView,text:String,icon:Int,color:Int,click:()->Unit):ViewGroup(context){
    private val label=style.label(text).apply{setTextColor(color);isSingleLine=true}
    private val image=style.icon(icon,color)
    init {addView(label);addView(image);isClickable=true;isFocusable=true;contentDescription=text;background=RippleDrawable(ColorStateList.valueOf(0x224099FF),null,null);setOnClickListener{click()}}
    override fun onMeasure(ws:Int,hs:Int){
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs);setMeasuredDimension(w,h)
        val scale=minOf(w/212f,h/60f);val icon=(28*scale).toInt();val gap=(8*scale).toInt()
        label.setTextSize(TypedValue.COMPLEX_UNIT_PX,26*scale)
        label.measure(MeasureSpec.makeMeasureSpec(w-icon-gap,MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(h,MeasureSpec.EXACTLY))
        image.measure(MeasureSpec.makeMeasureSpec(icon,MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(icon,MeasureSpec.EXACTLY))
    }
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int){label.layout(0,0,label.measuredWidth,height);val y=(height-image.measuredHeight)/2;image.layout(width-image.measuredWidth,y,width,y+image.measuredHeight)}
}
