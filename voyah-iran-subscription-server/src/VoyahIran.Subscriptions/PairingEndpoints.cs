using System.Security.Cryptography;
using System.Text;
using System.Text.RegularExpressions;
namespace VoyahIran.Subscriptions;
public static class PairingEndpoints {
 public static void MapPairing(this WebApplication app) {
  var group=app.MapGroup("/v2/pairing").RequireRateLimiting("pairing");
  group.AddEndpointFilter(async(ctx,next)=>{ctx.HttpContext.Response.Headers.CacheControl="no-store";return await next(ctx);});
  group.MapPost("/invitation",(PairingInviteRequest r,SubscriptionStore store,TokenSigner signer,TimeProvider clock,HttpContext http)=>{
   var now=clock.GetUtcNow();var auth=http.Request.Headers.Authorization.ToString();
   if(!auth.StartsWith("Bearer ")||!Regex.IsMatch(auth[7..],"^[A-Za-z0-9_-]{43}$")||r.SubscriptionToken==null||r.Invitation==null||!Regex.IsMatch(r.Invitation,"^[A-Za-z0-9_-]{43}$")||!ValidPublic(r.TboxPublic)||r.Expires<=now.ToUnixTimeSeconds()||r.Expires>now.ToUnixTimeSeconds()+60)return Results.Unauthorized();
   var vin=signer.SubscriptionVin(r.SubscriptionToken,now);if(vin==null)return Results.Unauthorized();
   var vehicle=Convert.ToHexString(SHA256.HashData(Encoding.ASCII.GetBytes(auth[7..]))).ToLowerInvariant();
   if(!store.BindPairingVehicle(vin,vehicle,now))return Results.Unauthorized();
   var ticket=new PairingTicket(vin,vehicle,r.Invitation,r.TboxPublic,r.Expires);store.RegisterPairingInvitation(ticket,now);
   return Results.Ok(new {ticket=signer.SignPairing("VI-PAIR-INVITE1",ticket),vin});
  });
  group.MapPost("/authorize",(PairingGrantRequest r,SubscriptionStore store,TokenSigner signer,TimeProvider clock)=>{
   var now=clock.GetUtcNow();if(Vin.Normalize(r.Vin)!=r.Vin||r.Vin==null||r.Vehicle==null||!Regex.IsMatch(r.Vehicle,"^[a-f0-9]{64}$")||r.Invitation==null||!Regex.IsMatch(r.Invitation,"^[A-Za-z0-9_-]{43}$")||r.Password==null||r.Password.Length>80||!ValidPublic(r.PhonePublic))return Results.Unauthorized();
   var ticket=store.FindPairingInvitation(r.Vin,r.Vehicle,r.Invitation,now);
   if(ticket==null||ticket.expires<=now.ToUnixTimeSeconds()||ticket.expires>now.ToUnixTimeSeconds()+60||!store.VerifyPairingPassword(ticket.vin,ticket.vehicle,r.Password,now))return Results.Unauthorized();
   // Recheck expiry after password verification; never extend the original QR window.
   if(ticket.expires<=clock.GetUtcNow().ToUnixTimeSeconds())return Results.Unauthorized();
   return Results.Ok(new {grant=signer.SignPairing("VI-PAIR-GRANT1",new PairingGrant(ticket.vin,ticket.vehicle,ticket.invitation,ticket.tboxPublic,r.PhonePublic,ticket.expires))});
  });
 }
 private static bool ValidPublic(string? value) {
  try {if(value==null||value.Length!=87)return false;var b=Convert.FromBase64String(value.Replace('-','+').Replace('_','/')+"=");if(b.Length!=65||b[0]!=4)return false;
   using var ec=ECDiffieHellman.Create(new ECParameters{Curve=ECCurve.NamedCurves.nistP256,Q=new ECPoint{X=b[1..33],Y=b[33..]}});return true;
  }catch(Exception e) when(e is FormatException or CryptographicException or ArgumentException){return false;}
 }
}
