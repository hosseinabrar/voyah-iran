using Npgsql;
namespace VoyahIran.Subscriptions;
public sealed partial class SubscriptionStore {
 private void BackfillPairing(NpgsqlConnection c,NpgsqlTransaction tx) {
  var vins=new List<string>();using(var q=new NpgsqlCommand("SELECT vin FROM subscriptions WHERE pairing_password_hash IS NULL OR pairing_password_recovery IS NULL ORDER BY vin",c,tx))
  using(var r=q.ExecuteReader())while(r.Read())vins.Add(r.GetString(0));
  foreach(var vin in vins)EnsurePairing(c,tx,vin);
 }
 private void EnsurePairing(NpgsqlConnection c,NpgsqlTransaction tx,string vin) {
  using var read=new NpgsqlCommand("SELECT pairing_password_hash,pairing_password_recovery FROM subscriptions WHERE vin=@vin FOR UPDATE",c,tx);read.Parameters.AddWithValue("vin",vin);
  bool hash,recovery;using(var r=read.ExecuteReader()){if(!r.Read())throw new InvalidOperationException("Missing subscription");hash=!r.IsDBNull(0);recovery=!r.IsDBNull(1);}
  if(hash&&recovery)return;
  if(hash!=recovery)throw new InvalidOperationException("Incomplete pairing credential; explicit repair required");
  var secret=pairingPasswords.Create(vin);
  using var q=new NpgsqlCommand("UPDATE subscriptions SET pairing_password_hash=@hash,pairing_password_recovery=@recovery WHERE vin=@vin",c,tx);
  q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("hash",secret.Hash);q.Parameters.AddWithValue("recovery",secret.Recovery);q.ExecuteNonQuery();
 }
 private static bool PairingAllowed(NpgsqlConnection c,NpgsqlTransaction tx,string vin,DateTimeOffset now) {
  using var q=new NpgsqlCommand("SELECT 1 FROM subscriptions s WHERE vin=@vin AND remote_access AND expires_at>@now AND NOT EXISTS(SELECT 1 FROM subscription_blocks b WHERE b.vin=s.vin)",c,tx);
  q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("now",now);return q.ExecuteScalar()!=null;
 }
 public bool BindPairingVehicle(string vin,string vehicle,DateTimeOffset now) {
  using var c=Open();using var tx=c.BeginTransaction();LockVin(c,tx,vin);
  if(!PairingAllowed(c,tx,vin,now))return false;
  using var q=new NpgsqlCommand("INSERT INTO remote_pairing_bindings(vehicle,vin,created_at) VALUES(@vehicle,@vin,@now) ON CONFLICT(vehicle) DO NOTHING; SELECT vin FROM remote_pairing_bindings WHERE vehicle=@vehicle",c,tx);
  q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("vehicle",vehicle);q.Parameters.AddWithValue("now",now);
  var match=(string?)q.ExecuteScalar()==vin;if(match)tx.Commit();return match;
 }
 public void RegisterPairingInvitation(PairingTicket ticket,DateTimeOffset now) {
  using var c=Open();using var tx=c.BeginTransaction();
  using var q=new NpgsqlCommand("DELETE FROM remote_pairing_invitations WHERE expires<=@now; INSERT INTO remote_pairing_invitations(vehicle,invitation,vin,tbox_public,expires) VALUES(@vehicle,@invitation,@vin,@public,@expires) ON CONFLICT(vehicle,invitation) DO NOTHING",c,tx);
  q.Parameters.AddWithValue("now",now.ToUnixTimeSeconds());q.Parameters.AddWithValue("vehicle",ticket.vehicle);q.Parameters.AddWithValue("invitation",ticket.invitation);q.Parameters.AddWithValue("vin",ticket.vin);q.Parameters.AddWithValue("public",ticket.tboxPublic);q.Parameters.AddWithValue("expires",ticket.expires);q.ExecuteNonQuery();tx.Commit();
 }
 public PairingTicket? FindPairingInvitation(string vin,string vehicle,string invitation,DateTimeOffset now) {
  using var c=Open();using var q=new NpgsqlCommand("SELECT tbox_public,expires FROM remote_pairing_invitations WHERE vehicle=@vehicle AND invitation=@invitation AND vin=@vin AND expires>@now",c);
  q.Parameters.AddWithValue("vehicle",vehicle);q.Parameters.AddWithValue("invitation",invitation);q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("now",now.ToUnixTimeSeconds());using var r=q.ExecuteReader();
  return r.Read()?new PairingTicket(vin,vehicle,invitation,r.GetString(0),r.GetInt64(1)):null;
 }
 public bool VerifyPairingPassword(string vin,string vehicle,string password,DateTimeOffset now) {
  using var c=Open();using var tx=c.BeginTransaction();LockVin(c,tx,vin);
  if(!PairingAllowed(c,tx,vin,now))return false;
  string? hash;
  using(var q=new NpgsqlCommand("SELECT s.pairing_password_hash FROM subscriptions s JOIN remote_pairing_bindings b ON b.vin=s.vin WHERE s.vin=@vin AND b.vehicle=@vehicle",c,tx)) {
   q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("vehicle",vehicle);hash=q.ExecuteScalar() as string;
  }
  if(hash==null)return false;
  var failures=0;
  using(var q=new NpgsqlCommand("SELECT failures,next_attempt,last_attempt FROM remote_pairing_attempts WHERE vin=@vin",c,tx)) {
   q.Parameters.AddWithValue("vin",vin);using var r=q.ExecuteReader();if(r.Read()){
    if(r.GetFieldValue<DateTimeOffset>(1)>now)return false;
    if(now-r.GetFieldValue<DateTimeOffset>(2)<TimeSpan.FromMinutes(15))failures=r.GetInt32(0);
   }
  }
  bool ok=PairingPasswords.Verify(password,hash);
  if(ok) {
   using var q=new NpgsqlCommand("DELETE FROM remote_pairing_attempts WHERE vin=@vin",c,tx);q.Parameters.AddWithValue("vin",vin);q.ExecuteNonQuery();
  } else {
   failures=Math.Min(failures+1,20);var delay=failures<5?0:Math.Min(60,1<<Math.Min(failures-5,6));
   using var q=new NpgsqlCommand("INSERT INTO remote_pairing_attempts(vin,failures,next_attempt,last_attempt) VALUES(@vin,@n,@next,@now) ON CONFLICT(vin) DO UPDATE SET failures=@n,next_attempt=@next,last_attempt=@now",c,tx);
   q.Parameters.AddWithValue("vin",vin);q.Parameters.AddWithValue("n",failures);q.Parameters.AddWithValue("next",now.AddSeconds(delay));q.Parameters.AddWithValue("now",now);q.ExecuteNonQuery();
  }
  tx.Commit();return ok;
 }
}
public sealed record PairingTicket(string vin,string vehicle,string invitation,string tboxPublic,long expires);
public sealed record PairingGrant(string vin,string vehicle,string invitation,string tboxPublic,string phonePublic,long expires);
public sealed record PairingInviteRequest(string SubscriptionToken,string Invitation,string TboxPublic,long Expires);
public sealed record PairingGrantRequest(string Vin,string Vehicle,string Invitation,string PhonePublic,string Password);
