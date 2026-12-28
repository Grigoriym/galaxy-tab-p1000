# Mainline Linux on the GT-P1000: done steps

## 1. ✅ Look: does it run, what is on it (2026-12-25)
Runs without a battery from the lab supply, stock Android boots, adb works.
Note: bootloader version was never read. Nothing on it to keep (user).

## 2. ✅ Prove the way back (2026-12-25)
A stock kernel was flashed with Heimdall and Android booted.
Note: BOJJ2 kernel on the BOJJ3 system, the original BOJJ3 kernel is gone. Needs our patched Heimdall.
The EFS backup was part of this, done in step 7.

## 3. ✅ Our own code on the screen (2026-12-25)
`port/shim.S` paints bands and gives Linux a framebuffer.
Note: the bootloader accepts unsigned kernels. The serial console is not needed so far.

## 4. ✅ Mainline Linux 6.18 boots to userspace (2026-12-26)
Commit `0f0be23`.
Note: three things in the way. Sbl.bin jumps to the kernel with MMU and D-cache on, the shim now
turns them off. Our own earlycon hit `BUG()` after `paging_init()`. cpufreq flooded the log without a
regulator, so it is off until step 11.

## 5. ✅ Root shell over USB, and a restart that works (2026-12-26)
Commit `cdeed75`. `port/tabsh 'command'` from the PC.
Verified: shell answers, UDC `configured`; `reboot -f` is back with a new boot_id in ~7 s.
Note: mainline's SWRESET restart switched the tablet off (0 A), so it restarts through the watchdog like
the stock kernel. `poweroff` was tested in step 6. Next: step 6.

