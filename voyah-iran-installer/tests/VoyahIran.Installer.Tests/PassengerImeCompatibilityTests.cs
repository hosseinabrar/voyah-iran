using VoyahIran.Installer.Core;
static class PassengerImeCompatibilityTests
{
    public static async Task Run()
    {
        foreach (var mode in new[]{"absent","success","bad-hash","restored","permissive","denied","disabled","read-failed","remount-failed","remove-failed"}) {
            var fake=new Fake(mode);bool failed=false;
            try { await PassengerImeCompatibility.VerifyAndFinish(fake,"CAR",_=>{}); }
            catch(IOException) { failed=true; }
            if(failed != (mode is not "absent" and not "success" and not "restored")) throw new Exception("IME verification: "+mode);
            if(fake.Removed != (mode is "success" or "restored" or "remove-failed"))
                throw new Exception("Unexpected IME stage cleanup: "+mode);
            if(fake.Restores != (mode is "restored" or "permissive" or "denied" or "read-failed" ? 1 : 0))
                throw new Exception("Unexpected enforcement change: "+mode);
            Console.WriteLine("PASS: H97A passenger IME "+mode);
        }
    }
    sealed class Fake(string mode):IAdbClient {
        public bool Removed;
        public int Restores;
        public Task<CommandResult> RunAsync(string? serial,IReadOnlyList<string> args,int timeoutSeconds=30,bool quiet=false) {
            if(serial!="CAR")throw new Exception("Wrong device");
            var a=string.Join(" ",args);var result=new CommandResult(0,"");
            if(a.Contains("ro.build.version.sdk"))result=new(0,"28");
            else if(a.Contains("test -f"))result=new(mode=="absent"?1:0,"");
            else if(a.Contains("sha256sum"))result=new(0,(mode=="bad-hash"?"bad":PassengerImeCompatibility.FixedHash)+"  file\n");
            else if(a=="shell getenforce")result=mode switch {
                "disabled" => new(0,"Disabled"),
                "read-failed" when Restores>0 => new(1,"Enforcing"),
                "restored" when Restores>0 => new(0,"Enforcing\r\n"),
                "restored" or "permissive" or "denied" or "read-failed" => new(0,"Permissive\r\n"),
                _ => new(0,"Enforcing")
            };
            else if(a=="shell setenforce 1"){Restores++;result=new(mode=="denied"?1:0,"");}
            else if(a=="remount")result=new(mode=="remount-failed"?1:0,mode=="remount-failed"?"failed":"remount succeeded");
            else if(a.Contains("rm -f")){Removed=true;result=new(mode=="remove-failed"?1:0,"");}
            return Task.FromResult(result);
        }
    }
}
