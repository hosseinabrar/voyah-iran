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

## Firmware-local policy preparation (2026-12-12)
The installer no longer identifies compatible H97A policies by the SHA-256 of
one research vehicle. On Android 9 H97A it preserves the live platform CIL,
uses the device mapping/vendor CIL inputs and kernel policy version, and compiles
both the unmodified baseline and scoped additions using on-device secilc.
Neverallow checks remain enabled. Missing inputs or compilation failures stop
before policy replacement and print the compiler diagnostic.

Reinstallation removes only the exact known VI suffix (the installed fragment,
or the bundled legacy fragment); it refuses unknown VI definitions or file
context conflicts. It does not reconstruct the policy from potentially stale
.vi-old backups. Existing original backups are retained. The bounded maintenance
transaction and return to Enforcing remain; successful restore to Enforcing is
now checked before marking that transaction committed. Normal operation and boot
remain enforcing. The shared install-bridge.sh contains the generated template for
both Windows and macOS installer builds.

Host fixture tests cover distinct OEM baseline contents, legacy reinstall,
unknown rules, file-context conflicts and compiler rejection with unchanged live
inputs. These are preparation/control-flow tests using a simulated compiler;
the tester's actual H97A policy compilation and device reboot remain to be tested.
