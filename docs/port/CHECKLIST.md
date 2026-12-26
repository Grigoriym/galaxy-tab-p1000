# Mainline Linux on the GT-P1000: checklist

**Progress:** 14 / 16 · **Current step:** 15 (⛔ user decides) or 16

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 15 | ⛔ What it is for, and sending the port upstream | - | decision |
| 16 | Real display driver | - | look at it |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 15. ⛔ What it is for, and sending the port upstream

⛔ **Gated: do not start without asking.** Decide what the tablet does (a Grafana screen was the first
idea; Grafana as a PNG is not wanted). Then split into its own steps. Separately: clean up the device
tree and offer it to mainline and postmarketOS; publishing needs the user's OK.

## 16. Real display driver

Split off from step 14. Today Linux draws into the picture the bootloader set up (`simple-framebuffer`), and only the
backlight can be switched. A real driver (FIMD through Exynos DRM, CMC623, LVDS, LMS700JF panel) could switch the
panel itself off and on and set the display up without the bootloader. Not needed for a picture, brightness or a dark screen.
Verify: the panel is off, then on again with the same picture; the same after a kexec.
