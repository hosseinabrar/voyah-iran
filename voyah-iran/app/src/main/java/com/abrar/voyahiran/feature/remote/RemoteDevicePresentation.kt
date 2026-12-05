package com.abrar.voyahiran.feature.remote

/** Identical phone/lease formatting in the reminder and permanent management page. */
internal object RemoteDevicePresentation {
    data class Validity(val text:String,val color:Int)
    fun number(raw:String):String = (if(raw.startsWith("+98")&&raw.length==13) "0"+raw.drop(3) else raw).ifBlank {"–"}
    fun validity(expiresAt:Long,now:Long,dark:Boolean):Validity {
        val remaining=expiresAt-now
        val text=if(remaining<=0) "دسترسی منقضی شده" else "${persian((remaining+86399)/86400)} روز باقی مانده"
        val color=if(remaining<=0) {if(dark)0xFFFF666B.toInt() else 0xFFB3261E.toInt()} else if(remaining<7*86400) {if(dark)0xFFFFB640.toInt() else 0xFF906000.toInt()} else {if(dark)0xFF72E652.toInt() else 0xFF27801C.toInt()}
        return Validity(text,color)
    }
    fun accessTime(seconds:Long,compact:Boolean=false):String {
        if(seconds<=0)return "ثبت نشده"
        val format=android.icu.text.SimpleDateFormat(if(compact)"MM/dd HH:mm" else "yyyy/MM/dd  HH:mm",android.icu.util.ULocale("fa_IR@calendar=persian"))
        format.timeZone=android.icu.util.TimeZone.getTimeZone("Asia/Tehran")
        return format.format(java.util.Date(seconds*1000))
    }
    fun nameWithAccess(name:String,seconds:Long):CharSequence {
        val suffix="  آخرین دسترسی: \u2066${accessTime(seconds,true)}\u2069"
        return android.text.SpannableString(name+suffix).apply {
            setSpan(android.text.style.RelativeSizeSpan(.5f),name.length,length,android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }
    }
    private fun persian(value:Long)=value.toString().map{if(it in '0'..'9') '۰'+(it-'0') else it}.joinToString("")
}
