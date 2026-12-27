# Mainline port: the map (prepared 2026-12-21)

## Sources to work from
- **Downstream kernel (the map of the board)**:
  https://github.com/CyanogenMod/android_kernel_samsung_p1 (Linux 2.6.35,
  branch `android-samsung-2.6.35`; also cm-9.0.0, cm-10.1, jellybean).
  Board file: `arch/arm/mach-s5pv210/mach-p1.c` (7700 lines: every chip,
  I2C bus/address, GPIO, regulator). GPIO names in
  `arch/arm/mach-s5pv210/include/mach/gpio-p1.h` or similar (to find).
- **Mainline starting point**: `arch/arm/boot/dts/samsung/s5pv210-aries.dtsi`
  + `s5pv210-galaxys.dts` (Galaxy S GT-I9000, same SoC and many of the same
  chips).
- **The people who did aries mainline**: Jonathan Bakker
  (https://github.com/xc-racer99/linux, branches `*-all-devices`,
  `for-upstream/aries-minimal-v2`, `v5.17-aries-powervr`) and Paweł Chmiel
  (https://github.com/PabloPL/linux). Their history shows how aries was
  brought up step by step.

## Chips on the p1 board (from `mach-p1.c`) vs mainline
| Part | Chip | Mainline |
|---|---|---|
| PMIC + RTC | MAX8998 | yes (`mfd/max8998.c`, aries uses it) |
| Fuel gauge | MAX17042 | yes (`max17042_battery.c`) |
| Charger | SMB136 | **no driver** (only named in the Tab 2 DTS); not needed with the dummy battery |
| USB/UART switch on the dock connector | FSA9480 | yes (`extcon-fsa9480.c`) |
| Touch | Atmel qt602240 (= mXT224) | yes (`atmel_mxt_ts.c`) |
| Audio | WM8994 | yes, with our own card driver (`port/0011-*.patch`; aries' doesn't fit): speakers work since step 33 |
| Wi-Fi/BT | BCM4329 (SDIO, Bluetooth on UART0) | yes (`brcmfmac`, `hci_bcm`), needs firmware + NVRAM file; Bluetooth scans since step 37 |
| Storage | OneNAND (`s5pc110-onenand`) + eMMC (moviNAND, sdhci) | yes |
| Display controller | FIMD | yes (Exynos DRM) |
| **Display path** | FIMD → **CMC623** (Samsung image processor, I2C) → **LVDS** → **LMS700JF** 7" 1024x600 panel, backlight PWM through the CMC623 | **no** (`cmc623`, `lms700` not in mainline). Ours: `port/0004-*.patch` (panel driver with backlight) and `port/0005-*.patch` (FIMD past the mDNIe), working since 2026-12-26. Downstream: `drivers/video/samsung/{tune_cmc623.c,s3cfb_lvds.c,s3cfb_lms700jf.c}`, `drivers/video/backlight/cmc623_pwm_bl.c` |
| Sensors | BMA020 accel, L3G4200D gyro, AK8973 compass, BH1721 light | light: yes (`bh1750`), working since step 32; accel: yes (`bma180`), working since step 35; gyro (`st_gyro`) yes, compass **no**; both not tried |
| Light behind the touch keys | unknown LED driver chip, told by pulses on one pin | **no**. Ours: `port/0006-*.patch`, working since 2026-12-26 |
| Cameras | S5K6AAFX (front), ISX005 or S5K5CCGX (back) on FIMC | FIMC yes (`exynos4-is`), front: mainline had a driver until after v6.1 (`s5k6aa`), ours is that one brought to 6.18 (`port/0007-*.patch`); back: **no** driver. Front one takes pictures since step 30 (`port/0009-*.patch`: FIMC's power domain); app: step 31 |
| 3G modem (DPRAM), HDMI/MHL (SII9234), CMC623 tuning | | skip |

## Memory (stock boot log, 2026-12-25)
0x30000000 80 MB, 0x40000000 256 MB, 0x50000000 256 MB (592 MB for Linux);
0x35000000 16 MB is shared with the modem (onedram). CyanogenMod's board file
says the same, minus its own 1 MB log buffer at the top.

## Serial console (not needed so far)
- 30-pin dock connector, from the Replicant wiki (GalaxyTabSerial, tested
  on the Tab 2, "should also work on the Galaxy Tab"; a commercial "UART
  cable for Galaxy Tab P1000 / Tab 2" uses it):
  pin 3 D+, 4 D-, 7+8 USB VBUS, 15+16 GND, **20 RX, 21 TX**, 30 GND.
  https://redmine.replicant.us/projects/replicant/wiki/GalaxyTabSerial
  (the web-fetch agent got a DNS error on that host; plain `curl` from Bash
  read it fine).
- Unknown, to measure: the logic voltage (measure pin 21 idle with the
  tablet on before connecting any adapter; 1.8 V vs 3.3 V decides the
  USB-UART adapter), whether the FSA9480 /
  `GPIO_UART_SEL` must be switched first (the board file routes UART between
  AP and modem with `GPIO_UART_SEL`).
- The stock BOJJ2 kernel's console is `ttySAC2,115200` (its own boot log,
  2026-12-25), so UART2 at 115200; `/dev/ttyFIQ0` is CyanogenMod's.
- Getting at pins 20/21: a 30-pin breakout board or the UART cable above;
  the ordinary USB cable doesn't carry them.

Order of work: `docs/port/CHECKLIST.md`. Stock boot log: `~/firmware/galaxy-tab-p1000/tablet-dump/dmesg-bojj2.txt`.
