package com.abrar.voyahiran.feature.remote

/** Local safety veto only. The TBox owns the READY session and completed receipt. */
internal class RemoteNoticePolicy {
    var ready:Boolean?=null;private set
    fun observeReady(value:Int?) {ready=when(value){0->false;1->true;else->null}}
    fun eligible(camera:Boolean?,hasDevices:Boolean)=ready==true && camera==false && hasDevices
}
