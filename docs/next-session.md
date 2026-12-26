# Start here (written 2026-12-26)

**State, 2026-12-26: mainline Linux 6.18.71 boots to our own init script on
the tablet, with a root shell over the USB cable** (test 7). The KERNEL partition holds
that test kernel, so Android does not start until the stock kernel is flashed
back (step 5 below). Bootloader, EFS and data are untouched.

## Download mode with the buttons: use the mouse's hub
Off (hold Power ~10 s), then Vol Down + Power, cable in the **Genesys USB 2 hub
(usb 7-1, where the mouse is)**: the PC sees 04e8:6601 (3 of 3, 2026-12-26).
On the Realtek hub (usb 3-1, with the keyboard) it never did. Probable reason,
not proven: Sbl.bin ignores USB if the FSA9480 reports a wall charger, and that
hub offers charging. So the way back to stock works without Android.

Flash ours:
`~/firmware/heimdall-src/new/build/bin/heimdall flash --KERNEL ~/firmware/p1-linux/out/p1-test.img`

## Our kernel (`port/`, build with `port/build.sh`, ~1 min, flashes nothing)
Linux 6.18.71 + BusyBox, runs from RAM, no storage drivers. Sources, toolchain,
output in `~/firmware/p1-linux/`. `shim.S` runs first: turns MMU and caches
off, paints four bands and points the display at 0x5f000000, which Linux uses
as a simple framebuffer. build.sh applies the patch only to a clean tree: after
changing the patch, reverse the old one there first.
What the tests showed:
- 1, 2: bands, then only marker 0. Sbl.bin jumps to the kernel at 0x32000000
  with **MMU and D-cache on**; Linux wants both off and clean.
- 3: shim turns them off: all markers and the first text. Marker 0 orange =
  they were on. Stopped after "Memory policy": our earlycon's early_ioremap
  hits BUG() late in setup_arch, ARM has no `__late_set_fixmap`. Now defined.
- 4: boots, init counts seconds. `cpufreq: Failed to change cpu frequency: -22`
  floods the screen: no regulator (PMIC) in the DTS, so raising the voltage
  is refused.
- 5: CONFIG_ARM_S5PV210_CPUFREQ off until the PMIC is in the DTS. Boots
  cleanly: init runs at 1.1 s, 588468 kB RAM, banner and counter on screen.
- 6: **USB works, root shell from the PC**: `port/tabsh 'command'` (gadget
  0525:a4a7, ttyGS0 on the tablet, ttyACM* on the PC; ttyACM0 is another
  device). PMIC (MAX8998) and FSA9480 answer on the downstream pins, the
  PMIC's RTC works. Only LDO3, LDO8 and SAFEOUT1 are in the DTS. **Don't copy
  the PMIC node from aries: P1's buck DVS GPIOs differ** (comment in the DTS).
- `reboot -f` from the shell (2026-12-26): USB went away and did not return
  within 45 s; it had switched off (0 A). Mainline s5pv210 restarts with
  SWRESET, the stock kernel with the watchdog (`mach/system.h`).
- 7: restart through the watchdog, `poweroff` through PS_HOLD. `reboot -f`
  tested: back with a shell in ~7 s. `poweroff` not tested.
- To do: make our kernel reboot itself into download mode, so the buttons are
  not needed. Samsung's kernel writes REBOOT_MODE to the param partition in
  OneNAND (`drivers/misc/param/param.c`), so this needs OneNAND writes.

## Safety net (milestone 2)
Recovery proven 2026-12-25: a stock kernel was flashed with Heimdall and
Android booted (BOJJ2 kernel on the BOJJ3 system; the original BOJJ3 kernel is
gone, no copy exists). Still open: EFS backup (steps 3 and 4).

## Switch it on
1. Supply **4.2 V, never above**, 2 A, output off. Leads straight onto the
   red (+) and black (−) wires, **no breadboard** (it lost 0.5 V and the
   tablet shut down at "3%"). White wire (NTC) stays open, it runs without.
