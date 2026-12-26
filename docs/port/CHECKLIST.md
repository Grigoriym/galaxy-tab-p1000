# Mainline Linux on the GT-P1000: checklist

**Progress:** 24 / 28 (17, 18 and 19 dropped) · **Current step:** 29 (21 waits for the converter)

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 21 | Wall power instead of the lab supply | the converter (ordered) | everything |
| 29 | Front camera: driver | | |
| 30 | Front camera: first picture | 29 | look at the pictures |
| 31 | Camera app in `dash/` | 30 | look at it, touch it |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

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

## 29. Front camera: driver

Steps 28 to 31 are the camera, picked by the user (2026-12-26), front one only; the back one is in the backlog. Read plan, Front camera, first.
**Mainline had a driver for the chip**: `drivers/media/i2c/s5k6aa.c`, still in v6.1, gone in v6.6.

- Bring `s5k6aa.c` from v6.1 to our 6.18: supplies, pins and clock from the device tree instead of platform data
  (the node is there since step 28), and what changed in V4L2 since.
- The camera's I2C runs at 65 kHz now: Samsung's ~2800 settings would take about 2 s. Try 400 kHz (`samsung,i2c-max-bus-freq`).
- Switch on V4L2 and `exynos4-is` (FIMC) in `config.fragment`; in the device tree camera port A with its pins, connected to the sensor.
  Samsung's values: 8-bit, UYVY, vsync inverted, pixel clock, href and hsync not.
Verify: `media-ctl -p` shows the sensor linked to a FIMC, a `/dev/video*` for it, no errors in `dmesg`; the screen and the dashboard work as before.

## 30. Front camera: first picture

The hard one: nobody is known to have tried `exynos4-is` on this tablet.
- First the chip's own test pattern (`s5k6aafx_pattern_on` in Samsung's `s5k6aafx.h`): right or wrong is plain to see, whatever the light.
  Then a real picture, 640x480, into a file, copied to the PC.
- If nothing arrives: are there FIMC interrupts, then the polarities, then the pixel clock.
- If the colours are bad: Samsung's settings (`s5k6aafx_common`) instead of the old driver's.
Verify: the user looks at the test pattern and a picture: sharp, right colours, right way up. 100 pictures in a row without an error.

## 31. Camera app in `dash/`

A new entry on the home screen: live picture and a button that saves one. To settle with the user before starting: where the pictures go, and
whether anything besides this app may switch the camera on. The camera has power only while the app is open.
Verify: on the tablet, upright and wide: live picture, a saved one opens on the PC, camera supplies off after leaving; frame rate and CPU load noted.

## Backlog

Ideas the user wants kept (2026-12-26), not steps yet: one gets a number when the user picks it.

- **More in Settings**: Wi-Fi. Uptime and memory are on the System screen since step 24.
- **More apps** on the home screen: **the user wants to think about these next** (2026-12-26). None named yet besides System (step 24)
  and Touch (step 25). The converter isn't needed for them.
- **Back camera** (split off from step 28, 2026-12-26), after the front one works. Chip unknown: ISX005 (I2C 0x1a) or S5K5CCGX (0x3c), Samsung's
  kernel has both; mainline has no driver for either. Enable gpj1-2, reset gpj1-5, LDO11, 13, 14, 15, autofocus; same i2c-0, port A and clock as the
  front one. **LDO14's voltage has to be settled before it gets power** (plan, Hardware).
