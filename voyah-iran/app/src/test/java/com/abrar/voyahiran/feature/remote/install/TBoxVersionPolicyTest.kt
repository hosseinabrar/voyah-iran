package com.abrar.voyahiran.feature.remote.install
import org.junit.Assert.assertEquals
import org.junit.Test
class TBoxVersionPolicyTest {
 @Test fun versionAndHealth() {
  assertEquals(TBoxVersionPolicy.Action.INSTALL,TBoxVersionPolicy.action(null,false,3))
  assertEquals(TBoxVersionPolicy.Action.UPDATE,TBoxVersionPolicy.action(0,false,3))
  assertEquals(TBoxVersionPolicy.Action.UPDATE,TBoxVersionPolicy.action(2,true,3))
  assertEquals(TBoxVersionPolicy.Action.REPAIR,TBoxVersionPolicy.action(3,false,3))
  assertEquals(TBoxVersionPolicy.Action.READY,TBoxVersionPolicy.action(3,true,3))
  assertEquals(TBoxVersionPolicy.Action.READY,TBoxVersionPolicy.action(4,true,3))
 }
}
