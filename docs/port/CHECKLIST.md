# Mainline Linux on the GT-P1000: checklist

**Progress:** 13 / 15 · **Current step:** 14

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 14 | Backlight and display | - | look at it |
| 15 | ⛔ What it is for, and sending the port upstream | - | decision |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 14. Backlight and display

Today the picture is what the bootloader left on, always at one brightness. Smallest useful thing
first: dim and switch off the backlight through the CMC623 (I2C 0x38; downstream
`cmc623_pwm_bl.c`). A real display driver (CMC623, LVDS, LMS700JF) is a second step, to be split off then.
Verify: brightness changes in steps, off and on again brings the same picture back.

## 15. ⛔ What it is for, and sending the port upstream

⛔ **Gated: do not start without asking.** Decide what the tablet does (a Grafana screen was the first
idea; Grafana as a PNG is not wanted). Then split into its own steps. Separately: clean up the device
tree and offer it to mainline and postmarketOS; publishing needs the user's OK.
