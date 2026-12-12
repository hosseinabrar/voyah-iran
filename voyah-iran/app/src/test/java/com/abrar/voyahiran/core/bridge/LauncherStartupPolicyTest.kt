package com.abrar.voyahiran.core.bridge
import org.junit.Assert.*
import org.junit.Test
import com.abrar.voyahiran.core.bridge.LauncherStartupPolicy.Action.*
import com.abrar.voyahiran.core.bridge.LauncherStartupPolicy.Surface.*
class LauncherStartupPolicyTest {
 @Test fun cameraAtBootDefersThenFactoryHomeStarts() {
  val p=LauncherStartupPolicy()
  assertEquals(WAIT,p.observe(0,OTHER,0));assertEquals(WAIT,p.observe(0,OTHER,120_000))
  assertEquals(WAIT,p.observe(0,FACTORY_HOME,121_000));assertEquals(START,p.observe(0,FACTORY_HOME,122_000))
 }
 @Test fun survivingLauncherNeedsThreeSecondsAndCanRecoverAgain() {
  val p=LauncherStartupPolicy()
  assertEquals(WAIT,p.observe(0,OUR_HOME,0));assertEquals(WAIT,p.observe(0,OUR_HOME,2999))
  assertEquals(READY,p.observe(0,OUR_HOME,3000));assertEquals(WAIT,p.observe(0,FACTORY_HOME,4000))
  assertEquals(START,p.observe(0,FACTORY_HOME,5000))
 }
 @Test fun anotherAppNeverRequestsHome() {
  val p=LauncherStartupPolicy();p.observe(0,OUR_HOME,0);p.observe(0,OUR_HOME,3000)
  for(t in listOf(4000L,20_000L,120_000L))assertEquals(WAIT,p.observe(0,OTHER,t))
 }
 @Test fun displaysAndPassengerWakeAreIndependent() {
  val p=LauncherStartupPolicy()
  assertEquals(READY,p.observe(1,POWERED_OFF,0));assertEquals(WAIT,p.observe(0,FACTORY_HOME,0))
  assertEquals(START,p.observe(0,FACTORY_HOME,1000));assertEquals(WAIT,p.observe(1,FACTORY_HOME,2000))
  assertEquals(START,p.observe(1,FACTORY_HOME,3000))
 }
 @Test fun noLaunchStormOrTransientHomeLaunch() {
  val p=LauncherStartupPolicy();p.observe(0,FACTORY_HOME,0)
  assertEquals(WAIT,p.observe(0,UNKNOWN,500));assertEquals(WAIT,p.observe(0,FACTORY_HOME,1000))
  assertEquals(START,p.observe(0,FACTORY_HOME,2000));assertEquals(WAIT,p.observe(0,FACTORY_HOME,2500))
  assertEquals(START,p.observe(0,FACTORY_HOME,7000))
 }
}
