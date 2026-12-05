package com.abrar.voyahiran.feature.remote

import android.app.Dialog
import android.content.Context
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.content.res.ColorStateList
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.*
import androidx.core.content.res.ResourcesCompat
import com.abrar.voyahiran.R

/** Native reusable form/QR/result surface and modal styling. Navigation remains outside. */
internal class RemoteFlowView(context:Context,title:String,panelArtwork:Int?=null,panelTop:Float=173f):ViewGroup(context) {
    private data class Item(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float)
    private val items=mutableListOf<Item>()
    val dark=resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK==Configuration.UI_MODE_NIGHT_YES
    val ink=if(dark) 0xFFF7F8FB.toInt() else 0xFF202732.toInt()
    val muted=if(dark) 0xFFCAD0DD.toInt() else 0xFF53606E.toInt()
    private val normal=ResourcesCompat.getFont(context,com.abrar.raha.feedback.R.font.iransansx_regular)
    private val bold=ResourcesCompat.getFont(context,com.abrar.raha.feedback.R.font.iransansx_bold)
    fun shape(top:Int,bottom:Int,radius:Float=24f)=GradientDrawable(GradientDrawable.Orientation.TOP_BOTTOM,intArrayOf(top,bottom)).apply { cornerRadius=radius;setStroke(1,if(dark) 0xFF536176.toInt() else 0xFFCDD3DC.toInt()) }
    fun label(value:String,heavy:Boolean=false)=TextView(context).apply {
        text=value;typeface=if(heavy) bold else normal;setTextColor(ink)
        includeFontPadding=false;gravity=Gravity.CENTER;textDirection=TEXT_DIRECTION_RTL
    }
    fun button(value:String,positive:Boolean=true,destructive:Boolean=false,action:()->Unit)=Button(context).apply {
        text=value;typeface=bold;setTextColor(Color.WHITE);isAllCaps=false;includeFontPadding=false
        setPadding(8,0,8,0);minHeight=0;minimumHeight=0;backgroundTintList=null
        background=RippleDrawable(ColorStateList.valueOf(0x33FFFFFF),shape(
            if(destructive) 0xFFEB515B.toInt() else if(positive) 0xFF2B9DFF.toInt() else 0xFF586579.toInt(),
            if(destructive) 0xFFBB303D.toInt() else if(positive) 0xFF0089F9.toInt() else 0xFF394455.toInt()),null)
        setOnClickListener { action() }
    }
    fun input(value:String,hintValue:String,phone:Boolean=false)=EditText(context).apply {
        setText(value);hint=hintValue;typeface=normal;setTextColor(ink);setHintTextColor(muted)
        isSingleLine=true;setPadding(22,0,22,0);gravity=Gravity.CENTER_VERTICAL or Gravity.RIGHT
        setBackgroundResource(R.drawable.remote_form_input)
        filters=arrayOf(android.text.InputFilter.LengthFilter(if(phone) 32 else 40))
        if(phone) { inputType=android.text.InputType.TYPE_CLASS_PHONE;textDirection=TEXT_DIRECTION_LTR }
    }
    fun place(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f):View {
        items.add(Item(v,x,y,w,h,font));addView(v);return v
    }
    init {
        setBackgroundColor(if(dark) 0xFF141C27.toInt() else 0xFFF1F3F6.toInt())
        place(label(title,true).apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL },930f,55f,670f,82f,54f)
        place(View(context).apply { setBackgroundResource(panelArtwork ?: if(title=="اتصال گوشی") R.drawable.remote_qr_panel else R.drawable.remote_form_panel) },45f,panelTop,1585f,703f-panelTop)
    }
    override fun onMeasure(ws:Int,hs:Int) {
        val w=MeasureSpec.getSize(ws);val h=MeasureSpec.getSize(hs);setMeasuredDimension(w,h)
        val sx=w/1658f;val sy=h/763f
        items.forEach { i ->
            if(i.font>0) (i.view as? TextView)?.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,i.font*minOf(sx,sy))
            i.view.measure(MeasureSpec.makeMeasureSpec((i.w*sx).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec(maxOf(1,(i.h*sy).toInt()),MeasureSpec.EXACTLY))
        }
    }
    override fun onLayout(c:Boolean,l:Int,t:Int,r:Int,b:Int) { items.forEach { i ->
        val x=(i.x*width/1658f).toInt();val y=(i.y*height/763f).toInt();i.view.layout(x,y,x+i.view.measuredWidth,y+i.view.measuredHeight)
    } }
    fun icon(id:Int,color:Int)=ImageView(context).apply { setImageResource(id);importantForAccessibility=IMPORTANT_FOR_ACCESSIBILITY_NO }
    fun modal(title:String,message:String,symbol:String,positive:String,destructive:Boolean=false,onCancel:()->Unit,onConfirm:()->Unit):Dialog =
        RemoteDialog.show(this,title,message,symbol,positive,destructive,onCancel=onCancel,onConfirm=onConfirm)
}
