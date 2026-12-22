using System.Security.Cryptography;

namespace VoyahIran.Installer.Core;

public enum InstallPhase { Device, Root, PreparePatch, Apk, Bridge, Framework, Reboot, Verify }
public enum PhaseState { Running, Succeeded, Failed }
public record PhaseUpdate(InstallPhase Phase, PhaseState State);

public sealed class InstallEngine(IAdbClient adb, PayloadBundle bundle, SessionLog log, string backupRoot, IFrameworkPatcher? patcher = null)
{
    public event Action<PhaseUpdate>? Progress;
    private InstallPhase phase;
    private string serial = "";
    private static bool IsStorageAllocationFailure(CommandResult result) =>
        result.ExitCode != 0 &&
        !result.Output.Split('\n').Any(line => line.Trim() == "Success") &&
        result.Output.Contains("java.lang.NullPointerException", StringComparison.Ordinal) &&
        result.Output.Contains("PackageManagerInternal.freeStorage(", StringComparison.Ordinal) &&
        result.Output.Contains("StorageManagerService.allocateBytes(", StringComparison.Ordinal) &&
        result.Output.Contains("PackageInstallerSession.doWriteInternal(", StringComparison.Ordinal);
    private async Task StopLauncherForInstall(InstallAppGuard guard)
    {
        // Freeze before inspecting displays, otherwise the app can create a new preview
        // between the inspection and PackageManager disabling it.
        var result = await adb.RunAsync(serial, ["shell", "pidof", "com.abrar.voyahiran"], 15);
        var pids = result.Output.Trim().Split(' ', StringSplitOptions.RemoveEmptyEntries);
        if ((result.ExitCode != 0 && !(result.ExitCode == 1 && pids.Length == 0)) ||
            pids.Any(p => !int.TryParse(p, out var id) || id <= 1))
            throw new IOException("Cannot identify launcher before display cleanup.");
        var suspended = new List<string>();
        try
        {
            foreach (var pid in pids) { await Root(15, "kill", "-STOP", pid); suspended.Add(pid); }
            var displays = LauncherInstallPreparation.PreviewDisplays(await Root(15, "dumpsys", "display"));
            if (displays.Count > 0 && pids.Length == 0)
                throw new IOException("Preview owner changed during preparation; installation cancelled.");
            if (displays.Count > 0)
            {
                var packages = LauncherInstallPreparation.PreviewPackages(await Root(15, "/system/bin/am", "stack", "list"), displays);
                foreach (var package in packages)
                {
                    log.Write($"Stopping embedded map before launcher display removal: {package}");
                    await Root(15, "/system/bin/am", "force-stop", "--user", "0", package);
                }
                if (LauncherInstallPreparation.PreviewPackages(await Root(15, "/system/bin/am", "stack", "list"), displays).Count != 0)
                    throw new IOException("Map tasks remain on preview; installation stopped before APK replacement.");
            }
            await guard.Block();
            await Root(15, "/system/bin/am", "force-stop", "--user", "0", "com.abrar.voyahiran");
        }
        finally
        {
            foreach (var pid in suspended)
            {
                try { await Root(15, $"for p in $(pidof com.abrar.voyahiran); do if [ \"$p\" = \"{pid}\" ]; then kill -CONT {pid}; fi; done"); }
                catch (Exception e) { log.Write($"Launcher resume check failed: {e.Message}"); }
            }
        }
    }
    private void Begin(InstallPhase next) { phase = next; log.Write($"PHASE {phase}: running"); Progress?.Invoke(new(phase, PhaseState.Running)); }
    private void Done() { log.Write($"PHASE {phase}: succeeded"); Progress?.Invoke(new(phase, PhaseState.Succeeded)); }
    private async Task<string> Command(int timeout, params string[] args)
    {
        var result = await new FrameworkServiceRecovery(adb, log.Write).Run(serial, args, timeout);
        if (result.ExitCode != 0) throw new IOException($"فرمان نصب ناموفق بود (کد {result.ExitCode}). جزئیات در گزارش ثبت شده است.");
        return result.Output.Trim();
    }
    private Task<string> Root(int timeout, params string[] args) => Command(timeout, ["shell", .. args]);
    private static string FirstWord(string value) => value.Split((char[]?)null, StringSplitOptions.RemoveEmptyEntries).FirstOrDefault()?.ToLowerInvariant() ?? "";
    private async Task VerifyHash(string remote, string expected)
    {
        var actual = FirstWord(await Root(30, "sha256sum", remote));
        if (actual != expected) throw new InvalidDataException($"هش فایل خودرو مطابق انتظار نیست: {remote}; expected={expected}; actual={actual}");
    }
    private async Task ReconnectAfterPatch(string fingerprint, string bootId)
    {
        log.Write("پچ آماده است؛ در انتظار اتصال همان خودرو (حداکثر دو دقیقه). کابل USB را متصل و نمایشگر خودرو را روشن نگه دارید.");
        try
        {
            var waiting = adb.RunAsync(serial, ["wait-for-device"], 120);
            while (!waiting.IsCompleted)
            {
                if (await Task.WhenAny(waiting, Task.Delay(10000)) == waiting) break;
                log.Write("[connection/wait] منتظر اتصال خودرو هستیم؛ پچ آماده حفظ شده و دوباره ساخته نمی‌شود.");
            }
            var connected = await waiting;
            if (connected.ExitCode != 0) throw new IOException("ADB wait failed: " + connected.Output.Trim());
        }
        catch (Exception e) when (e is TimeoutException or IOException)
        {
            throw new IOException("اتصال USB با خودرو برقرار نشد. کابل، روشن‌بودن نمایشگر و فعال‌بودن USB debugging را بررسی کنید و نصب را دوباره آغاز کنید. هنوز نصب APK و فایل سیستم شروع نشده است.", e);
        }
        // A long local patch may outlive the USB connection or a vehicle reboot.
        // Recheck the same serial and boot before any payload writes; never replay writes.
        var currentFingerprint = await Command(15, "shell", "getprop", "ro.build.fingerprint");
        var currentBoot = await Command(15, "shell", "cat", "/proc/sys/kernel/random/boot_id");
        if (currentFingerprint != fingerprint || currentBoot != bootId)
            throw new IOException("خودرو هنگام آماده‌سازی پچ راه‌اندازی مجدد شده یا مشخصات سیستم تغییر کرده است. نصب را دوباره آغاز کنید؛ هنوز فایل‌های برنامه و سیستم تغییر نکرده‌اند.");
        if (await Command(15, "shell", "id", "-u") != "0") await PrepareWritableSystem();
        log.Write("اتصال همان خودرو پس از آماده‌سازی پچ تأیید شد؛ بررسی فایل سیستم و ادامهٔ نصب.");
    }
    private async Task VerifyPostBootAdb()
    {
        // wait-for-device can return on the old shell transport while adbd restarts.
        for (var attempt = 1; attempt <= 3; attempt++)
        {
            var response = await Command(20, "root");
            await Command(45, "wait-for-device");
            var uid = await Root(15, "id", "-u");
            log.Write($"Post-boot ADB verification attempt={attempt}; uid={uid}; response={response}");
            if (uid == "0") return;
            if (uid != "2000" || response.Contains("cannot run as root", StringComparison.OrdinalIgnoreCase)) break;
            if (attempt < 3) await Task.Delay(1500);
        }
        throw new IOException("دسترسی روت پس از راه‌اندازی مجدد تأیید نشد. بررسی نهایی نصب کامل نشده است.");
    }

