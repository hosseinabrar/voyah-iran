using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
namespace VoyahIran.Subscriptions;
public sealed class TokenSigner : IDisposable {
 private readonly RSA rsa=RSA.Create();
 private readonly object gate=new();
 private readonly SubscriptionOptions options;
 public string KeyId { get; }
 public string PublicKeyPem { get; }
 public TokenSigner(SubscriptionOptions options) {
  this.options=options;
  rsa.ImportFromPem(File.ReadAllText(options.PrivateKeyPath));
  if(rsa.KeySize<2048)throw new InvalidOperationException("RSA key must be at least 2048 bits");
  _=rsa.ExportParameters(true); // Fail at startup if only a public key was supplied.
  PublicKeyPem=rsa.ExportSubjectPublicKeyInfoPem();
  KeyId=Convert.ToHexString(SHA256.HashData(rsa.ExportSubjectPublicKeyInfo()))[..16].ToLowerInvariant();
 }
 public string Sign(SubscriptionGrant grant, DateTimeOffset now) {
  var header=Encode(JsonSerializer.SerializeToUtf8Bytes(new {alg="RS256",typ="JWT",kid=KeyId}));
  var payload=Encode(JsonSerializer.SerializeToUtf8Bytes(new {v=1,iss=options.Issuer,aud=options.Audience,sub=grant.Vin,iat=now.ToUnixTimeSeconds(),exp=grant.ExpiresAt,vip_user=grant.VipUser,remote_access=grant.RemoteAccess}));
  var input=header+"."+payload;
  byte[] signature;lock(gate) signature=rsa.SignData(Encoding.ASCII.GetBytes(input),HashAlgorithmName.SHA256,RSASignaturePadding.Pkcs1);
  return input+"."+Encode(signature);
 }
 public string SignPairing<T>(string purpose,T claims) {
  var input=purpose+"."+Encode(JsonSerializer.SerializeToUtf8Bytes(claims));
  byte[] signature;lock(gate)signature=rsa.SignData(Encoding.ASCII.GetBytes(input),HashAlgorithmName.SHA256,RSASignaturePadding.Pkcs1);
  return input+"."+Encode(signature);
 }
 public T? VerifyPairing<T>(string purpose,string token) where T:class {
  try {
   var p=token.Split('.');if(p.Length!=3||p[0]!=purpose||token.Length>6000)return null;
   bool ok;lock(gate)ok=rsa.VerifyData(Encoding.ASCII.GetBytes(p[0]+"."+p[1]),Decode(p[2]),HashAlgorithmName.SHA256,RSASignaturePadding.Pkcs1);
   return ok?JsonSerializer.Deserialize<T>(Decode(p[1])):null;
  }catch(Exception e) when(e is FormatException or JsonException or CryptographicException){return null;}
 }
 public string? SubscriptionVin(string token,DateTimeOffset now) {
  try {
   var p=token.Split('.');if(p.Length!=3||token.Length>6000)return null;
   using var h=JsonDocument.Parse(Decode(p[0]));if(h.RootElement.GetProperty("alg").GetString()!="RS256")return null;
   bool ok;lock(gate)ok=rsa.VerifyData(Encoding.ASCII.GetBytes(p[0]+"."+p[1]),Decode(p[2]),HashAlgorithmName.SHA256,RSASignaturePadding.Pkcs1);
   if(!ok)return null;
   using var doc=JsonDocument.Parse(Decode(p[1]));var c=doc.RootElement;
   if(c.GetProperty("iss").GetString()!=options.Issuer||c.GetProperty("aud").GetString()!=options.Audience||c.GetProperty("exp").GetInt64()<=now.ToUnixTimeSeconds()||c.GetProperty("iat").GetInt64()>now.ToUnixTimeSeconds()+30||!c.GetProperty("remote_access").GetBoolean())return null;
   return Vin.Normalize(c.GetProperty("sub").GetString());
  }catch(Exception e) when(e is FormatException or JsonException or CryptographicException or KeyNotFoundException or InvalidOperationException){return null;}
 }
 private static byte[] Decode(string s)=>Convert.FromBase64String(s.Replace('-','+').Replace('_','/')+new string('=',(4-s.Length%4)%4));
 private static string Encode(byte[] data)=>Convert.ToBase64String(data).TrimEnd('=').Replace('+','-').Replace('/','_');
 public void Dispose()=>rsa.Dispose();
}
