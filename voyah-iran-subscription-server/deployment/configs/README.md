# Neshan compatibility catalog

Public URL: `http://voyah-iran.ir/configs/neshan.json`

Only upload the signed `neshan.json`. Do not upload `secrets/` or the unsigned source.

One-time server setup: add the `/configs/neshan.json` location from
`../nginx.conf.example` to the existing `voyah-iran.ir` server block, then:

```sh
sudo mkdir -p /var/www/voyah-iran/configs
sudo nginx -t && sudo systemctl reload nginx
```

Upload the public file to `/tmp/neshan.json`, then publish atomically:

```sh
sudo install -m 644 /tmp/neshan.json /var/www/voyah-iran/configs/neshan.json.new
sudo mv /var/www/voyah-iran/configs/neshan.json.new /var/www/voyah-iran/configs/neshan.json
curl -i http://voyah-iran.ir/configs/neshan.json
```

No Docker image rebuild or database change is needed. Keep the nginx location for future updates.
Future releases: edit `configs/neshan.source.json`, retain earlier supported profiles,
increase `revision`, then run `python tools/sign-neshan-config.py` (requires `cryptography`
on the maintainer's computer only). Upload the newly signed file to the same URL.
The private key defaults to the existing ignored `secrets/private.pem`. Back it up securely.

The first client upgrade requires a complete Windows installer run to replace the bridge.
There is deliberately no embedded version profile. Until the first successful download,
Neshan integration waits; unrelated features continue. Thereafter a verified local copy
works offline. Logcat tags: `NeshanConfig`, `NeshanDirect`, `NeshanDriving`.

The engine supports the existing typed update/reset hook contract. Changes to identifiers,
UI labels and resource IDs can be delivered as configuration. A genuinely different data
contract still requires an engine update. Unknown APK hashes never fall back to a guessed profile.

### Version-specific UI contracts (revision 6)

The updated client consumes optional per-profile data:
- adSuppression: enabled, viewIds (Android application resource IDs), viewClasses (exact class names).
- androidTheme: preferences (basename without extension), key, value (integer).

Only the SHA-256-matched profile is used. Omit a section to leave that behavior untouched;
set adSuppression.enabled to false to stop ad suppression. The bridge reloads a newly
accepted signed catalog and reattaches the hook. No executable code is accepted in these fields.
70789, 70794 and 70799 have individually verified ad selectors and Android theme preferences.
Older clients ignore these optional fields: install the updated client once before using them.
Upload deployment/configs/neshan.json; the unsigned source and private key stay local.

### Native navigation contracts (revision 16)

All supported APKs now include `driving.nativeEntry`, the three
`driving.nativeActions` (route-driving, route-start, follow), and the native
return-to-route controller in `cardRecenter`. These optional fields require the
native-action client engine; older clients ignore them and retain their existing
behavior. The APK hash match, signature and monotonic revision checks remain.

| Neshan / code | Free-driving entry | Driving listener | Start listener | Follow listener | Route recenter |
| --- | --- | --- | --- | --- | --- |
| 14.12.0.3 / 70789 | MainActivity.K6 | bs.b | k50.i | f41.d | tl0.t0.y4 |
| 14.13.0.6 / 70794 | MainActivity.S6 | sz.b | zc0.i | dc1.e | rt0.t0.z4 |
| 14.14.0.4 / 70799 | MainActivity.o7 | uz.b | cd0.i | fd1.e | dv0.u0.z4 |

Evidence reviewed on 2026-12-11:
- Source APK hashes were recomputed from `../Assets/Neshan versions` (relative to
  the repository root) and match each catalog entry.
- 70789/70794 decoded sources and resources are in
  `../work/neshan-route-70789{,-res}` and `../work/neshan-route-70794{,-res}`.
- Driving's `tvBriefAction` is two parents below `container` in
  `infobox_brief_item_action.xml`; the scoped list is `buttonsRecycler`.
  The matching holder's `P` callback dispatches the selected place action.
- Start's `collapse_button_text_view` is two parents below `collapse_card_view`
  in `control_panel_bottom_view.xml`. ControlPanelBottomView.e registers the
  listed listener, which calls the stock view-model action through a/f.
- Follow listeners dispatch f41.h.H, dc1.i.I, and fd1.i.I respectively. They
  preserve the stock manual-camera predicate and apply the follow state.
- Free-driving entries preserve the GPS/permission helper. Their Runnables
  (t31.v, rb1.w, wc1.x2) dispatch the stock car-mode/free-driving camera setup.
- Recenter's stock callbacks reach tl0.t0.D2→y4, rt0.t0.E2→z4 and dv0.u0.E2→z4.
  Controller methods have matching instruction structure: update camera mode,
  clear temporary overlay, dispatch the stock coroutine. No state is patched.

70799 has live headunit verification, including both native route-stage callbacks
before the ten-second countdown and owner-confirmed Follow. 70789/70794 were
verified statically against their own APKs/resources, not by replacing the
owner's installed Neshan. This distinction belongs in engineering records, not UI.

Publication: revision 16 was uploaded atomically on 2026-12-11. The public URL
returned HTTP 200 and byte-for-byte matched the locally signed artifact
(SHA-256 `740ff8a4112ace1869a8b85ef69a2e90e10fd5974eb9e6de8708d3d7793006c8`).
Catalog signature/schema/rollback tests, bridge/route-progress tests, and all 60
native-action JavaScript lifecycle checks passed before publication.
