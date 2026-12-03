2026-12-02 — WebAuthn entry UX experiment (owner requested a trial)

Standalone page only. No changes to the production PWA entry point or its service
worker inventory, no vehicle state/keys, no backend authentication or command path.
This deliberately evaluates native platform-authenticator UX before integration.
The local public-key record is only a demo binding, not a protected vehicle secret.
Local assertion verification is not a security boundary against modified JS/storage.
Production adoption requires authorization enforcement independent of this screen.

Serve the remote directory on localhost and open /experiments/biometric-entry/.
Phone testing needs an HTTPS origin; opening a file or plain HTTP LAN IP is not enough.
Published trial: https://remote.voyah-iran.ir/experiments/biometric-entry/
A credential is origin-bound: a localhost registration
cannot be reused on the production HTTPS origin. Requires platform authenticator,
screen lock and a modern browser with getPublicKey/getAuthenticatorData support.
No password collection or fake biometric UI. System selects its verification method;
biometric-only enrollment cannot be detected/enforced by this web flow. Synced
passkeys are possible and must not replace the per-phone pairing identity.

First user tap creates a platform/resident ES256 credential with required UV.
Later cold load attempts an assertion; when browser requires user interaction or
user cancels, the entry button remains. Every reopen/return is locked; no session
unlock is persisted. Every return currently requires a tap to confirm, including
return from SMS. No SMS grace period was requested for this experiment.
Visibility events during the native prompt are treated specially to avoid cancelling
its own sheet. Pagehide invalidates the attempt; a late result cannot unlock.
Without supported verification, access remains locked; no password-only app fallback.
System PIN/passcode fallback is allowed and handled only by the OS.

Verification: fresh random challenge, origin/type/rpIdHash, UP+UV flags, selected
credential ID, P-256 signature over authenticatorData/clientDataJSON hash and
nonzero signature counters. Counters of synced passkeys may be zero.
No attestation trust claim. Registration requires one local user-verified ceremony.

Run test.cjs with Playwright available on NODE_PATH and local server port8873.
Chromium CDP platform authenticator tested registration, assertion, reopen, cancel,
pagehide/late completion and negative challenge/origin/RP/UV/signature/ID checks.
Render: parent Voyah work/biometric-entry-20261202/locked-phone.png.
This is browser emulation, not an actual iPhone/Android biometric test.
