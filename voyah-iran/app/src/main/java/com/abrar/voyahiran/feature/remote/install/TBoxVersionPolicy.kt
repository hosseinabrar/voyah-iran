package com.abrar.voyahiran.feature.remote.install

internal object TBoxVersionPolicy {
    enum class Action { INSTALL, UPDATE, REPAIR, READY }
    fun action(installed:Int?, complete:Boolean, required:Int):Action {
        require(required>0)
        return when {
            installed==null -> Action.INSTALL
            installed<required -> Action.UPDATE
            !complete -> Action.REPAIR
            else -> Action.READY
        }
    }
}
