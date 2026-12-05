package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.view.KeyEvent
import android.view.MotionEvent
import android.widget.FrameLayout

/** Shared secure overlay root. Back belongs to popup 2, never the app behind it. */
internal class RemoteNoticeWindow(context:Context,private val acceptsBack:()->Boolean,private val close:()->Unit):FrameLayout(context) {
    override fun dispatchKeyEvent(event:KeyEvent):Boolean {
        if(acceptsBack() && event.keyCode==KeyEvent.KEYCODE_BACK) {
            if(event.action==KeyEvent.ACTION_UP && !event.isCanceled)close()
            return true
        }
        return super.dispatchKeyEvent(event)
    }
    override fun dispatchTouchEvent(event:MotionEvent):Boolean {
        // Includes Android 10+'s partial occlusion flag.
        if(event.flags and 3 != 0)return false
        return super.dispatchTouchEvent(event)
    }
}
