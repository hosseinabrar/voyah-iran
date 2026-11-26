package com.abrar.voyahiran.feature.remote

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory

/** Immutable offline-authored artwork. Call on the IO dispatcher, never the UI thread. */
internal object RemoteArtwork {
    private val cache=mutableMapOf<String,Bitmap>()
    @Synchronized fun load(context:Context,name:String):Bitmap = cache.getOrPut(name) {
        context.assets.open("remote/$name").use { requireNotNull(BitmapFactory.decodeStream(it)) }
    }
}
