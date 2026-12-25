# galaxy-tab-p1000: an old Samsung Galaxy Tab to play with

## Concept
A used **Samsung Galaxy Tab GT-P1000** (2010, bought by the user, 2026-12)
to experiment on. **Goal not decided yet** (open question to the user). The
obvious candidate: a wall/desk screen for the home Grafana
(`../esp32-home-dashboard`, Grafana `http://192.168.0.139:34897/`), like
`../esp32-photoframe-dashboard`, but this device is a complete Android
computer with Wi-Fi and its own screen. So it starts with **software** (does
it boot, what does it run, can a browser show a Grafana page, newer
Android/Linux images made for it), not a teardown.

Sibling projects (`../`): `esp32-photoframe-dashboard` (the other "old screen
as dashboard" project), `esp32-home-dashboard` (the data and Grafana).
Planning home: `../grappim-watcher` (`docs/esp32/`).

## Shared docs
One source of truth per fact, never a copy (the user's rule, 2026-10-03):
- **Everything about the device and its parts**: its entry in the
  **Homebox inventory** (`http://192.168.0.139:34899`), tag **`Salvage`**,
  description `<state>. Project: galaxy-tab-p1000. Useful inside: <...>`.
  Read: `python3 ../grappim-watcher/docs/esp32/inventory/parts.py show GT-P1000`.
  Writes: `../grappim-watcher/docs/esp32/inventory/README.md`, with the user's
  OK. Entered 2026-12-21 (label, battery measurements).

**Rule: a new fact about the device goes in its Homebox entry, not here.**
This file keeps what is this project's own: decisions, milestones.

## Rules for this project
- **Lithium battery inside.** No metal tools near it, never puncture, bend
  or press it; a swollen battery gets taken out, not charged. Battery and
  back cover are fine (user, 2026-12-21); the back cover was opened by the
  user (photo 02 shows it coming off).
- **Nothing irreversible without the user's OK**: no flashing a new system
  image (erases the device), no cutting or desoldering, until they agree.
  Back up first if there is anything on it.
- **Measure, don't guess**: what runs on it (Android version, bootloader)
  gets read off the device itself, then looked up.
- **Test the way back from the state the tablet will be in.** The stock kernel
  was put back once from a running Android (`adb reboot download`), our kernel
  went on, and only then did it show that the buttons' download mode isn't seen
  by the PC (2026-12-25). Before a flash that ends Android, check the route that
  works without Android.

## Photos
`docs/outside/` (label, bottom edge), `docs/inside/` (battery connector).
They show the IMEI and serial: keep them out of public places.
Not in git (`.gitignore`), so this machine has the only copy. What they
show (label data, connector) is in the Homebox entry.

## Decisions
- **Runs without a battery** (decided 2026-12-21, working 2026-12-25): lab
  supply at 4.2 V (never above), 2 A, straight onto wires soldered to the
  battery socket's legs; the NTC wire can stay open. For the wall later: a
  5 V buck module in the empty battery bay. No lithium cell left on a charger
  24/7.
- Samsung 30-pin USB cable: here, adb and Heimdall work
  (patched Heimdall only, see `docs/next-session.md`). The
  serial console needs pins 20/21, which that cable doesn't carry: a 30-pin
  breakout board is on the user's shopping list (`docs/port-map.md`).
- What can run on it (ROMs, postmarketOS, mainline Linux): `docs/options.md`.
- The port's map (sources, chips vs mainline drivers, serial pins, order
  of work): `docs/port-map.md`.
- Grafana-as-PNG: not wanted (user, 2026-12-21).
- **2026-12-21: goal = port mainline Linux to it** (user: "fine with
  breaking new grounds"). Nobody has done this tablet (see
  `docs/options.md`); its sister phone, the Galaxy S (aries), is in mainline
  and is the starting point. Only the kernel partition gets flashed; **the
  bootloader is never touched** (that is the brick risk), so stock can
  be put back from download mode, once the PC sees it there (open problem
  2026-12-25, `docs/next-session.md`).

## Milestones
**Next session starts at `docs/next-session.md`.**

0. **Look** (no changes): runs from the dummy battery and boots; Android
   version, bootloader version, download mode (Vol Down + Power) works;
   anything on it to keep. Facts to Homebox.
   **State 2026-12-25:** runs from the lab supply; download mode comes up, but
   over USB only after `adb reboot download`.
   Supply: **4.2 V, never above**, 2 A, leads straight onto the red/black
   wires: a breadboard in the path lost 0.5 V and it shut down at "3%". Left: bootloader version (nothing on it to keep, user). The battery
   went to recycling with its plug, so the wires (AWG 26) are soldered to the
   socket's legs. Printed plugs (`plug/`, v1 in `plug/archive/`) didn't give
   reliable contact: dropped, don't propose again. USB + supply at 4.2 V
   together is fine (board 4.17 V, status Full, supply still sourcing). adb
   worked under Android, no root. System is T-Mobile Germany (DTM), P1000BOJJ3.
1. ~~Decide with the user~~: mainline Linux port (above).
2. **Safety net**: stock firmware for the exact version on disk, EFS backed
   up, a stock kernel flashed back once with Heimdall to prove recovery.
   **State 2026-12-25:** firmware on disk is BOJJ2 (no BOJJ3 found), kernel
   flashed and boots. EFS backup still open.
   Way back needs the PC to see download mode, which fails when entered with
   the buttons: see `docs/next-session.md` first.
3. **Serial console**: find the UART (board pads or the 30-pin jig mode),
   read the stock boot log. Optional for now: our kernel can print on the
   screen instead (`port/`).
4. **First mainline boot**: minimal DTS from `s5pv210-galaxys.dts` (CPU,
   RAM, UART), busybox initramfs, a shell on the serial line.
   **State 2026-12-25:** `port/` boots our own code and draws on the screen;
   Linux itself stops before printing.
5. **Hardware one by one**: storage, display + backlight, touch, Wi-Fi,
   charger/fuel gauge. The downstream p1 kernel's board file is the map.
6. **Userspace and upstream**: Alpine/postmarketOS on it; DTS to mainline,
   port to pmaports.
