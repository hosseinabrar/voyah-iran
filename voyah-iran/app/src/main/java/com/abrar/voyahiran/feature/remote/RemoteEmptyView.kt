package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.content.res.ColorStateList
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Color
import android.graphics.RectF
import android.graphics.drawable.RippleDrawable
import android.graphics.drawable.GradientDrawable
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.Button
import android.widget.ImageView
import android.widget.TextView
import androidx.core.content.res.ResourcesCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Approved empty-pairing composition. Coordinates are measured from the 1658 × 763
 * content region of the approved reference (navigation is owned by the app shell).
 * Cards, labels and buttons are native. Only vehicle/phone artwork and a small
 * reusable decorative glow are bitmaps; there is no screen-sized image.
 * Scaling one shared coordinate system keeps the artwork, its light, and hit target aligned.
 */
internal class RemoteEmptyView(context: Context, hasAccess: Boolean = true, actionLabel:String="+ افزودن گوشی", onAdd: () -> Unit) : ViewGroup(context) {
    private data class Placement(val view: View, val bounds: RectF, val fontPixels: Float = 0f)
    private val placements = mutableListOf<Placement>()
    private val artwork = ImageView(context).apply {
        scaleType=ImageView.ScaleType.FIT_CENTER
        importantForAccessibility=IMPORTANT_FOR_ACCESSIBILITY_NO
    }
    private val lights=mutableListOf<ImageView>()
    private val scalableShapes=mutableListOf<Pair<GradientDrawable,Float>>()
    private fun shape(colors: IntArray, radius: Float, stroke: Int?=null): GradientDrawable {
        return GradientDrawable(GradientDrawable.Orientation.TOP_BOTTOM,colors).apply {
            cornerRadius=radius
            if(stroke!=null) setStroke(1,stroke)
            scalableShapes.add(this to radius)
        }
    }
    private fun light(x: Float,y: Float,w: Float,h: Float,opacity: Float=1f) {
        val image=ImageView(context).apply {
            scaleType=ImageView.ScaleType.FIT_XY;alpha=opacity
            importantForAccessibility=IMPORTANT_FOR_ACCESSIBILITY_NO
        }
        lights.add(image);place(image,x,y,w,h)
    }
    private val night = resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
    private val primary = if (night) Color.rgb(247,248,251) else Color.rgb(32,39,50)
    private val secondary = if (night) Color.rgb(192,202,220) else Color.rgb(83,96,110)
    private val regular = ResourcesCompat.getFont(context, com.abrar.raha.feedback.R.font.iransansx_regular)
    private val bold = ResourcesCompat.getFont(context, com.abrar.raha.feedback.R.font.iransansx_bold)

