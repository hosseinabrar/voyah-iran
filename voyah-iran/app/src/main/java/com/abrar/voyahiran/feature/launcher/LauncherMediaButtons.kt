package com.abrar.voyahiran.feature.launcher

import android.content.Context
import android.media.AudioManager
import android.media.session.PlaybackState
import android.view.KeyEvent

internal fun LauncherMediaState.dispatchButton(context: Context, button: Int) {
    val controls = controller?.transportControls
    // A tap can arrive before the card has redrawn after Pause.
    val state = if (button == 1) null else controller?.playbackState?.state
    dispatchMediaButton(button, playing, state) { key ->
        if (controls == null) {
            val audio = context.getSystemService(AudioManager::class.java)
            audio.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN, key))
            audio.dispatchMediaKeyEvent(KeyEvent(KeyEvent.ACTION_UP, key))
        } else when (key) {
            KeyEvent.KEYCODE_MEDIA_PREVIOUS -> controls.skipToPrevious()
            KeyEvent.KEYCODE_MEDIA_NEXT -> controls.skipToNext()
            KeyEvent.KEYCODE_MEDIA_PAUSE -> controls.pause()
            KeyEvent.KEYCODE_MEDIA_PLAY -> controls.play()
        }
    }
}

internal fun dispatchMediaButton(button: Int, playing: Boolean, state: Int?, send: (Int) -> Unit) {
    when (button) {
        0 -> send(KeyEvent.KEYCODE_MEDIA_PREVIOUS)
        2 -> send(KeyEvent.KEYCODE_MEDIA_NEXT)
        else -> return send(if (playing) KeyEvent.KEYCODE_MEDIA_PAUSE else KeyEvent.KEYCODE_MEDIA_PLAY)
    }
    val active = when (state) {
        null -> playing
        PlaybackState.STATE_PLAYING, PlaybackState.STATE_BUFFERING, PlaybackState.STATE_CONNECTING -> true
        else -> false
    }
    if (!active) send(KeyEvent.KEYCODE_MEDIA_PLAY)
}
