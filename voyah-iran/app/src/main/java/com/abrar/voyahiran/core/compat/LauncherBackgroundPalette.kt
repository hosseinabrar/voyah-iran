package com.abrar.voyahiran.core.compat

/** Shared colors only: usable by app_process without loading Android UI classes. */
internal object LauncherBackgroundPalette {
    fun background(light: Boolean): Int = if (light) 0xffe5ebf3.toInt() else 0xff000000.toInt()
}
