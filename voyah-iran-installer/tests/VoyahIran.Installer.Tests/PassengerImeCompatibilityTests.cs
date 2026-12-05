using VoyahIran.Installer.Core;
static class PassengerImeCompatibilityTests
{
    public static async Task Run()
    {
        foreach (var mode in new[]{"absent","success","bad-hash","permissive","remount-failed","remove-failed"}) {
            var fake=new Fake(mode);bool failed=false;
            try { await PassengerImeCompatibility.VerifyAndFinish(fake,"CAR",_=>{}); }
            catch(IOException) { failed=true; }
            if(failed != (mode is not "absent" and not "success")) throw new Exception("IME verification: "+mode);
            if(mode is "absent" or "bad-hash" or "permissive" or "remount-failed")
                if(fake.Removed) throw new Exception("Removed unverified IME stage: "+mode);
            Console.WriteLine("PASS: H97A passenger IME "+mode);
        }
    }
    sealed class Fake(string mode):IAdbClient {
        public bool Removed;
        public Task<CommandResult> RunAsync(string? serial,IReadOnlyList<string> args,int timeoutSeconds=30,bool quiet=false) {
            if(serial!="CAR")throw new Exception("Wrong device");
            var a=string.Join(" ",args);var result=new CommandResult(0,"");
            if(a.Contains("ro.build.version.sdk"))result=new(0,"28");
            else if(a.Contains("test -f"))result=new(mode=="absent"?1:0,"");
            else if(a.Contains("sha256sum"))result=new(0,(mode=="bad-hash"?"bad":PassengerImeCompatibility.FixedHash)+"  file\n");
            else if(a.Contains("getenforce"))result=new(0,mode=="permissive"?"Permissive":"Enforcing");
            else if(a=="remount")result=new(mode=="remount-failed"?1:0,mode=="remount-failed"?"failed":"remount succeeded");
            else if(a.Contains("rm -f")){Removed=true;result=new(mode=="remove-failed"?1:0,"");}
            return Task.FromResult(result);
        }
    }
}
