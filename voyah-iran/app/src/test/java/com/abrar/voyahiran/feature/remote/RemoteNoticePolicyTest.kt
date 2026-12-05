package com.abrar.voyahiran.feature.remote
import org.junit.Assert.*
import org.junit.Test
class RemoteNoticePolicyTest {
 @Test fun requiresReadyAndKnownClearCameraAndNonemptyRoster() {
  val p=RemoteNoticePolicy()
  assertFalse(p.eligible(false,true));p.observeReady(0);assertFalse(p.eligible(false,true))
  p.observeReady(1);assertFalse(p.eligible(null,true));assertFalse(p.eligible(true,true));assertFalse(p.eligible(false,false));assertTrue(p.eligible(false,true))
 }
 @Test fun unknownOrDisconnectedCANVetoesVisibility() {
  val p=RemoteNoticePolicy();p.observeReady(1);assertTrue(p.eligible(false,true))
  for(value in listOf(null,-1,2)){p.observeReady(value);assertFalse(p.eligible(false,true))}
  p.observeReady(1);assertTrue(p.eligible(false,true));p.observeReady(0);assertFalse(p.eligible(false,true))
 }
}
