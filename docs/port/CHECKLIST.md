# Mainline Linux on the GT-P1000: checklist

**Progress:** 17 / 22 (17 dropped) · **Current step:** 23 (21 waits for the converter, 18 runs by itself meanwhile)

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 16 | Real display driver | - | look at it |
| 18 | Does it run for days | - | - |
| 19 | ⛔ Sending the port upstream | - | decision |
| 21 | Wall power instead of the lab supply | the converter | everything |
| 23 | Update over Wi-Fi | - | pull the USB cable, once |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 16. Real display driver

Split off from step 14. Today Linux draws into the picture the bootloader set up (`simple-framebuffer`), and only the
backlight can be switched. A real driver (FIMD through Exynos DRM, CMC623, LVDS, LMS700JF panel) could switch the
panel itself off and on and set the display up without the bootloader. Not needed for a picture, brightness or a dark screen.
Verify: the panel is off, then on again with the same picture; the same after a kexec.

## 18. Does it run for days

`dash` was tested for minutes, with one outage of 3.5 minutes made by a blocked route. Tablet runs since 2026-12-26 17:12, `dash` since 18:10 (turning the picture starts it again; check `uptime` and the first line of the log: a restart begins the count again). Look at its memory (29 MB at the start, 43 after an hour of use with two turns, `VmRSS` in `/proc/$(pidof dash)/status`), at `/tmp/dash.log`, and at what happens when Wi-Fi itself goes away.
Verify: after two days the page is current and free memory isn't shrinking.

## 19. ⛔ Sending the port upstream

⛔ **Gated: do not start without asking.** Clean up the device tree and offer it to mainline and postmarketOS;
publishing needs the user's OK.

## 21. Wall power instead of the lab supply

A 5 V charger with two ports, 2 A or more. Port 1: USB-C breakout (owned, has the 5.1k resistors) -> converter at 4.10 V in the
empty battery bay -> the red/black wires; this runs the tablet. Port 2: the normal Samsung 30-pin cable into the dock connector; this
only makes it start by itself after a power cut. If two cables on the wall bother the user: one cable, and a second Samsung cable cut
open onto the same 5 V. No 30-pin to USB-C adapter found for Samsung's plug (Apple's 30-pin is another one).
**The dock plug stays removable, the bottom edge reachable**: the PC cable goes there for flashing, or when Wi-Fi is broken.

- Converter chosen: Pololu S9V11MA (#2869), Eckstein PO2869, 12.84 EUR; two suggested, one as a spare. Ordered or not: ask the user.
  2-16 V in, 2.5-9 V out, 11-turn trimmer, 1.5 A, 13 x 15 mm. Not #2868 (cuts off at low input). Second choice #5719. Dropped:
  TPS63020 boards (one seller gives 1.2 A at 4.2 V), 12 V in (a broken converter could put that on the battery wires).
- Set it to 4.10 V without load: it may read up to 3 % high at light load, and 4.2 V is the limit. No protection against swapped + and -.
- Measured 2026-12-26, **USB unplugged** (with it in, the PC supplies part and the fuel gauge shows far less): 0.57 A in normal use,
  0.78 with backlight 80, 1.10 at most with CPU and Wi-Fi busy too (readings every 0.4 s). Cold start works with a 1.2 A limit.
- Power back on the battery wires alone doesn't start it. With 5 V at the dock connector it starts: cable plugged in while off, and
  cable left in while the supply was off for 10 s. The SD card's file system recovered by itself each time.

In this order: 1. converter alone, set the voltage. 2. Lab supply (5 V) -> converter -> tablet, full load. 3. Charger instead of the lab
supply. 4. Charger at the dock connector too: does it start the tablet as the PC does, and do converter and the tablet's own
charging circuit get along? 5. Pull the plug and put it back. 6. Build it in, insulated.
Useful before the converter is here: step 23, and the fixed address (Backlog).
Verify: with the lab supply gone, 10 minutes of full load without a restart, 4.0-4.2 V at the board, converter not hot; it starts by
itself when the wall plug is pulled and put back.

## 23. Update over Wi-Fi

On the wall the dock connector gets a charger, not the PC. SSH over Wi-Fi already works (plan, Wi-Fi), the two tools don't use it:
- `dash/install.sh` calls `ssh -F port/ssh_config tab`, which is the USB address. Give `port/ssh_config` a second host for Wi-Fi (same
  key, `HostKeyAlias 172.16.42.1`) and let the script take it.
- `port/tabsh --kexec` sends the image over USB serial and takes "gone from USB and back" as proof. Over Wi-Fi: send it over SSH, check
  the sha256, start `p1kexec` the same way, then wait for SSH with another `boot_id`. Keep the USB way.
- A kernel without working Wi-Fi can't be reached over Wi-Fi: the way back is the flashed kernel (power off and on; plan, Switch it on)
  or the USB cable. So first a kernel known to work, the one that is flashed. Nothing is flashed in this step.
Verify, with the USB cable out: `dash/install.sh` over Wi-Fi puts a changed program on (compare sha256), `--kexec` over Wi-Fi comes back
with another `boot_id` and the dashboard on the screen. Then both once more over USB.

## Backlog

Ideas the user wants kept (2026-12-26), not steps yet: one gets a number when the user picks it. The two-day run and the real
display driver came up in the same talk; they are steps 18 and 16.

- **Fixed address** for the tablet in the router (only the user can), now 192.168.0.75. Helps step 23, not needed for it.
- **Night mode**: dim or switch off the backlight at night, a touch wakes it.
- **More in Settings** (step 22 made the page): night mode, Wi-Fi, restart, and a line with address, uptime and memory.
- **More apps** on the home screen: the user may want some, none named yet.
- **Light behind the keys** below the screen (gpd0-0, not described yet): Home and Back work but can't be seen in the dark.
