# Repository build inputs

The owner explicitly approved tracking these existing keys and OEM build inputs
in this private repository on 2026-12-12, so Windows/macOS publishing works after
pull without copying a workstation's external work archive. Keys were copied
byte-for-byte, not regenerated. Existing installations retain the same authority
and storage root.

- keys/: existing release authority and 32-byte storage root.
- sources/: 31 exact inputs consumed by the offline firmware/runtime builders.

These are build-machine inputs, not install payload members. The release builder
uses an explicit payload allowlist: keys, this directory and original firmware
sources must never be embedded as files in the APK or distributed installer.
The storage key's existing protected runtime representation remains unchanged.
There are no per-vehicle backups, customer credentials or calibration dumps here.
Git attributes preserve exact bytes on Windows; publish restores private key
permissions after checkout. Do not generate replacement keys on a new laptop.
