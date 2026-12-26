# Mainline Linux on the GT-P1000: checklist

**Progress:** 6 / 15 · **Current step:** 7

Reference (how to switch on, flash, talk to it; what is known): [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md).
Finished steps: [CHECKLIST-DONE.md](CHECKLIST-DONE.md). Rules for "do step N": `CLAUDE.md`, Multi-session work.

| Step | What | Needs | You at the tablet |
|---|---|---|---|
| 7 | Full read-only backup of the internal flash, EFS included | - | - |
| 8 | Network and SSH over the USB cable | - | - |
| 9 | eMMC and SD card | - | maybe an SD card |
| 10 | ⛔ A real Linux system (Alpine) on storage | 8, 9 | decision |
| 11 | Power chip in full, fuel gauge, CPU speed | 7 | - |
| 12 | Touchscreen and buttons | - | touch it |
| 13 | Wi-Fi | 9 | - |
| 14 | Backlight and display | 11 | look at it |
| 15 | ⛔ What it is for, and sending the port upstream | 10, 13 | decision |

Test kernels start with `port/tabsh --kexec` (plan, Our kernel), so no step needs a flash to be tried.

## 7. Full read-only backup of the internal flash, EFS included

The oldest open safety item: EFS holds the IMEI and calibration, and no copy exists. Our own
kernel can read the OneNAND, so no Android root is needed. Enable `onenand` in the DTS
(`samsung,s5pv210-onenand`, `onenand_samsung.c`), as a **read-only** MTD. Before the first boot,
read what the driver writes at probe (unlock, bad-block table) and make sure none of it reaches
the flash. Dump the whole chip (513024 KB seen by Android), with OOB if the driver gives it.
Keep it in `~/firmware/galaxy-tab-p1000/`, never in the repo (IMEI).
Verify: two dumps have the same sha256; the KERNEL area contains the flashed image (plan, Our kernel); the
bootloader area contains a recognisable Sbl.

## 8. Network and SSH over the USB cable

`CONFIG_NET`, USB Ethernet next to the serial shell (keep the serial port: it is the fallback).
Fixed private addresses, a small SSH server in the initramfs, key login only.
Verify: `ssh` from the PC works, a 10 MB file arrives with the right sha256, `port/tabsh` still works.

## 9. eMMC and SD card

eMMC on `sdhci0`, 8 bit (stock log: SEM16G, 14.8 GiB, p1-p3), SD slot on `sdhci2`. Power enables
from `gpio-p1.h` for board revision 18: `GPIO_MASSMEMORY_EN` gpj1-1, `..._EN2_REV06` gpj4-1, SD detect
gph3-4: check which apply. Mount read-only in this step.
Verify: all three eMMC partitions show their sizes from the plan, p1 mounts read-only and lists
files, 100 MB reads without errors in `dmesg`. The SD card too, if there is one.

## 10. ⛔ A real Linux system (Alpine) on storage

⛔ **Gated: do not start without asking.** Where should it live? An SD card changes nothing on the
tablet. The eMMC erases Android's data (the user doesn't need the files, 2026-12-25), and needs
step 7 done. Recommendation: SD card first.
Then: Alpine armv7 root, our initramfs mounts it and hands over, SSH and serial shell from it.
Verify: boots to Alpine by itself after `reboot`, `apk` works, the initramfs shell is still
reachable if the storage is missing.

## 11. Power chip in full, fuel gauge, CPU speed

All MAX8998 supplies from `mach-p1.c`. **The pins that select the CPU voltages differ from aries**
(plan, Hardware). Read the voltages the bootloader set out of the chip first, compare, then let the
kernel control them. Then MAX17042, then `ARM_S5PV210_CPUFREQ` again.
**Danger: wrong core voltages can damage the tablet.** Step 7 must be done first.
Verify: read-back voltages match `mach-p1.c`, the CPU changes speed under load without errors for
10 minutes, supply voltage from the fuel gauge is close to the lab supply's.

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
