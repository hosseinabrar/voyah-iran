package com.abrar.voyahiran.core.bridge

/** Actual HWUI completion, not a task's merely requested size. */
internal object MapFrameReadiness {
    fun latestFrame(dump:String):Long {
        var column=-1
        var latest=0L
        dump.lineSequence().forEach { line ->
            val fields=line.trim().split(',')
            if(fields.firstOrNull()=="Flags") column=fields.indexOf("FrameCompleted")
            else if(column>=0) {
                val value=fields.getOrNull(column)?.toLongOrNull()
                if(value!=null && value>latest && value<Long.MAX_VALUE) latest=value
            }
        }
        return latest
    }
}
