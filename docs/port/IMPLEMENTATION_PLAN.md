# Mainline Linux on the GT-P1000: plan and reference

The goal and the rules are in `CLAUDE.md`, the order of work in [CHECKLIST.md](CHECKLIST.md). This file is what
a session needs to know to do a step. Update it with what each step taught. Chips, their mainline
drivers and the dock pins: [../port-map.md](../port-map.md).

## Approach
- Start from the sister phone (Galaxy S, `s5pv210-aries.dtsi`), take every pin, address and voltage from
  Samsung's own kernel for this tablet (`mach-p1.c`, `gpio-p1.h`), never from aries unchecked.
- Only the KERNEL partition is written. Describe only the hardware a step needs.
- Test kernels run from RAM (kexec). The system is on the eMMC since 2026-12-28 (Alpine, below).

## Switch it on
1. Supply **4.2 V, never above**, limit **2 A** (at 1.2 A it switches off under load), output off. Leads straight onto the
   red (+) and black (−) wires, **no breadboard** (it lost 0.5 V and the
   tablet shut down at "3%"). White wire (NTC) stays open, it runs without.
2. Output on, hold Power. It should show 100%.
3. USB cable to the PC. `adb devices` must list it (USB-Debugging is on).
   Board voltage: `adb shell cat /sys/class/power_supply/battery/batt_vol`,
   was ~4172 (mV) with USB and supply together. Much above 4250: pull USB.
