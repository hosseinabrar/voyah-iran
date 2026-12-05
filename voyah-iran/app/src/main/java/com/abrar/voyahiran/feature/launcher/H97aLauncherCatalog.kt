package com.abrar.voyahiran.feature.launcher

import android.content.ComponentName
import android.content.Context
import android.content.Intent

/** H97A AppUtils.generateApp resources and AppLauncher destinations, not APK placeholders. */
internal object H97aLauncherCatalog {
    private data class Item(val subtype:String,val pkg:String,val artwork:String,val label:String,val action:String?=null)
    private val items=listOf(
        Item("Music","com.qinggan.app.music","music","music"),
        Item("Radio","com.qinggan.app.radio","radio","radio"),
        Item("Vehicle","com.qinggan.app.vehicle","car_h97","car"),
        Item("AC","com.qinggan.app.vehicle","ac","ac","com.qinggan.app.vehicle.SHOW_AIR"),
        Item("Seat","com.qinggan.app.vehicle","seat","seat","com.qinggan.app.vehicle.SHOW_SEAT"),
        Item("BTPhone","com.qinggan.bluetoothphone","phone","phone"),
        Item("Video","com.qinggan.app.video","video","video"),
        Item("Setting","com.qinggan.app.setting","setting","setting"),
        Item("Galley","com.qinggan.app.gallery","gallery","gallery"),
        Item("Camera","com.qinggan.camera","camera","camera"),
        Item("DVR","com.qinggan.camera","dvr","dvr")
    )
    fun openService(context:Context,entry:LauncherAppsEntry,display:Int):Boolean {
        if(!com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a || android.os.Build.VERSION.SDK_INT!=28 ||
            entry.component!=null || entry.id !in setOf("Camera","DVR"))return false
        check(context.startService(Intent().setClassName("com.qinggan.camera","com.qinggan.camera.CameraService")
            .putExtra("launcher_app",true).putExtra("dest_display_id",display).putExtra("in_type",entry.id))!=null)
        return true
    }
    fun load(context:Context):List<LauncherAppsEntry> {
        val pm=context.packageManager
        val resources=pm.getResourcesForApplication(LauncherFallbackPolicy.PACKAGE)
        return items.filter {LauncherAppsPolicy.visible(it.subtype)}.mapNotNull {item ->
            val camera=item.subtype=="Camera" || item.subtype=="DVR"
            if(camera) {
                val service=runCatching {pm.getServiceInfo(ComponentName(item.pkg,"com.qinggan.camera.CameraService"),0)}.getOrNull()
                if(service==null || !service.enabled || !service.exported)return@mapNotNull null
            }
            val intent=if(item.action!=null) Intent(item.action).setPackage(item.pkg)
                else pm.getLaunchIntentForPackage(item.pkg) ?: return@mapNotNull null
            val info=pm.resolveActivity(intent,0)?.activityInfo ?: return@mapNotNull null
            if(!info.enabled || !info.exported || !info.applicationInfo.enabled)return@mapNotNull null
            val iconId=resources.getIdentifier("all_app_"+item.artwork,"drawable",LauncherFallbackPolicy.PACKAGE)
            val labelId=resources.getIdentifier("all_app_name_"+item.label,"string",LauncherFallbackPolicy.PACKAGE)
            if(iconId==0 || labelId==0)return@mapNotNull null
            LauncherAppsEntry(item.subtype,resources.getString(labelId),
                LauncherAppIcon.create(context.resources,resources.getDrawable(iconId,null)),
                if(camera)null else ComponentName(info.packageName,info.name),item.action)
        }
    }
}
