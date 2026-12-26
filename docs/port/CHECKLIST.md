# Mainline Linux on the GT-P1000: checklist

**Progress:** 16 / 19 (17 dropped) · **Current step:** 18, or 16

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 16 | Real display driver | - | look at it |
| 18 | Does it run for days | - | - |
| 19 | ⛔ Sending the port upstream | - | decision |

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