4. Download mode (to flash; not needed to try a kernel): tablet off, Vol Down + Power. Leave it: hold Power ~10 s.
5. With our kernel, no adb: `port/tabsh 'uname -a'` (USB 0525:a4aa, build #9: a4a7). `/dev/ttyACM0` on this PC is
   another device, `tabsh` finds the right port by itself.

## Download mode with the buttons: use a port that doesn't offer charging
Off (hold Power ~10 s), then Vol Down + Power: the PC sees 04e8:6601. It depends on the hub (2026-12-26):

| Hub | Tablet detects (FSA9480 dev1) | Download mode |
|---|---|---|
| Genesys USB 2, usb 7-1, where the mouse is | 0x04, normal port | every time, 6 of 6 |
| Genesys, usb 3-2 (05e3:0610), with a USB-C adapter | 0x04 | works, flashed #29 there |
| Realtek, usb 3-1, with the keyboard | 0x20, port that offers charging | never |

So Sbl.bin most likely takes a charging port for a wall charger and ignores USB (the detection is measured, that part isn't).
**Check any other port first**, with Linux running and the cable in it: `ssh -F port/ssh_config tab-wifi 'p1regs i2c 4 25 a 1'`, 04 is good.
The way back to stock works without Android. **Since 2026-12-28 Android's /data and internal SD partitions are gone** (eMMC erased): the stock kernel can still be flashed, whether Android then starts was not tried.

Flash ours:
`~/firmware/heimdall-src/new/build/bin/heimdall flash --KERNEL ~/firmware/p1-linux/out/p1-test.img`

**Back to stock Android**, same way with the stock kernel:
`~/firmware/heimdall-src/new/build/bin/heimdall flash --KERNEL <zImage>`
(stock one: `bojj2-dtmjj4-ia/unpacked/x-P1000BOJJ2-REV03-ALL-CL618963/zImage`).
**Not Ubuntu's Heimdall 2.0.2**: it hangs at 0% on this bootloader (twice)
and leaves the "phone ! PC" screen, from which a retry works. Ours is 2.0.2
plus `docs/patches/heimdall-2.0.2-no-empty-transfers.patch`.
If a flash breaks off (2026-12-26, hub 3-2 lost all its devices for a moment): more tries end with "Protocol initialisation failed", also after the tablet
was gone from USB for 3 s. Switch it off, then Vol Down + Power: it shows "phone ! PC" instead of the usual picture, and the flash works from there.
After the flash's reboot, replug USB or adb doesn't see the tablet.
Not checked: Wi-Fi/sound/camera on the BOJJ2 kernel. Never flash the bootloader.

## Our kernel (`port/`, build with `port/build.sh`, ~1 min, flashes nothing)
Linux 6.18.71 + BusyBox, runs from RAM and hands over to Alpine on an SD card or the eMMC (Alpine, below). Sources, toolchain,
output in `~/firmware/p1-linux/`. `shim.S` runs first: turns MMU and caches
off, paints four bands and points the display at 0x5f000000, where Linux's early console writes until the display
driver starts (~2 s, see Screen). build.sh applies the patches only to a clean tree: after
changing a patch, reverse the old one there first.

**Try a kernel without flashing**: `port/tabsh --kexec ~/firmware/p1-linux/out/p1-test.img`, back in ~13 s, with Alpine ~22 s.
Over Wi-Fi, without the cable: `port/tabsh --wifi --kexec IMAGE`, back in ~23 s; it waits for SSH with another `boot_id`. A kernel without
working Wi-Fi can't be reached that way: power off and on, or the cable.
It sends the image over USB and `/bin/p1kexec` starts it at 0x32000000, like the bootloader does.
The new kernel is only in RAM: `reboot -f` or a power cycle brings the flashed one back. So keep a known-good
one flashed, and a kernel that hangs costs a power cycle.
Flashed now: build #47 (2026-12-28, starts from the eMMC too), a copy is `~/firmware/p1-linux/out/p1-build47-internal.img`; before it #46 (`p1-build46-step37.img`, knows only the SD card); the one before is
`p1-build44-step35.img` (`p1-test.img` changes with every build). Check which one runs: `port/tabsh 'uname -v'`.
From #29 on, don't kexec an image older than #29: the display clock is off then, and the old `shim.S` writes to
the display controller without switching it on (would probably hang, not tried).

`port/tabsh --put FILE DEST` copies a file to the tablet (3 MB in 0.9 s, checked by sha256). To run something
after the shell answers, end with `& true`, not `&` alone: `port/tabsh '(sleep 1; reboot -f) & true'`. In Alpine use `reboot`, not `reboot -f`: it unmounts the card first.

**SSH over the same cable**, in Alpine and in the RAM shell: `ssh -F port/ssh_config tab`.
The tablet is 172.16.42.1 and gives the PC 172.16.42.2 by DHCP, without router or DNS, so nothing is set up on
the PC. Key login only. Copy a file: `ssh -F port/ssh_config tab 'cat > /tmp/x' < x` (no scp or sftp on the tablet).
- The programs are Alpine packages (dropbear, `busybox-extras` for udhcpd), fetched by `port/fetch-ssh.sh`, once.
  Alpine's `busybox-static` has no udhcpd.
- Login key, host key and `known_hosts` are in `~/firmware/p1-linux/ssh/`, not in git, and **the image contains
  the host's private key**. If the host key is lost: make a new one with
  the Docker line in `README.md`, Build (dropbear's format; made and compared 2026-12-26, not started with), then a new image and `known_hosts`.
- The PC's ModemManager holds the serial port for ~25 s after each start, looking for a modem. `tabsh` waits for
  it; `--kexec` checks over SSH first. SSH works during that time.

**Alpine** (`port/make-alpine.sh`, `port/alpine-install.sh`): ext4, on the eMMC (label `tabinternal`, `mmcblk0p1`) and on the 32 GB SD card (label `tabroot`). The initramfs
waits up to 3 s for `tabroot`, then takes `tabinternal`, and starts `/sbin/init` from it; neither: the RAM shell. **The card wins if it is in the slot**, so
**the way out of a broken Alpine is to put the card in**. Left in, new settings and photos go to the card. The card is a copy of 2026-12-28, nothing updates it.
- The label is also in each one's own `/etc/fstab`: after copying a system, change it there.
- `make-alpine.sh` only makes SD cards. It needs the RAM shell or Alpine on the eMMC running (the second not tried; until 2026-12-28 it would have erased the card and then failed on the missing host key).
- To the eMMC (done 2026-12-28 from Alpine on the card): `blkdiscard -f /dev/mmcblk0` (4 s; 157 places read back empty), one partition from sector 8192, `mkfs.ext4 -L tabinternal`, tar from a bind mount of `/`.
- Install a package: `apk add NAME` over Wi-Fi. Without Wi-Fi, through the PC:
  `ssh -F port/ssh_config -R 8080:dl-cdn.alpinelinux.org:80 tab 'http_proxy=http://127.0.0.1:8080 apk add NAME'`.
  Its `/etc/apk/repositories` says http for this; packages are signed.
- New card, a fresh system: start the tablet without a card (Alpine on the eMMC comes up), put the new one in, `port/make-alpine.sh --erase-sd`. It erases the card in
  the slot and refuses anything that isn't an SD card. Changes made by hand in Alpine are not in the script.
- **Move to another card with everything kept** (done 2026-12-28, 1 GB to 32 GB): in Alpine `mount --bind / /run/cardcopy` and tar that to the PC over SSH; swap the
  cards with the tablet off; from the RAM shell (now that the eMMC has a system, Alpine comes up instead and has `mkfs.ext4` itself) partition as in `alpine-install.sh`, format with `mke2fs` and its libraries out of the archive (chroot; needs `libgcc_s` too),
  label `tabroot`, unpack with `--numeric-owner`. All files compared by checksum. The archive is in `~/firmware/p1-linux/card-backup/` (has the Wi-Fi password and SSH keys: never in git).
- Alpine has its own copies of `p1kexec` and `p1regs` in `/bin`, made at install time: `--put` newer ones there.
- To test a start without the card while it is in: `tune2fs -L hidden /dev/mmcblk2p1`, kexec, then `tabroot` again. For the RAM shell hide `tabinternal` too and set it back
  from there (in a chroot, with `/dev` and `/proc` mounted).

**Wi-Fi**: `ssh -t -F port/ssh_config tab wifi-join` asks for the network and password (2.4 GHz only with this firmware) and
stores them in Alpine (without a PC: Settings on the tablet, below); from then on it joins at every start. `wpa_supplicant` is an OpenRC service, `udhcpc` runs from
`/etc/inittab`. SSH works over Wi-Fi too (key only): `ssh -F port/ssh_config tab-wifi`. Its address, 192.168.0.75, is reserved in the router
(Einstellungen, LAN, Statisches DHCP; 2026-12-26) for the MAC address below, and written in `port/ssh_config`. The RAM shell has `wlan0` but nothing to join a network with.
- Firmware and NVRAM are in `~/firmware/p1-linux/wifi/` and **in the image**, because the driver is built in and asks for them
  before the SD card is there. Firmware: `brcmfmac4329-sdio.bin` from linux-firmware (4.220.48). NVRAM: Samsung's
  `nvram_net.txt`, the one for board R1.2 (the `_lna`/`_nolna` ones are for R0.4).
- Signal and rate: `iw link`, `station get` and `wpa_cli signal_poll` don't have them with this old firmware (the driver only asks for the signal
  after statistics the firmware doesn't send). Asked directly it answers: `iw dev wlan0 vendor recv 0x001018 0x1 -` with the command
  on stdin, 127 signal in dBm, 12 rate in 0.5 Mbit/s (`chipAsks` in `dash/monitor.go`; a scan gave the same signal within 2 dBm).
- MAC address: 00:90:4c:c5:34:23, the placeholder in Samsung's NVRAM file. The real one is in EFS, not read.

- **If the Wi-Fi chip's firmware crashes** ("Firmware has halted or crashed", seen once, step 37), the driver loads it again from `/lib/firmware/brcm` in Alpine: the files
  have to be there too (since 2026-12-27; `alpine-install.sh` copies them, not tried on a new card). By hand, over the cable: write `eb300000.mmc` to `unbind`, then `bind`, in
  `/sys/bus/platform/drivers/s3c-sdhci/`. Then `pkill -x udhcpc`: it holds on to the old `wlan0` and never gets an address, inittab starts it again. The crash's own recovery with the files there wasn't seen.

**Bluetooth** (needs kernel #46): mainline's `hci_bcm` on UART0. Classic Bluetooth 2.1 only, no Low Energy, so such devices never show up. It is off until switched on.
- On and scan (`bluez-btmgmt`, installed on the card by hand): `btmgmt power on </dev/null`, `timeout 12 btmgmt find -b </dev/null`. Be found: `btmgmt name NAME`, `connectable on`, `discov on`.
  Without a terminal give it `</dev/null` and a `timeout`: it can hang. Raw traffic: `btmon` (`bluez-btmon`).
- A phone is only visible while its "Pair new device" screen is open. The dev PC is no use for a test: its Bluetooth heard nothing at all in 20 s, not even other devices.
- **During a scan (10 s) Wi-Fi nearly stops**: 69-82% of pings lost, 0 to 3 pages fetched where there are ~31 in 5 s without. Fine again right after. Off and on without a scan: nothing lost.
- **Don't write the Wi-Fi firmware's `btc_mode`** (how the two share the antenna, 1 now): its firmware crashed a few seconds after the first try, a write of the 1 it already had.
  Seen once; the same load without the write didn't crash it. Reading is fine.
- `power off` leaves the chip's reset released, it only sleeps. Really off: `echo serial0-0 > /sys/bus/serial/drivers/hci_uart_bcm/unbind`.
- Firmware: `BCM4329B1.hcd`, in the image and on the card like Wi-Fi's; build 0590 when it's loaded, 0000 without. Address 43:29:B1:00:00:00 is the chip's placeholder, not a real one.

**The dashboard on the screen** (`dash/`): `dash/build.sh` (tests, then builds in Docker), `dash/install.sh [--wifi] [URL]` (puts it on the
tablet and into `/etc/inittab`). A Go program that draws to `/dev/fb0` and reads the touchscreen itself. Four pages, swiped sideways.
- It asks Grafana, without login, for the dashboard (`/api/dashboards/uid/desk`) and sends all its queries in one request
  (`/api/ds/query`) every minute. It fills in `${room:json}` itself: Grafana's server doesn't, only its page does.
- It starts with the dashboard. A tap on the header, or the Home or Back key below the screen: the home screen, with tiles for
  Dashboard, Settings, System, Touch, Camera and Remote. A new app: `apps` in `dash/screens.go`, and its drawing and touches in the loop in `main.go`; one with
  several pages to swipe: `swiped`.
- System: Live (power, processor, memory, Wi-Fi, the last 5 minutes), About and Log. `monitor.go` reads the values every 2 s all the time and draws
  only while the screen is open (~20% CPU then). `system.go` draws; `dash-pc -png` shows it with made-up values. No network name or addresses
  on it, the user films it. Left out because they mean nothing here: battery percent and temperature. No sensor reports the processor's.
- Log (`kernel.go`): the kernel's latest messages from `/dev/kmsg`, errors in red. MAC and IP addresses, what follows "ssid" and `user@host` become "…"
  (`private`). Redrawn only when there is a new one. Try it: `echo "<3>text" > /dev/kmsg` on the tablet, 3 is an error.
- Remote (`remote.go`): something else shows its values or its picture here, over Wi-Fi or the USB cable. It listens (TCP 21930, no password: home network only) while the
  screen is open, to one sender at a time; what goes over the wire is at the top of `remote.go`. Two kinds:
  - **The piano** (`piano.go`, read only): the values of `../esp32-piano` as JSON, in a layout of its own, redrawn part by part. The way: piano, USB cable, its
    bridge on the PC, UDP 21931, `dash/remote/piano.c`, tablet. The byte format is the piano's (`main/ui_wire.h` there, compiled by path, so its checkout
    must match its firmware and have that file). The cable is used while it is plugged in, else Wi-Fi, and
    it changes over by itself. From the PC to the screen: ~16 ms by cable, ~28 over Wi-Fi, where pauses of 100-300 ms remain (ping shows them too;
    Wi-Fi power saving on or off made no difference). What moves with the beat is a small part of its own (`on` in `pianoParts`): drawing the
    whole grid and copying the whole screen took 30 ms a step. Knobs are 0-127, as on the piano.
  - **Debug** (`pianodebug.go`), Remote's second page, one swipe to the left: the piano's load, memory and key scans, its controls as they arrive, and the connection
    (updates a second, time from the PC to the screen and back, pauses, how often it was lost and why). Drawn once a second, the controls at once. Not while a picture is
    shown, whose touches go to the sender. Drawing this page takes time itself: its round trips are longer (~130 ms) than with the piano page. New values need the new sender too:
    `systemctl --user restart piano-tablet` after `install.sh`.
  - A picture (RGB565, any size to 1024), enlarged; touches go back. For anything that draws on a small screen. `piano.sh --picture` is the example: ~100 ms.
  - By itself: `dash/remote/service.sh` once on the PC, then the sender starts and stops with the piano's service (`journalctl --user -u piano-tablet`).
    Without a piano: `dash/remote/piano.sh --demo`. Not to 127.0.0.1 while the piano's tape page runs, it has the same port: 127.0.0.2.
  - The screen stays on, at night too, as long as something is shown; without a sender or a piano "Screen off" counts again. When the piano comes back it lights up.
- Touch (`scratch.go`): draws the finger's path, a dot for each report, and says where it is, in the same pixels as `dash/touch.py`.
- Camera (`photo.go` the screen, `camera.go` the hardware; needs kernel #38, with an older one it says so): live picture, mirrored like a mirror, and a button.
  A photo is 1280x960, upright for the way the tablet is set, not mirrored, `/root/photos/photo-DATE-TIME.jpg`, for root only; refused below
  50 MB free. To the PC: `dash/photos.sh [--wifi] [DIR]`. The camera has power only while this screen is open; it closes after 2 minutes without a
  touch and when the night begins. Nothing else may switch it on (user, 2026-12-26).
  FIMC writes the live picture into the screen's memory by itself (the framebuffer as a DMA buffer, a "compose" rectangle in it): 14 a second, ~0% CPU. So
  nothing may be drawn there meanwhile (`copyAround`), and `camera.stop` comes before the next screen is drawn. Tap to saved file: ~2-3 s.
- Settings keep `/etc/dash-brightness` (4-80, set again at every start), `/etc/dash-turn`, `/etc/dash-turn-auto`, `/etc/dash-night` and `/etc/dash-idle`. Turning starts the
  program again, on the same screen and page; it hands Grafana's last answer over in `/run/dash-answer`, so the dashboard is back in ~2 s (6 s without). The
  graphs on the System screen start empty again.
- Turning by itself (`motion.go`, off until switched on in Settings, needs kernel #44, with an older one there is no switch): five readings a second, only while this is on.
  It turns when the tablet has been within 30 degrees of a side for 0.8 s and is tilted at least 30 degrees up from lying flat; ~3 s until the picture is there. Not in the dark, with a finger on
  the screen, or on the Touch and Camera screens: then later. Choosing a side by hand switches it off.
  To test without turning it: mount a file over each of `in_accel_x_raw`, `_y_raw`, `_z_raw` as with the light sensor, 256 is 1 g.
- Automatic brightness (`light.go`, off until switched on in Settings, needs kernel #39, with an older one there is no switch): a curve from lux to brightness, in
  `/etc/dash-auto`: `on` or `off` and the slider's place (0-1) at 0, 10, 50, 200, 1000 and 3000 lux. Moving the slider bends the curve near the present light; delete the
  file and `pkill -x dash` to forget that. Brighter counts after 2 s, darker after 5 s, small changes not at all. The sensor is read twice a second, only while this is on.
  To test without a lamp: `echo 215 > /tmp/raw; mount --bind /tmp/raw /sys/bus/iio/devices/iio:device1/in_illuminance_raw`, write other numbers into it, `umount` it at the end.
- Screen off without a touch (`idle.go`, "Screen off" in Settings: 30 s to 30 min or Never, 2 min until changed; `/etc/dash-idle`, in seconds, 0 is never): the whole
  panel goes off at any time of the day. A touch or a key only wakes it, on the same screen; only the camera closes, to the home screen. While it is dark the System screen isn't drawn.
- Dark at night (`night.go`, off until switched on in Settings): the whole panel is off between two times, by Grafana's clock and time zone.
  A touch or a key only wakes it; after a minute without one it goes back to the dashboard and dark (with "Screen off" at 30 s: dark sooner, on the same screen). Before the first answer
  from Grafana it stays on. The file, `23:00 07:00 on`, is read only at the start: `pkill -x dash` after changing it by hand.
- Light behind the keys (`KeyLight` in `tablet.go`): on at any touch or key, off 10 s after the last one and whenever the panel is dark. Always the
  brighter of its two levels.
- Restart and Switch off in Settings ask once more; they run Alpine's `reboot` and `poweroff`, so the card is unmounted first.
  With the dock cable in, Switch off says "Unplug the cable" and does nothing (why: Hardware, Restart); pulled within 20 s, it asks "Really switch off?" by itself. The cable is seen by the
  FSA9480 (`/sys/class/extcon`), by its data lines: a charger it doesn't recognise would be missed. `poweroff` in a shell doesn't check.
- Wi-Fi (`wifi.go` talks to `wpa_supplicant`'s socket, `wifiscreen.go` is the screen; Settings, Networks): join, forget, type a password again. A network is saved only once it has
  connected; if it doesn't (wrong password: ~5 s, 25 s at the most) the old one comes back and the card's file stays as it was. Where several saved ones are in range, the one
  chosen last wins. The file is `wifi-join`'s, with the key and never the password. **`wifi-join` writes a new file with only its own network**: the others are gone after it.
  Can't do: networks that hide their name, WPA3 alone, a login with a user name, WEP. The list shows the neighbours' names (the card in Settings shows none): **no pictures of it in public**.
  It searches every 20 s while the list is open. The picture doesn't turn by itself on this screen. The tall Settings screen is full now: another card needs a second page.
- Which way up: Settings, or `/etc/dash-turn` on the tablet, 0, 90, 180 or 270, then `pkill -x dash`. 270 is tall with the dock connector
  down (in use since 2026-12-26, the user confirmed it), 0 is wide with it on the right. Without the file: 0.
  Tall pages have their own layout. On the PC: `dash-pc -turn 270 -png DIR`.
- A new or renamed panel needs a place in both `wide` and `tall` in `dash/pages.go`. Until then the log names it, or its card says "not on the dashboard".
- See the pages without the tablet: `dash/out/dash-pc -png DIR`, which also prints the values.
- Log `/tmp/dash.log`, the one before `/tmp/dash.log.1`; address `/etc/dash-url`. Restart it: `pkill -x dash`.
- Clock and time axis use Grafana's time, so it doesn't wait for `ntpd`. `dash-start` still stores the time in the PMIC's clock.
- 16 s from kernel start to a complete picture, ~6% CPU, 39 MB (the whole tablet: 81 of 572 MB). No answer for 2.5 minutes: a red
  "No answer since" at the top, the old picture stays.
- Usual check once in a while, not a step and nothing waits for it: `uptime`, `VmRSS` in `/proc/$(pidof dash)/status` (29 MB at the start, 43
  after an hour of use; since step 24 62 after an hour, 78 at the most; since step 39 92 once every screen and the camera had been open, and level there for a minute of steady use; well above 100 would be a leak), `/tmp/dash.log`, and whether the page is current. Runs since 2026-12-26 21:49 (step 27).
- After a restart of the program wait with `rm /tmp/dash.log; pkill -x dash; until grep -qs "first complete" /tmp/dash.log; do sleep 1; done`.
- To test without a finger: `dash/touch.py` (taps, swipes, pictures of the screen; it writes to `/dev/input/event0` and reads `/dev/fb0`). Wait for "first complete picture" in the
  *new* log first: right after an install the old one is still there, and touches get lost.
  If the screen is dark, the first tap or swipe only wakes it: begin with one that may be lost.
  Open a screen with `app:Remote`, not with a place noted before: the tablet turns by itself, and such a tap once opened the camera (2026-12-28). Over Wi-Fi: `--wifi`.
- To try another setting (`/etc/dash-*`): write it, `pkill -x dash`, wait 9 s, only then put the old one back, else the program reads the old one. The running
  program keeps the test value until the next `pkill`. Is the screen dark: `/sys/class/graphics/fb0/blank`, 0 is on, 4 is off.
- How long drawing takes on the tablet itself: `GOARCH=arm GOARM=7 go test -c` in the container of `dash/build.sh`, copy the file to the tablet's `/tmp`, run it with
  `-test.run xxx -test.bench .`. The PC's times say nothing: ~2 ms there was ~30 here.
- `dash/remote/piano.sh --demo` takes the Remote screen away from the real piano: `systemctl --user stop piano-tablet` first, `start` after, and ask if someone is playing.
  Someone's own taps mix with `touch.py`'s steps: a wrong page in a picture may be theirs, repeat before looking for a bug (2026-12-30).
- "not connected any more" in the sender's log and "use of closed network connection" in `/tmp/dash.log` are normal: Remote was closed. A real loss is counted on Remote's Debug page ("Lost").
- Grafana's own page for comparison, on the dev PC: headless Firefox over Marionette works, headless Brave never finishes on it.

**Grafana in a browser** (step 15, not in use since step 20, its packages are still on the card): `port/make-kiosk.sh [URL]` and a
restart bring it back; `dash/install.sh` replaces it again. `/etc/inittab` then starts
`/usr/local/bin/kiosk` at every start, and again if it ends. X on `/dev/fb0`, and `kiosk.py`, a window with nothing but WebKit.
- Another page: change `/etc/kiosk-url`, then `pkill xinit`. Log with the page's own errors: `/tmp/kiosk.log`.
- 1.5-2.5 minutes from start to a complete page, then ~27% CPU and ~280 of 572 MB with the home dashboard. Needs ~450 MB on the card.
- Grafana doesn't start without a real `LANG` ("invalid language tag: C"), its error page only says files failed to load.
- No udev, so X finds no input by itself: the touchscreen is named in `kiosk-xorg.conf`, turned by 180° like the picture.
- The clock: `ntpd` sets it over Wi-Fi, `kiosk` waits for that (up to 60 s) and stores it in the PMIC's clock.
- What is on the screen, from the PC: read `/dev/fb0` over SSH, then
  `ffmpeg -f rawvideo -pix_fmt bgr0 -s 1024x600 -i fb.raw -vf hflip,vflip -frames:v 1 shot.png`.

**The log of the previous boot** is in RAM (`ramoops`, 0x5f300000): `mount -t pstore p /tmp/ps`, then `console-ramoops-0`.
It survives a kexec, a restart and a watchdog reset, not a power cut.
**Crashes and hangs** (since step 38, `dash/install.sh` sets it up): after a kernel panic or oops the tablet restarts in 5 s (`/etc/sysctl.d/crash.conf`), when it hangs
in 30 s (BusyBox `watchdog` in `/etc/inittab`). `dash/last-start` says once per start why it started: "On purpose", "Crash", "Froze" or "Power was off".
It's on System, About; all starts are in `/var/log/starts/list` (UTC), with the kernel log of the last 5 crashes and freezes next to it.
- "Froze" means the log just stops. Holding Power and switching on at once may look the same, not tried.
- Not covered: a hang before Alpine's `default` runlevel is up, and a dashboard that stands still while the system runs on (one that ends is started again).
- An oops at every start would be a restart loop: the RAM shell has none of this. To get there: flash #46 (download mode) with no card in, it doesn't know the eMMC.
- Try it: `sync; echo c > /proc/sysrq-trigger` (crash), `kill -STOP $(pidof watchdog)` (hang). To switch the watchdog off: delete its line in `/etc/inittab`, `kill -HUP 1`, `pkill -x watchdog`.
**Trying a kernel that may hang**: put `s3c2410_wdt.tmr_atboot=1 watchdog.open_timeout=60` in `bootargs` in the DTS. If nothing
opens `/dev/watchdog` in a minute the tablet should restart into the flashed kernel (that part was never needed yet). When it's up:
`exec 3>/dev/watchdog; printf V >&3; exec 3>&-`, or it restarts too.

**It went away: hung or off?** Wait a minute, a hang ends by itself (above). Then look at the current on the lab supply before pressing anything: 0 A is off (power: check the limit), more is hung.
Switching it on again loses the log in RAM.

**Read chip registers** (only reads): `p1regs mem ADDR COUNT`, `p1regs i2c BUS CHIP REG COUNT [w]`, numbers in hex.
PMIC: `p1regs i2c 3 66 0 2f`, fuel gauge: `p1regs i2c 5 36 0 30 w`. Supplies: `/sys/kernel/debug/regulator/regulator_summary`,
clocks: `/sys/kernel/debug/clk/clk_summary`; in Alpine first `mount -t debugfs d /sys/kernel/debug`.

`port/0002-*.patch` fixes a mainline bug: after a visit to 100 MHz the memory (DMC0) was refreshed 4 times too
often, and 4 times more with each kexec. Check: `p1regs mem f0000030 1` is about 0x500 above 100 MHz.

`port/0003-*.patch` fixes another: `sdhci3` was given clock input 3, which doesn't exist (all four controllers use 2). Nobody noticed
because no mainline board uses `sdhci3`.

`port/0008-*.patch` fixes a third, in the camera driver (FIMC): `media-ctl -p` alone put a warning with a call trace into the log, once per boot.

`port/0010-*.patch` fixes a fourth, also in FIMC: when the sensor refused to start, the device answered "Resource busy" until the next boot. So on a kernel
before #38 one refused mode makes every later try fail, whatever it is.

`port/0009-*.patch` switches power domains, which mainline doesn't do on this processor. The bootloader leaves only audio, display and the
always-on part running (`p1regs mem e010c204 1`: 0x89), so camera (bit 5), video codec (1), GPU (2) and TV (4) have no power. The patch knows
only the camera one, on while FIMC is in use; another block needs its bit there and `power-domains` in the DTS.
**A block that probes without an error but whose registers all read 0 has no power.** State: `/sys/kernel/debug/pm_genpd/pm_genpd_summary`.

`port/0012-*.patch` changes two waiting times of the sound chip in mainline: 130 ms between off and on (was 36), 20 ms until the first access (was 3). With the old
ones it often doesn't answer ("Failed to write 102 = 3: -6", then an error for every register). Measured on our chip, revision D.

`port/0013-*.patch` corrects the motion sensor's scale in mainline: the table was the 14-bit BMA180's, this chip has 10 bits, so 1 g read as 0.63 m/s2.

**Interrupts after a kexec**: the old kernel leaves its GPIO interrupts on. A level one fires before its driver is there,
and Linux then switches off the line that all banks except gph share (`irq 46: nobody cared`): the device probes fine
but never reports. So `shim.S` masks them all. A device that works after a cold boot but is dead after a kexec:
look for that line in `dmesg` first.

**Screen** (since build #29): Exynos DRM with our panel driver, `port/0004-*.patch` (CMC623, LVDS, panel, backlight in one) and
`port/0005-*.patch` (the bootloader sends the picture through the processor's image enhancer, mDNIe; the driver takes the direct path).
`/dev/fb0` is as before (1024x600 BGRX, 4096 bytes a line).
- Is it on? `/sys/class/drm/card0-DPI-1/dpms`. Not `fb0/blank`: that says 4 (off) after a start although the panel is on.
- Panel off: `echo 4 > /sys/class/graphics/fb0/blank`, on: `echo 0 > ...`, back after ~0.3 s with the same picture. Programs can go on drawing.
  Saves ~0.35 A on top of the backlight's ~0.3 A at 80 (differences, USB cable in).
- While it is off the display controller has no clock: don't read its registers (`p1regs mem f8000000`), that probably hangs (not tried).
- After a kexec the screen stays dark, without the bands, until the driver starts.
- Was the chip set up right? Its registers must equal the bootloader's: `p1regs i2c 6 38 0 100 w` before and after. Second bank: write 1 to register 0
  first, and 0 afterwards (`p1regs` can't write). Samsung's `cmc623_initial_set` gives the same values.
- Timing: 1024+142+50+210 by 600+10+10+11, 54 MHz from VPLL, both syncs inverted.

**Which way up**: the user holds the tablet turned by 180°, so the console is too (`fbcon=rotate:2`). Only the console:
`/dev/fb0` and touch coordinates stay the panel's, and they match each other. A program that draws has to turn both.
To show a picture: `chvt 2`, then write 1024x600 BGRX to `/dev/fb0` (turned by 180°).

**Backlight**: `/sys/class/backlight/cmc623/`: `brightness` 0-80 (80 is the most Samsung's kernel uses on this panel), `bl_power` 4 is off,
0 is on with the old brightness. The bootloader leaves 28; from #29 on it is 28 after a kexec too, until `dash` sets its own. Off saves ~0.1 A at 28.

**Sound** (since build #42): WM8994, our card driver is `port/0011-*.patch`; aries' insists on that phone's dock, headset and modem parts. Speakers only so far.
- Once: `port/sound-setup.sh [--wifi] [VOLUME]` installs `alsa-utils`, opens the way from the player to the speakers (all closed in the chip by default) and keeps it for every start.
  Default 57 (0 dB); Samsung's kernel uses 62 and 6 dB more in the "Speaker Boost". Play: `aplay FILE.wav`.
- The chip has power only while something plays and 5 s after: `/sys/bus/i2c/devices/8-001a/power/runtime_status`. What is on: `/sys/kernel/debug/asoc/P1000/wm8994-codec/dapm/`.
- Its registers: `/sys/kernel/debug/regmap/8-001a/registers`, only while it is on. **Not `p1regs`**: that sends 8-bit register numbers, this chip has 16-bit ones, and it shows zeros.
- The driver removes four of mainline's routes for revision D (`AIF1DACDAT` and `AIF2DACDAT` lead into each other): the kernel takes the loop for a source and never switches off.
  For anything on the second interface (modem) they would have to come back.
- "Failed to request Mic1 detect IRQ" in `dmesg` is normal: the chip's interrupt isn't described.

**Light behind the keys** (since build #30, `port/0006-*.patch`): `/sys/class/leds/button-backlight/brightness`, 0 off, 1 dim, 2 bright (0.5 and 2 mA
according to Samsung's code, not measured). `dash` sets it, but only when it changes: a value written by hand stays until then.

`build.sh` prints `NOT SET` for any wanted config option that didn't survive.

## Hardware: what is known
- **Board revision 18 (0x12)**, from the stock log. `gpio-p1.h` defines several pins two or three times,
  per revision (touch, Wi-Fi enable, CMC623): pick the block for 18.
- Sbl.bin loads the kernel at 0x32000000 and jumps with its MMU and D-cache on.
- PMIC MAX8998: I2C on gpj4-0/gpj4-3, address 0x66. All supplies from `mach-p1.c` are in the DTS. LDO5, 6, 10 are on
  from the bootloader but not in `mach-p1.c`: not described, so nothing switches them off.
  **Linux switches off every supply without a user**: what must stay on (CPU, core) is `always-on`. LDO17 belongs to the panel driver.
  Camera supplies are off. The front camera's (LDO11, 12, 13) are settled, the back one's not: LDO14 is 1.8 V in the stock boot log,
  1.2 V in `mach-p1.c`.
- **Front camera** (S5K6AAFX, takes pictures since step 30): i2c-0 (gpd1-0, gpd1-1), 0x3c, standby gpb-0 and reset gpb-2, both active low,
  24 MHz on gpe1-3 (`SCLK_CAM0` from `xusbxti`). Firmware API version 0x0001, revision 0x0107.
  On: LDO11 (2.8 V), LDO12 (1.5 V), LDO13 (2.8 V), 50 us after each; standby high, 500 us; clock, 200 us; reset high, then 100 ms before
  the first read. Off: the other way round, reset first. LDO12 is 1.5 V: a comment in `mach-p1.c` says 1.8, its table 1.5, and the old mainline
  driver wants 1.4 to 1.6 for the core.
  **Driver**: `port/0007-*.patch`, `s5k6aa.c` from v6.1. `/dev/video1` is the camera through FIMC.0,
  `/dev/v4l-subdev2` the chip itself; video0 and 2 only convert pictures, video3 is FIMC.2, not linked. **Opening `/dev/video1` switches
  the camera on** and sets it up, closing it switches it off: 0.2 s for both. I2C runs at 378 kHz. Links: `media-ctl -p` (`v4l-utils`, installed
  on the card by hand).
  **Take a picture** (on the tablet; the formats have to be set by hand on each part, or streaming fails with "Broken pipe"):
  ```
  F='fmt:YUYV8_2X8/640x480 field:none colorspace:jpeg'
  media-ctl -V "\"s5k6aa 0-003c\":0 [$F crop:(0,32)/1280x960 @1/15]"
  media-ctl -V "\"FIMC.0\":0 [$F]"; media-ctl -V "\"FIMC.0\":2 [$F]"
  v4l2-ctl -d /dev/video1 --set-fmt-video=width=640,height=480,pixelformat=YUYV --stream-mmap=4 --stream-skip=45 --stream-count=1 --stream-to=/tmp/s.raw
  ```
  On the PC: `ffmpeg -f rawvideo -pix_fmt yuyv422 -s 640x480 -i s.raw photo.png`. Without the crop the picture is stretched (1280x1024 into 4:3).
  Skip the first pictures: they start black, then yellow, right after ~1 s. Not mirrored, no flip needed. Upright when the tablet is held tall
  with the dock connector down; to the panel's memory it is a quarter turn clockwise (`cameraMount`).
  Pictures a second, measured on #38: 14.7 at 640x480, 800x600 and 1280x960 with `@1/15`, 10.0 at 1280x960 with `@1/10`, 28.7 at 640x480 with `@1/30`.
  1280x720 with `@1/20` is refused (error 0xb). Up to #37 everything above 640x480 was refused at 15: the driver switched binning on for slow rates, which
  leaves 640x512 pixels, and the chip only scales down. Its error code: `echo 1 > /sys/module/s5k6aa/parameters/debug`, then `dmesg`.
  FIMC itself gives RGB (`BGR4`, the screen's format), `YU12` for JPEG, other sizes, and turns: `rotate` is clockwise and comes first, the flips after it.
  With a compose rectangle it can't make the picture larger than what the chip sends.
  Photos have coloured dots along bright edges (user, 2026-12-26: fine, the camera won't be used). Not looked into; a guess is bits read wrongly,
  the pixel clock may go up to 48 MHz here and Samsung uses 24. To try first: `PCLK_FREQ_MAX` 24 MHz, "NPvi clocks" 2.
  Its other mode (`vid-dev` in `subdev_conf_mode`, no `media-ctl` needed) looks broken in mainline: `__video_try_or_set_format()` hands `try` to
  `fimc_pipeline_try_format()`, which wants `set`, the opposite. Read in the code, not tried, not fixed.
  Test pattern (colour bars): `s5k6aafx_pattern_on` from Samsung's `s5k6aafx.h`, sent over `/dev/i2c-0` with `I2C_SLAVE_FORCE` while it streams.
  Write 0x7000 to 0x0028 at the end, the driver counts on it. Gone when the camera is switched off.
  What the driver doesn't set and Samsung's `s5k6aafx_common` does (the pictures are good without): PVI mask 0x42 (0x24c),
  a pixel clock of exactly 24 MHz (the driver allows 24 to 48), mirror 0x0f (0x262, both ways), "NPvi clocks" 2 (the driver: 1).
  FIMC's clock is MPLL / 4 = 166.75 MHz: with the driver's own 166 MHz the divider would presumably give 133.
  **No I2C on this bus while LDO11 is off**: the lines have no power then, each try waits 5 s ("timeout waiting for bus idle") and ends with EIO.
  The back camera's enable and reset (gpj1-2, gpj1-5) are held low by the front one's pins in the DTS: one of its two possible chips has 0x3c too.
- **CPU and core voltage**, from the table inside the stock BOJJ2 zImage, same as mainline's: 1000 MHz 1.25 V, 800 1.20,
  400 1.05, 200 and 100 0.95; core 1.10 V, 1.00 at 100 MHz. **Not from `downstream/`'s `cpu-freq.c`**: that is an
  overclocker's version (1.35 V at 1 GHz). The bootloader leaves 1.30 / 1.15 V at 800 MHz.
  Select pins: gph0-2, gph0-3 (buck 1), gph0-4 (buck 2); aries has gph0-3, 4, 5. They stay out of the DTS: they are
  pulled to 0 (slot 1) and slot 1 is rewritten over I2C, as Samsung's own kernel does.
- Fuel gauge MAX17042: I2C on gpj3-4/gpj3-3, 0x36. `voltage_now` and `current_now` in
  `/sys/class/power_supply/max170xx_battery` are good: with the supply at 4.20 V it reads 4.14 V at 0.31 A and 4.06 V at
  0.67 A, which is ~0.2 ohm of leads. The current assumes a 10 mOhm resistor, not measured. With USB plugged in it shows only the part
  the PC doesn't supply: measure consumption over Wi-Fi, cable out. Percent, temperature
  and charge mean nothing without a battery.
- FSA9480: I2C on gpj2-7/gpj2-3, 0x25. On the PC's Genesys hub it reports a normal USB port (dev1 0x4).
- Restart: watchdog. SWRESET switches the tablet off. `poweroff -f` works (0 A).
- **Switched off with the dock cable in, Power doesn't start it; it started when the cable was pulled** (user, 2026-12-27, once, with "Switch off" in Settings). The log in RAM was gone.
  Samsung's kernel never switches off with a charger connected, it restarts instead (`p1_power_off` in `mach-p1.c`); ours just lets go of PS_HOLD. Why the power chip then ignores
  the button isn't known. 0 A on the lab supply doesn't prove "off" while the cable is in: USB may be feeding it.
- Reboot into download mode: the stock kernel writes REBOOT_MODE into the param partition in OneNAND
  (`drivers/misc/param/param.c`). Means writing that flash, so not without the user's OK.
- Sound chip: WM8994 revision D, I2C on mp05-3 (data) and mp05-2 (clock), 0x1a, bus 8. Power: `CODEC_LDO_EN` gpf3-4, for its own two regulators. Clock: 24 MHz crystal on the processor's XCLKOUT.
  I2S0 on gpi-0, 2, 3, 4; the chip makes the bit clocks. Two speakers, SPKOUTL and SPKOUTR.
- Light sensor: BH1721, mainline's `bh1750.c` (since build #39), I2C on gpj3-0 (data) and gpj3-1 (clock), 0x23, reset gpg2-2, active low (the SD slot's card
  detect by name, ours is gph3-4). `/sys/bus/iio/devices/iio:device1/in_illuminance_raw` (device0 up to #42; `dash` looks for the file) x 0.83 is lux, 0.16 s a reading. No supply described: works, probably from LDO9 (always on).
  Somewhere near the front camera. The compass (AK8973, 0x1c) is on the same bus by Samsung's code, not tried. New `i2c-gpio` buses go last in the DTS: the numbers `p1regs i2c` takes follow the order.
- Motion sensor: BMA020, mainline's `bma180.c` as `bosch,bma023` (same chip ID 2; since build #44), I2C on gpj3-6 (data) and gpj3-7 (clock), 0x38, bus 9.
  `/sys/bus/iio/devices/iio:device0/in_accel_{x,y,z}_raw` x `in_accel_scale` is m/s2, 256 is 1 g. +x is up with the dock connector to the left, -y with it down, +z out of the screen.
  Interrupt gph0-1 not described: `dash` just reads, Samsung's driver doesn't use it either. Supply probably LDO9 (always on), as on aries. The gyroscope
  (L3G4200D, 0x68) is on the same bus by Samsung's code, not tried.
- Touch: mXT224, I2C 0x4a on `i2c2`, interrupt gpj0-5 (level low), power gph2-1 (`GPIO_TOUCH_EN_REV06`; gpj1-3 has the same
  name for older boards). It has Samsung's settings in its own memory (1024x600, key row Menu, Home, Back, Search): the driver
  only reads them, so "maxtouch.cfg failed" in `dmesg` is normal. No reset pin.
- CMC623 (image processor, makes the backlight PWM): I2C on mp04-5/mp04-6, 0x38, registers 16 bits, high byte first (`p1regs ... w`
  prints them swapped). Backlight: register 0 = 0 (bank), 0xb4 = 0x4000 + duty * 16, 0x28 = 0 (takes effect).
  Its pins sleep, enable, reset, shutdown, bypass are gpc1-0 to 4, all high from the bootloader. Panel type: VA (stock log).
- Panel and backlight power: `GPIO_LCD_LDO_EN` gpj2-6, `GPIO_LVDS_SHDN` mp05-4 (`s3cfb_lms700jf.c`), on from the bootloader.
- Buttons, active low: power gph2-6, volume up gph3-0, down gph3-1 (aries has up on gph3-2).
  Light behind the touch keys: gpd0-0 (`KEYLED_EN`), no switch: an LED driver chip counts the pin's pulses (up to 16 a value, from 17 on
  a register, 1 ms pause after each). Which chip isn't known; the numbers are from Samsung's `qt602240.c`. It only works in its low current mode.
- Storage controllers: `sdhci0` eMMC (`mmcblk0`), `sdhci2` SD slot (`mmcblk2`, tested), `sdhci3` Wi-Fi (`mmc3`).
- eMMC power: `GPIO_MASSMEMORY_EN` gpj1-1, on from the bootloader. EN2 (gpj4-1) is not needed for reading. Its
  voltage is unknown, so it isn't `vmmc-supply`: without a voltage the kernel logs "could not set regulator OCR"
  all the time. SD slot power: MAX8998 LDO7, 2.8 V (`vcc_vtf` in `mach-p1.c`).
- Wi-Fi/Bluetooth chip BCM4329: reset gpg3-2, enable `WLAN_BT_EN` gpj0-0 (shared with Bluetooth: a regulator with both as users, off only when both are), wake gpj2-5 (kept low),
  interrupt to the CPU gph2-4. `GPIO_WLAN_RST` gpg1-2 is for older boards, not connected on ours. Bluetooth: UART0 (gpa0-0 to 3), reset gpb-3, wake gpj2-4,
  interrupt gph2-5, which has to be an edge one in the DTS (the driver asks for that; with a level one it failed to bind a second time). 32 kHz clock: from the PMIC, on.
- Stock Wi-Fi files: `~/firmware/galaxy-tab-p1000/tablet-dump/system/etc/wifi/` (`bcm4329_sta.bin`, `nvram_net*.txt`),
  Bluetooth `system/bin/BCM4329B1_*.hcd`.

## Stock firmware on disk
**Firmware**: all BOJJ3 links found are dead (multiupload gone, z3x-team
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

## Partitions
From `~/firmware/galaxy-tab-p1000/tablet-dump/pit.txt`.
bml1 IBL+PBL, 2 PIT, 3 EFS, 4 SBL, 5 SBL2, 6 PARAM, **7 KERNEL**,
8 RECOVERY, 9 FACTORYFS, 10 DBDATAFS, 11 CACHE, 12 MODEM (names from the
PIT, in order; its sizes match the bml sizes below). Never flash 1, 4, 5.

## Flash backup
`~/firmware/galaxy-tab-p1000/onenand/dump1.bin` and `dump2.bin` (identical, `SHA256SUMS` beside them), taken
2026-12-26 with our kernel #9 in KERNEL. **They hold the IMEI: never publish.** Only copies, on this PC.
- Format: 2048 blocks of 64 pages, each page 4096 bytes + 128 spare bytes. Strip the spare before
  comparing with a file: page n starts at n * 4224.
- First block of each partition (256 KB blocks): IBL+PBL 0, PIT 1, EFS 2, SBL 42, SBL2 47, PARAM 52, KERNEL 72,
  RECOVERY 102, FACTORYFS 132, DBDATAFS 1452, CACHE 1800, MODEM 1940, bad-block reserve 2004-2047.
- Block 1028 (in FACTORYFS) is bad, the stock system uses 2042 instead. All other blocks read without errors.
- EFS, PARAM and the file systems are in Samsung's own layer (FSR/STL), so they don't mount as they are.
- Read again: `port/tabsh --dump-flash FILE [FIRST COUNT]` (blocks). Never run it on a kernel that has an
  OneNAND driver: both would use the same chip registers.

## Read off the tablet over adb (2026-12-25)
- ro.build.PDA P1000BOJJ3, built 2010-10-27, CSC P1000DTMJJ4 (DTM),
  `user/release-keys`, ro.secure 1, no su. ro.bootloader "unknown".
- CPU ARMv7 rev 2 (0xc08), Hardware GT-P1000, Revision 0012.
- OneNAND 513024 KB, bml1..12 in KB: 256, 256, 10240, 1280, 1280, 5120, 7680,
  7680, 337920, 89088, 35840, 16384. Names: Partitions, above.
- Mounts: stl3 /efs, stl6 /mnt/.lfs (j4fs), stl9 /system, stl10 /dbdata,
  stl11 /cache (all rfs but stl6), mmcblk0p2 /data, mmcblk0p1 /mnt/sdcard.
- eMMC 15552512 KB: p1 13455328, p2 1738752, p3 358400 (Android's; erased 2026-12-28, one ext4 partition now).
- Its toolbox has no grep or head: filter on the PC.

The ~2.6 GB of old files on the internal storage: the user doesn't need them (2026-12-25), not opened.
