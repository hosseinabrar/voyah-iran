"""Exercise the real Java sealer/reader on a JVM; not an Android device test."""
from pathlib import Path
import os
import zipfile
import subprocess
import tempfile
import unittest

APP = Path(__file__).resolve().parents[1]
JAVA_HOME = Path(os.environ.get('JAVA_HOME', '/Applications/Android Studio.app/Contents/jbr/Contents/Home'))

class PayloadTests(unittest.TestCase):
    def test_protected_plain_and_tampered(self):
        for protected in (False, True):
            with self.subTest(protected=protected), tempfile.TemporaryDirectory() as tmp:
                root=Path(tmp);assets=root/'assets';generated=root/'generated';classes=root/'classes';cache=root/'cache';cache.mkdir()
                source=root/'input.zip'
                with zipfile.ZipFile(source,'w') as z:
                    z.writestr('manifest.json','{"versionCode":1}')
                    z.writestr('payload',b'payload-content'*10000)
                plain=source.read_bytes()
                subprocess.run([str(JAVA_HOME/'bin/java'),str(APP/'tools/SealTBoxPayload.java'),str(source),str(assets),str(generated),str(protected).lower()],check=True)
                context=root/'android/content/Context.java';context.parent.mkdir(parents=True)
                context.write_text('package android.content; public class Context { public java.io.File cache; public android.content.res.AssetManager assets; public java.io.File getCacheDir(){return cache;} public android.content.res.AssetManager getAssets(){return assets;} }')
                manager=root/'android/content/res/AssetManager.java';manager.parent.mkdir(parents=True)
                manager.write_text('package android.content.res; public class AssetManager { public String root; public java.io.InputStream open(String p)throws Exception{return new java.io.FileInputStream(root+"/"+p);} }')
                harness=root/'Harness.java'
                harness.write_text('import java.nio.file.*; public class Harness { public static void main(String[] a)throws Exception { android.content.Context c=new android.content.Context(); c.cache=new java.io.File(a[1]);c.assets=new android.content.res.AssetManager();c.assets.root=a[0];java.io.File f=com.abrar.voyahiran.feature.remote.install.TBoxPayload.stage(c);if(!java.util.Arrays.equals(Files.readAllBytes(f.toPath()),Files.readAllBytes(Path.of(a[2]))))throw new Exception("bytes differ");f.delete(); } }')
                key=generated/'com/abrar/voyahiran/feature/remote/install/TBoxAssetKey.java'
                reader=APP/'src/main/java/com/abrar/voyahiran/feature/remote/install/TBoxPayload.java'
                subprocess.run([str(JAVA_HOME/'bin/javac'),'-d',str(classes),str(context),str(manager),str(harness),str(key),str(reader)],check=True)
                command=[str(JAVA_HOME/'bin/java'),'-cp',str(classes),'Harness',str(assets),str(cache),str(source)]
                subprocess.run(command,check=True)
                packaged=assets/'tbox-install/payload.bin'
                self.assertEqual(packaged.read_bytes()==plain,not protected)
                corrupt=bytearray(packaged.read_bytes());corrupt[-1]^=1;packaged.write_bytes(corrupt)
                self.assertNotEqual(subprocess.run(command,capture_output=True).returncode,0)
                self.assertEqual(list(cache.iterdir()),[])

if __name__=='__main__': unittest.main()
