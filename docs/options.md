# What can run on the GT-P1000 (research, 2026-12-21)

Codename **p1** (not "espresso": that is the Galaxy Tab 2, a search
summary mixed them up) (SoC: Samsung S5PV210 / Exynos 3110, same family as the
Galaxy S GT-I9000, codename aries). Stock: Android 2.2, Samsung's last
official update 2.3 (Gingerbread).

## Android ROMs (CyanogenMod)
- CyanogenMod's device tree for it exists:
  https://github.com/CyanogenMod/android_device_samsung_p1
  ("Board support package for Galaxy Tab(s) - P1000/L/N"). Branches: ics,
  jellybean, cm-10.1, cm-10.2 (default), cm-11.0 (KitKat 4.4, updated until
  2015). So **Android 4.4 is the realistic newest**, the community's own
  work, nothing since 2015.
- Lollipop (5.0, Omni) and Marshmallow (CM13) builds are claimed only by
  guide sites that copy each other: unverified, treat as rumours until an
  XDA thread with a download is found.
- Variants matter: P1000T builds and ROMs are not interchangeable with
  P1000. Ours says GT-P1000 on the label; confirm in download mode / Settings.
- Flashing: Samsung download mode + Heimdall (Linux). Erases the device:
  user's OK first, and back up EFS (IMEI etc.) before.

## postmarketOS
- **No port**: no `device-samsung-p1` in pmaports (main, community,
  testing, downstream, archived), checked via the GitLab API 2026-12-21.
  The wiki (now wiki.nura.eco, behind a bot check) can't be read by a
  session: the user can open
  https://wiki.postmarketos.org/wiki/Samsung_Galaxy_Tab_(samsung-p1) in a
  browser to see whether an abandoned attempt is described there.
- Lookup that works: GitLab API tree listing of `device/<category>` in
  `postmarketOS/pmaports` on gitlab.postmarketos.org (needs `curl -L`, the
  API answers 308 first).

## Mainline Linux
- `arch/arm/boot/dts/samsung/` has S5PV210 boards: aries (shared),
  galaxys (GT-I9000), fascinate4g, aquila, goni, smdkc110. **Nothing for
  p1.**
- So a p1 port would be new work: a device tree derived from aries, then
  display, touch, Wi-Fi brought up one by one. Real "own firmware"; a long
  project, and nobody has done it before us as far as found.

## Takeaway
| Path | State |
|---|---|
| Stock 2.3 + own app or image viewer | works today, no flashing |
| CyanogenMod 11 (Android 4.4) | existed, community, 2015 |
| postmarketOS | does not exist |
| Mainline Linux | SoC supported, this tablet not: a porting project |

## The same on an old phone (asked 2026-12-28, nothing bought)
Alpine and `dash/` on a phone: take one that postmarketOS supports already, then there is no kernel to port. Models from memory, not checked:
Moto G4 Play (LCD, removable battery, the best fit), Poco F1, OnePlus 6/6T (OLED: a fixed picture can burn in). To check before buying: the device's page in
postmarketOS's wiki, that the bootloader can be unlocked, whether it runs without its battery. What in `dash/` is made for this tablet only:
- 1024x600, 32 bits a pixel (`openScreen`, `panelW`), the places and text sizes made for it, and `/dev/fb0`
- the touchscreen found by its name (`maXTouch`), and touch reports of 16 bytes (`decodeTouch`): a 64-bit kernel's are 24
- `build.sh` builds for 32-bit ARM; camera, the power card and the keys' light are this hardware's
