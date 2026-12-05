package com.abrar.voyahiran.feature.remote

import android.app.Application
import android.view.KeyEvent
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class)
class RemoteNoticeWindowTest {
 @Test fun backClosesReminderOnceAndDoesNotReachUnderlyingApp() {
  var reminder=true;var closes=0
  val view=RemoteNoticeWindow(RuntimeEnvironment.getApplication(),{reminder},{closes++})
  assertTrue(view.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_DOWN,KeyEvent.KEYCODE_BACK)))
  assertEquals(0,closes)
  assertTrue(view.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_UP,KeyEvent.KEYCODE_BACK)))
  assertEquals(1,closes)
  view.dispatchKeyEvent(KeyEvent.changeFlags(KeyEvent(KeyEvent.ACTION_UP,KeyEvent.KEYCODE_BACK),KeyEvent.FLAG_CANCELED))
  assertEquals(1,closes)
  reminder=false
  view.dispatchKeyEvent(KeyEvent(KeyEvent.ACTION_UP,KeyEvent.KEYCODE_BACK))
  assertEquals(1,closes)
 }
}
