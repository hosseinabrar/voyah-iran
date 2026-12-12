package com.abrar.voyahiran.core.bridge

/** Per-display observations, never a permanent 'done' marker for a boot splash. */
internal class LauncherStartupPolicy {
    enum class Surface { UNKNOWN, OTHER, FACTORY_HOME, OUR_HOME, POWERED_OFF }
    enum class Action { WAIT, START, READY }
    private val visibleSince=mutableMapOf<Int,Long>()
    private val factorySince=mutableMapOf<Int,Long>()
    private val lastStart=mutableMapOf<Int,Long>()
    fun observe(display:Int,surface:Surface,now:Long):Action {
        if(surface!=Surface.OUR_HOME)visibleSince.remove(display)
        if(surface!=Surface.FACTORY_HOME)factorySince.remove(display)
        return when(surface) {
            Surface.POWERED_OFF -> Action.READY
            Surface.UNKNOWN, Surface.OTHER -> Action.WAIT
            Surface.OUR_HOME -> if(now-visibleSince.getOrPut(display){now}>=3000) Action.READY else Action.WAIT
            Surface.FACTORY_HOME -> {
                val stable=now-factorySince.getOrPut(display){now}>=1000
                val due=lastStart[display]?.let {now-it>=5000} ?: true
                if(stable && due) {lastStart[display]=now;Action.START} else Action.WAIT
            }
        }
    }
}
