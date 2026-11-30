package com.abrar.raha.feedback

import android.accessibilityservice.AccessibilityService
import android.content.Intent
import android.view.accessibility.AccessibilityEvent
import android.util.Log

/** Window host; inspect window bounds/layers only, never retrieve node content. */
class RahaOverlayService : AccessibilityService() {
    override fun onCreate() { super.onCreate(); Log.i("RahaFeedback", "overlay service created") }
    override fun onServiceConnected() { super.onServiceConnected(); instance=this; Log.i("RahaFeedback", "accessibility overlay host connected") }
    override fun onAccessibilityEvent(event: AccessibilityEvent?) = Unit
    override fun onInterrupt() = Unit
    override fun onUnbind(intent: Intent?): Boolean { Log.w("RahaFeedback", "overlay service disconnected"); if(instance===this) { instance=null; RahaFeedback.hostDisconnected() }; return super.onUnbind(intent) }
    override fun onDestroy() { if(instance===this) { instance=null; RahaFeedback.hostDisconnected() }; super.onDestroy() }
    /** Fail closed when the system cannot account for our window or any higher
     * window overlaps it. Never read another app's accessibility node tree. */
    fun isUnobscured(view: android.view.View): Boolean = try {
        // getWindows deliberately omits non-interactive windows. A foreign
        // accessibility service could put a non-touchable overlay above us;
        // do not treat an apparently clear window list as proof in that case.
        val access=getSystemService(android.view.accessibility.AccessibilityManager::class.java)
        val ownService=android.content.ComponentName(this,RahaOverlayService::class.java)
        val foreign=access.getEnabledAccessibilityServiceList(android.accessibilityservice.AccessibilityServiceInfo.FEEDBACK_ALL_MASK)
            .any {android.content.ComponentName.unflattenFromString(it.id)!=ownService}
        val all=if(foreign) emptyList() else windows
        val node=view.createAccessibilityNodeInfo()
        val windowId=node.windowId
        node.recycle()
        val own=all.firstOrNull {it.id==windowId}
        if(own==null) false else {
            val bounds=android.graphics.Rect()
            val fullyVisible=view.getGlobalVisibleRect(bounds) && view.width>0 && view.height>0 &&
                bounds.width()==view.width && bounds.height()==view.height && view.alpha>=.99f
            fullyVisible && all.none { other ->
                if(other.id==own.id || other.layer<=own.layer) false else {
                    val otherBounds=android.graphics.Rect();other.getBoundsInScreen(otherBounds)
                    android.graphics.Rect.intersects(bounds,otherBounds)
                }
            }
        }
    } catch (_:Exception) {false}
    companion object { @Volatile var instance: RahaOverlayService? = null; private set }
}
