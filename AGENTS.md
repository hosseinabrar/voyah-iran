# Mandatory publication policy (all projects and channels)

Keep each project and its publisher scripts together in a dedicated parent directory. Write all publisher scripts and platform wrappers entirely in English, including menus, prompts, errors, comments and help. Accept localized decimal digits via Unicode-aware parsing without embedding non-English text. Check the scripts and their output after changes.

Name each adjacent publisher `publish-<exact-project-directory-name>` including all prefixes and matching case. Use the project folder, not its parent. For example, `vi-remote/` has sibling files `publish-vi-remote.command`, `publish-vi-remote.cmd` and `publish-vi-remote.py`.

Always publish through the project's user-facing publisher, using the same release option the owner uses. This applies to production, beta, hotfixes and repeat releases. Never publish by calling an internal helper directly, manually uploading files or running deployment commands on the server. If the publisher is missing or fails, create or fix it and retry through the publisher. If blocked, report the blocker instead of bypassing it. Verify the live result using read-only checks and distinguish an unchanged release from a new deployment.

# Feature subscription policy

## Neshan version compatibility

Keep every Neshan-specific class, method, field, resource selector, and other version-dependent identifier in the signed, APK-matched Neshan configuration, never hardcoded in the client hook. Verify selectors against each supported APK; omit unsupported contracts rather than guessing. Version/obfuscation-only changes must be deliverable through configuration without a Voyah Iran app update. Generic Android APIs and our own display identifiers are not Neshan selectors.

## Launcher artwork performance

Bake fixed lighting, shadows, hue/saturation variants, theme tints, and decorative gradients into project assets offline. Do not reconstruct these in onDraw or at launcher startup. Load immutable artwork asynchronously and cache it. Keep runtime drawing for actual state, text, progress, and transitions; preserve approved geometry and verify both themes with render tests. Offline asset authoring tests must be disabled by default and never packaged in the app.

## End-user interface copy

Keep titles and descriptions focused on what a control does for the end user. Do not expose implementation details, CAN/state values, protocol names, experimental/tester notes, or developer-facing explanations in ordinary UI copy. The project owner provides tester instructions separately. Preserve actionable user guidance and necessary safety warnings, and keep technical details in logs/developer documentation. When asked to audit copy, propose replacements and wait for approval before applying them.

Permanent owner preference for all future consumer-facing copy (2026-12-14)
Keep feature descriptions and info pop-ups brief, ideally one natural sentence about the benefit. For notifications, describe what the user will be reminded of. Omit internal thresholds, GPS tolerances, algorithms, timing checks, exceptions and lists of when messages will not arrive. Show user-selected values in their controls. Keep necessary safety warnings and actionable error guidance. Apply this across features and check new copy against it before publishing.

## Release branch preparation

When creating a new release branch, first align Android versionName and installer Version/InformationalVersion with the release number, and increment Android versionCode. Verify macOS bundle metadata and Windows output naming use the matching version sources. Do not build or commit unless requested.

Before implementing a genuinely new user-facing feature/control (such as a new option in Voyah Iran), ask whether it belongs to the ordinary or VIP subscription unless already specified. Extending an existing feature, including adding commands to Raha, inherits that feature's established subscription policy; do not ask again. Existing feature fixes retain their assigned tier.

VIP restrictions must preserve saved user preferences: mask unavailable controls without clearing stored settings, and resume those settings after a valid VIP entitlement returns. Enforce entitlement at runtime as well as in the UI.

# Installer platform parity

For every installer change, inspect both the Windows and macOS installer paths. Apply shared behavior, fixes, payload updates, and validation to both platforms, preferably through their shared core and patch sources. Platform-specific features (such as macOS Universal packaging) remain platform-specific; explicitly verify that they do not break the other installer. Distinguish source coverage from rebuilt/tested release artifacts; never claim a Windows runtime test based only on macOS validation.

## Raha web / Android parity

Keep recognition acceptance, numeric grounding, and semantic guards equivalent between the owner's web test and Android. Every guard change requires matching implementation and shared positive/negative parity tests. Human semantic reviews are pending evidence for shared rule changes, never web-only execution overrides. Sync model changes through the existing export workflow; do not confuse model confidence, guard acceptance, or exact-case training accuracy.

## T-box enablement research handoff

Before continuing T-box radio/network/signal integration, read `docs/tbox-enablement-handoff-20261108.txt` and its linked local runbook. The successful H97X experiment is firmware-hash-specific; product integration is deferred. Keep private dumps/binaries outside the repository and do not assume hard-brick recovery or cross-model compatibility.

### Unified TBox installer policy (owner, 2026-11-30)
The owner now authorizes product integration of preparation/install from USB and
the entitled headunit remote-control page.
For every TBox installer, boot hook and runtime operation, determine the firmware
family first from the original OEM_Software_Version prefix (H97X or H97C).
Read the exact TBOX_Software_Version within that family for version-specific
actions and binary compatibility. For both XML keys prefer the _orig field,
falling back to the base field only when the original field is absent.
Never infer family from a numeric version or a displayed identity.
Keep shared behavior at family level. Explicitly validate each supported
binary pairing (currently H97X 2.0.7 and H97C 2.2.2). Skip family-specific
actions on unknown identity and reject incompatible payloads. Test masked,
unknown and mismatched identities when adding support for a new release.

