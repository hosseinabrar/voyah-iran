package com.abrar.voyahiran.feature.launcher

import android.app.Presentation
import android.content.Context
import android.content.res.Configuration
import android.graphics.Color
import android.graphics.SurfaceTexture
import android.hardware.display.DisplayManager
import android.os.*
import android.view.*
import android.widget.*
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.core.compat.VehiclePlatform
import com.abrar.voyahiran.core.logging.AppLog
import com.abrar.voyahiran.core.shell.ProcessCommandRunner
import com.abrar.voyahiran.feature.media.ClusterMusicPreferences
import kotlinx.coroutines.*

/** A single H97A music-page window. The map shares the card's existing EGL producer. */
internal object H97aClusterDisplay {
    val supported get() = Build.VERSION.SDK_INT == 28 && VehiclePlatform.isH97a
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var context: Context? = null
    private var job: Job? = null
    private var window: Output? = null
    private var relay: MapFrameRelay? = null
    private var inCard = false
    private var media = LauncherMediaState()
    private var mediaAt = 0L
    private var mapReady = false
    private var musicReady = false
    private var boundSurface: Surface? = null
    private var requested = false
    private var retryAt = 0L
    private var lastTheme = 4
    fun media(c: Context, value: LauncherMediaState) {
        if (!supported) return
        context = c.applicationContext; media = value; mediaAt = SystemClock.elapsedRealtime()
        ensure()
    }
    fun show(c: Context, value: MapFrameRelay) {
        if (!supported) return
        context = c.applicationContext
        if (relay !== value) { relay?.cluster(null,0,0,null); relay = value; mapReady = false; bindMap() }
        inCard = true; ensure()
    }
    fun presence(value: MapFrameRelay, present: Boolean) { if (relay === value) inCard = present }
    fun hide(value: MapFrameRelay?) {
        if (value != null && relay !== value) return
        inCard = false; relay?.cluster(null,0,0,null); relay = null; mapReady = false
    }
    private fun ensure() {
        if (job?.isActive == true) return
        job = scope.launch {
            val runner = ProcessCommandRunner()
            try {
                while (isActive) {
                    val c = context ?: break
                    val allowed = (c as VoyahIranApplication).subscriptions.allowed
                    val music = allowed && ClusterMusicPreferences.enabled(c)
                    val map = LauncherClusterMap.available(c)
                    if (!allowed || (!music && !map) || SystemClock.elapsedRealtime() - mediaAt > 5000) {
                        closeWindow()
                        withContext(Dispatchers.IO) { runner.run(listOf("su","0","cluster-h97a","stop"),3) }
                        break
                    }
                    if (SystemClock.elapsedRealtime() < retryAt) { delay(500); continue }
                    try {
                        val action = if (musicReady && (relay == null || !inCard || mapReady)) "ready" else "refresh"
                        val result = withContext(Dispatchers.IO) { runner.run(listOf("su","0","cluster-h97a",action),3) }
                        check(result.exitCode == 0 && !result.timedOut) { result.output }
                        fun field(key: String) = Regex("(?:^| )$key=([^ ]+)").find(result.output)?.groupValues?.get(1)
                        field("session")?.let { H97aClusterSession.ensure(c,it) }
                        requested = field("requested") == "1"
                        val theme = field("theme")?.toIntOrNull()?.takeIf { it in setOf(1,2,4) } ?: lastTheme
                        ClusterMapCalibration.themeId = theme
                        if (window == null || theme != lastTheme) {
                            closeWindow(); lastTheme = theme
                            val display = (c.getSystemService(Context.DISPLAY_SERVICE) as DisplayManager).getDisplay(2)
                                ?: error("H97A cluster display unavailable")
                            check(display.displayId == 2 && display.width == 1920 && display.height == 720)
                            window = Output(c, display, theme).also { it.show() }
                        }
                        window?.update(media, requested && map && inCard && mapReady && LauncherClusterMap.allowed(c))
                    } catch (e: Exception) {
                        if (e is CancellationException) throw e
                        AppLog.changed("H97aCluster", "output unavailable: ${e.message}")
                        closeWindow(); retryAt = SystemClock.elapsedRealtime() + 3000
                    }
                    delay(200)
                }
            } finally { closeWindow(); job = null }
        }
    }
    private fun bindMap() {
        val target = relay ?: return
        val surface = boundSurface ?: return
        mapReady = false
        target.cluster(surface,1920,720,Runnable { scope.launch { if (relay === target && boundSurface === surface) mapReady = true } })
    }
    private fun closeWindow() {
        relay?.cluster(null,0,0,null); mapReady = false; musicReady = false
        window?.dismiss(); window = null
        boundSurface?.release(); boundSurface = null
    }
    private class Output(c: Context, display: android.view.Display, private val theme: Int) : Presentation(c,display) {
        private lateinit var music: View
        private lateinit var map: TextureView
        private lateinit var factory: Context
        private var cover: Any? = null
        private var identity = ""
        override fun onCreate(savedInstanceState: Bundle?) {
            super.onCreate(savedInstanceState)
            window!!.addFlags(WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE)
            window!!.setBackgroundDrawableResource(android.R.color.transparent)
            window!!.decorView.systemUiVisibility = 5894
            // Pateo embeds the same three OEM music layouts as the newer cluster renderer.
            // Its custom text/image views and resource IDs must resolve in its own APK context.
            val resources = context.packageManager.getResourcesForApplication("com.pateonavi.naviapp")
            val config = Configuration(resources.configuration).apply { densityDpi = 160; fontScale = 1f }
            val metrics = android.util.DisplayMetrics().apply { setTo(resources.displayMetrics); densityDpi=160; density=1f; scaledDensity=1f }
            val external = android.content.res.Resources(resources.assets,metrics,config)
            val apk = context.packageManager.getApplicationInfo("com.pateonavi.naviapp",0).sourceDir
            val loader = dalvik.system.PathClassLoader(apk,javaClass.classLoader)
            factory = object : android.view.ContextThemeWrapper(context,android.R.style.Theme_Material_NoActionBar) {
                override fun getClassLoader(): ClassLoader = loader
                override fun getResources(): android.content.res.Resources = external
                override fun getAssets(): android.content.res.AssetManager = external.assets
                override fun getPackageName(): String = "com.pateonavi.naviapp"
            }
            val style = when(theme) { 1 -> "simple"; 2 -> "classic"; else -> "white" }
            val id = factory.resources.getIdentifier("layout_panel_media_music_${style}_view","layout",factory.packageName)
            check(id != 0) { "OEM music layout unavailable" }
            music = LayoutInflater.from(factory).cloneInContext(factory).inflate(id,null)
            val root = FrameLayout(context)
            root.setBackgroundColor(Color.BLACK)
            // Pateo MediaControl.setLeftMargin: each OEM theme has its own music bounds.
            // These are output pixels. Keep the separately calibrated map layer untouched.
            val musicBounds = when(theme) {
                1 -> FrameLayout.LayoutParams(574,464).apply { leftMargin = 66; topMargin = 200 }
                2 -> FrameLayout.LayoutParams(466,466).apply { leftMargin = 129; topMargin = 207 }
                else -> FrameLayout.LayoutParams(477,506).apply { leftMargin = 65; topMargin = 154 }
            }
            root.addView(music,musicBounds)
            map = TextureView(context).apply {
                isOpaque = false; alpha = 0f
                surfaceTextureListener = object : TextureView.SurfaceTextureListener {
                    override fun onSurfaceTextureAvailable(texture: SurfaceTexture,w: Int,h: Int) {
                        texture.setDefaultBufferSize(1920,720)
                        boundSurface?.release(); boundSurface = Surface(texture); bindMap()
                    }
                    override fun onSurfaceTextureSizeChanged(t: SurfaceTexture,w: Int,h: Int) {}
                    override fun onSurfaceTextureUpdated(t: SurfaceTexture) {}
                    override fun onSurfaceTextureDestroyed(t: SurfaceTexture): Boolean {
                        relay?.cluster(null,0,0,null); mapReady = false
                        boundSurface?.release(); boundSurface = null; return true
                    }
                }
            }
            root.addView(map,FrameLayout.LayoutParams(1920,720))
            setContentView(root)
            window!!.setLayout(1920,720)
            music.post { musicReady = true; AppLog.info("H97aCluster", "music rendered size=${music.width}x${music.height} theme=$theme display=${display.displayId}") }
            text("music_tv_title", "موسیقی")
            (node("music_tv_title") as? TextView)?.let { it.setTextSize(android.util.TypedValue.COMPLEX_UNIT_PX,it.textSize*.8f) }
            listOf("music_tv_song_name","music_tv_artist_name","music_tv_title").forEach { name -> (node(name) as? TextView)?.apply {
                isSingleLine = true; ellipsize = android.text.TextUtils.TruncateAt.END; isSelected = false
            } }
        }
        private fun node(name: String): View? = music.findViewById(factory.resources.getIdentifier(name,"id",factory.packageName))
        private fun text(name: String,value: String) { (node(name) as? TextView)?.text = value }
        fun update(value: LauncherMediaState, showMap: Boolean) {
            val nextIdentity = "${value.sourcePackage}/${value.title}/${value.artist}/${value.playing}/${value.position}"
            if (identity != nextIdentity) {
                identity = nextIdentity
                text("music_tv_title",value.source.ifBlank { "موسیقی" })
                text("music_tv_song_name",value.title.ifBlank { if(value.hasContent) "" else "برنامهٔ موسیقی را باز کنید" })
                text("music_tv_artist_name",value.artist)
                node("music_tv_disconnect")?.visibility = View.GONE
                node("music_iv_stop")?.visibility = if(value.playing || !value.hasContent) View.GONE else View.VISIBLE
                if (cover !== value.cover) { (node("music_iv_cover") as? ImageView)?.setImageBitmap(value.cover); cover = value.cover }
                fun clock(ms: Long): String { val s=ms.coerceAtLeast(0)/1000;return "%d:%02d".format(s/60,s%60) }
                text("music_tv_play_time",clock(value.position));text("music_tv_total_time",clock(value.duration))
                (node("music_progress") as? ProgressBar)?.apply { max=1000;progress=if(value.duration>0)(value.position*1000/value.duration).toInt().coerceIn(0,1000) else 0 }
            }
            val alpha = if(showMap)1f else 0f
            if(map.tag != showMap) { map.tag=showMap;map.animate().alpha(alpha).setDuration(360).start();music.animate().alpha(1-alpha).setDuration(360).start() }
        }
    }
}
