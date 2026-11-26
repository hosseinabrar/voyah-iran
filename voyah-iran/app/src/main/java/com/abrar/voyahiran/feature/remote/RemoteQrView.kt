package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.view.View
import android.view.ViewGroup
import android.widget.ImageView
import kotlin.math.roundToInt

/** Dynamic QR data and its white surround have independent bounds. */
internal class RemoteQrView(context: Context, bitmap: Bitmap) : ViewGroup(context) {
    private val surround = View(context).apply {
        background = GradientDrawable().apply { setColor(Color.WHITE); cornerRadius = 16f }
    }
    private val code = ImageView(context).apply {
        setImageBitmap(bitmap)
        scaleType = ImageView.ScaleType.FIT_XY
    }
    private val modulesWidth = bitmap.width
    private val modulesHeight = bitmap.height
    init { addView(surround); addView(code) }
    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val w = MeasureSpec.getSize(widthSpec)
        val h = MeasureSpec.getSize(heightSpec)
        setMeasuredDimension(w, h)
        // Preserve the preceding 440px QR rendering scale and 5px inset exactly.
        val scale = minOf((w - 10) / 440f, (h - 10) / 440f)
        surround.measure(MeasureSpec.makeMeasureSpec(w - 20, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(h - 20, MeasureSpec.EXACTLY))
        code.measure(MeasureSpec.makeMeasureSpec((modulesWidth * scale).roundToInt(), MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec((modulesHeight * scale).roundToInt(), MeasureSpec.EXACTLY))
    }
    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        for (child in listOf(surround, code)) {
            val x = (width - child.measuredWidth) / 2
            val y = (height - child.measuredHeight) / 2
            child.layout(x, y, x + child.measuredWidth, y + child.measuredHeight)
        }
    }
}