    private async Task PrepareWritableSystem()
    {
        for (var attempt = 0; attempt < 2; attempt++)
        {
            log.Write($"Preparing writable system; attempt={attempt + 1}: adb root, reconnect, UID, remount.");
            await Command(20, "root");
            await Command(45, "wait-for-device");
            if (await Command(15, "shell", "id", "-u") != "0")
                throw new IOException("سرویس ADB با دسترسی روت آماده نشد؛ نصب متوقف شد.");
            // Read output even on nonzero exit: first-time overlay/verity setup can request a reboot.
            var result = await adb.RunAsync(serial, ["remount"], 45);
            var output = result.Output;
            var rebootRequired = output.Contains("reboot", StringComparison.OrdinalIgnoreCase);
            log.Write($"Remount attempt={attempt + 1}; exit={result.ExitCode}; output={output}");
            if (result.ExitCode == 0 && !rebootRequired &&
                output.Contains("remount succeeded", StringComparison.OrdinalIgnoreCase) &&
                !output.Contains("failed", StringComparison.OrdinalIgnoreCase))
            {
                log.Write("ADB root and remount verified on selected device.");
                return;
            }
            if (rebootRequired && attempt == 0)
            {
                log.Write("برای آماده‌سازی سیستم، دستگاه راه‌اندازی مجدد می‌شود؛ کابل را جدا نکنید. نصب خودکار ادامه پیدا می‌کند.");
                await new DeviceRebooter(adb, log).RebootAsync(serial, "Initial remount preparation");
                log.Write("Preparation reboot verified; reapplying root and remount before installing any payload.");
                continue;
            }
            throw new IOException("قابل‌نوشتن شدن سیستم تأیید نشد. گزارش ریمانت را بررسی کنید؛ ریبوت آماده‌سازی بیش از یک بار انجام نمی‌شود.");
        }
    }
    public async Task RunAsync(string deviceSerial)
    {
        serial = deviceSerial;
        var stage = "/data/local/tmp/voyahiran-stage-" + Guid.NewGuid().ToString("N");
        var prefix = stage + "/payload";
        var tokenPath = bundle.File("session.token");
        var stageCreated = false;
        var uncertain = false;
        FileStream? backupLease = null;
        InstallAppGuard? appGuard = null;
        var accessibility = new InstallAccessibility(args => Root(15, args));
        try
        {
            Begin(InstallPhase.Device);
            var discovery = await adb.RunAsync(null, ["devices", "-l"]);
            var ready = DeviceParser.SingleReady(DeviceParser.Parse(discovery.Output));
            if (discovery.ExitCode != 0 || ready?.Serial != serial) throw new IOException("اتصال خودرو تغییر کرده است. فقط همین خودرو را متصل نگه دارید.");
            var sdkText = await Command(15, "shell", "getprop", "ro.build.version.sdk");
            var vendorFingerprint = await Command(15, "shell", "getprop", "ro.vendor.build.fingerprint");
            var systemFingerprint = await Command(15, "shell", "getprop", "ro.build.fingerprint");
            var platform = VehicleInstallProfile.Detect(sdkText, systemFingerprint, vendorFingerprint);
            log.Write($"COMPATIBILITY: {platform.Name}; sdk={sdkText}; vendor={vendorFingerprint}; frameworkPatch={platform.PatchFramework}");
            Done();
            Begin(InstallPhase.Root);
            await PrepareWritableSystem();
            if (await Root(15, "id", "-u") != "0") throw new IOException("دسترسی روت خودرو فراهم نیست. نصب انجام نشد.");
            var fingerprint = await Command(15, "shell", "getprop", "ro.build.fingerprint");
            var currentHash = FirstWord(await Root(30, "sha256sum", "/system/framework/services.jar"));
            if (!System.Text.RegularExpressions.Regex.IsMatch(currentHash, "^[0-9a-f]{64}$")) throw new InvalidDataException("هش فایل سیستم خوانده نشد.");
            var bootId = await Command(15, "shell", "cat", "/proc/sys/kernel/random/boot_id");
            if (!Guid.TryParse(bootId, out _)) throw new InvalidDataException("شناسهٔ راه‌اندازی خودرو خوانده نشد.");
            var directory = Path.Combine(backupRoot, DateTime.Now.ToString("yyyyMMdd-HHmmss") + "-" + Guid.NewGuid().ToString("N"));
            Directory.CreateDirectory(directory);
            backupLease = new FileStream(Path.Combine(directory,".installer-lease"),FileMode.OpenOrCreate,FileAccess.ReadWrite,FileShare.None);
            var backup = Path.Combine(directory, "services.jar");
            await Command(90, "pull", "/system/framework/services.jar", backup);
            if (PayloadBundle.Digest(backup) != currentHash) throw new InvalidDataException("بررسی بکاپ لپ‌تاپ ناموفق بود.");
            log.Write($"Verified current vehicle JAR backup: {backup}");
            string? legacyVdex = platform.LegacyFramework ? "none" : null;
            var legacyVdexHash = "";
            if (platform.LegacyFramework && currentHash == "1c16f5976318fadcf7add92c518a93896f99e2a78f742b7347d8539103264882")
            {
                const string vdexRemote = "/system/framework/oat/arm64/services.vdex";
                legacyVdexHash = FirstWord(await Root(30, "sha256sum", vdexRemote));
                if (!Android9Firmware.IsValidVdexHash(legacyVdexHash))
                    throw new InvalidDataException("هش فایل سیستم خوانده نشد. فایل‌های خودرو تغییر نکردند.");
                legacyVdex = Path.Combine(directory, "services.vdex");
                await Command(90, "pull", vdexRemote, legacyVdex);
                if (PayloadBundle.Digest(legacyVdex) != legacyVdexHash) throw new InvalidDataException("بکاپ VDEX با فایل خودرو مطابقت ندارد.");
                log.Write("Verified Android 9 VDEX backup; reconstructing services code locally before any APK/framework writes.");
            }
            Done();
            Begin(InstallPhase.PreparePatch);
            var patch = platform.PatchFramework
                ? await (patcher ?? new JavaFrameworkPatcher(bundle, log, legacyVdex)).PatchAsync(backup, Path.Combine(directory, "patch"))
                : new FrameworkPatchResult(currentHash, currentHash, backup, true);
            if (!platform.PatchFramework)
                log.Write("H97A Android 9: original services.jar/odex/vdex preserved. Keyboard persistence and display framework correction are unavailable in this compatibility profile.");
            if (patch.OriginalHash != currentHash) throw new InvalidDataException("Patch input hash differs from vehicle backup");
            await File.WriteAllTextAsync(Path.Combine(directory, "patch-result.json"), System.Text.Json.JsonSerializer.Serialize(patch, new System.Text.Json.JsonSerializerOptions { WriteIndented = true }));
            if (platform.PatchFramework && patch.AlreadyPatched) log.Write("The exact supported keyboard and display patches are already present; framework replacement will be skipped.");
            await ReconnectAfterPatch(fingerprint, bootId);
            // Detect concurrent firmware changes before installing any app files.
            await VerifyHash("/system/framework/services.jar", currentHash);
            if (legacyVdexHash.Length != 0) await VerifyHash("/system/framework/oat/arm64/services.vdex", legacyVdexHash);
            Done();
            Begin(InstallPhase.Apk);
            log.Write("Stopping Voyah Iran before APK replacement.");
            // Disable interception before force-stop can reveal HOME and reopen our app.
            await Root(15, "/system/bin/settings", "put", "global", "voyah_iran_launcher_lease", "0");
            log.Write("Suspending Voyah Iran accessibility services before stopping the app.");
            await accessibility.Suspend();
            appGuard = new InstallAppGuard(args => Root(15, args), Path.Combine(directory, "app-enabled-state.txt"));
            await appGuard.Capture();
            await StopLauncherForInstall(appGuard);
            // Catch an in-flight enable request from the old process before copying the APK.
            await accessibility.Suspend();
            // Clear again in case an in-flight heartbeat renewed it while stopping.
            // Keep the user's saved launcher preference.
            await Root(15, "/system/bin/settings", "put", "global", "voyah_iran_launcher_lease", "0");
            // Newer units require push installation; H97A cannot open shell-labelled staging files.
            // Keep the same transport on recovery; verify installed bytes before a bounded retry.
            var apkTransport = platform.StreamApk ? "--streaming" : "--no-streaming";
            log.Write(platform.StreamApk
                ? "Installing APK with streaming for H97A: bypassing shell_data_file staging via PackageManager stdin. Keep USB connected."
                : "Installing APK without streaming; transfer and package installation are separate. Keep USB connected.");
            await appGuard.Verify();
            var apkResult = await new ApkInstallRecovery(adb, log.Write).Run(serial, apkTransport,
                bundle.File("app.apk"), bundle.Manifest.Files["app.apk"], async () => {
                    await PrepareWritableSystem();
                    if (await Root(15, "getprop", "ro.build.fingerprint") != fingerprint)
                        throw new IOException("نسخهٔ سیستم خودرو تغییر کرده است؛ نصب ادامه پیدا نکرد.");
                    await VerifyHash("/system/framework/services.jar", currentHash);
                    if (legacyVdexHash.Length != 0) await VerifyHash("/system/framework/oat/arm64/services.vdex", legacyVdexHash);
                    await accessibility.Suspend();
                    await appGuard.Capture();
                    await StopLauncherForInstall(appGuard);
                    await appGuard.Verify();
                });
            if (apkResult.ExitCode != 0 || !apkResult.Output.Split('\n').Any(l => l.Trim() == "Success"))
            {
                log.Write($"APK install failed: exit={apkResult.ExitCode}; output={apkResult.Output}");
                // Read-only diagnostics; never uninstall the previous app or clear its data.
                foreach (var diagnostic in new string[][] {
                    ["logcat", "-d", "-b", "crash", "-t", "2000", "-v", "threadtime"],
                    ["logcat", "-d", "-b", "all", "-t", "10000", "-v", "threadtime"],
                    ["devices", "-l"],
                    ["shell", "df", "-h", "/data"],
                    ["shell", "pidof", "system_server"],
                    ["shell", "cat", "/proc/sys/kernel/random/boot_id"] })
                {
                    try { await adb.RunAsync(diagnostic[0] == "devices" ? null : serial, diagnostic, 15); }
                    catch (Exception diagnosticError) { log.Write($"APK diagnostic {string.Join(" ", diagnostic)} unavailable: {diagnosticError.Message}"); }
                }
                if (IsStorageAllocationFailure(apkResult))
                    throw new IOException("سرویس ذخیره‌سازی اندروید هنگام نصب خطای داخلی freeStorage داده است. نصب خودکار تکرار نشد؛ گزارش کامل را برای بررسی بفرستید.");
                throw new IOException($"نصب APK ناموفق بود (کد {apkResult.ExitCode}). اتصال USB و گزارش نصب را بررسی کنید.\n{apkResult.Output.Trim()}");
            }
            // PackageManager may reset disabled-user to DEFAULT during a successful
            // replacement. Re-establish the guard using the same freeze/map-cleanup
            // sequence before touching bridge/framework files; retain the pre-install state.
            log.Write("APK installed; re-establishing app restart prevention after package replacement.");
            await appGuard.Capture();
            await StopLauncherForInstall(appGuard);
            await appGuard.Verify();
            Done();
            Begin(InstallPhase.Bridge);
            await Root(15, "mkdir", "-m", "700", stage); stageCreated = true;
            await Root(15, "chown", "2000:2000", stage);
            var token = Convert.ToHexString(RandomNumberGenerator.GetBytes(32)).ToLowerInvariant();
            log.Hide(token);
            await File.WriteAllTextAsync(tokenPath, token);
            await Command(30, "push", tokenPath, prefix + ".token");
            await Root(15, "chmod", "600", prefix + ".token");
            await Command(30, "push", bundle.File("bridge.rc"), prefix + ".rc");
            await Command(30, "push", bundle.File("install-bridge.sh"), prefix + ".sh");
            foreach (var (local, suffix) in new[] { ("roa/frida-inject", ".roa-inject"), ("roa/hook.js", ".roa-hook"),
                ("roa/frida-inject.sha256", ".roa-inject.sha256"), ("roa/hook.sha256", ".roa-hook.sha256") })
            {
                await Command(90, "push", bundle.File(local), prefix + suffix);
                await VerifyHash(prefix + suffix, bundle.Manifest.Files[local]);
            }
            var bridge = await Root(360, "/system/bin/sh", prefix + ".sh", prefix, bundle.Manifest.Files["app.apk"], "defer-provision");
            if (!bridge.Contains("VOYAH_BRIDGE_INSTALLED", StringComparison.Ordinal)) throw new IOException("نصب واسط تأیید نشد.");
            Done();
            Begin(InstallPhase.Framework);
            await VerifyHash("/system/framework/services.jar", currentHash);
            if (!patch.AlreadyPatched)
            {
                await Command(60, "push", patch.FilePath, stage + "/services.jar");
                await VerifyHash(stage + "/services.jar", patch.PatchedHash);
                await Command(30, "push", bundle.File("manage-keyboard-framework.sh"), stage + "/framework.sh");
                var framework = await Root(180, "/system/bin/sh", stage + "/framework.sh", "install", stage + "/services.jar", patch.OriginalHash, patch.PatchedHash, legacyVdexHash);
                if (!framework.Contains("Keyboard framework installed and verified", StringComparison.Ordinal) && !framework.Contains("Already installed", StringComparison.Ordinal))
                    throw new IOException("نصب فایل سیستم تأیید نشد؛ خودرو ریبوت نشد.");
            }
            await VerifyHash("/system/framework/services.jar", patch.PatchedHash);
            // Also apply on upgrades where the keyboard/display patch is already present.
            const string resizeSetting = "force_resizable_activities";
            await Root(15, "/system/bin/settings", "put", "global", resizeSetting, "1");
            if (await Root(15, "/system/bin/settings", "get", "global", resizeSetting) != "1")
                throw new IOException("فعال‌سازی تغییر اندازهٔ برنامه‌ها تأیید نشد.");
            log.Write("Global activity resizing enabled and verified before reboot.");
            Done();
            // Remove staging while root is available, before deliberately disconnecting ADB.
            await Cleanup(stage, prefix); stageCreated = false;
            Begin(InstallPhase.Reboot);
            bootId = await Command(15, "shell", "cat", "/proc/sys/kernel/random/boot_id");
            if (!Guid.TryParse(bootId, out _)) throw new InvalidDataException("شناسهٔ خودرو پیش از ریبوت خوانده نشد.");
            await Command(20, "reboot");
            var deadline = DateTime.UtcNow.AddMinutes(5);
            var rebooted = false;
            while (DateTime.UtcNow < deadline)
            {
                await Task.Delay(2500);
                try
                {
                    var identity = await adb.RunAsync(serial, ["shell", "cat", "/proc/sys/kernel/random/boot_id"], 10, true);
                    if (identity.ExitCode != 0 || !Guid.TryParse(identity.Output.Trim(), out _) || identity.Output.Trim() == bootId) continue;
                    var boot = await adb.RunAsync(serial, ["shell", "getprop", "sys.boot_completed"], 10, true);
                    if (boot.ExitCode == 0 && boot.Output.Trim() == "1") { rebooted = true; break; }
                }
                catch (TimeoutException) { log.Write("Waiting for the same device to complete boot; only status reads are repeated."); }
            }
            if (!rebooted) throw new TimeoutException("خودرو در مهلت پنج دقیقه دوباره آماده نشد. اتصال را بررسی کنید و گزارش را نگه دارید.");
            Done();
            Begin(InstallPhase.Verify);
            await VerifyPostBootAdb();
            await PassengerImeCompatibility.VerifyAndFinish(adb, serial, log.Write);
            await VerifyHash("/system/framework/services.jar", patch.PatchedHash);
            await VerifyHash("/data/local/tmp/voyahiran-bridge/bridge.apk", bundle.Manifest.Files["app.apk"]);
            await VerifyHash("/data/local/tmp/voyahiran-bridge/roa/frida-inject", bundle.Manifest.Files["roa/frida-inject"]);
            await VerifyHash("/data/local/tmp/voyahiran-bridge/roa/hook_camera_front_roa_switch.js", bundle.Manifest.Files["roa/hook.js"]);
            var running = false;
            for (var i = 0; i < 15; i++)
            {
                if (await Command(10, "shell", "getprop", "init.svc.voyahiran_bridge") == "running") { running = true; break; }
                await Task.Delay(2000);
            }
            if (!running) throw new IOException("سرویس واسط پس از راه‌اندازی اجرا نشده است.");
            var packages = await Command(20, "shell", "pm", "path", "com.abrar.voyahiran");
            var apk = packages.Split('\n').Select(l => l.Trim()).FirstOrDefault(l => l.StartsWith("package:/", StringComparison.Ordinal))?[8..];
            if (apk == null || apk.Any(c => !(char.IsAsciiLetterOrDigit(c) || "/._-=+~".Contains(c)))) throw new InvalidDataException("مسیر APK نصب‌شده معتبر نیست.");
            await VerifyHash(apk, bundle.Manifest.Files["app.apk"]);
            await appGuard.ActivateInstalledApp();
            log.Write("Installed app explicitly enabled for user 0 and verified; stale disabled state cleared.");
            await appGuard.WithEnabled(async () => {
                await new BridgeCredentialProvisioner(adb,log.Write).Provision(serial,token);
                log.Write("App bridge credential provisioned after reboot and verified package restoration.");
            });
            await VoyahPermissions.GrantAsync(adb, serial, log.Write);
            await MicrogSupport.PrepareAsync(adb, serial, bundle, log.Write);
            await accessibility.Restore();
            if (appGuard.CanLaunch) await PostBootAppLauncher.LaunchAsync(adb, serial, log.Write);
            // Only after reboot, service readiness and all installed hashes were verified.
            // A cleanup failure must not turn a verified installation into a rollback.
            try { log.Write(await Root(120, InstallationStorage.RemoteCleanup)); }
            catch (Exception cleanupError) { log.Write($"WARNING: verified install; remote backup cleanup incomplete: {cleanupError.Message}"); }
            backupLease.Dispose(); backupLease=null;
            try { InstallationStorage.CleanLocal(backupRoot, bundle.Root, log.Write); }
            catch (Exception cleanupError) { log.Write($"WARNING: local cleanup incomplete: {cleanupError.Message}"); }
            Done(); log.Write("INSTALLATION VERIFIED. No keyboard preference was forced; use the app to select Gboard.");
        }
        catch (Exception e)
        {
            uncertain = e is TimeoutException;
            log.Write($"PHASE {phase}: FAILED\n{e}"); Progress?.Invoke(new(phase, PhaseState.Failed));
            throw;
        }
        finally
        {
            // A framework restart can temporarily remove settings/package services.
            // Retry restoration only; never repeat an ambiguous APK installation.
            var recoveryDeadline = DateTime.UtcNow.AddSeconds(60);
            while (true)
            {
                Exception? recoveryError = null;
                try { if (appGuard != null) await appGuard.Restore(); }
                catch (Exception e) { recoveryError = e; }
                try { await accessibility.Restore(); }
                catch (Exception e) { recoveryError ??= e; }
                if (recoveryError == null) break;
                if (DateTime.UtcNow >= recoveryDeadline)
                {
                    log.Write($"WARNING: settings recovery incomplete; package recovery command is in the installation backup: {recoveryError.Message}");
                    break;
                }
                log.Write("Waiting for Android services to restore pre-install settings; APK installation will not be retried.");
                await Task.Delay(2000);
            }
            backupLease?.Dispose();
            try { if (File.Exists(tokenPath)) File.Delete(tokenPath); }
            catch (Exception e) { log.Write($"Local credential cleanup failed: {e.Message}"); }
            if (stageCreated && !uncertain)
            {
                try { await Cleanup(stage, prefix); } catch (Exception e) { log.Write($"Staging cleanup failed: {e.Message}"); }
            }
            else if (stageCreated) log.Write($"Staging retained because remote completion is uncertain: {stage}");
        }
    }
    private async Task Cleanup(string stage, string prefix)
    {
        await Root(15, "rm", "-f", prefix + ".token", prefix + ".rc", prefix + ".sh", prefix + ".roa-inject", prefix + ".roa-hook", prefix + ".roa-inject.sha256", prefix + ".roa-hook.sha256", stage + "/framework.sh", stage + "/services.jar");
        await Root(15, "rmdir", stage);
    }
}

