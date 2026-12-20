# Publishing
Use the Release publish profile in Visual Studio with build enabled.
Before embedding the payload, Publish-Android.ps1 builds :app:assembleRelease,
protects the resulting APK, signs the new protection run and then Prepare-Payload.ps1
packs it. Any failure stops publication. Ordinary builds without a publish profile
only prepare the existing signed payload.

A masked desktop dialog requests the keystore password on each publish.
Leave the key password empty if it matches. Credentials are not written to source,
command arguments or configuration files. They are passed through the child process
environment and removed/restored when the pipeline ends.

Keep voyah-iran and voyah-iran-installer as siblings. The keystore defaults to
voyah-iran/Keystore/voyahiran, alias voyahiran. Copy the existing private keystore
securely to a new development machine; do not commit it.

Development machine requirements:
- Visual Studio with .NET 8 / WPF tooling.
- Android SDK packages and accepted licenses required by the Android project.
  Configure local.properties locally, or ANDROID_HOME / ANDROID_SDK_ROOT.
- Compatible JDK (the project's Gradle daemon currently specifies Java 25);
  JAVA_HOME or the standard Android Studio JBR installation.
- Python 3.10+ accessible through py/python/python3. The existing Codex runtime
  fallback is also supported.
- Installer tools/assets as required by Prepare-Payload.ps1.
- Network access for uncached Gradle dependencies and the initial DPT tool download.

No workstation-specific repository path is embedded in the publish scripts.
SDK paths in local.properties are machine configuration and must be updated on
a new machine. No Android SDK or compiler is bundled for developers.

### Fresh TBox payload (Windows and macOS)

Production publish runs `build/prepare-tbox.py` before Android/Android-cache reuse.
It builds and signs the current TBox source, then Gradle embeds that exact output
and applies the selected APK protection. Failure aborts publish; no old ZIP fallback.
The shared helper excludes concurrent TBox builds in the same checkout.

Owner decision, 2026-12-12: the existing authority/storage keys and the exact
31 required source inputs are tracked under voyah-iran-remote/TBox/remote/TBox-remote/build-inputs
in this private repository. A fresh clone/pull needs no local path configuration.
No device backup, pairing record, VIN secret or customer calibration is included.
Never initialize/rotate the keys merely to publish on another laptop.
Optional overrides remain in TBoxBuild.local.json or environment variables
VI_TBOX_SIGNING_KEY, VI_TBOX_STORAGE_ROOT, VI_TBOX_INPUT_ROOT. A {} config uses
the checkout defaults. Source hashes are still validated by offline builders.
Publish tightens permissions on repository-managed key copies after checkout:
mode 600 on POSIX; current account, Administrators and SYSTEM on Windows.
External override paths are validated without changing their permissions.
Go (module toolchain 1.25+) and clang supporting aarch64-linux-gnu must be on PATH.
Python 3.9+ is required; pyelftools 0.32 is installed into a project-local venv if
missing. Windows uses -PythonExe when supplied, otherwise py -3 / python. Mac
uses the publish interpreter. Windows private-key ACLs must restrict read access
to the current account, Administrators and SYSTEM; POSIX keys must be mode 600.
No signing/storage key or local settings are included in APK/installer outputs.

2026-12-12 validation: shared builder completed on macOS, producing signed
Linux ARM64 payload and developer tools for both Mac architectures and Windows.
Gradle prepareTBoxPayload accepted the new payload. Windows host execution is
not claimed; shared tests cover ordering, failure/no fallback, config, line
endings and ACL invocation, plus existing Mac publish tests.
