package com.abrar.voyahiran.feature.remote

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.View
import android.view.ViewGroup
import android.widget.TextView
import com.abrar.voyahiran.R
import com.abrar.voyahiran.databinding.ActivityMainBinding
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.*
import java.io.File

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class,qualifiers="fa-rIR-w1775dp-h670dp-land-night-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class RemoteDevicesRenderTest {
 @Test fun threePhoneStates()=render(3,"dark")
 @Test fun onePhoneEmptySlots()=render(1,"dark")
 @Test fun twoPhonesEmptySlot()=render(2,"dark")
 @Test @Config(qualifiers="fa-rIR-w1775dp-h670dp-land-mdpi") fun lightTheme()=render(3,"light")
 private fun render(count:Int,theme:String){
  val controller=org.robolectric.Robolectric.buildActivity(androidx.activity.ComponentActivity::class.java)
  val c=controller.get();c.setTheme(R.style.Theme_VoyahIran);controller.setup()
  val now=1806500000L
  val devices=JSONArray().apply{repeat(count){i->put(JSONObject().put("id","id-$i")
   .put("name",listOf("گوشی من","گوشی دوم","گوشی سوم")[i]).put("lastAccessAt",1806500000L-3600).put("platform",if(i==1)"Android" else "iOS")
   .put("expiresAt",now+86400*listOf(23,5,-1)[i])
   .put("wakeNumbers",JSONArray().put(listOf("+989121234567","+989129876543","+989361234567")[i]).apply{if(i==0)put("+989351234567")}))}}
  val b=ActivityMainBinding.inflate(android.view.LayoutInflater.from(c))
  listOf(b.settingsPage.root,b.displayMediaMapPage.root,b.comfortPage.root,b.apolloPage.root,b.voicePage.root,b.permissionsPage.root,b.aboutPage.root,b.diagnosticsPage.root).forEach{it.visibility=View.GONE}
  b.remotePage.visibility=View.VISIBLE;b.remoteTab.visibility=View.VISIBLE;b.remoteTab.isSelected=true;b.settingsTab.isSelected=false
  var renewed="";var edited="";var revoked="";var added=-1
  val page=RemoteDevicesView(c,devices,{added=it},{edited=it.getString("id")},{revoked=it.getString("id")},{renewed=it.getString("id")},now)
  b.remotePage.addView(page,android.widget.LinearLayout.LayoutParams(-1,-1));c.setContentView(b.root)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  b.root.measure(View.MeasureSpec.makeMeasureSpec(1775,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(670,View.MeasureSpec.EXACTLY));b.root.layout(0,0,1775,670)
  val all=mutableListOf<View>()
  fun visit(v:View){all.add(v);if(v is TextView){assertEquals("clipped ${v.text}",0,v.layout?.let{l->(0 until l.lineCount).sumOf{l.getEllipsisCount(it)}}?:0)};if(v is ViewGroup)repeat(v.childCount){visit(v.getChildAt(it))}}
  visit(page)
  val texts=all.filterIsInstance<TextView>()
  assertEquals(count,texts.count{it.text=="تمدید ۳۰ روزه"})
  assertEquals(count,texts.count{it.text=="لغو دسترسی"})
  assertEquals(3-count,all.count{it.contentDescription=="افزودن گوشی"})
  assertTrue(texts.any{it.text=="09121234567"})
  assertTrue(page.getChildAt(1).left>page.getChildAt(2).left && page.getChildAt(2).left>page.getChildAt(3).left)
  texts.first{it.text=="تمدید ۳۰ روزه"}.performClick();assertEquals("id-0",renewed)
  all.first{it.contentDescription=="ویرایش"}.performClick();assertEquals("id-0",edited)
  all.first{it.contentDescription=="لغو دسترسی"}.performClick();assertEquals("id-0",revoked)
  page.setRenewing("id-0",true);assertFalse(texts.first{it.text=="تمدید ۳۰ روزه"}.isEnabled);page.setRenewing("id-0",false)
  if(count<3){all.first{it.contentDescription=="افزودن گوشی"}.performClick();assertEquals(count,added)}
  if(count==3)assertTrue(texts.any{it.text=="دسترسی منقضی شده"})
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  System.getenv("VI_REMOTE_NOTICE_RENDER")?.let{path->
   val bitmap=Bitmap.createBitmap(1775,670,Bitmap.Config.ARGB_8888);b.root.draw(Canvas(bitmap))
   File(path,"devices-$theme-$count.png").apply{parentFile.mkdirs();outputStream().use{bitmap.compress(Bitmap.CompressFormat.PNG,100,it)}}
  }
  controller.pause().stop().destroy()
 }
}
