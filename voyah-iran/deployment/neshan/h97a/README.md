# H97A scoped Neshan runtime

Android 9 H97A only; X/C keep the existing injector path and subscription gates.

`supervisor.c` is a static ARM64 Linux executable (no Android shared-library dependency). It accepts only the verified Neshan PID and the fixed root-owned script/injector paths. It owns the native child, forwards the app heartbeat, reaps on stdin EOF, parent death or 15-second input loss, and escalates only its own child from TERM to KILL. `--stop` verifies both the executable path and dedicated SELinux context before signalling an old runtime. No network listener is added.

Build using Zig 0.13.0:

```sh
python3 build.py --zig /path/to/zig
```

This regenerates the embedded block in `../../install-bridge.sh`, shared by the Windows installer, macOS installer and standalone PowerShell installer. Generated native/intermediate files are ignored; the final script carries the checked native payload. No extra production download is needed.

The installation validates OEM CIL + the additional rules with neverallow checks enabled. It keeps one original `.vi-old` per replaced platform policy/context/cache-discriminator file. An unknown original platform policy or file-context hash fails before replacement. The bounded maintenance transaction restores Enforcing on exit and restores previous policy files on a failed commit. No boot-time permissive mode or verity changes are used.

At boot, a changed platform/mapping cache discriminator causes Android init to compile the platform policy instead of using the original vendor precompiled policy. The post-fs-data action only restores labels on the two private root-owned executables. The app starts the supervisor after signed profile/hash checks and valid subscription leases; it does not depend on host ADB.

The dedicated domain has access to untrusted-app processes, not a package-specific kernel ACL. Package/PID/profile checks remain mandatory. It cannot change SELinux enforcement or load policy. Its agent memfd is the only additional shared writable/executable file type.

For rollback, restore the three platform files from their `.vi-old` originals, remove the app-owned runtime init file, and reboot. Do not mix originals from another firmware. Do not delete the original backups until rollback is verified.
