package com.abrar.voyahiran.feature.launcher

import android.content.Context
import android.hardware.display.DisplayManager
import android.hardware.display.VirtualDisplay
import android.view.SurfaceHolder
import android.view.SurfaceView
import com.abrar.voyahiran.core.bridge.AppDensityPreferences
import com.abrar.voyahiran.feature.navigation.NavigationPreferences

/** Same direct SurfaceHolder output as the vehicle-tested virtual-screen experiment.
 * No SurfaceControl reparenting and no input portal: card taps belong to the launcher.
 */
internal class LauncherEmbeddedMapSurface(private val context:Context,private val view:SurfaceView) {
    companion object {
        // DisplayManager's hidden Android 9+ flag. Once the map has left, destroy the
        // remaining empty anchor instead of OEM reparenting it to the physical HOME.
        private const val DESTROY_CONTENT_ON_REMOVAL=1 shl 8
        @Volatile var automationDisplayId: Int? = null; private set }
    private var display:VirtualDisplay?=null
    private var background:android.media.ImageReader?=null
    private var bufferWidth=0
    private var bufferHeight=0
    private var renderBufferWidth=0
    private var renderBufferHeight=0
    private var relay: MapFrameRelay?=null
    private var initializing:MapFrameRelay?=null
    private fun safeCleanup(action:()->Unit) { runCatching(action).onFailure {
        com.abrar.voyahiran.core.logging.AppLog.error("ClusterMap","Recovery cleanup failed",it)
    } }
    private fun failed(attempt:Int,failure:Throwable) {
        if(closed || attempt!=generation)return
        generation++
        val old=relay;relay=null
        val pending=initializing;initializing=null
        safeCleanup { display?.surface=null }
        safeCleanup { old?.let {LauncherClusterMap.hide(it)} }
        safeCleanup { old?.close() }
        safeCleanup { pending?.close() }
        safeCleanup { display?.surface=cardHolder?.surface?.takeIf {it.isValid} ?: background?.surface }
        retryRelay()
        com.abrar.voyahiran.core.logging.AppLog.error("ClusterMap","GPU relay failed; recovery scheduled",failure)
    }
    private val retry=ClusterMapRetry()
    private val handler=android.os.Handler(android.os.Looper.getMainLooper())
    private var retryAt=0L
    private var wanted=false
    private var closed=false
    private var generation=0
    private val retryRun=Runnable { if(!closed && wanted) cluster(true) }
    private fun retryRelay() {
        val wait=retry.nextDelay()
        retryAt=android.os.SystemClock.elapsedRealtime()+wait
        handler.removeCallbacks(retryRun)
        if(!closed && wanted)handler.postDelayed(retryRun,wait)
    }
    private var cardHolder: SurfaceHolder?=null
    private var cardSurface:android.view.Surface?=null
    var attached=false;private set
    val displayId get()=display?.display?.displayId
    fun fitCard() {
        if (android.os.Build.VERSION.SDK_INT != 28 ||
            !com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a || !attached)return
        if (renderBufferWidth==bufferWidth && renderBufferHeight==bufferHeight)return
        // Create the task at the larger extent first (OEM fullscreen ceiling),
        // then use native card pixels. Avoid the H97A SurfaceView scaling bug.
        display?.resize(bufferWidth,bufferHeight,160)
        renderBufferWidth=bufferWidth;renderBufferHeight=bufferHeight
    }
    private var attachedDpi = 0

    // Android 11 relaunches Neshan when the card and fullscreen app densities differ.
    private fun cardDpi(pkg: String): Int {
        if (pkg != NavigationPreferences.NESHAN || android.os.Build.VERSION.SDK_INT < 30) return 160
        val resolver = context.contentResolver
        val overrides = android.provider.Settings.Global.getString(resolver, AppDensityPreferences.PACKAGES)
        val global = android.provider.Settings.Global.getInt(resolver, AppDensityPreferences.GLOBAL, 160)
        return AppDensityPreferences.effectiveDpi(pkg, overrides, global)
    }

