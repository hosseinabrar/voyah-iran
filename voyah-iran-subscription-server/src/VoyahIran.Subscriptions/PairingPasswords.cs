using System.Security.Cryptography;
using System.Text;
using System.Text.Json;
using Konscious.Security.Cryptography;
namespace VoyahIran.Subscriptions;

public sealed class PairingPasswords : IDisposable {
 private readonly RSA recovery=RSA.Create();
 private readonly object gate=new();
 private const string Alphabet="23456789ABCDEFGHJKLMNPQRSTUVWXYZ";
 public PairingPasswords(string publicPath) {
  recovery.ImportFromPem(File.ReadAllText(publicPath));
  if(recovery.KeySize<3072)throw new InvalidOperationException("Recovery RSA key too small");
 }
 public (string Hash,string Recovery) Create(string vin) {
  var raw=new string(Enumerable.Range(0,16).Select(_=>Alphabet[RandomNumberGenerator.GetInt32(Alphabet.Length)]).ToArray());
  var password=string.Join("-",Enumerable.Range(0,4).Select(n=>raw.Substring(n*4,4)));
  var salt=RandomNumberGenerator.GetBytes(16);
  var hash=Hash(raw,salt);
  byte[] encrypted;
  lock(gate) encrypted=recovery.Encrypt(JsonSerializer.SerializeToUtf8Bytes(new {v=1,vin,password}),RSAEncryptionPadding.OaepSHA256);
  return ($"a2id-v1${Convert.ToBase64String(salt)}${Convert.ToBase64String(hash)}","VI-R1."+Convert.ToBase64String(encrypted));
 }
 private static byte[] Hash(string value,byte[] salt) {
  using var a=new Argon2id(Encoding.ASCII.GetBytes(value)){Salt=salt,DegreeOfParallelism=1,Iterations=2,MemorySize=19456};
  return a.GetBytes(32);
 }
 public static bool Verify(string supplied,string encoded) {
  if(supplied.Length>80)return false;
  var normalized=supplied.Replace("-","").Replace(" ","").ToUpperInvariant();
  if(normalized.Length!=16 || normalized.Any(c=>!Alphabet.Contains(c)))return false;
  var parts=encoded.Split('$');
  if(parts.Length!=3||parts[0]!="a2id-v1")throw new InvalidOperationException("Unsupported pairing verifier");
  return CryptographicOperations.FixedTimeEquals(Hash(normalized,Convert.FromBase64String(parts[1])),Convert.FromBase64String(parts[2]));
 }
 public void Dispose()=>recovery.Dispose();
}