Do not require source
file hashes to match the original research device as an additional compatibility
gate. This supersedes the earlier hash-specific product-integration deferral;
it does not make other firmware versions supported.
Prepare patched files offline at build time; never patch binaries at installation
or startup. Install by replacing with the appropriate prepared files. Preserve
one original copy on the TBox with the `.old` suffix before replacement; repeated
installation must not overwrite that original backup or accumulate dated copies.
Retain bundle integrity checks, completed-copy verification and rollback/error
handling. A read-only factory filesystem requires a persistent replacement
mechanism, not an unverified successful `cp`; distinguish files from raw modem/DSP
partitions and do not treat partition flashing as ordinary file replacement.
Use the same version profiles and checkpoints for USB and headunit installation.
APK payload protection follows the existing build Protection option: enabled
means protect packaged installation assets as far as the supported pipeline
allows; disabled means ordinary assets. Authenticity checks and trusted USB
installer authorization are independent of that option. Do not claim that assets
executed on a rooted device are impossible to extract.

## Portable project storage (permanent owner requirement)

Keep all project-related artifacts, backups, source inputs and working files inside the parent Voyah folder containing this repository. Never leave durable project files in Downloads, Desktop or temporary directories. Keep large/private device dumps outside Git but inside that parent folder. Document host paths relative to the repository or an explicitly named archive root; scripts must resolve resources from their own location, never hardcode a username or host home directory. Preserve absolute on-device paths and original raw log evidence where required. When relocating artifacts, update references and manifests and verify preservation.

## VI Remote architecture and continuity
Keep first-party code private to each project. When multiple projects need the same data contract, maintain separate local definitions and verify wire compatibility. Do not introduce a shared application library or import another project's implementation.
Organize remote projects by independent executability. Give each independently runnable application its own project directory and adjacent publisher with build-only and build-and-publish options (publish only when no build is needed). Keep embedded modules such as Remote Gateway push inside their parent, without a separate publisher, binary or dist directory. Clean up obsolete local build outputs after merges.

Before remote-control work, read `voyah-iran-remote/TBox/remote/TBox-remote/docs/ARCHITECTURE.fa.txt` and the feature runbook (`voyah-iran-remote/TBox/remote/TBox-remote/SECURITY.txt`, `SMS.txt`, or `voyah-iran-remote/TBox/remote/TBox-remote/docs/README-battery.txt`). Runtime vehicle operations belong on the TBox through audited OEM APIs and OEM sequencing, independent of the Voyah Iran headunit app being awake. Keep headunit entitlement/pairing distinct from operation execution. Never infer all remote commands fail from BCM authentication failures, or equate native receipt/browser tests with physical actuation/media delivery. Update the feature runbook with exact source evidence, tested scope and unresolved links before handing off.

## UI architecture and concept fidelity (permanent owner requirement)
Treat the approved concept and subsequent explicit changes as the visual contract.
Do not relocate or resize unrelated content while making a requested correction.
Use shared components/layout tokens for repeated cards and states. Keep spacing
content-relative with flex/grid and intrinsic sizing; a font/content change must
resize its enclosing background automatically without new per-element offsets.
Do not accumulate override blocks: consolidate the component's authoritative CSS.
When matching launcher artwork, inspect source geometry, both canvas scale axes,
asset bounds and any nested transforms. Derive dimensions from those inputs, never
claim parity from an estimated constant. Verify computed browser bounds and render
at the target iPhone viewport before delivery. Clearly distinguish exact geometry,
intentional owner-requested adaptations, and unverified physical functionality.
Record accepted changes in the feature runbook; do not rely on chat memory alone.

## Remote render presentation (owner requirement, 2026-11-24)
Always present app renders inside the owner's supplied iPhone mockup on a pure white exterior background. The preserved frame is at ../work/render-frames/iphone-user-frame.png. Use voyah-iran-remote/client/web-app/vi-remote/design-tools/render-phone-mockup.cjs with actual browser screenshots; do not regenerate app UI with image generation. Keep safe areas visible; status bar/home indicator are mock presentation chrome, not app UI. Current UI validation remains393x852 (iPhone15Pro); supplied frame filename is15ProMax, so do not claim native ProMax layout validation from composition alone.

## Approved concepts are a pixel-level contract (owner correction, 2026-11-26)
When implementing an approved concept, do not substitute a similar composition.
Match measured bounds, alignment, typography weight, button size, corner geometry,
artwork, shadows, highlights and edge lighting against that exact reference.
Permission to use the app font changes the font family only, not weight, alignment,
spacing or element dimensions. Reuse approved artwork instead of regenerating it.
Before claiming completion, render the real implementation at the reference aspect
ratio and compare side-by-side/overlaid. Fix every visible discrepancy within scope;
a passing build or an approximate render is not completion. Record the reference,
measured geometry, comparison evidence and any unresolved mismatch. Never call an
unmatched implementation finished or require the owner to identify obvious drift.
The visual contract must be implemented as real UI components: native buttons,
labels, cards and layout. Never use a generated full-screen image/background plate
with invisible or overlaid controls as a shortcut. Import only individual artwork
that cannot reasonably be represented by the existing UI components, at appropriate
asset dimensions, and place it explicitly. Preserve the existing navigation rail.

## Remote customer-release compatibility policy (owner, effective 2026-12-05)
Customer vehicle installations have started. Backward compatibility is mandatory
from this date. This supersedes the 2026-11-30 pre-release permission to break
protocol/state compatibility or require tester reinstall/re-pairing freely.
Preserve compatibility across deployed TBox agents, headunit APKs, web app and
server, including mixed-version operation and staged updates. Preserve pairing,
credentials, permissions, subscriptions, settings and persistent data during
updates. Plan and test migrations and upgrade paths before changing protocols,
storage schemas, installation behavior or version requirements. Do not assume
customers can wipe, reflash or re-pair to recover from an update. Identify any
unavoidable breaking change and obtain the owner's explicit approval before
implementing that break. Existing explicitly approved version gates remain part
of the upgrade contract; do not silently tighten them or remove them.
The last prepared TBox release at this announcement is 1.0.19/code20; do not
assume every customer has it—check actual deployed versions when planning changes.
