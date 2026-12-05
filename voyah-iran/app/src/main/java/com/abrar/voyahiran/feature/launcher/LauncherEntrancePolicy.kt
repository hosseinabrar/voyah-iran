package com.abrar.voyahiran.feature.launcher

/** Focus-only overlays do not constitute a new launcher entrance. */
internal object LauncherEntrancePolicy {
    fun keepVisible(hidden:Boolean,otherForeground:Boolean,focusOnlyWhileResumed:Boolean,avmVisible:Boolean):Boolean =
        !hidden && !otherForeground && (focusOnlyWhileResumed || avmVisible)
}

/** A factory Home hop is not an app departure; any other destination breaks continuity. */
internal class LauncherHomeContinuity {
    var keepVisible=false
        private set
    fun presented(){keepVisible=true}
    fun foreground(ownHome:Boolean,factoryHome:Boolean) {
        if(!ownHome && !factoryHome)keepVisible=false
    }
}
