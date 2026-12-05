import java.nio.file.*;
import java.security.*;
import java.util.*;
import javax.crypto.*;
import javax.crypto.spec.*;

/** Build-only: a fresh key per protected bundle. No private signing material. */
public final class SealTBoxPayload {
 public static void main(String[] args) throws Exception {
  Path input=Path.of(args[0]),assets=Path.of(args[1]),javaRoot=Path.of(args[2]);
  boolean protect=Boolean.parseBoolean(args[3]);
  byte[] plain=Files.readAllBytes(input), key=new byte[32],share=new byte[32],nonce=new byte[12];
  if(plain.length==0 || plain.length>256*1024*1024)throw new IllegalArgumentException("Invalid TBox bundle size");
  String digest=HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(plain));
  String manifest;
  try(var zip=new java.util.zip.ZipFile(input.toFile())){manifest=new String(zip.getInputStream(zip.getEntry("manifest.json")).readAllBytes(),java.nio.charset.StandardCharsets.UTF_8);}
  var codeMatch=java.util.regex.Pattern.compile("\"versionCode\"\\s*:\\s*([0-9]+)").matcher(manifest);
  if(!codeMatch.find())throw new IllegalArgumentException("Missing TBox version");
  int code=Integer.parseInt(codeMatch.group(1));if(code<1)throw new IllegalArgumentException("Invalid TBox version");
  Files.createDirectories(assets.resolve("tbox-install"));
  Path output=assets.resolve("tbox-install/payload.bin");
  if(protect){
   SecureRandom rng=new SecureRandom();rng.nextBytes(key);rng.nextBytes(share);rng.nextBytes(nonce);
   try(var out=new java.io.DataOutputStream(Files.newOutputStream(output))){
    out.write(new byte[]{'V','I','T','B','O','X','1',0});out.writeLong(plain.length);
    for(int offset=0,index=0;offset<plain.length;index++){
     int size=Math.min(65536,plain.length-offset);rng.nextBytes(nonce);
     Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");cipher.init(Cipher.ENCRYPT_MODE,new SecretKeySpec(key,"AES"),new GCMParameterSpec(128,nonce));
     cipher.updateAAD(("VI-TBOX-PAYLOAD-1|"+index+"|"+plain.length).getBytes(java.nio.charset.StandardCharsets.US_ASCII));
     byte[] encrypted=cipher.doFinal(plain,offset,size);out.write(nonce);out.writeInt(encrypted.length);out.write(encrypted);offset+=size;
    }
   }
  }else Files.write(output,plain);
  StringBuilder a=new StringBuilder(),b=new StringBuilder();
  for(int i=0;i<32;i++){if(i>0){a.append(',');b.append(',');}a.append(share[i]);b.append((byte)(share[i]^key[i]));}
  Path generated=javaRoot.resolve("com/abrar/voyahiran/feature/remote/install/TBoxAssetKey.java");Files.createDirectories(generated.getParent());
  Files.writeString(generated,"package com.abrar.voyahiran.feature.remote.install; final class TBoxAssetKey { static int versionCode(){return "+code+";} static boolean protectedPayload(){return "+protect+";} static String hash(){return \""+digest+"\";} static byte[] key(){byte[] a={"+a+"},b={"+b+"};for(int i=0;i<a.length;i++)a[i]^=b[i];java.util.Arrays.fill(b,(byte)0);return a;} }");
  Arrays.fill(plain,(byte)0);Arrays.fill(key,(byte)0);Arrays.fill(share,(byte)0);
 }
}