2. Output on, hold Power. It should show 100%.
3. USB cable to the PC. `adb devices` must list it (USB-Debugging is on).
   Board voltage: `adb shell cat /sys/class/power_supply/battery/batt_vol`,
   was ~4172 (mV) with USB and supply together. Much above 4250: pull USB.
4. Download mode: tablet off, Vol Down + Power. Leave it: hold Power ~10 s.

## Steps
1. **Firmware**: all BOJJ3 links found are dead (multiupload gone, z3x-team
   redirects in a loop). Using BOJJ2 + CSC DTMJJ4 (one build older, same CSC)
   from https://archive.org/details/P1000BOJJ2DTMJJ4V2.2RepairFirmware ,
   sha1 7513e8309a9934b3c0d794f711a6587d78b0268f, into
   `~/firmware/galaxy-tab-p1000/bojj2-dtmjj4-ia/`. Unpacked in `unpacked/`.
   Checked 2026-12-25: archive sha1 and the md5 inside all three Samsung tars
   match; of 936 system files also on the tablet, 806 are identical, 130
   differ (build.prop differs only as BOJJ2 vs BOJJ3 would). The kernel
   (zImage) itself was not compared, but boots.
   Tablet's /system copy: `tablet-dump/system/` (5 files unreadable without
   root; its inner `system/` is a leftover partial copy).
2. ~~Partition map~~ done 2026-12-25, `~/firmware/galaxy-tab-p1000/tablet-dump/pit.txt`.
   Enter download mode with `adb reboot download` or the buttons (see the top).
   bml1 IBL+PBL, 2 PIT, 3 EFS, 4 SBL, 5 SBL2, 6 PARAM, **7 KERNEL**,
   8 RECOVERY, 9 FACTORYFS, 10 DBDATAFS, 11 CACHE, 12 MODEM (names from the
   PIT, in order; its sizes match the bml sizes below). Never flash 1, 4, 5.
3. **Root** (asked 2026-12-25, the user hasn't said yes yet): needed to copy
   EFS and the raw partitions. Pick a Froyo exploit with readable source.
4. **Backup**: EFS (stl3 / bml3 by the mounts below), the kernel, all bml
   partitions. Holds the IMEI: keep it out of the repo.
5. ~~Prove the way back~~ done 2026-12-25. With the tablet in download mode:
   `~/firmware/heimdall-src/new/build/bin/heimdall flash --KERNEL <zImage>`
   (stock one: `bojj2-dtmjj4-ia/unpacked/x-P1000BOJJ2-REV03-ALL-CL618963/zImage`).
   **Not Ubuntu's Heimdall 2.0.2**: it hangs at 0% on this bootloader (twice)
   and leaves the "phone ! PC" screen, from which a retry works. Ours is 2.0.2
   plus `docs/patches/heimdall-2.0.2-no-empty-transfers.patch`.
   After the flash's reboot, replug USB or adb doesn't see the tablet.
   Not checked: Wi-Fi/sound/camera on the BOJJ2 kernel. Never flash the bootloader.

The ~2.6 GB of old files on the internal storage: the user doesn't need them
(2026-12-25), not opened.

## Read off the tablet over adb (2026-12-25)
- ro.build.PDA P1000BOJJ3, built 2010-10-27, CSC P1000DTMJJ4 (DTM),
  `user/release-keys`, ro.secure 1, no su. ro.bootloader "unknown".
- CPU ARMv7 rev 2 (0xc08), Hardware GT-P1000, Revision 0012.
- OneNAND 513024 KB, bml1..12 in KB: 256, 256, 10240, 1280, 1280, 5120, 7680,
  7680, 337920, 89088, 35840, 16384. Names: step 2.
- Mounts: stl3 /efs, stl6 /mnt/.lfs (j4fs), stl9 /system, stl10 /dbdata,
  stl11 /cache (all rfs but stl6), mmcblk0p2 /data, mmcblk0p1 /mnt/sdcard.
- eMMC 15552512 KB: p1 13455328, p2 1738752, p3 358400.
- Its toolbox has no grep or head: filter on the PC.
