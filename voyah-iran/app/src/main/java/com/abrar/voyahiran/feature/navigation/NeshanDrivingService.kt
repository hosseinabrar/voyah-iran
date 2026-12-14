package com.abrar.voyahiran.feature.navigation

import android.accessibilityservice.AccessibilityService
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityNodeInfo
import android.view.accessibility.AccessibilityWindowInfo
import com.abrar.voyahiran.VoyahIranApplication
import com.abrar.voyahiran.core.logging.AppLog

/** Operates Neshan's visible menu and reads its upcoming-turn panel, without coordinates. */
@Suppress("DEPRECATION") // Nodes are pooled on the car's Android 11 and must be recycled there.
class NeshanDrivingService : AccessibilityService() {
    // Accessibility node queries synchronously wait for the other app. Never run
    // them on HOME's UI thread, especially during display reconfiguration.
    private val worker = android.os.HandlerThread("NeshanAccessibility").apply { start() }
    private val handler = Handler(worker.looper)
    @Volatile private var closed = false
    private val focusQueued = java.util.concurrent.atomic.AtomicBoolean(false)
    private val focusRequested = java.util.concurrent.atomic.AtomicBoolean(false)
    private fun requestInspection(forceFocus: Boolean = true) {
        if (forceFocus) focusRequested.set(true)
        if (closed || !focusQueued.compareAndSet(false, true)) return
        handler.post {
            focusQueued.set(false)
            if (!closed) {
                runCatching { if (focusRequested.getAndSet(false) || !session.inside) inspectFocus() }.onFailure { AppLog.error(TAG, "focus inspection failed", it) }
                if (session.inside) schedule()
            }
        }
    }
    private val session = NeshanEntrySession()
    private var verifyUntil = 0L
    private var menuClicked = false
    private var nativeDrivingRetryAt = 0L
    private var rootIsCard = false
    private var cardRetryAt = 0L
    private var cardFollowRetryAt = 0L
    private val cardVisible get() = com.abrar.voyahiran.feature.launcher.VoyahLauncherActivity.mapPageVisible &&
        com.abrar.voyahiran.feature.launcher.LauncherEmbeddedMapSurface.automationDisplayId != null
    private val cardWatch = object : Runnable {
        override fun run() {
            if (closed) return
            runCatching { if (cardVisible && enabled) inspectFocus() }
                .onFailure { AppLog.error(TAG, "card inspection failed", it) }
            handler.postDelayed(this, 1500L)
        }
    }
    private var tickPending = false
    private val tick = Runnable {
        tickPending = false
        if (!closed) runCatching { inspect() }.onFailure { AppLog.error(TAG, "inspection failed", it) }
    }
    private val preferences get() = NavigationPreferences(this)
    private val phoneRoute get() = NeshanVoiceNavigation.pending?.remote == true &&
        preferences.navigator == NavigationPreferences.NESHAN &&
        (application as VoyahIranApplication).subscriptions.remoteAllowed
    private val enabled get() = phoneRoute || (application as VoyahIranApplication).subscriptions.vipAllowed &&
        (preferences.autoDriving || preferences.voiceNavigationEnabled || com.abrar.voyahiran.feature.launcher.LauncherPreferences.clusterMap(this))

    override fun onServiceConnected() {
        instance = this
        if (android.os.Build.VERSION.SDK_INT == 28 && com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a) {
            runCatching {
                val info = serviceInfo
                info.javaClass.getField("relevantDisplay").setInt(info, -1)
                serviceInfo = info
            }.onFailure { AppLog.error(TAG, "OEM multi-display event registration failed", it) }
        }
        handler.removeCallbacks(cardWatch)
        handler.postDelayed(cardWatch, 1500L)
        NeshanVoiceNavigation.serviceConnected = true
        AppLog.info(TAG, "accessibility connected; menu entry + visible navigation reader")
        requestInspection()
    }
    override fun onAccessibilityEvent(event: AccessibilityEvent?) {
        // Do not retain the framework-owned event or query nodes in this callback.
        requestInspection(event?.eventType == AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED ||
            event?.eventType == AccessibilityEvent.TYPE_WINDOWS_CHANGED)
    }

