package com.abrar.voyahiran.feature.launcher

import android.content.res.Resources
import android.graphics.*
import android.graphics.drawable.BitmapDrawable
import android.graphics.drawable.Drawable

/** Normalize visible bounds once during catalog loading, not during drawing or dragging. */
internal object LauncherAppIcon {
    /** Antialiased rounded bitmap edges; clipPath produces hard stair steps on Android 9. */
    fun drawRounded(canvas:Canvas, icon:Drawable, bounds:RectF, radius:Float) {
        if(icon is BitmapDrawable) {
            val bitmap=icon.bitmap
            val shader=BitmapShader(bitmap,Shader.TileMode.CLAMP,Shader.TileMode.CLAMP)
            shader.setLocalMatrix(Matrix().apply {setRectToRect(RectF(0f,0f,bitmap.width.toFloat(),bitmap.height.toFloat()),bounds,Matrix.ScaleToFit.FILL)})
            canvas.drawRoundRect(bounds,radius,radius,Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG).apply {this.shader=shader})
        } else {
            val old=Rect(icon.bounds)
            try {icon.setBounds(bounds.left.toInt(),bounds.top.toInt(),bounds.right.toInt(),bounds.bottom.toInt());icon.draw(canvas)}
            finally {icon.bounds=old}
        }
    }
    fun create(resources:Resources, source:Drawable?, rounded:Boolean=false):Drawable? {
        source ?: return null
        val size=256
        val input=Bitmap.createBitmap(size,size,Bitmap.Config.ARGB_8888)
        val old=Rect(source.bounds)
        val w=source.intrinsicWidth.coerceAtLeast(1)
        val h=source.intrinsicHeight.coerceAtLeast(1)
        val scale=size.toFloat()/maxOf(w,h)
        val dw=(w*scale).toInt().coerceAtLeast(1);val dh=(h*scale).toInt().coerceAtLeast(1)
        try {source.setBounds((size-dw)/2,(size-dh)/2,(size+dw)/2,(size+dh)/2);source.draw(Canvas(input))}
        finally {source.bounds=old}
        val pixels=IntArray(size*size);input.getPixels(pixels,0,size,0,0,size,size)
        var left=size;var top=size;var right=-1;var bottom=-1
        for(y in 0 until size)for(x in 0 until size)if(Color.alpha(pixels[y*size+x])>=128) {
            left=minOf(left,x);top=minOf(top,y);right=maxOf(right,x);bottom=maxOf(bottom,y)
        }
        if(right<left){input.recycle();return source}
        val bounds=Rect(left,top,right+1,bottom+1)
        val output=Bitmap.createBitmap(size,size,Bitmap.Config.ARGB_8888)
        val canvas=Canvas(output)
        val fit=size.toFloat()/maxOf(bounds.width(),bounds.height())
        val width=bounds.width()*fit;val height=bounds.height()*fit
        val destination=RectF((size-width)/2,(size-height)/2,(size+width)/2,(size+height)/2)
        val paint=Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
        if(rounded){
            paint.shader=BitmapShader(input,Shader.TileMode.CLAMP,Shader.TileMode.CLAMP).apply {
                setLocalMatrix(Matrix().apply {setRectToRect(RectF(bounds),destination,Matrix.ScaleToFit.FILL)})
            }
            canvas.drawRoundRect(destination,48f,48f,paint)
        }else canvas.drawBitmap(input,bounds,destination,paint)
        input.recycle()
        return BitmapDrawable(resources,output).apply {isFilterBitmap=true;setAntiAlias(true)}
    }
}
