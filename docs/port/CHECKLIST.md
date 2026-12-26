# Mainline Linux on the GT-P1000: checklist

**Progress:** 19 / 23 (17 and 18 dropped) · **Current step:** 25 (16 is open too, 21 waits for the converter)

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 16 | Real display driver | - | look at it |
| 19 | ⛔ Sending the port upstream | - | decision |
| 21 | Wall power instead of the lab supply | the converter (ordered) | everything |
| 25 | Kernel log and touch test on the System screen | - | try it |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 16. Real display driver

Split off from step 14. Today Linux draws into the picture the bootloader set up (`simple-framebuffer`), and only the
backlight can be switched. A real driver (FIMD through Exynos DRM, CMC623, LVDS, LMS700JF panel) could switch the
panel itself off and on and set the display up without the bootloader. Not needed for a picture, brightness or a dark screen.
Verify: the panel is off, then on again with the same picture; the same after a kexec.

## 19. ⛔ Sending the port upstream

⛔ **Gated: do not start without asking.** Clean up the device tree and offer it to mainline and postmarketOS;
publishing needs the user's OK.

## 21. Wall power instead of the lab supply

A 5 V charger with two ports, 2 A or more. Port 1: USB-C breakout (owned, has the 5.1k resistors) -> converter at 4.10 V in the
empty battery bay -> the red/black wires; this runs the tablet. Port 2: the normal Samsung 30-pin cable into the dock connector; this
only makes it start by itself after a power cut. If two cables on the wall bother the user: one cable, and a second Samsung cable cut
open onto the same 5 V. No 30-pin to USB-C adapter found for Samsung's plug (Apple's 30-pin is another one).
**The dock plug stays removable, the bottom edge reachable**: the PC cable goes there for flashing, or when Wi-Fi is broken.

- Converter chosen: Pololu S9V11MA (#2869), Eckstein PO2869, 12.84 EUR; two suggested, one as a spare. Ordered (user, 2026-12-26), not here yet.
  2-16 V in, 2.5-9 V out, 11-turn trimmer, 1.5 A, 13 x 15 mm. Not #2868 (cuts off at low input). Second choice #5719. Dropped:
  TPS63020 boards (one seller gives 1.2 A at 4.2 V), 12 V in (a broken converter could put that on the battery wires).
- Set it to 4.10 V without load: it may read up to 3 % high at light load, and 4.2 V is the limit. No protection against swapped + and -.
- Measured 2026-12-26, **USB unplugged** (with it in, the PC supplies part and the fuel gauge shows far less): 0.57 A in normal use,
  0.78 with backlight 80, **1.20 at most** with CPU and Wi-Fi busy too (step 23, 59 readings in 20 s, lowest 3.95 V; an earlier
  run gave 1.10). With the supply limited to 1.2 A it switched off twice, though a cold start had worked. The converter's 1.5 A
  leaves 0.3 A: test full load for long, and again while it starts.
- Power back on the battery wires alone doesn't start it. With 5 V at the dock connector it starts: cable plugged in while off, and
  cable left in while the supply was off for 10 s. The SD card's file system recovered by itself each time.

In this order: 1. converter alone, set the voltage. 2. Lab supply (5 V) -> converter -> tablet, full load. 3. Charger instead of the lab
supply. 4. Charger at the dock connector too: does it start the tablet as the PC does, and do converter and the tablet's own
charging circuit get along? 5. Pull the plug and put it back. 6. Build it in, insulated.
Verify: with the lab supply gone, 10 minutes of full load without a restart, 4.0-4.2 V at the board, converter not hot; it starts by
itself when the wall plug is pulled and put back.

## 25. Kernel log and touch test on the System screen

Agreed with step 24 (2026-12-26), split off so that Live and About came first. A third page with the kernel's latest messages, errors
in red, and a place to draw with the finger that shows the coordinates (swiping sideways must not fight with drawing: own screen or tile).
No network name and no addresses on the screen, it gets filmed: the kernel log can contain them.
Verify: a message written to `/dev/kmsg` shows up, one with error level in red; a synthetic swipe draws a line where it was sent.

## Backlog

Ideas the user wants kept (2026-12-26), not steps yet: one gets a number when the user picks it. The real display driver
came up in the same talk, it is step 16.

- **Night mode**: dim or switch off the backlight at night, a touch wakes it.
- **More in Settings** (step 22 made the page): night mode, Wi-Fi, restart. Uptime and memory are on the System screen since step 24.
- **More apps** on the home screen: the user may want some, none named yet besides System (step 24).
- **Light behind the keys** below the screen (gpd0-0, not described yet): Home and Back work but can't be seen in the dark.
