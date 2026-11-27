package com.abrar.voyahiran.feature.remote

import android.animation.ValueAnimator
import android.transition.Fade
import android.transition.TransitionManager
import android.view.View
import android.view.ViewGroup
import android.view.animation.DecelerateInterpolator
import android.widget.LinearLayout

/** Motion belongs to the remote content only; shell navigation and artwork geometry stay fixed. */
internal object RemoteMotion {
    private const val PAGE_DURATION = 180L

    fun replace(root: LinearLayout, content: View) {
        // Finish an interrupted transition before capturing the next one. No queued callbacks
        // can restore an obsolete pairing step after cancellation or leaving the page.
        TransitionManager.endTransitions(root)
        (content as? ViewGroup)?.isTransitionGroup = true
        if (root.isLaidOut && root.isAttachedToWindow && ValueAnimator.areAnimatorsEnabled()) {
            val fade = Fade().apply {
                duration = PAGE_DURATION
                interpolator = DecelerateInterpolator()
                // Fade complete compositions, not each label/QR cell independently.
                for (i in 0 until root.childCount) addTarget(root.getChildAt(i))
                addTarget(content)
            }
            TransitionManager.beginDelayedTransition(root, fade)
        }
        root.setPadding(0, 0, 0, 0)
        root.removeAllViews()
        root.addView(content, LinearLayout.LayoutParams(-1, -1))
    }

    fun stop(root: ViewGroup) = TransitionManager.endTransitions(root)
}
