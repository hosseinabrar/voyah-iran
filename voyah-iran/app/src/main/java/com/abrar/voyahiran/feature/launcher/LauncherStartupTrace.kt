package com.abrar.voyahiran.feature.launcher

import android.content.Context
import android.os.SystemClock
import java.io.File

/** One bounded startup trace survives the OEM's very short logcat buffer. No user data. */
internal object LauncherStartupTrace {
    @Synchronized fun record(context: Context, event: String) {
        runCatching {
            val file = File(context.filesDir,"launcher-startup.log")
            val previous = if(file.isFile) file.readLines().takeLast(63) else emptyList()
            val line = "${System.currentTimeMillis()} uptime=${SystemClock.elapsedRealtime()} ${event.replace('\n',' ').replace('\r',' ').take(1500)}"
            file.writeText((previous + line).joinToString("\n",postfix="\n"))
        }
    }
}
