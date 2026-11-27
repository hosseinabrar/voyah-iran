package com.abrar.voyahiran.feature.remote

import android.app.Dialog
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import com.abrar.voyahiran.R

/** Single native popup layout for every headunit remote dialog. Static artwork is shared. */
internal object RemoteDialog {
    fun show(style:RemoteFlowView,title:String,message:String,symbol:String,positive:String,
        destructive:Boolean=false,content:View?=null,autoDismiss:Boolean=true,
        onCancel:()->Unit,onConfirm:()->Unit):Dialog {
        val context=style.context
        val resources=context.resources
        val dialog=Dialog(context)
        data class Part(val view:View,val x:Float,val y:Float,val w:Float,val h:Float,val font:Float=0f)
        val parts=mutableListOf<Part>()
        val panel=object:ViewGroup(context) {
            init { setBackgroundResource(R.drawable.remote_timeout_panel) }
            override fun onMeasure(ws:Int,hs:Int) {
                val w=MeasureSpec.getSize(ws);val scale=w/390f
                setMeasuredDimension(w,((if(content==null) 228 else 320)*scale).toInt())
                parts.forEach { p ->
                    if(p.font>0) (p.view as TextView).setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,p.font*scale)
                    p.view.measure(MeasureSpec.makeMeasureSpec((p.w*scale).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((p.h*scale).toInt(),MeasureSpec.EXACTLY))
                }
            }
            override fun onLayout(changed:Boolean,l:Int,t:Int,r:Int,b:Int) {
                val scale=width/390f
                parts.forEach { p -> val x=(p.x*scale).toInt();val y=(p.y*scale).toInt();p.view.layout(x,y,x+p.view.measuredWidth,y+p.view.measuredHeight) }
            }
        }
        fun add(v:View,x:Float,y:Float,w:Float,h:Float,font:Float=0f) { parts.add(Part(v,x,y,w,h,font));panel.addView(v) }
        val inlineHeader=destructive || content!=null
        val iconId=if(destructive) R.drawable.ic_remote_delete else if(content!=null) R.drawable.ic_remote_edit else if(symbol=="◷") R.drawable.ic_remote_clock else R.drawable.ic_remote_warning
        if(inlineHeader) {
            add(style.icon(iconId,style.ink),326f,18f,38f,44f)
            add(style.label(title,true).apply { gravity=Gravity.RIGHT or Gravity.CENTER_VERTICAL },28f,18f,286f,44f,23f)
        } else {
            add(style.icon(iconId,style.ink),173f,16f,44f,44f)
            add(style.label(title,true),20f,67f,350f,32f,23f)
        }
        val buttonY=if(content==null) 158f else 250f
        if(content==null) add(style.label(message),28f,if(inlineHeader) 78f else 101f,334f,if(inlineHeader) 58f else 36f,18f)
        else add(content,28f,74f,334f,160f)
        add(style.button("بیخیال",false) { dialog.dismiss();onCancel() },28f,buttonY,159.5f,44f,22f)
        add(style.button(positive,true,destructive) {
            if(autoDismiss) dialog.dismiss()
            onConfirm()
        }.apply { id=android.R.id.button1 },202.5f,buttonY,159.5f,44f,22f)
        dialog.setContentView(panel);dialog.setCanceledOnTouchOutside(false);dialog.setOnCancelListener { onCancel() }
        dialog.window?.setBackgroundDrawableResource(android.R.color.transparent)
        // Platform window animations cover buttons, Back/cancel and programmatic dismissal.
        // The OS window-animation scale (including disabled animations) is respected.
        dialog.window?.setWindowAnimations(R.style.RemoteDialogMotion)
        dialog.show()
        dialog.window?.setLayout(minOf((resources.displayMetrics.widthPixels*390f/1161f).toInt(),resources.displayMetrics.widthPixels-48),-2)
        return dialog
    }
}
