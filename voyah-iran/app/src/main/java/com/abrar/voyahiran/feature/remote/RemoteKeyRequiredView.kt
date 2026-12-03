package com.abrar.voyahiran.feature.remote

import android.app.Dialog
import android.content.Context
import android.view.Gravity
import android.view.ViewGroup
import android.widget.TextView
import com.abrar.voyahiran.R

internal class RemoteKeyRequiredException:IllegalStateException("vehicle_key_required")

/** Shared one-button acknowledgement for the page and the always-on owner overlay. */
internal class RemoteKeyRequiredView(context:Context,onClose:()->Unit):ViewGroup(context) {
    private val style=RemoteFlowView(context,"")
    private val icon=style.icon(R.drawable.ic_remote_warning,style.ink)
    private val message=style.label("سوییچ خودرو شناسایی نشد",true).apply {gravity=Gravity.CENTER}
    private val close=style.button("فهمیدم",action=onClose)
    init {
        setBackgroundResource(R.drawable.remote_timeout_panel)
        filterTouchesWhenObscured=true
        listOf(icon,message,close).forEach(::addView)
    }
    override fun onMeasure(ws:Int,hs:Int) {
        val w=MeasureSpec.getSize(ws);val s=w/390f
        setMeasuredDimension(w,(228*s).toInt())
        listOf(Triple(icon,44f,44f),Triple(message,350f,42f),Triple(close,159.5f,44f)).forEach {(view,width,height)->
            view.measure(MeasureSpec.makeMeasureSpec((width*s).toInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((height*s).toInt(),MeasureSpec.EXACTLY))
        }
        message.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,23*s)
        (close as TextView).setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,22*s)
    }
    override fun onLayout(changed:Boolean,l:Int,t:Int,r:Int,b:Int) {
        val s=width/390f
        listOf(Triple(icon,173f,20f),Triple(message,20f,82f),Triple(close,115.25f,158f)).forEach {(view,x,y)->
            val left=(x*s).toInt();val top=(y*s).toInt()
            view.layout(left,top,left+view.measuredWidth,top+view.measuredHeight)
        }
    }
    companion object {
        fun show(context:Context):Dialog {
            val dialog=Dialog(context)
            dialog.setContentView(RemoteKeyRequiredView(context){dialog.dismiss()})
            dialog.setCanceledOnTouchOutside(false)
            dialog.window?.setBackgroundDrawableResource(android.R.color.transparent)
            dialog.window?.setWindowAnimations(R.style.RemoteDialogMotion)
            dialog.show()
            val width=context.resources.displayMetrics.widthPixels
            dialog.window?.setLayout(minOf((width*390f/1161f).toInt(),width-48),-2)
            return dialog
        }
    }
}
