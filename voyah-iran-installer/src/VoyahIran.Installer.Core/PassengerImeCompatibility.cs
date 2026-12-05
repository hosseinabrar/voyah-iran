namespace VoyahIran.Installer.Core;

// Shared Windows/macOS post-boot verification for the one-time H97A installation.
public static class PassengerImeCompatibility
{
    public const string FixedHash = "c9a724ddd2486f025260b80113fd24ef73956f5c6e6bdf54eab52486a48149c7";
    public const string Stage = "/system/etc/init/vi-passenger-ime-stage.rc";
    public static async Task VerifyAndFinish(IAdbClient adb, string serial, Action<string> log)
    {
        var sdk = await adb.RunAsync(serial, ["shell", "getprop", "ro.build.version.sdk"], 15);
        if (sdk.ExitCode != 0) throw new IOException("Cannot read headunit API level: " + sdk.Output);
        if (sdk.Output.Trim() != "28") return;
        var pending = await adb.RunAsync(serial, ["shell", "test", "-f", Stage], 15);
        if (pending.ExitCode == 1 && string.IsNullOrWhiteSpace(pending.Output)) return;
        if (pending.ExitCode != 0) throw new IOException("Cannot inspect passenger IME installation: " + pending.Output);
        var hash = await adb.RunAsync(serial, ["shell", "sha256sum", "/system/etc/selinux/plat_service_contexts"], 15);
        if (hash.ExitCode != 0 || hash.Output.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries).FirstOrDefault() != FixedHash)
            throw new IOException("H97A passenger IME installation was not applied; keep the installation log.");
        var mode = await adb.RunAsync(serial, ["shell", "getenforce"], 15);
        if (mode.ExitCode != 0 || mode.Output.Trim() != "Enforcing")
            throw new IOException("SELinux enforcement not confirmed after passenger IME installation.");
        var remount = await adb.RunAsync(serial, ["remount"], 45);
        if (remount.ExitCode != 0 || !remount.Output.Contains("remount succeeded", StringComparison.OrdinalIgnoreCase) ||
            remount.Output.Contains("reboot", StringComparison.OrdinalIgnoreCase) || remount.Output.Contains("failed", StringComparison.OrdinalIgnoreCase))
            throw new IOException("Cannot finish one-time passenger IME installation: " + remount.Output);
        var remove = await adb.RunAsync(serial, ["shell", "rm", "-f", Stage], 15);
        if (remove.ExitCode != 0) throw new IOException("Cannot remove completed passenger IME stage: " + remove.Output);
        var check = await adb.RunAsync(serial, ["shell", "test", "!", "-e", Stage], 15);
        if (check.ExitCode != 0) throw new IOException("Passenger IME installation stage remains present.");
        await adb.RunAsync(serial, ["shell", "sync"], 15);
        log("H97A passenger IME verified; SELinux Enforcing; temporary boot action removed; original backup retained.");
    }
}
