package com.abrar.voyahiran.core.bridge

/** A stack can already fill the destination while its app window is still card-sized. */
internal object MapWindowGeometry {
    private val frame = Regex("""(?:^|\s)(?:mFrame|frame)=\[(-?\d+),(-?\d+)\]\[(-?\d+),(-?\d+)\]""")
    private val display = Regex("""\bmDisplayId=(\d+)\b""")
    private val requested = Regex("""Requested w=(\d+) h=(\d+)""")

    fun fits(dump: String, pkg: String, id: Int, width: Int, height: Int): Boolean {
        if (width <= 0 || height <= 0) return false
        fun sized(w: Int, h: Int) = w >= width * .85 && h >= height * .8
        for (window in dump.split("Window #").drop(1)) {
            val title = window.substringBefore('\n')
            if (!title.contains(" $pkg/") || title.contains("Starting ") ||
                title.contains("EXITING") || window.contains("mHasSurface=false") ||
                window.contains("mViewVisibility=0x8") || window.contains("isOnScreen=false")) continue
            if (display.find(window)?.groupValues?.get(1)?.toIntOrNull() != id) continue
            val rect = frame.find(window)?.destructured ?: continue
            val (left, top, right, bottom) = rect
            if (!sized(right.toInt() - left.toInt(), bottom.toInt() - top.toInt())) return false
            val size = requested.find(window)?.groupValues ?: return true
            return sized(size[1].toInt(), size[2].toInt())
        }
        return false
    }
}
