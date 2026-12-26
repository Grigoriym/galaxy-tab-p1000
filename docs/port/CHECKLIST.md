# Mainline Linux on the GT-P1000: checklist

**Progress:** 29 / 34 (17, 18 and 19 dropped) · **Current step:** 34 (21 waits for the converter)

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 21 | Wall power instead of the lab supply | the converter (ordered) | everything |
| 34 | Sound: headphone socket, microphone | | headphones, talk |
| 35 | Motion sensor: the screen turns by itself | | turn it |
| 36 | Compass and gyroscope | | turn it |
| 37 | Bluetooth | | |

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

## 34. Sound: headphone socket, microphone

Samsung's pins: plugged in `GPIO_DET_35` gph1-0, button on the cable gph1-4, power for the main microphone gpj4-2, for the headset's mp01-5 (board 18; other
revisions have others). Headphones are HPOUT1.
Verify: music in the headphones, speakers silent while they are plugged in and back afterwards; a recording that can be understood.

## 35. Motion sensor: the screen turns by itself

BMA020, 0x38, with the gyroscope on an own I2C: gpj3-6 (data), gpj3-7 (clock). Interrupt gph0-1. Mainline's `bma180.c` has its relatives (BMA023, BMA150,
SMB380), so probably by one of their names. In `dash/`: a switch in Settings, as with the brightness.
Verify: about 1 g on the right axis in four positions; the picture turns after a moment, not at a short tilt, and stays when the tablet lies flat.

## 36. Compass and gyroscope

AK8973 (**no driver in mainline**; 0x1c, on the light sensor's I2C; reset gpb-1, interrupt gph3-2) and L3G4200D (0x68, on the motion sensor's; interrupt gph2-2). Only the kernel; no use for them yet.
Verify: the compass follows a turn of the tablet, the gyroscope shows about 0 at rest and the right sign when turned.

## 37. Bluetooth

In the Wi-Fi chip (BCM4329): UART0 with flow control (gpa0-0 to 3), reset gpb-3, wake gpj2-4, wakes the CPU gph2-5, firmware `BCM4329B1_*.hcd` from the tablet's own
Android (not ours to publish). It shares its enable pin with Wi-Fi: Wi-Fi must survive Bluetooth going on and off.
Verify: a scan finds a device nearby, Wi-Fi works meanwhile.

## Backlog

Ideas the user wants kept (2026-12-26), not steps yet: one gets a number when the user picks it.

- **More in Settings**: Wi-Fi. Uptime and memory are on the System screen since step 24.
- **More apps** on the home screen: **the user wants to think about these next** (2026-12-26). None named yet besides System (step 24),
  Touch (step 25) and Camera (step 31). The converter isn't needed for them.
- **Back camera** (split off from step 28, 2026-12-26). The front one works, but the user doesn't plan to use it: ask before starting. Chip unknown: ISX005 (I2C 0x1a) or S5K5CCGX (0x3c), Samsung's
  kernel has both; mainline has no driver for either. Enable gpj1-2, reset gpj1-5, LDO11, 13, 14, 15, autofocus; same i2c-0, port A and clock as the
  front one. **LDO14's voltage has to be settled before it gets power** (plan, Hardware).
