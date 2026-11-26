package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.content.res.ColorStateList
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.RippleDrawable
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.*
import androidx.core.content.res.ResourcesCompat
import com.abrar.voyahiran.R
import org.json.JSONArray
import org.json.JSONObject

/** Three stable equal slots, filled in RTL order, independent of device count. */
internal class RemoteDevicesView(
    context: Context, devices: JSONArray,
    onAdd: (Int)->Unit, onEdit: (JSONObject)->Unit, onDelete: (JSONObject)->Unit
) : ViewGroup(context) {
    private val night=resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
    private val foreground=if(night) 0xFFF7F8FB.toInt() else 0xFF202732.toInt()
    private val secondary=if(night) 0xFFCAD0DD.toInt() else 0xFF53606E.toInt()
    private val blue=if(night) 0xFF63B5FF.toInt() else 0xFF247ED4.toInt()
    private val red=if(night) 0xFFFF666B.toInt() else 0xFFB3261E.toInt()
    private val line=if(night) 0xFF657080.toInt() else 0xFFCDD3DC.toInt()
    private val regular=ResourcesCompat.getFont(context,com.abrar.raha.feedback.R.font.iransansx_regular)
    private val bold=ResourcesCompat.getFont(context,com.abrar.raha.feedback.R.font.iransansx_bold)
    private val texts=mutableListOf<Pair<TextView,Float>>()
    private val title=text("ریموت کنترل",58f,true)
    private val row=LinearLayout(context).apply { orientation=LinearLayout.HORIZONTAL;layoutDirection=LAYOUT_DIRECTION_RTL }
    private fun text(value:String,size:Float,heavy:Boolean=false,ink:Int=foreground)=TextView(context).apply {
        text=value;typeface=if(heavy) bold else regular;setTextColor(ink)
        includeFontPadding=false;gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL
        textDirection=TEXT_DIRECTION_RTL;isSingleLine=true;ellipsize=TextUtils.TruncateAt.END
        texts.add(this to size)
    }
    private fun icon(id:Int,ink:Int)=ImageView(context).apply { setImageResource(id);importantForAccessibility=IMPORTANT_FOR_ACCESSIBILITY_NO }
    private fun rule()=View(context).apply { setBackgroundColor(line) }
    private fun action(label:String,id:Int,ink:Int,click:()->Unit)=LinearLayout(context).apply {
        gravity=Gravity.CENTER;orientation=LinearLayout.HORIZONTAL;layoutDirection=LAYOUT_DIRECTION_RTL
        isClickable=true;isFocusable=true;contentDescription=label
        background=RippleDrawable(ColorStateList.valueOf(0x224099FF),null,null)
        addView(icon(id,ink),LinearLayout.LayoutParams(28,28))
        addView(text(label,27f,ink=ink),LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT,LayoutParams.MATCH_PARENT).apply { marginStart=12 })
        setOnClickListener { click() }
    }
    init {
        setBackgroundColor(if(night) 0xFF141C27.toInt() else 0xFFF1F3F6.toInt())
        addView(title);addView(row)
        repeat(3) { index ->
            val card=LinearLayout(context).apply {
                orientation=LinearLayout.VERTICAL;layoutDirection=LAYOUT_DIRECTION_RTL
                setPadding(32,25,32,20)
                background=GradientDrawable(GradientDrawable.Orientation.TL_BR,
                    if(night) intArrayOf(0xFF303B4D.toInt(),0xFF222B39.toInt()) else intArrayOf(Color.WHITE,0xFFE8EDF5.toInt())).apply {
                    cornerRadius=32f;setStroke(1,if(night) 0xFF4D596D.toInt() else 0xFFCDD3DC.toInt())
                }
            }
            row.addView(card,LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,1f).apply { if(index<2) marginEnd=22 })
            if(index>=devices.length()) {
                card.gravity=Gravity.CENTER
                card.isClickable=true;card.isFocusable=true;card.contentDescription="افزودن گوشی"
                card.foreground=RippleDrawable(ColorStateList.valueOf(0x334099FF),null,null)
                card.addView(text("+",82f,ink=blue).apply { gravity=Gravity.CENTER },LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,90))
                card.addView(text("افزودن گوشی",31f,true,blue).apply { gravity=Gravity.CENTER },LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,60))
                card.setOnClickListener { onAdd(index) }
            } else {
                val device=devices.getJSONObject(index)
                val head=LinearLayout(context).apply { gravity=Gravity.CENTER_VERTICAL;layoutDirection=LAYOUT_DIRECTION_RTL }
                head.addView(icon(R.drawable.ic_remote_phone,foreground),LinearLayout.LayoutParams(38,56))
                val names=LinearLayout(context).apply { orientation=LinearLayout.VERTICAL }
                names.addView(text(device.getString("name"),34f,true),LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,44))
                names.addView(text("متصل‌شده",23f,ink=secondary),LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,34))
                head.addView(names,LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,1f).apply { marginStart=24 })
                card.addView(head,LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,80))
                card.addView(rule(),LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,1).apply { topMargin=14;bottomMargin=8 })
                card.addView(text("شماره‌های بیدارباش",25f),LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,42))
                val numbers=device.optJSONArray("wakeNumbers") ?: JSONArray()
                repeat(2) { n ->
                    val numberRow=LinearLayout(context).apply { gravity=Gravity.CENTER_VERTICAL;layoutDirection=LAYOUT_DIRECTION_RTL }
                    numberRow.addView(text(if(n==0) "شماره اول" else "شماره دوم",23f,ink=secondary),LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,0.42f))
                    numberRow.addView(text(numbers.optString(n,"").ifBlank { "—" },30f,true).apply {
                        textDirection=TEXT_DIRECTION_LTR;gravity=Gravity.LEFT or Gravity.CENTER_VERTICAL
                    },LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,0.58f))
                    card.addView(numberRow,LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,0,1f))
                }
                card.addView(rule(),LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,1).apply { topMargin=10;bottomMargin=8 })
                val actions=LinearLayout(context).apply { gravity=Gravity.CENTER_VERTICAL;layoutDirection=LAYOUT_DIRECTION_RTL }
                actions.addView(action("ویرایش",R.drawable.ic_remote_edit,blue) { onEdit(device) },LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,1f))
                actions.addView(rule(),LinearLayout.LayoutParams(1,28))
                actions.addView(action("حذف",R.drawable.ic_remote_delete,red) { onDelete(device) },LinearLayout.LayoutParams(0,LayoutParams.MATCH_PARENT,1f))
                card.addView(actions,LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT,64))
            }
        }
    }
    override fun onMeasure(wSpec:Int,hSpec:Int) {
        val w=MeasureSpec.getSize(wSpec);val h=MeasureSpec.getSize(hSpec);setMeasuredDimension(w,h)
        val scale=minOf(w/1658f,h/763f)
        texts.forEach { (view,size)-> view.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,size*scale) }
        title.measure(MeasureSpec.makeMeasureSpec((440*w/1658f).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((77*h/763f).toInt(),MeasureSpec.EXACTLY))
        row.measure(MeasureSpec.makeMeasureSpec((1568*w/1658f).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((430*h/763f).toInt(),MeasureSpec.EXACTLY))
    }
    override fun onLayout(changed:Boolean,l:Int,t:Int,r:Int,b:Int) {
        val x=(1160*width/1658f).toInt();val y=(57*height/763f).toInt()
        title.layout(x,y,x+title.measuredWidth,y+title.measuredHeight)
        val rx=(45*width/1658f).toInt();val ry=(177*height/763f).toInt()
        row.layout(rx,ry,rx+row.measuredWidth,ry+row.measuredHeight)
    }
}