    private fun inspectFocus() {
        if (!enabled) { reset(); return }
        val root = automationRoot() ?: return
        try {
            val pkg = root.packageName?.toString()
            if (pkg == NavigationPreferences.NESHAN) {
                NeshanVoiceNavigation.pending?.entered = true
                if (!session.inside) AppLog.info(TAG, "foreground visit started")
                session.enter(SystemClock.elapsedRealtime())
                schedule()
            } else if (pkg != null && pkg != "com.android.systemui" &&
                packageManager.getLaunchIntentForPackage(pkg) != null) {
                if (session.inside) AppLog.info(TAG, "foreground visit ended next=$pkg")
                NeshanVoiceNavigation.pending?.takeIf { it.entered }?.failure = "Neshan left foreground before navigation completed"
                reset()
            }
        } finally { root.recycle() }
    }
    private fun schedule() {
        if (!closed && !tickPending) { tickPending = true; handler.postDelayed(tick, 350) }
    }
    private fun inspect() {
        if (!enabled || !session.inside) { reset(); return }
        if (com.abrar.voyahiran.feature.launcher.LauncherMapWakeSession.restarting) { schedule(); return }
        val now = SystemClock.elapsedRealtime()
        val root = automationRoot()
        try {
            if (root != null && root.packageName?.toString() == NavigationPreferences.NESHAN) {
                clusterRouting=NeshanConfigStore.profile?.labels("routeIds")?.any {visible(root,it)} == true
                val route = NeshanVoiceNavigation.pending
                if (route != null) {
                    session.consume(); verifyUntil = 0L // A voice destination never starts free driving in this visit.
                    route.entered = true
                    if (!route.destinationSent) {
                        // No free-driving or route clicks while the normal entry initializes.
                        val profile = NeshanConfigStore.profile
                        val ids = if (profile != null) profile.labels("moreScopeIds") + profile.labels("activeIds") + profile.labels("routeIds")
                            else listOf("bottomNavigationViewMain", "closeMaterialCardViewDrivingControl", "address_panel_upcoming_step_frame")
                        route.startup.observe(ids.any { visible(root, it) }, now)
                    } else if (if (route.remote) phoneRoute else preferences.voiceNavigationEnabled) enterRoute(root, route, now)
                } else if (rootIsCard && preferences.autoDriving) {
                    maintainCardDriving(root, now)
                } else if (preferences.autoDriving && (!session.consumed || verifyUntil != 0L)) enterDriving(root, now)
            }
        } catch (e: RuntimeException) {
            AppLog.error(TAG, "inspect failed", e)
        } finally { root?.recycle() }
        if (verifyUntil != 0L && now >= verifyUntil) {
            AppLog.info(TAG, "free-driving not confirmed; check GPS, permissions or changed Neshan UI")
            verifyUntil = 0L
        }
        if (NeshanVoiceNavigation.pending != null || (preferences.autoDriving && (!session.consumed || verifyUntil != 0L))) schedule()
    }
    /** Re-arm only on a recognizable idle map, never on a destination/route preview. */
    private fun maintainCardDriving(root: AccessibilityNodeInfo, now: Long) {
        val profile = NeshanConfigStore.profile ?: return
        // Route guidance owns its native back-to-route flow. Never click
        // the free-driving follow control over an active route.
        val routing = profile.labels("routeIds").any { visible(root, it) }
        val driving = profile.labels("activeIds").any { visible(root, it) }
        val nativeFollow=profile.driving.optJSONObject("nativeActions")?.optJSONObject("follow")
        val followId=nativeFollow?.getString("viewId") ?: profile.json.optJSONObject("cardRecenter")?.optString("buttonId")
        val followVisible = !followId.isNullOrEmpty() && visible(root, followId)
        val action = NeshanCardDrivingPolicy.action(routing, driving, followVisible)
        if (action != NeshanCardDrivingPolicy.Action.ENTER_DRIVING) {
            if (action == NeshanCardDrivingPolicy.Action.FOLLOW && now >= cardFollowRetryAt) {
                cardFollowRetryAt = now + 1500L
                if(nativeFollow!=null) {
                    val display=com.abrar.voyahiran.feature.launcher.LauncherEmbeddedMapSurface.automationDisplayId
                    if(display!=null) {
                        val result=com.abrar.voyahiran.core.bridge.BridgeClient.run(listOf("neshan-direct","follow",display.toString()),3)
                        AppLog.info(TAG,"card native follow exit=${result.exitCode}")
                    }
                } else if (followId!=null && clickVisibleId(root, followId))
                    AppLog.info(TAG, "card free-driving follow clicked")
            }
            if (!followVisible) cardFollowRetryAt = 0L
            if (verifyUntil != 0L) AppLog.info(TAG, "card driving confirmed")
            session.consume(); verifyUntil = 0L; menuClicked = false; cardRetryAt = 0L
            return
        }
        // A manual route preview can exist before guidance exposes its route IDs.
        if (listOf("شروع", "رانندگی").any { hasVisibleLabel(root, it) }) {
            session.consume(); verifyUntil = 0L; menuClicked = false
            return
        }
        if (verifyUntil != 0L) return
        if (session.consumed) {
            if (now < cardRetryAt || !profile.labels("moreScopeIds").any { visible(root, it) }) return
            session.leave(); session.enter(now); menuClicked = false
            AppLog.info(TAG, "card idle map detected; entering free driving")
        }
        enterDriving(root, now)
        if (session.consumed) cardRetryAt = now + 10_000L
    }
    private fun enterRoute(root: AccessibilityNodeInfo, request: NeshanVoiceNavigation.Request, now: Long) {
        val progress = request.progress
        if (request.completed || request.failure != null || !progress.ready(now)) return
        val labels = when (progress.step) {
            NeshanRouteProgress.Step.DRIVING -> listOf("رانندگی")
            NeshanRouteProgress.Step.START -> listOf("شروع")
            else -> emptyList()
        }
        val nativeAction=when(progress.step) {
            NeshanRouteProgress.Step.DRIVING -> "route-driving"
            NeshanRouteProgress.Step.START -> "route-start"
            else -> null
        }
        val native=NeshanConfigStore.profile?.driving?.optJSONObject("nativeActions")?.optJSONObject(nativeAction ?: "")
        val invoked=if(native!=null && nativeAction!=null) {
            if(hasVisibleLabel(root,native.getString("label"))) {
                val display=if(rootIsCard) com.abrar.voyahiran.feature.launcher.LauncherEmbeddedMapSurface.automationDisplayId else 0
                display!=null && com.abrar.voyahiran.core.bridge.BridgeClient.run(listOf("neshan-direct",nativeAction,display.toString()),3).let {
                    it.exitCode==0 && !it.timedOut && it.output.contains("RESULT=invoked ")
                }
            } else false
        } else labels.any { clickLabel(root, NeshanDrivingLabels.normalize(it)) }
        if (invoked) {
            AppLog.info("NeshanRoute", "clicked stage=${progress.step} destination=${request.destination.name}")
            progress.clicked(now)
        }
        val routeIds = NeshanConfigStore.profile?.labels("routeIds")
            ?: listOf("address_panel_upcoming_step_frame", "streetNameNormal", "streetNameCompact")
        val guidanceVisible=routeIds.any { visible(root, it) }
        if (progress.verify(guidanceVisible, now)) {
            request.completed = true
            AppLog.info("NeshanRoute", "route guidance verified destination=${request.destination.name}")
        }
        if (now - progress.startedAt > 43_000) {
            dump(root, "voice-route-timeout-${progress.step}")
            request.failure = "Navigation buttons or guidance not found: ${progress.step}"
        }
    }
    private fun enterDriving(root: AccessibilityNodeInfo, now: Long) {
        val profile = NeshanConfigStore.profile
        if (profile == null) {
            AppLog.changed(TAG, "Waiting for a downloaded profile matching installed Neshan")
            session.leave(); session.enter(now) // Config/network delay must not consume the entry window.
            return
        }
        if (profile.labels("activeIds").any { visible(root, it) }) {
            AppLog.info(TAG, if (verifyUntil != 0L) "free-driving verified" else "already driving; no action")
            session.consume(); verifyUntil = 0L
            return
        }
        // Never replace an active route with free driving.
        if (profile.labels("routeIds").any { visible(root, it) }) {
            AppLog.info(TAG, "route guidance already visible; skip free-driving entry")
            session.consume(); verifyUntil = 0L
            return
        }
        if (verifyUntil != 0L) return
        if (!session.canAttempt(now)) {
            AppLog.info(TAG, "menu entry timed out menuClicked=$menuClicked")
            dump(root, "entry-timeout")
            session.consume()
            return
        }
        if (profile.driving.has("nativeEntry")) {
            if(now<nativeDrivingRetryAt)return
            nativeDrivingRetryAt=now+1500L
            val display=if(rootIsCard)
                com.abrar.voyahiran.feature.launcher.LauncherEmbeddedMapSurface.automationDisplayId ?: return
                else 0
            val result=com.abrar.voyahiran.core.bridge.BridgeClient.run(listOf("neshan-direct","free-driving",display.toString()),3)
            if(result.exitCode==0 && !result.timedOut) {
                session.consume()
                verifyUntil=now+8000L
                AppLog.info(TAG,"native free-driving entry dispatched; awaiting visible confirmation")
            } else AppLog.changed(TAG,"native free-driving entry pending exit=${result.exitCode}")
            return
        }
        // This menu route is available at rest, unlike the speed-dependent map button.
        if (profile.labels("entryLabels").map(NeshanDrivingLabels::normalize).any { clickLabel(root, it) }) {
            session.consume() // Do not re-enter after the user manually leaves the mode.
            verifyUntil = now + 8000L
            AppLog.info(TAG, "free-driving menu item clicked")
        } else if (!menuClicked) {
            val label = NeshanDrivingLabels.normalize(profile.driving.getString("moreLabel"))
            for (id in profile.labels("moreScopeIds")) {
                val nodes = root.findAccessibilityNodeInfosByViewId("${NavigationPreferences.NESHAN}:id/$id")
                try { menuClicked = nodes.any { it.isVisibleToUser && clickLabel(it, label) } }
                finally { nodes.forEach { it.recycle() } }
                if (menuClicked) break
            }
            if (menuClicked) AppLog.info(TAG, "More tab clicked; profile=${profile.id}")
        }
    }
    private fun hasVisibleLabel(root: AccessibilityNodeInfo, label: String): Boolean {
        val nodes = root.findAccessibilityNodeInfosByText(label)
        return try {
            nodes.any { node -> node.isVisibleToUser && listOf(node.text, node.contentDescription).any {
                it != null && NeshanDrivingLabels.normalize(it.toString()) == label
            } }
        } finally { nodes.forEach { it.recycle() } }
    }
    private fun clickLabel(root: AccessibilityNodeInfo, label: String): Boolean {
        val nodes = if (listOf(root.text, root.contentDescription).any { it?.toString()?.let(NeshanDrivingLabels::normalize) == label })
            listOf(AccessibilityNodeInfo.obtain(root)) else root.findAccessibilityNodeInfosByText(label)
        try {
            for (node in nodes) {
                val exact = listOf(node.text, node.contentDescription).any { it != null && NeshanDrivingLabels.normalize(it.toString()) == label }
                if (!exact || !node.isVisibleToUser || !node.isEnabled) continue
                if (node.isClickable && node.performAction(AccessibilityNodeInfo.ACTION_CLICK)) {
                    AppLog.info(TAG, "label clicked label=$label id=${node.viewIdResourceName}")
                    return true
                }
                var parent = node.parent
                var depth = 0
                while (parent != null && depth++ < 4) {
                    val current = parent
                    parent = null
                    try {
                        if (current.isVisibleToUser && current.isEnabled && current.isClickable) {
                            val clicked = current.performAction(AccessibilityNodeInfo.ACTION_CLICK)
                            AppLog.info(TAG, "label parent click label=$label id=${current.viewIdResourceName} result=$clicked")
                            if (clicked) return true
                        }
                        parent = current.parent
                    } finally { current.recycle() }
                }
                parent?.recycle()
            }
            return false
        } finally { nodes.forEach { it.recycle() } }
    }
    private fun dump(root: AccessibilityNodeInfo, reason: String) {
        var count = 0
        fun visit(node: AccessibilityNodeInfo, depth: Int) {
            if (depth > 18 || count >= 120 || !node.isVisibleToUser) return
            count++
            AppLog.info("NeshanUi", "$reason id=${node.viewIdResourceName} text=${node.text?.take(100)} description=${node.contentDescription?.take(100)} clickable=${node.isClickable}")
            for (i in 0 until node.childCount) {
                val child = node.getChild(i) ?: continue
                try { visit(child, depth + 1) } finally { child.recycle() }
            }
        }
        visit(root, 0)
    }
    private fun visible(root: AccessibilityNodeInfo, id: String): Boolean {
        val nodes = root.findAccessibilityNodeInfosByViewId("${NavigationPreferences.NESHAN}:id/$id")
        return try { nodes.any { it.isVisibleToUser } } finally { nodes.forEach { it.recycle() } }
    }
    private fun clickVisibleId(root: AccessibilityNodeInfo, id: String): Boolean {
        val nodes = root.findAccessibilityNodeInfosByViewId("${NavigationPreferences.NESHAN}:id/$id")
        return try {
            nodes.any { it.isVisibleToUser && it.isEnabled && it.isClickable &&
                it.performAction(AccessibilityNodeInfo.ACTION_CLICK) }
        } finally { nodes.forEach { it.recycle() } }
    }
    /** Click nodes in the app itself, never inject a gesture through the launcher card. */
    private fun automationRoot(): AccessibilityNodeInfo? {
        rootIsCard = false
        val cardDisplay = com.abrar.voyahiran.feature.launcher.LauncherEmbeddedMapSurface.automationDisplayId
            .takeIf { com.abrar.voyahiran.feature.launcher.VoyahLauncherActivity.mapPageVisible }
        val target = NeshanVoiceNavigation.pending?.displayId
        val legacyMultiDisplay = android.os.Build.VERSION.SDK_INT == 28 &&
            com.abrar.voyahiran.core.compat.VehiclePlatform.isH97a
        val displays = listOfNotNull(0, 1, cardDisplay).distinct()
        val candidates: List<Pair<Int, AccessibilityWindowInfo>> = if (android.os.Build.VERSION.SDK_INT >= 30) {
            val all = windowsOnAllDisplays
            buildList {
                for (i in 0 until all.size()) {
                    val display = all.keyAt(i)
                    if (display in displays) all.valueAt(i).forEach { add(display to it) }
                    else all.valueAt(i).forEach { it.recycle() }
                }
            }
        } else if (legacyMultiDisplay) {
            // H97A backports the per-display accessibility API to Android 9.
            // Obtain the owner display from the query, not an unavailable SDK30 window getter.
            val query = runCatching { AccessibilityService::class.java.getMethod("getWindows", Int::class.javaPrimitiveType) }.getOrNull()
            buildList {
                for (display in displays) {
                    @Suppress("UNCHECKED_CAST")
                    val result = runCatching { query?.invoke(this@NeshanDrivingService, display) as? List<AccessibilityWindowInfo> }.getOrNull().orEmpty()
                    result.forEach { add(display to it) }
                }
            }
        } else windows.map { 0 to it }
        try {
            for ((display, window) in candidates) {
                if (window.type != AccessibilityWindowInfo.TYPE_APPLICATION) continue
                val card = display == cardDisplay
                if (target != null && display != target) continue
                val passenger = display == 1
                if (!card && !passenger && !window.isActive && !window.isFocused) continue
                val root = window.root ?: continue
                if (root.packageName?.toString() == NavigationPreferences.NESHAN && root.isVisibleToUser) {
                    rootIsCard = card
                    return root
                }
                root.recycle()
            }
            if (target != null && target != 0) return null
            val root = rootInActiveWindow ?: return null
            if (candidates.any { it.second.id == root.windowId && it.second.type == AccessibilityWindowInfo.TYPE_APPLICATION }) return root
            root.recycle()
            return null
        } finally { candidates.forEach { it.second.recycle() } }
    }

    private fun reset() {
        handler.removeCallbacks(tick); tickPending = false; session.leave(); verifyUntil = 0L; menuClicked = false; cardFollowRetryAt = 0L
    }
    override fun onInterrupt() { handler.post { NeshanVoiceNavigation.pending?.failure = "Accessibility interrupted"; reset() } }
    override fun onDestroy() {
        closed = true
        handler.removeCallbacksAndMessages(null)
        worker.quitSafely()
        if (instance === this) instance = null
        NeshanVoiceNavigation.serviceConnected = false
        NeshanVoiceNavigation.pending?.failure = "Accessibility disconnected"
        super.onDestroy()
    }
    companion object {
        @Volatile var clusterRouting=false
            private set
        private const val TAG = "NeshanDriving"
        private var instance: NeshanDrivingService? = null
        internal fun inspectForRoute() { instance?.let { it.requestInspection() } }
    }
}
