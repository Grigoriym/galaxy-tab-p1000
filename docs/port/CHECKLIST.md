# Mainline Linux on the GT-P1000: checklist

**Progress:** 16 / 20 (17 dropped) · **Current step:** 21 (18 runs by itself meanwhile)

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 16 | Real display driver | - | look at it |
| 18 | Does it run for days | - | - |
| 19 | ⛔ Sending the port upstream | - | decision |
| 21 | Wall power instead of the lab supply | converter to buy | everything |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 16. Real display driver

Split off from step 14. Today Linux draws into the picture the bootloader set up (`simple-framebuffer`), and only the
backlight can be switched. A real driver (FIMD through Exynos DRM, CMC623, LVDS, LMS700JF panel) could switch the
panel itself off and on and set the display up without the bootloader. Not needed for a picture, brightness or a dark screen.
Verify: the panel is off, then on again with the same picture; the same after a kexec.

## 18. Does it run for days

`dash` was tested for minutes, with one outage of 3.5 minutes made by a blocked route. Look at its memory (39 MB after 7 minutes,
`VmRSS` in `/proc/$(pidof dash)/status`), at `/tmp/dash.log`, and at what happens when Wi-Fi itself goes away.
Verify: after two days the page is current and free memory isn't shrinking.

## 19. ⛔ Sending the port upstream

⛔ **Gated: do not start without asking.** Clean up the device tree and offer it to mainline and postmarketOS;
publishing needs the user's OK.

## 21. Wall power instead of the lab supply

USB charger (5 V) -> USB-C breakout (owned, has the 5.1k resistors) -> converter in the empty battery bay -> the red/black wires.
- Measured 2026-12-26 by the fuel gauge: 0.1-0.35 A in normal use, 0.64 A at most with CPU, Wi-Fi and backlight 80 together
  (readings every 0.5 s, so short peaks don't show). The current at a cold start is not measured.
- Converter: 5 V to 4.2 V leaves only 0.8 V, less after a cable. Many step-down modules need more, so a buck-boost one. Candidate:
  Pololu S9V11MA (#2869), 2-16 V in, 2.5-9 V out, 11-turn trimmer, 1.5 A. #5719 is the cheaper one, trimmer turns not stated.
  Not bought. 5 V in and not 12 V: the owned breakouts give 5 V, and a broken converter would put less on the battery wires.
- Set it to 4.10 V without load: it may read up to 3 % high at light load, and 4.2 V is the limit. No protection against swapped + and -.
- Before buying: does the tablet cold-start with the lab supply limited to 1.2 A?
- Open: does it start by itself when power comes back, or must someone hold Power?
Verify: with the lab supply gone, 10 minutes of full load without a restart, 4.0-4.2 V at the board, converter not hot; a cold start works.
