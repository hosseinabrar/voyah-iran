package com.abrar.voyahiran.feature.media

/** Unknown/initial door readings are not an opening event. */
internal class MusicAutomationPolicy {
    companion object {
        suspend inline fun awaitPlayback(
            wait: (Long) -> Unit,
            isPlaying: () -> Boolean
        ): Boolean {
            repeat(32) {
                if (isPlaying()) return true
                wait(250L)
            }
            return isPlaying()
        }

        fun windowDue(attempt: Int, hasSession: Boolean): Boolean =
            attempt >= (if (hasSession) 8 else 2)
    }

    private var previousDoor: Int? = null
    fun doorOpened(value: Int): Boolean {
        if (value !in 0..1) { previousDoor = null; return false }
        val opened = previousDoor == 0 && value == 1
        previousDoor = value
        return opened
    }
    fun resetDoor() { previousDoor = null }
}
