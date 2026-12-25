# Start here (written 2026-12-25)

**State, end of 2026-12-25:** the tablet has OUR first test kernel in the
KERNEL partition, so Android does not start until the stock kernel is flashed
back. The bootloader, EFS and data are untouched. Uncommitted in git.

## First thing to do: get the PC to see download mode
Entered with the buttons (Vol Down + Power), download mode shows on screen but
the PC sees no USB device (4 tries, also after a full power cut). Every flash
so far was entered with `adb reboot download`, or retried from the "phone ! PC"
screen after a broken flash.
- Read from the bootloader (Sbl.bin, base 0x40244000, loop at 0x4025428c): on
  a new cable it resets the FSA9480 and, if that reports a wall charger (0x40),
  ignores USB until the cable is unplugged.
- The tablet was always on the PC's Realtek hub (usb 3-1, with the keyboard).
  Stock Android's log there shows FSA9480 dev1 0x20 = charging USB port.
  **Theory, not proven**: that hub's charging support trips the check.
- **Next try: a plain port. Unplug the mouse (Genesys USB 2 hub, usb 7-1) and
  use its port**, or another computer. The ports on the back of
  the PC are hard for the user to reach.
  Look with `lsusb -d 04e8:6601`.
- If that fails: Vol Up + Power (recovery, own partition bml8, untried: it may
  load the same KERNEL), then `adb reboot download` if adb is there.

Then flash the debug kernel (user agreed 2026-12-25) and get a photo:
`~/firmware/heimdall-src/new/build/bin/heimdall flash --KERNEL ~/firmware/p1-linux/out/p1-test.img`
Or the stock kernel to get Android back: step 5 below.

## Our kernel (`port/`, build with `port/build.sh`, ~1 min, flashes nothing)
Linux 6.18.71 + BusyBox, runs from RAM, no storage drivers. Sources, toolchain,
output in `~/firmware/p1-linux/`. `shim.S` runs first: paints four bands and
points the display at 0x5f000000, which Linux uses as a simple framebuffer.
- Test 1 (2026-12-25): **the bands showed, colours right.** So the bootloader
  accepts unsigned kernels, and the screen works without a panel driver. Then
  Linux stopped before any text; where is unknown.
- Test 2 (built, NOT flashed yet) adds strips in the grey band, in order:
  black = entering zImage, white = decompressor started, yellow = unpacked,
  magenta = kernel entry, cyan = page tables made. Then Linux's early messages
  as text over the bands (`earlycon=p1fb`). The last thing visible is where it
  stops.
- To do: make our kernel reboot itself into download mode, so the buttons are
  not needed (the bootloader checks REBOOT_MODE in its parameters).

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
   Enter download mode with `adb reboot download`: with the buttons the
   PC sees no USB device (see the top).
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
