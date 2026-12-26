# Mainline Linux on the GT-P1000: checklist

**Progress:** 10 / 15 · **Current step:** 10

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 10 | ⛔ A real Linux system (Alpine) on storage | SD card | put the card in, decision |
| 12 | Touchscreen and buttons | - | touch it |
| 13 | Wi-Fi | - | - |
| 14 | Backlight and display | - | look at it |
| 15 | ⛔ What it is for, and sending the port upstream | 10, 13 | decision |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 10. ⛔ A real Linux system (Alpine) on storage

⛔ **Gated: do not start without asking.** Where should it live? An SD card changes nothing on the
tablet. The eMMC erases Android's data (the user doesn't need the files, 2026-12-25).
Recommendation: SD card first (Intenso 32 GB, Class 10, ordered, about 2026-12-28).
A spare 1 GB card is there now and may be erased (user, 2026-12-26): enough for the slot test and a basic Alpine.
SD slot tested 2026-12-26 on build #19 with that card (932 MiB, empty FAT): seen when put in and taken out, 100 MB read
twice with the same hash at 12 MB/s, no errors.
To do: Alpine armv7 root, our initramfs mounts it and hands over, SSH and serial shell from it.
Verify: boots to Alpine by itself after `reboot`, `apk` works, the initramfs shell is still
reachable if the storage is missing.
Booting by itself needs a new kernel in KERNEL: the flashed #9 has no storage driver. Needs the user's OK.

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