## 6. ✅ Load test kernels without flashing (kexec) (2026-12-26)
`port/tabsh --kexec IMAGE`, with our own small loader `port/p1kexec.c`.
Verified: flashed #9 started #10 by kexec, shell answers, USB `configured`, screen clean (photo by the user).
#10 started itself again twice. After `reboot -f` #9 was back, so KERNEL was not written.
`poweroff -f`: 0 A, screen dark.
Note: kexec-tools not needed; the image is loaded whole, shim included, and the shim sets the screen up
again. One flash (#9) was needed to get `CONFIG_KEXEC` onto the tablet. Next: step 7.

## 7. ✅ Full read-only backup of the internal flash, EFS included (2026-12-26)
`port/tabsh --dump-flash FILE`, with our own reader `port/p1onenand.c`. Copies: plan, Flash backup.
Verified: two full dumps (all 2048 blocks with spare bytes, ~107 s each) have the same sha256; the KERNEL
area is build #9 byte for byte; the SBL area says "Samsung Secondary Bootloader (SBL) v3.0".
Note: not done with the kernel driver as planned. `onenand_samsung.c` in 6.18 has no device tree match, so
the DTS node does nothing, and its probe sends an unlock to the flash. The reader runs on the
flashed kernel through `/dev/mem`, and the only command it can send is "load page". Nothing was flashed.
Block 1028 is unreadable: a known bad block, see the plan. EFS was copied raw, its files were not
unpacked. Next: step 8.

## 8. ✅ Network and SSH over the USB cable (2026-12-26)
`ssh -F port/ssh_config tab`, details in the plan, Our kernel. `g_cdc` replaces `g_serial`: Ethernet and serial.
Verified on build #13, started by kexec: 10 MB to the tablet in 2.7 s and back in 1.5 s, same sha256;
login without the key refused (only `publickey` offered); `port/tabsh` works at the same time as SSH.
Note: the tablet runs a DHCP server instead of the PC getting a fixed setting, so the PC needs no
configuration; its default route stayed as it was. Nothing was flashed: after `reboot -f` #9 is back, without SSH.
Next: step 9.

## 9. ✅ eMMC (2026-12-26)
eMMC on `sdhci0`, 8 bit, in `port/s5pv210-p1.dts`; the SD slot (`sdhci2`) is described too, **not tested with a card**.
Verified on build #15, started by kexec: p1-p3 have the sizes from the plan, p1 mounts read-only (47 entries at
the top), 100 MB read from p2 at 28.6 MB/s, no errors in `dmesg`. Nothing was written to the eMMC.
Note: only `GPIO_MASSMEMORY_EN` (gpj1-1) is described. The bootloader leaves both enables on; with EN2 (gpj4-1)
switched off, 20 MB still read the same. The SD card hasn't arrived, so its test moved to step 10.
Next: step 11 (step 10 waits for the card and the user's decision).

## 11. ✅ Power chip in full, fuel gauge, CPU speed (2026-12-26)
All supplies from `mach-p1.c`, MAX17042 and `ARM_S5PV210_CPUFREQ` (governor `ondemand`). Values: plan, Hardware.
Verified on build #19, started by kexec (copy: `~/firmware/p1-linux/out/p1-build19-step11.img`): CPU and core voltage
read back right at all five speeds; 10 minutes of load with pauses, 5847 speed changes, every hash of RAM and eMMC data
right, no errors in `dmesg`; the gauge reads 4.06-4.17 V with the supply at 4.20 V. `reboot -f` brings #9 back.
Note: CPU voltages come from the table in the stock zImage, not from `downstream/`, which holds an overclocker's
1.35 V. Reading the memory registers before and after a speed change showed a mainline bug, fixed in `port/0002-*.patch`:
the load tests alone had passed with it. To compare voltage with speed, pin the speed (`userspace`), or it changes between
two reads. Not looked at: whether the picture flickers during speed changes. Nothing was flashed.
Next: step 10.

## 10. ✅ A real Linux system (Alpine) on storage (2026-12-26)
Alpine 3.25.1 on the spare 1 GB SD card (user's choice; the eMMC and Android's data are untouched), put there by
`port/make-alpine.sh`. Our initramfs starts it. Build #20 is flashed (user's OK). How to use it: plan, Alpine.
Verified on the flashed #20: `reboot` is back in Alpine with SSH after 18 s; `apk` installed and removed a package through
an SSH tunnel; with the card taken out, the RAM shell comes up with SSH and serial.
Note: the first start took longer to answer on SSH, dropbear was making its other host keys. The 32 GB card isn't here
yet: moving to it is a new run of `make-alpine.sh`. Next: step 12.

## 12. ✅ Touchscreen and buttons (2026-12-26)
Touch, the four touch keys, volume and power, in `port/s5pv210-p1.dts`; the drivers were already in the config.
Verified on build #23, started by kexec (copy: `~/firmware/p1-linux/out/p1-build23-step12.img`): taps on five drawn crosses
(four corners and one off-centre) landed within 9 px, one 21 px off; all seven buttons give their own key.
Note: read from `/dev/input/event*` and decoded on the PC instead of with `evtest`: the SD card was out, so the tablet
was in the RAM shell. The first corner test, without crosses, could not tell a right picture from one turned by 90°.
Touch was dead after the second kexec: the old kernel's touch interrupt was still on and flooded the new one. `shim.S`
now masks the GPIO interrupts; two kexecs in a row were fine. The console is turned by 180° (user's wish).
#23 is flashed (user's OK) and starts Alpine from the card, with touch and buttons detected. Next: step 13.

## 13. ✅ Wi-Fi (2026-12-26)
BCM4329 on `sdhci3` with `brcmfmac`, `port/wifi-join` for the password. How to use it: plan, Wi-Fi.
Verified on build #27, flashed (user's OK, copy: `~/firmware/p1-linux/out/p1-build27-step13.img`): joins the home network by itself
after the flash and after `reboot`; 600 of 600 pings to the Grafana host in 10 minutes (59 ms on average, up to 285); Grafana's login page loads on the tablet.
Note: `sdhci3` had a wrong clock input in mainline, fixed in `port/0003-*.patch`. The first kernel with the fix hung at start (commands
to `mmc3` timing out, clock register 0x8001), started by kexec from the kernel without it. Not explained and not seen again: every
later start was fine (4 kexecs, the first one from #23, then the flash and a `reboot`). Setting the
controller's registers by hand from a working kernel showed the pins and the fix were right without risking another hang.
Added on the way: the log of the previous boot in RAM. The clock is wrong after a start (2005), nothing sets it over the network yet.
The Wi-Fi additions to `alpine-install.sh` were made by hand on this card; a fresh install with them was not run.
Next: step 14.

## 14. ✅ Backlight (2026-12-26)
Brightness and off/on through the CMC623, a new small driver (`port/0004-*.patch`). How to use it: plan, Backlight.
Verified on build #28, started by kexec (copy: `~/firmware/p1-linux/out/p1-build28-step14.img`): the user saw the steps
from 80 down to 1, and the same picture after off and on. The tablet's current follows: 299 mA at 0, 407 at 28, 641 at 80.
Note: only the backlight. The display driver was split off as step 16. #28 is flashed (user's OK) and starts
Alpine with backlight control and Wi-Fi. Next: step 15 (the user's decision) or 16.

## 15. ✅ Grafana on the screen at every start (2026-12-26)
The user's decision: Grafana is the default for now. The live page in WebKit, installed by `port/make-kiosk.sh`, nothing
flashed. How to use it: plan, Grafana on the screen.
Verified after `reboot`: the dashboard came up by itself, clock right 14 s after the start, tiles complete after ~2 minutes;
the user's swipe scrolled to the graphs and a tap folded a section.
Note: scrolling is very slow (user), and the "Powered by" bar was left in the middle of the page while it scrolled. So the
user's idea is our own program (step 20). Upstreaming, once part of this step, is step 19. The first memory numbers were
of Grafana's error page, only the screen capture showed that: look at the picture before measuring.
`make-kiosk.sh` ran on a card that already had the packages; a fresh card was not tried.
Next: step 20 or 17 (the user picks), 18 any time.

## 20. ✅ Our own program instead of the browser (2026-12-26)
`dash/`: draws the Grafana dashboard's panels itself, on four pages swiped sideways. Nothing flashed. How to use it: plan, The dashboard.
Verified, browser (step 15) and ours, both measured with the same synthetic swipe: the picture moves after 4.6 s / 0.03 s, stands still
after 15 s / 0.7 s; CPU 37% / 6%; memory in use 296 / 81 MB; start to complete picture 1.5-2.5 min / 16 s after `reboot`. The tiles gave
the same values as Grafana's page in Firefox at the same moment (one Wi-Fi signal 1 dBm apart). Cut off from Grafana: red
warning, and current again within seconds after. The user swiped: "much better".
Note: no service had to change, Grafana answers everything in one request (~1 s). Titles, queries, colours and words come from the
dashboard, so there is no second copy to keep right. Checking the restart markers over 14 days showed the lines falling apart
into dots, which 24 hours never would: a line now breaks only where readings are missing, as in Grafana.
Not tried: `dash/install.sh` on a fresh card, and `make-kiosk.sh` bringing the browser back after its change here.
Next: step 18, or 16.

## 22. ✅ A home screen with settings (2026-12-26)
The user missed a desktop. Agreed: our own home screen in `dash/`, no X. Tiles for Dashboard and Settings, brightness and which way up
in Settings; it still starts with the dashboard. How to use it: plan, The dashboard.
Verified on the tablet with synthetic touches, screen and files read back: header, tiles, Home and Back keys, swipe, brightness from 4 to
80, sliding off a button does nothing, turning to wide and back, both settings kept after a restart of the program.
The user then used it by hand: brightness to the top, connector up and back down ("seems fine").
Not tried: a restart of the whole tablet, connector left (only in the tests on the PC).
Note: the synthetic touches found two mistakes. When the finger went up during a redraw, its last moves were lost (the slider stopped short,
sliding off a button still pressed it). And the kernel reports only coordinates that changed, so the first tap after a start could
land elsewhere: the program now asks for the last place first. A move of the slider took 52 ms, now 25: the round corners of a card went
through the slow rasterizer with the whole card (30 ms), found by timing each piece on the tablet after a wrong guess.
Next: step 23, updating over Wi-Fi.

## 17. Dropped: a dashboard made for this screen (2026-12-26)
Step 20 made it pointless: our program lays the same panels out for 1024x600.

## 23. ✅ Update over Wi-Fi (2026-12-26)
`dash/install.sh --wifi` and `port/tabsh --wifi --kexec IMAGE`, both through the new host `tab-wifi` in `port/ssh_config`. Nothing flashed.
Verified with the USB cable out: a changed program put on (same sha256), three kexecs with build #28, each back after 22-24 s with another
`boot_id`, screen read back with the complete dashboard. Then over USB: changed program and back, kexec back after 18 s.
Note: with the cable out the tablet switched off twice, first during a kexec, then while the screen was copied over Wi-Fi. The lab supply was
still limited to 1.2 A from the cold start test. At 2 A the same kexec and more load ran without trouble; full load peaks at 1.20 A. With the
cable in, the PC supplied part of it, so the test with the cable in had passed. The first explanation (the USB disconnect without a cable) was
wrong: that line works. What settled it: the supply showed 0 A, so off and not hung.
Not tried: a kernel without working Wi-Fi (the tool should give up after 60 s and say what to do), and a dock connector with a charger in it.
Next: step 16, or 21 when the converter is here.

## 18. Dropped: does it run for days (2026-12-26)
Not a step (user): a usual check after some time, nothing waits for it and it isn't brought up as the next thing. What to look at: plan, The dashboard.

## 24. ✅ System screen: what the tablet says about itself (2026-12-26)
A third tile on the home screen, two pages: Live and About. Nothing flashed. How it works: plan, The dashboard.
Verified on the tablet with synthetic touches and pictures of the screen: tile, both pages with real values, swiping stops at the last page,
Home, and the dashboard still on the page it was left at. Signal compared with a scan (-46 to -48 and -46 dBm). While open ~15% CPU;
closed, between two answers from Grafana, under 1%. The program grew from 37 to 74 MB in
6 minutes of use. Not a leak in the new screen: 6900 rounds of reading and drawing on the PC (almost 4 hours of it open) left the memory in use
the same. Go keeps up to as much again as is in use, so about 85 MB is the expected end. After 58 minutes on the tablet: 62 MB, 78 at the most.
Note: signal strength had been promised before it was read, and the usual commands don't give it; found by trying them before writing
the page. The Wi-Fi chip answers when asked directly, so no kernel change. With the USB cable in, the power shown is only the part the PC doesn't
supply, the card says so. The touches had been scripted anew in each step: now `dash/touch.py`.
Not tried: wide on the tablet (only pictures on the PC), the power card without the USB cable, `touch.py` in other directions than 270.
Next: step 25.

## 25. ✅ Kernel log and touch test (2026-12-26)
The log is the System screen's third page. Drawing got a tile of its own, Touch, since System's pages are swiped. Nothing flashed. How they work:
plan, The dashboard.
Verified on the tablet (upright) with messages written to `/dev/kmsg` and synthetic touches: level 6 in white, level 3 in red, one that came while the
page was open showed up, an IP address in them became "…". Two swipes drew their lines at the height and between the ends they were sent to;
Clear emptied the place, a tap on the header left it, and the dashboard still worked. System screen open: 18-23% CPU (one core), memory 69 MB
a few minutes after the start.
Note: the kernel's first line names who built it on which computer, so `user@host` is hidden too, not only addresses.
The user then drew with a finger: "seems fine".
Not tried: wide on the tablet (only the tests and pictures on the PC).
Next: step 16, or 21 when the converter is here.

## 16. ✅ Real display driver (2026-12-26)
Linux sets up and switches the panel itself: Exynos DRM plus our panel driver (`port/0004-*.patch`, replaces the backlight-only one) and a fix
for the picture's path (`port/0005-*.patch`). Build #29 is flashed (user's OK). How to use it: plan, Screen.
Verified on build #29, started by kexec from #28 and then from itself (copy: `~/firmware/p1-linux/out/p1-build29-step16.img`). Off: panel supply,
image chip and display clock all off, ~0.35 A less than with only the backlight off. On after ~0.3 s, the chip's registers (both banks) the same as
the bootloader's, also after the second kexec. The user saw the usual dashboard, then the screen go dark and come back with it.
Note: first try worked, because the live registers were read first: they gave timing, clock and chip settings, and showed what the board file
doesn't, that the bootloader sends the picture through the mDNIe. `simple-framebuffer` had to go: the Exynos driver doesn't take over from it, and the
new screen would have become `/dev/fb1`. `shim.S` now switches the display clock on, a kernel that shut down cleanly leaves it off.
After the flash it started from the bootloader by itself: chip settings the same, dashboard complete after 17 s.
Not tried: a start after the power was off, an image older than #29 by kexec from #29.
Next: step 21 when the converter is here. 19 waits for the user's decision; the rest is in the backlog.

## 26. ✅ Dark at night, restart and switch off (2026-12-26)
Two new cards in Settings, from the backlog while the converter is on its way. Nothing flashed. How they work: plan, The dashboard.
Verified on the tablet (upright) with synthetic touches: hours set by tapping, dark a minute after the last touch, a tap on the header while dark
only woke it and didn't open the home screen; on by itself when the night ended; ended while dark, the program leaves the panel on. "Really switch
off?" goes away after 5 s. Restart: card unmounted cleanly, back after ~24 s, the hours kept. Left switched off, 23:00 to 07:00: the user switches
the tablet off at night until the converter is here.
Note: `fb0/blank` says off after a start although the panel is on, the kernel begins with that value: `dpms` tells the truth.
Not tried: Switch off (someone has to be there to switch it on again), a real finger while the panel is off, wide on the tablet.
Next: step 21 when the converter is here. 19 waits for the user's decision; the rest is in the backlog.

## 19. Dropped: sending the port upstream (2026-12-26)
The user's decision: the port was made with AI and people there mostly don't want that. postmarketOS forbids it; the Linux kernel allows it
with an `Assisted-by:` line and a person who signs off and answers for the code. Instead this repository gets public.
Next: step 21 when the converter is here; the rest is in the backlog.

## 27. ✅ Light behind the keys (2026-12-26)
From the backlog, picked by the user. Own small driver (`port/0006-touch-key-light.patch`), switched by `dash/`. Build #30 is flashed (user's OK,
copy `~/firmware/p1-linux/out/p1-build30-step27.img`). How it works: plan, Light behind the keys.
Verified: the user saw the keys light up (build #30 by kexec). Read back on the tablet with synthetic taps: on at the tap, off about 10 s later, the
same after the flash; with a night set for the test, panel and light dark after a minute and both back at a tap. Dashboard complete 14 s after the start.
Note: the backlog had it as a plain pin. It isn't: Samsung's code sends counted pulses, so mainline's `leds-gpio` wouldn't do. For the test of the
dark, nobody may touch the tablet for a minute: the first run was spoiled by a touch that wasn't the script's, found by logging the touch events.
Not tried: the dimmer level by eye.
Next: step 28 (camera), or 21 when the converter is here.

## 28. ✅ Front camera: does it answer? (2026-12-26)
It does. The step "Camera" was split into 28 to 31 first, the back camera went to the backlog. Nothing flashed: test kernels #31 and #32 by kexec,
then back to the flashed #30. The device tree has the camera now (not in #30), without a driver for it. Values and order: plan, Front camera.
Verified: API version 0x0001 and revision 0x0107, six times out of six, each after off and on again. With power and clock on but the front chip in
reset nobody is at 0x3c, so it isn't the back camera that answers. All camera supplies off afterwards, dashboard running.
Note: "nothing at 0x3c while it is off" alone proves nothing, the whole bus is dead without LDO11; that's why the check in reset was added.
Read by a small driver in `drivers/misc`, one on/read/off per read of a file in sysfs; taken out again, not in the repository.
Not tried: the clean build without the test driver was built, not started.
Next: step 29 (the driver), or 21 when the converter is here.

## 29. ✅ Front camera: driver (2026-12-26)
Mainline's old `s5k6aa.c` runs on 6.18 (`port/0007-*.patch`) and is linked to FIMC.0. Nothing flashed: test kernels #34 and #35 by kexec, #35 is
kept as `~/firmware/p1-linux/out/p1-build35-step29.img`. How to use it: plan, Front camera.
Verified: `media-ctl -p` shows the sensor linked to FIMC.0 and `/dev/video1`; no errors in `dmesg`; camera switched on, set up and off again 25 times
without an error at 378 kHz, its supplies off afterwards. Dashboard complete 14 s after the start, screen off and on, synthetic taps: as before.
Note: probing alone had looked perfect; `media-ctl -p`, only meant to show the links, brought out a warning in mainline's FIMC driver
(`port/0008-*.patch`). Changed in the old driver besides the porting: a failed setup switches the camera off again, an error
in the preview settings is no longer overwritten by the next write, smallest and largest height were swapped. MIPI and its fourth supply are left out.
Not tried: a picture, or any streaming at all (that's step 30); a start of this kernel from the bootloader.
Next: step 30 (first picture), or 21 when the converter is here.

## 30. ✅ Front camera: first picture (2026-12-26)
It takes pictures, 640x480. The camera interface (FIMC) had no power: own small driver, `port/0009-*.patch`. Nothing flashed: test kernels #36 and
#37 by kexec, #37 is kept as `~/firmware/p1-linux/out/p1-build37-step30.img`. How to take a picture: plan, Front camera.
Verified: the chip's test pattern shows the eight right colours in the right order; the user looked at a photo of themselves and said it is correct
(right way up, colours, not mirrored). 100 pictures in a row, all different, no error, 14.6 a second; 10 times on and off; camera supplies
and FIMC's power off afterwards; dashboard complete 14 s after the start.
Note: two things looked like "no picture". "Broken pipe": the formats have to be set by hand first, not a fault. Then no interrupts at all: the
step's list (polarities, pixel clock) would have been the wrong place, the data pins were moving and every FIMC register read 0. Setting the power
bit by hand from Python gave a picture before any driver was written. #36 had wrong register offsets; the kernel refused the access.
Samsung's own chip settings weren't needed.
Not tried: other sizes, more than 15 pictures a second, a start of this kernel from the bootloader, poor light.
Next: step 31 (camera app), or 21 when the converter is here.

## 31. ✅ Camera app in `dash/` (2026-12-26)
A tile on the home screen: live picture, a button that saves a photo in 1280x960. Decided by the user before starting: pictures only on the SD card, nothing but
the app switches the camera on. How it works: plan, The dashboard on the screen. Tested with kernel #38 by kexec, then flashed
(user's OK, `~/firmware/p1-linux/out/p1-build38-step31.img`): it starts by itself, dashboard complete after 14.5 s, camera works. The first flash broke off, see plan.
Verified: the user looked at the live picture (tall) and at a photo on the PC, both right. Wide by numbers: live picture and photo each match a picture straight
from the chip, turned as expected (correlation 1.00). 14 pictures a second, ~0% CPU for `dash`. Camera power off after leaving, after leaving within 0 to 1.5 s, in
the middle of a photo (it was still saved) and after `kill -9`; no warnings in `dmesg`.
Note: the first try said "starting: invalid argument". Two mistakes in the drivers: binning on for all slow rates (`port/0007`, ours now), and FIMC staying busy
after a refused start (`port/0010`). The second one hid the first: a list of modes tried one after the other looked as if none worked, and before that, with the
errors filtered out of the output, as if all did. The live picture was a quarter turn off, which only the user's eye could tell.
It closes by itself after two minutes without a touch.
Not tried: the closing at night with the camera open, poor light.
Next: step 21, when the converter is here.

## 32. ✅ Light sensor: brightness follows the room (2026-12-26)
A switch "Automatic" on the Brightness card in Settings, off until switched on. The user asked for the way phones do it: the slider goes on working, moves by
itself, and moving it teaches the tablet. Sensor and mainline driver: plan, Hardware; how it behaves: plan, The dashboard on the screen. Tested with kernel #39 by
kexec, then flashed (user's OK, `~/firmware/p1-linux/out/p1-build39-step32.img`): it starts by itself, dashboard complete after 14.5 s, sensor and camera work.
Verified: raw 215 in the evening with the room light, 0 covered and in the dark, 1800 at the most with a phone torch; half and double measuring time give half and double. With made-up
values: up after ~2.5 s, down after ~5.5 s, gradually; 2 s of shadow change nothing; what the slider taught was there after a restart; the panel stays dark at night;
switched off, the light changes nothing and the slider works as before. No errors in `dmesg`. The user tried it in the evening: "seems fine".
Note: Samsung's pins and address were right at once. Ten equal readings looked like a stuck value; the measuring time showed they weren't.
It may stay unused: the user is no fan of automatic brightness.
Not tried: daylight; the new `dash` on an older kernel, where Settings should have no switch.
Next: step 21, when the converter is here.

## 33. ✅ Sound: the speakers (2026-12-26)
Both speakers play. Own small sound card driver (`port/0011-*.patch`), and longer pauses for the sound chip's power (`port/0012-*.patch`). Tested with
kernels #40 to #42 by kexec, then #42 flashed (user's OK, `~/firmware/p1-linux/out/p1-build42-step33.img`): it starts by itself, dashboard complete after 16 s, sound card and settings there. How to use it: plan, Sound.
Verified: the user heard both, clearly from different places; 5 s files take 5.1 s at 44.1 and 48 kHz (5.5 s when the chip has to start first); no errors in `dmesg`; the chip is off
again 5 s after the last sound, and came back each time; the settings are there after a restart; dashboard complete 15 s after the start.
Note: the first kernel had a sound card and every register access failed. Measured by switching the chip's power pin by hand: after less than 125 ms off it often never
answers again, and it needs up to 15 ms to start; mainline allowed 36 and 3. Then everything played well and the chip never went off again, which only a look at its
state after playing showed: two routes in mainline that lead into each other.
Not tried: which speaker is left (the user couldn't tell, not even with noise bursts), Samsung's full volume, its equaliser.
Next: step 34 or any other; 21 when the converter is here.

## 35. ✅ Motion sensor: the screen turns by itself (2026-12-27)
A switch on the "Which way up" card in Settings, off until switched on. Taken before 34, the user's choice. Sensor: plan, Hardware; how it behaves: plan, The dashboard on the
screen. Tested with kernel #44 by kexec, then flashed (user's OK,
`~/firmware/p1-linux/out/p1-build44-step35.img`): it starts by itself, dashboard complete after 18.5 s (Wi-Fi was late), motion and light sensor, sound card and camera are there.
Verified: the user turned it through all four sides, the picture followed each time. Recorded meanwhile: 0.9 to 1.1 g on the right axis on all four sides; the picture stayed
when the tablet lay flat. With made-up values: 3 s from turning to the complete picture. A tilt of 0.6 s changes nothing (program's test, not tried by hand).
Note: mainline's driver knew the chip at once, but its scale was wrong (`port/0013-*.patch`); one reading lying flat showed it. How the chip sits in the tablet came from one
reading, held tall with the connector down. A restart of `dash` took 6 s with no dashboard, too long for this, so it now hands Grafana's last answer over.
Not tried: turning in the dark, with a finger on the screen, and with Touch or Camera open.
Next: step 34 or any other; 21 when the converter is here.

## 37. ✅ Bluetooth (2026-12-27)
Taken before 34, the user's choice. No patch needed: device tree, config and Samsung's firmware file. Tested with kernels #45 and #46 by kexec, then #46 flashed (user's OK,
`~/firmware/p1-linux/out/p1-build46-step37.img`): it starts by itself, dashboard complete after 15.9 s, Bluetooth, motion and light sensor, sound card and camera are there. How to use it: plan, Bluetooth.
Verified: the tablet found the user's phone in every scan while its pairing screen was open, and the phone found the tablet. Wi-Fi lost no ping while Bluetooth went off and on 6 times and while
its part of the chip lost its reset 3 times; dashboard complete 15.9 s after the start.
**Only half true: "Wi-Fi works meanwhile".** It stays connected, but nearly stops during a scan (numbers in the plan).
Note: the first scans found nothing and it looked like a deaf radio. The phone wasn't visible, and the PC, taken for comparison, hears nothing itself. The phone finding the tablet settled it.
Trying another way of sharing the antenna crashed the Wi-Fi firmware, and it couldn't come back: its files were only in the initramfs. Now on the card too.
Not tried: pairing, a connection, sound over Bluetooth. After the flash a scan ran but no visible phone was near, so finding one was only seen after a kexec.
Next: step 34 or 36; 21 when the converter is here.

## 38. ✅ Restarts by itself, and says why (2026-12-27)
Not from the list: the user asked about self-diagnostics while waiting for the converter. Watchdog, restart after a crash, saved logs, "Last restart" on the System
screen. Nothing flashed, kernel #46 had all it needs. How it works: plan, Crashes and hangs.
Verified on the tablet: a normal restart and a kexec are "On purpose"; a kernel crash made on purpose was back in 27 s as "Crash", with the panic in the saved log; with the
watchdog's program stopped it restarted by itself, back in 49 s, as "Froze". About shows it. Under full load with 160 MB written to the card (~25 s) no false restart.
Note: the kernel already restarted after a panic, but only after 120 s; a hang would have stayed.
Not tried: "Power was off" (the log was gone after a cold start, but the script wasn't there yet), a real hang of the kernel, a long time under load. Step 21's tests will show the first and the last.
Next: step 34 or 36; 21 when the converter is here.

## 39. ✅ The screen goes off by itself (2026-12-27)
Not from the list: the user wanted it as phones have it. "Screen off" in Settings, 30 s to 30 min or Never; 2 minutes until changed. How it behaves: plan, The dashboard on the screen.
Only `dash/` changed, nothing flashed.
Verified on the tablet, with simulated touches: set to 30 s it was on after 20 s and off after 36 s, set to 2 min it went off too; the touch that woke it didn't press the button under it;
the Home key wakes it; the System screen was still there after waking, and the program's load fell from 18% to 5% in the dark; from the Camera screen the camera was off too. The setting is in its file.
Note: the first camera test tested nothing: the screen was already dark, so the first tap only woke it. The screenshots showed it.
Not tried: a real finger, "Never", the night's times together with this.
Next: step 34 or 36; 21 when the converter is here.

## 40. ✅ Wi-Fi in Settings (2026-12-27)
From the backlog, the user's choice while waiting for the converter. A card in Settings opens the list of networks; join, forget, a keyboard for the password. How it behaves: plan, The
dashboard on the screen. Only `dash/` changed, nothing flashed.
Verified on the tablet: a wrong password for the home network (simulated touches) was back on the old connection in ~5 s, the saved file unchanged, what was typed still there; then the user typed
the right one by hand: connected, the old entry replaced, the same key in the file, SSH over Wi-Fi works. Back goes from the keyboard to the list to Settings, Home goes home.
Note: a screenshot after going back showed the red "Wrong password?" still above the list, where it would have stayed for good; no test had looked for that.
Not tried on the tablet, only against a made-up `wpa_supplicant` in the tests: forgetting a network, changing to another one, an open one. The wide layout only as pictures on the PC.
Next: step 34 or 36; 21 when the converter is here.

## 41. ✅ The system on the internal storage (2026-12-28)
Not from the backlog: the user got a 32 GB SD card, the system moved to it from the 1 GB one, then to the eMMC (user's decision, Android's data erased). `port/init` starts from the card if
it is in, else from the eMMC. How: plan, Alpine. Kernel #47 flashed (user's OK).
Verified: every file, owner and permission compared after both copies (only `fstab` and the running log differ); by kexec with the card and with its label hidden; after the flash from the card,
then with the card out: Alpine from `mmcblk0p1`, Wi-Fi, the dashboard's program running, no storage errors. In `dash/` the System screen says Storage instead of SD card.
Not tried: the RAM shell with this `init` (neither label there). The eMMC doesn't report its wear.
Next: step 34 or 36; 21 when the converter is here.
