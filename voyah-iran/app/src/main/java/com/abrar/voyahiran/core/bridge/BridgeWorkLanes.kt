package com.abrar.voyahiran.core.bridge

import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.locks.ReentrantLock

/** Keep UI transfers independent of slow vehicle work, but serialize display mutations. */
internal class BridgeWorkLanes : AutoCloseable {
    private fun pool(workers:Int, queue:Int) =
        ThreadPoolExecutor(workers,workers,0,TimeUnit.SECONDS,ArrayBlockingQueue<Runnable>(queue))
    private val commands=pool(4,16)
    private val displays=pool(2,8)
    private val recenter=pool(1,2)
    val displayLock=ReentrantLock()
    fun isDisplay(operation:String) = operation.startsWith("launcher-map") ||
        operation in listOf("launcher-drawer","screen-swap-runtime")
    fun execute(command:List<String>?, task:Runnable) {
        val pool=when {
            command?.let { isDisplay(it.first()) } == true -> displays
            command?.firstOrNull()=="neshan-direct" && command.getOrNull(1) in listOf("recenter","free-driving","follow","route-driving","route-start") -> recenter
            else -> commands
        }
        pool.execute(task)
    }
    override fun close() { commands.shutdownNow(); displays.shutdownNow(); recenter.shutdownNow() }
}
