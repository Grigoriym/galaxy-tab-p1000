# Mainline Linux on the GT-P1000: checklist

**Progress:** 11 / 15 · **Current step:** 12

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 12 | Touchscreen and buttons | - | touch it |
| 13 | Wi-Fi | - | - |
| 14 | Backlight and display | - | look at it |
| 15 | ⛔ What it is for, and sending the port upstream | 13 | decision |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 12. Touchscreen and buttons

Atmel mXT224 (`atmel_mxt_ts`), I2C 0x4a on `i2c2`; volume, power and the four touch keys. Pins depend on
the board revision (18): interrupt and enable have several candidates in `gpio-p1.h`.
Verify: `evtest` shows sane coordinates in all four corners and every button.

## 13. Wi-Fi

BCM4329 on `sdhci3` (gpg3), enable/reset/wake pins in `gpio-p1.h`, `brcmfmac`. Firmware and NVRAM candidates
are in the tablet's own `/system/etc/wifi` copy (plan): not ours to publish, keep out of git.
The user types the Wi-Fi password, it never goes in the repo.
Verify: joins the home network, pings the Grafana host for 10 minutes, survives `reboot`.

## 14. Backlight and display

Today the picture is what the bootloader left on, always at one brightness. Smallest useful thing
first: dim and switch off the backlight through the CMC623 (I2C 0x38; downstream
`cmc623_pwm_bl.c`). A real display driver (CMC623, LVDS, LMS700JF) is a second step, to be split off then.
Verify: brightness changes in steps, off and on again brings the same picture back.

## 15. ⛔ What it is for, and sending the port upstream

⛔ **Gated: do not start without asking.** Decide what the tablet does (a Grafana screen was the first
idea; Grafana as a PNG is not wanted). Then split into its own steps. Separately: clean up the device
tree and offer it to mainline and postmarketOS; publishing needs the user's OK.