    private fun place(view: View, x: Float, y: Float, width: Float, height: Float, font: Float = 0f) {
        placements.add(Placement(view, RectF(x,y,x+width,y+height),font)); addView(view)
    }
    private fun label(value: String, heavy: Boolean = false, ink: Int = primary) = TextView(context).apply {
        text=value; typeface=if(heavy) bold else regular; setTextColor(ink)
        includeFontPadding=false; gravity=Gravity.CENTER; textDirection=TEXT_DIRECTION_RTL
        setPadding(0,0,0,0); isSingleLine=true
    }
    init {
        layoutDirection=LAYOUT_DIRECTION_LTR
        setBackgroundColor(if(night) Color.rgb(20,28,39) else Color.rgb(241,243,246))
        val panel=View(context).apply {
            background=shape(if(night) intArrayOf(0xFF293241.toInt(),0xFF1C2533.toInt()) else intArrayOf(0xFFFFFFFF.toInt(),0xFFE8EDF5.toInt()),34f,if(night) 0xFF465164.toInt() else 0xFFCDD3DC.toInt())
        }
        place(panel,45f,173f,1585f,490f)
        // Separate light assets preserve rounded card geometry; no raster panel.
        light(300f,157f,1050f,32f,0.65f)
        light(310f,647f,1050f,32f,0.9f)
        light(70f,480f,510f,160f,0.8f)
        light(585f,516f,270f,116f,0.9f)
        place(artwork,62f,255f,807f,367f)
        place(label("ریموت کنترل",true), 1160f,57f,440f,77f,58f)
        if (hasAccess) {
        place(label("گوشی خود را به خودرو متصل کنید",true),835f,246f,790f,80f,52f)
        place(label("برای کنترل خودرو از راه دور، گوشی خود را اضافه کنید.",ink=secondary),835f,336f,790f,65f,35f)
        place(label("امکان اتصال حداکثر ۳ گوشی.",ink=secondary),919f,560f,647f,61f,34f)
        // Native action: its background, ripple, focus and touch bounds belong to the button.
        val action=Button(context).apply {
            text=actionLabel; contentDescription=actionLabel
            textDirection=TEXT_DIRECTION_RTL
            typeface=bold; setTextColor(Color.WHITE); isAllCaps=false
            includeFontPadding=false; gravity=Gravity.CENTER
            minWidth=0; minimumWidth=0; minHeight=0; minimumHeight=0
            setPadding(0,0,0,0); backgroundTintList=null
            background=RippleDrawable(ColorStateList.valueOf(0x33FFFFFF),shape(
                intArrayOf(0xFF2B9DFF.toInt(),0xFF0089F9.toInt()),28f,0xFF59B7F9.toInt()),null)
            setOnClickListener { onAdd() }
        }
        // One centered RTL text run keeps the plus on the label's baseline.
        place(action,919f,443f,647f,99f,39.6f)
        } else {
            place(label("کنترل خودرو با گوشی",true),835f,246f,790f,80f,52f)
            place(label("با وویا ایران ریموت می‌تونی از طریق گوشی ماشینت رو کنترل کنی. در صورت تمایل برای استفاده از وویا ایران ریموت با هزینه ۵۰ میلیون تومان در تلگرام به اکانت \u2066@hosseinabrar\u2069 پیام بدید.",ink=secondary).apply {
                isSingleLine=false
                gravity=Gravity.TOP or Gravity.CENTER_HORIZONTAL
                setLineSpacing(6f,1.15f)
            },870f,345f,720f,280f,34f)
        }
    }
    override fun onMeasure(widthMeasureSpec: Int, heightMeasureSpec: Int) {
        val w=MeasureSpec.getSize(widthMeasureSpec); val h=MeasureSpec.getSize(heightMeasureSpec)
        setMeasuredDimension(w,h)

        val sx=w/DESIGN_WIDTH; val sy=h/DESIGN_HEIGHT; val fontScale=min(sx,sy)
        scalableShapes.forEach { (shape,radius) -> shape.cornerRadius=radius*fontScale }
        placements.forEach { p ->
            (p.view as? TextView)?.setTextSize(TypedValue.COMPLEX_UNIT_PX,p.fontPixels*fontScale)
            p.view.measure(MeasureSpec.makeMeasureSpec((p.bounds.width()*sx).roundToInt(),MeasureSpec.EXACTLY),MeasureSpec.makeMeasureSpec((p.bounds.height()*sy).roundToInt(),MeasureSpec.EXACTLY))
        }
    }
    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        val sx=width/DESIGN_WIDTH; val sy=height/DESIGN_HEIGHT
        placements.forEach { p ->
            val x=(p.bounds.left*sx).roundToInt(); val y=(p.bounds.top*sy).roundToInt()
            p.view.layout(x,y,x+p.view.measuredWidth,y+p.view.measuredHeight)
        }
    }
    suspend fun loadArtwork() {
        val images=withContext(Dispatchers.IO) {
            synchronized(cacheLock) {
                listOf("pairing-free318.webp","pairing-light.webp").map { name ->
                    imagesCache.getOrPut(name) { context.assets.open("remote/$name").use { BitmapFactory.decodeStream(it) } }
                }
            }
        }
        artwork.setImageBitmap(images[0])
        lights.forEach { it.setImageBitmap(images[1]) }
    }
    companion object {
        private const val DESIGN_WIDTH=1658f
        private const val DESIGN_HEIGHT=763f
        private val cacheLock=Any()
        private val imagesCache=mutableMapOf<String,Bitmap>()
    }
}
