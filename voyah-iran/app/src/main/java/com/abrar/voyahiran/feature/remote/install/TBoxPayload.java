package com.abrar.voyahiran.feature.remote.install;

import android.content.Context;
import java.io.*;
import java.security.*;
import java.util.Arrays;
import javax.crypto.*;
import javax.crypto.spec.*;

/** Decrypt only into app-private staging; publish no bytes until tag/hash checks pass. */
public final class TBoxPayload {
 public static int requiredVersion(){return TBoxAssetKey.versionCode();}
 public static File stage(Context context) throws Exception {
  File file=File.createTempFile("tbox-install-", ".zip", context.getCacheDir());
  boolean success=false;byte[] key=null;
  try(InputStream asset=context.getAssets().open("tbox-install/payload.bin")){
   MessageDigest hash=MessageDigest.getInstance("SHA-256");
   try(FileOutputStream output=new FileOutputStream(file)){
    if(TBoxAssetKey.protectedPayload()){
     DataInputStream input=new DataInputStream(asset);byte[] magic=new byte[8];input.readFully(magic);
     if(!Arrays.equals(magic,new byte[]{'V','I','T','B','O','X','1',0}))throw new IOException("I102");
     long total=input.readLong();if(total<=0||total>256L*1024*1024)throw new IOException("I102");
     key=TBoxAssetKey.key();long done=0;int index=0;
     while(done<total){
      byte[] nonce=new byte[12];input.readFully(nonce);int length=input.readInt();
      int expected=(int)Math.min(65536,total-done);if(length!=expected+16)throw new IOException("I102");
      byte[] encrypted=new byte[length];input.readFully(encrypted);
      Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");cipher.init(Cipher.DECRYPT_MODE,new SecretKeySpec(key,"AES"),new GCMParameterSpec(128,nonce));
      cipher.updateAAD(("VI-TBOX-PAYLOAD-1|"+index+"|"+total).getBytes(java.nio.charset.StandardCharsets.US_ASCII));
      byte[] clear=cipher.doFinal(encrypted);
      try{output.write(clear);hash.update(clear);}finally{Arrays.fill(clear,(byte)0);}
      done+=expected;index++;
     }
     if(input.read()!=-1)throw new IOException("I102");
    }else{
     byte[] buffer=new byte[65536];long total=0;int n;
     try{while((n=asset.read(buffer))!=-1){total+=n;if(total>256L*1024*1024)throw new IOException("I102");output.write(buffer,0,n);hash.update(buffer,0,n);}}finally{Arrays.fill(buffer,(byte)0);}
    }
    output.getFD().sync();
   }
   StringBuilder digest=new StringBuilder();for(byte b:hash.digest())digest.append(String.format(java.util.Locale.ROOT,"%02x",b&255));
   if(!MessageDigest.isEqual(digest.toString().getBytes(java.nio.charset.StandardCharsets.US_ASCII),TBoxAssetKey.hash().getBytes(java.nio.charset.StandardCharsets.US_ASCII)))throw new IOException("I102");
   success=true;return file;
  }finally{if(key!=null)Arrays.fill(key,(byte)0);if(!success)file.delete();}
 }
 private TBoxPayload(){}
}