    fun attach(holder:SurfaceHolder,width:Int,height:Int,pkg:String) {
        val dpi = cardDpi(pkg)
        require(width>0 && height>0 && holder.surface.isValid)
        // surfaceCreated, surfaceChanged and onResume can report the same output.
        // Reconnecting it would tear down the relay's EGL window and discard its frame.
        // surfaceDestroyed clears attached even when Android reuses the Surface wrapper.
        if(attached && cardHolder===holder && cardSurface===holder.surface &&
            bufferWidth==width && bufferHeight==height && attachedDpi==dpi)return
        cardHolder=holder
        val manager=context.getSystemService(DisplayManager::class.java)
        // H97A Android 9 creates container surfaces at 2 * max(display dimensions),
        // then retains that ceiling after moving the task to a physical display.
        // Keep enough initial extent for both screens; scale DPI with pixels so the
        // card's logical layout and aspect ratio stay unchanged.
        val minimumExtent = if (android.os.Build.VERSION.SDK_INT == 28 &&
            com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a) {
            manager.displays.filter { it.displayId in 0..1 }.maxOfOrNull {
                val size = android.graphics.Point()
                it.getRealSize(size)
                maxOf(size.x, size.y)
            } ?: 0
        } else 0
        val scale = maxOf(1.0, minimumExtent.toDouble() / (2 * maxOf(width, height)))
        val renderWidth = kotlin.math.ceil(width * scale).toInt()
        val renderHeight = kotlin.math.ceil(height * scale).toInt()
        val density = kotlin.math.round(dpi * scale).toInt()
        renderBufferWidth=renderWidth;renderBufferHeight=renderHeight
        if(display==null) {
            display=manager.createVirtualDisplay("VoyahIran.MapPreview",renderWidth,renderHeight,density,relay?.source ?: holder.surface,
                DisplayManager.VIRTUAL_DISPLAY_FLAG_PUBLIC or DisplayManager.VIRTUAL_DISPLAY_FLAG_OWN_CONTENT_ONLY or
                    DESTROY_CONTENT_ON_REMOVAL)
            checkNotNull(display) {"Virtual display creation failed"}
        } else {
            display!!.surface=relay?.source ?: holder.surface
            if(bufferWidth!=width || bufferHeight!=height || attachedDpi!=dpi) display!!.resize(renderWidth,renderHeight,density)
        }
        attachedDpi=dpi
        bufferWidth=width;bufferHeight=height
        background?.close();background=null
        attached=true
        cardSurface=holder.surface
        relay?.let {it.resize(width,height);it.card(holder.surface,width,height)}
    }
    fun cluster(inCard: Boolean) {
        wanted=inCard
        if(closed)return
        if(!inCard)handler.removeCallbacks(retryRun)
        if(!LauncherClusterMap.available(context)) {relay?.let {LauncherClusterMap.hide(it,"feature_unavailable")};return}
        if(!inCard) {relay?.let {LauncherClusterMap.cardPresence(it,false)};return}
        if(relay==null && android.os.SystemClock.elapsedRealtime()<retryAt) {
            handler.removeCallbacks(retryRun)
            handler.postDelayed(retryRun,(retryAt-android.os.SystemClock.elapsedRealtime()).coerceAtLeast(0))
            return
        }
        if(relay==null && initializing==null && android.os.SystemClock.elapsedRealtime()>=retryAt && attached && bufferWidth>0 && bufferHeight>0) {
            val attempt=++generation
            try {
                initializing=MapFrameRelay(context,bufferWidth,bufferHeight,
                    { failure -> handler.post { failed(attempt,failure) } },
                    { output -> handler.post {
                        if(closed || attempt!=generation || !wanted || !attached || !LauncherClusterMap.available(context)) {
                            if(initializing===output)initializing=null
                            safeCleanup {output.close()}
                        } else try {
                            display?.surface=null
                            relay=output;initializing=null
                            output.resize(bufferWidth,bufferHeight)
                            display?.surface=output.source
                            output.card(cardHolder?.surface,bufferWidth,bufferHeight)
                            LauncherClusterMap.show(context.applicationContext,output)
                        } catch(e:Exception) {failed(attempt,e)}
                    } })
            } catch(e:Exception) {
                failed(attempt,e)
            }
        }
        relay?.let {LauncherClusterMap.show(context.applicationContext,it)}
    }
    fun active(value:Boolean) {
        if(value && attached) automationDisplayId=displayId
        else if(automationDisplayId==displayId) automationDisplayId=null
        // Keep rendering during task handoff; detaching the producer mid-move can strand it.
    }
    fun detach() {
        cluster(false)
        relay?.card(null,0,0);cardHolder=null;cardSurface=null
        attached=false
        active(false)
        safeCleanup {display?.surface=null}
    }
    fun park() {
        cardHolder=null;cardSurface=null
        attached=false
        active(false)
        if(relay!=null) {relay?.card(null,0,0);return}
        if(display==null || background!=null || bufferWidth<=0 || bufferHeight<=0)return
        // SurfaceView's surface dies when HOME is covered. Keep a draining output
        // on the SAME display so the map task keeps rendering without a transfer.
        val reader=android.media.ImageReader.newInstance(renderBufferWidth,renderBufferHeight,android.graphics.PixelFormat.RGBA_8888,2)
        reader.setOnImageAvailableListener({ source ->
            runCatching { source.acquireLatestImage()?.close() }
        },android.os.Handler(android.os.Looper.getMainLooper()))
        try { display!!.surface=reader.surface;background=reader }
        catch(e:Exception) {reader.close();throw e}
    }
    fun close() {
        closed=true;generation++;handler.removeCallbacks(retryRun)
        safeCleanup {relay?.let {LauncherClusterMap.hide(it,"owner_closed")}}
        safeCleanup {detach()}
        safeCleanup {display?.release()};display=null
        safeCleanup {background?.close()};background=null
        safeCleanup {relay?.close()};relay=null
        safeCleanup {initializing?.close()};initializing=null
    }
}
