package com.abrar.voyahiran.feature.remote

import android.content.Context
import com.abrar.voyahiran.feature.launcher.LauncherLoadingView

/** Reuse the map artwork, rotation and theme; no second spinner implementation. */
internal fun remoteLoadingView(context: Context): RemoteFlowView =
    RemoteFlowView(context, "ریموت کنترل").apply {
        place(LauncherLoadingView(context).apply { light = !dark },
            0f, 173f, 1658f, 530f)
    }
