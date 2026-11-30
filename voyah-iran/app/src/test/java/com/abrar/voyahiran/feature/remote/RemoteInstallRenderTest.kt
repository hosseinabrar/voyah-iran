package com.abrar.voyahiran.feature.remote

import android.app.Application
import android.graphics.Bitmap
import android.graphics.Canvas
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import com.abrar.voyahiran.R
import com.abrar.voyahiran.databinding.ActivityMainBinding
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.*
import java.io.File

@RunWith(RobolectricTestRunner::class)
@Config(sdk=[30],application=Application::class,qualifiers="fa-rIR-w1775dp-h670dp-land-night-mdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class RemoteInstallRenderTest {
 @Test fun install()=render("install",false)
 @Test fun update()=render("update",true)
 @Test fun progress()=render("progress",true,62)
 @Test fun complete()=render("complete",true,complete=true)
 @Test fun failure()=render("failure",true,error="I301")
 @Test @Config(qualifiers="fa-rIR-w1775dp-h670dp-land-mdpi") fun light()=render("install-light",false)
 private fun render(name:String,update:Boolean,progress:Int?=null,complete:Boolean=false,error:String?=null) {
  val controller=org.robolectric.Robolectric.buildActivity(androidx.activity.ComponentActivity::class.java)
  val c=controller.get();c.setTheme(R.style.Theme_VoyahIran);controller.setup()
  val b=ActivityMainBinding.inflate(android.view.LayoutInflater.from(c))
  listOf(b.settingsPage.root,b.displayMediaMapPage.root,b.comfortPage.root,b.apolloPage.root,b.voicePage.root,b.permissionsPage.root,b.aboutPage.root,b.diagnosticsPage.root).forEach{it.visibility=View.GONE}
  b.remotePage.visibility=View.VISIBLE;b.remoteTab.visibility=View.VISIBLE;b.remoteTab.isSelected=true;b.settingsTab.isSelected=false
  b.remotePage.addView(RemoteFlowView(c,"ریموت کنترل"),android.widget.LinearLayout.LayoutParams(-1,-1))
  val root=FrameLayout(c);root.addView(b.root,FrameLayout.LayoutParams(-1,-1))
  root.addView(View(c).apply {setBackgroundColor(0x99000000.toInt())},FrameLayout.LayoutParams(-1,-1))
  val panel=RemoteInstallView(c,update,progress,complete,error,{},{})
  root.addView(panel,FrameLayout.LayoutParams(1030,-2,Gravity.CENTER));c.setContentView(root)
  org.robolectric.Shadows.shadowOf(android.os.Looper.getMainLooper()).idle()
  root.measure(View.MeasureSpec.makeMeasureSpec(1775,View.MeasureSpec.EXACTLY),View.MeasureSpec.makeMeasureSpec(670,View.MeasureSpec.EXACTLY));root.layout(0,0,1775,670)
  System.getenv("VI_REMOTE_NOTICE_RENDER")?.let{output->
   val image=Bitmap.createBitmap(1775,670,Bitmap.Config.ARGB_8888);root.draw(Canvas(image))
   File(output,"tbox-$name.png").apply{parentFile.mkdirs();outputStream().use{image.compress(Bitmap.CompressFormat.PNG,100,it)}}
  };controller.pause().stop().destroy()
 }
}
