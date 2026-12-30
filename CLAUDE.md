# galaxy-tab-p1000: an old Samsung Galaxy Tab to play with

## Concept
A used **Samsung Galaxy Tab GT-P1000** (2010, bought by the user, 2026-12)
to experiment on. **Goal: port mainline Linux to it** (Decisions, below); what it
is for: a screen for the home Grafana, for now (user, 2026-12-26; Decisions)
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
This file keeps what is this project's own: decisions, rules. The work itself is in `docs/port/`.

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
  battery socket's legs; the NTC wire can stay open. For the wall: a 5 V
  charger and a buck-boost converter in the empty battery bay (checklist, step 21). No lithium cell left on a charger
  24/7.
- Samsung 30-pin USB cable: here, adb and Heimdall work
  (patched Heimdall only, see `docs/port/IMPLEMENTATION_PLAN.md`). The
  serial console needs pins 20/21, which that cable doesn't carry: a 30-pin
  breakout board is on the user's shopping list (`docs/port-map.md`).
- What can run on it (ROMs, postmarketOS, mainline Linux): `docs/options.md`.
- The port's map (sources, chips vs mainline drivers, serial pins, order
  of work): `docs/port-map.md`.
- Grafana-as-PNG: not wanted (user, 2026-12-21).
- **2026-12-26: our own program shows the home dashboard at every start** (`dash/`, Go, no X, no browser): the browser with
  Grafana's page took minutes to load and seconds to scroll. What is shown (panels, queries, colours, words) is read from
  the Grafana dashboard, never copied here; `dash/pages.go` only says where each panel goes.
- **2026-12-26: no ready-made desktop.** `dash/` has its own home screen: Dashboard, Settings, System (what the tablet says about itself), Touch (a place to draw, to test the touchscreen), Camera, Remote (swipe: the piano's debug page), room for more. It starts with the dashboard.
- **2026-12-28: Remote shows the piano** (`../esp32-piano`), in the tablet's own layout, not a copy of the piano's small screen. **Read only**: the tablet doesn't control the piano. It isn't opened by itself (user), and stays lit while the piano is shown. The piano sends all its values always; a change of that format is agreed with that project first.
- **2026-12-26: Camera app:** pictures stay on the tablet (`dash/photos.sh` copies them), and only the open app may switch the camera on. The user doesn't plan to use the camera: no work on its picture quality unless asked.
- **2026-12-26: the usual hardware gets done just in case** (sound, motion sensor, compass, gyroscope, Bluetooth: steps 33 to 37), no use for it planned.
- **2026-12-21: goal = port mainline Linux to it** (user: "fine with
  breaking new grounds"). Nobody has done this tablet (see
  `docs/options.md`); its sister phone, the Galaxy S (aries), is in mainline
  and is the starting point. Only the kernel partition gets flashed; **the
  bootloader is never touched** (that is the brick risk), so the stock kernel can
  be put back from download mode (Android's data is gone since 2026-12-28, its start not tried; USB port matters: `docs/port/IMPLEMENTATION_PLAN.md`).
- **2026-12-28: the system runs from the internal 16 GB (eMMC)**, no SD card in the slot. Android's data there was erased (user: no use for Android 2.2; the previous owner's files not kept).
  The 32 GB card has the same system as of that day and is the rescue disk: put in, the tablet starts from it.
- **2026-12-26: not sent upstream** (kernel, postmarketOS), don't propose it again; instead this repository is public since that day: `github.com/Grigoriym/galaxy-tab-p1000`. Pushed when a step is done (user, 2026-12-27: otherwise it gets forgotten), after a look through the unpushed commits for the things below.
  So nothing with the IMEI, serial number, keys or passwords gets committed, no built images or flash dumps, no Samsung files.
  Licences: Apache-2.0, `port/` GPL-2.0.

## Supply and battery (settled)
- **4.2 V, never above**, limit 2 A (**not less**: full load takes 1.20 A, at a 1.2 A limit it switched off, 2026-12-26), leads straight onto the red/black wires: a breadboard in the path lost
  0.5 V and it shut down at "3%". USB and supply together is fine (board 4.17 V).
- The battery went to recycling with its plug, the wires (AWG 26) are soldered to the socket's legs.
  Printed plugs (`plug/`, v1 in `plug/archive/`) didn't give reliable contact: dropped, don't propose again.

## Multi-session work
Same way as TaigaMobileNova. The port is split into steps, one per session, in `docs/port/`:
- **`CHECKLIST.md`**: open steps. Its `Progress` / `Current step` header is the only record of how far we are.
- **`CHECKLIST-DONE.md`**: finished steps with their notes.
- **`IMPLEMENTATION_PLAN.md`**: the reference: switching on, flashing, what is known. Read it before a step.

**"Do step N" means:** read the checklist and the plan, do exactly that step, run its `Verify:`, move it to
`CHECKLIST-DONE.md` with a `Note:` (what differed, and which step comes next), update the header. Don't start
a step whose needs aren't done, don't go beyond it. A step marked ⛔ waits for the user's decision. An answer
to a later step's question goes in the plan, it doesn't start that step.

**Close a step without being asked:** run the `finalize` skill, put what was learned in the plan, check the
docs for claims the step made false (also `README.md`, What works: it is what strangers read), commit to local `main` (one commit per step), push.
