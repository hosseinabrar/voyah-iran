using Npgsql;
using System.Security.Cryptography;
using System.Text.Json;
using VoyahIran.Subscriptions;
internal static class PairingDatabaseTests {
 public static void Run(string connectionString,string publicPath,RSA recovery,Action<bool,string> check){
  var schema="pairing_"+Guid.NewGuid().ToString("N");using var admin=new NpgsqlConnection(connectionString);admin.Open();using var setup=admin.CreateCommand();setup.CommandText=$"CREATE SCHEMA {schema}";setup.ExecuteNonQuery();
  try{
   var options=new SubscriptionOptions{ConnectionString=new NpgsqlConnectionStringBuilder(connectionString){SearchPath=schema}.ToString(),PairingRecoveryPublicKeyPath=publicPath};
   var store=new SubscriptionStore(options);var now=DateTimeOffset.UtcNow;const string vin="L523456789012345A";var vehicle=new string('a',64);
   store.RegisterOrRenew(vin,now);using var c=new NpgsqlConnection(options.ConnectionString);c.Open();using var q=c.CreateCommand();q.CommandText="SELECT pairing_password_recovery FROM subscriptions WHERE vin='"+vin+"'";var encrypted=(string)q.ExecuteScalar()!;
   using var record=JsonDocument.Parse(recovery.Decrypt(Convert.FromBase64String(encrypted[6..]),RSAEncryptionPadding.OaepSHA256));var password=record.RootElement.GetProperty("password").GetString()!;
   check(!store.BindPairingVehicle(vin,vehicle,now),"No pairing binding without remote entitlement");
   q.CommandText="UPDATE subscriptions SET remote_access=TRUE WHERE vin='"+vin+"'";q.ExecuteNonQuery();
   check(store.BindPairingVehicle(vin,vehicle,now),"Authenticated route bound to VIN");
   check(store.VerifyPairingPassword(vin,vehicle,password,now),"Correct vehicle password accepted");
   check(!store.VerifyPairingPassword(vin,new string('b',64),password,now),"Password cannot authorize unbound route");
   for(int i=0;i<5;i++)check(!store.VerifyPairingPassword(vin,vehicle,"WRONG",now),"Wrong password denied");
   store=new SubscriptionStore(options);
   check(!store.VerifyPairingPassword(vin,vehicle,password,now),"Attempt delay survives process restart");
   check(store.VerifyPairingPassword(vin,vehicle,password,now.AddSeconds(2)),"Temporary delay expires without permanent lockout");
   store.RegisterOrRenew(vin,now.AddDays(29));q.CommandText="SELECT pairing_password_recovery FROM subscriptions WHERE vin='"+vin+"'";
   check((string)q.ExecuteScalar()! ==encrypted,"Renewal and restart preserve original password");
   var ticket=new PairingTicket(vin,vehicle,new string('x',43),"public",now.ToUnixTimeSeconds()+60);store.RegisterPairingInvitation(ticket,now);
   check(store.FindPairingInvitation(vin,vehicle,ticket.invitation,now)==ticket,"Registered QR lookup");
   check(store.FindPairingInvitation(vin,vehicle,ticket.invitation,now.AddSeconds(61))==null,"QR expiry is not extended");
   store.SetBlocked(vin,true,now,"");check(!store.VerifyPairingPassword(vin,vehicle,password,now.AddSeconds(3)),"Blocked vehicle denied despite correct password");
  }finally{setup.CommandText=$"DROP SCHEMA {schema} CASCADE";setup.ExecuteNonQuery();}
 }
}
