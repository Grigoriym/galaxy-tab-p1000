# Mainline Linux on the Samsung Galaxy Tab (GT-P1000)

Linux 6.18 and Alpine on Samsung's first Galaxy Tab from 2010, with a small program that shows a home Grafana
dashboard on its screen. As far as I could find, nobody had put mainline Linux on this tablet before.

It is a hobby project, tested on **one** tablet (GT-P1000, board revision 18), and built with a lot of help from an AI
(Claude). It is not sent to the Linux kernel or postmarketOS.

## What works

| Part | State |
|---|---|
| Boot | from the tablet's own bootloader, unchanged; only the kernel partition is written |
| Screen, backlight | yes, with our own panel driver (CMC623 + LVDS panel) |
| Touchscreen, touch keys and the light behind them, buttons | yes |
| Wi-Fi (BCM4329) | yes, 2.4 GHz; networks are chosen on the tablet, with a keyboard on the screen for the password |
| SD card, eMMC | yes; the system runs from the eMMC, or from an SD card if one with the system is in the slot |
| USB | serial console and network over the dock cable, SSH |
| CPU speed, power chip, fuel gauge | yes |
| Restart, switch off | yes; it restarts by itself after a crash or a hang, and keeps the log |
| Trying a kernel without flashing | yes, with kexec over USB or Wi-Fi |
| Front camera | yes: live picture and photos in 1280x960, 15 pictures per second |
| Screen off by itself | yes, after a time without a touch (30 s to 30 min, or never); a touch wakes it |
| Light sensor | yes: the brightness can follow the light in the room |
| Motion sensor | yes: the picture can turn with the tablet |
| Sound | the two speakers; headphones and microphone not done |
| Bluetooth (BCM4329) | finds devices and is found; pairing and connections not tried. Wi-Fi nearly stops during a 10 s scan |
| Gyroscope, compass, back camera, 3G modem, GPU | not done |
| Charging a battery | not done: this tablet runs without one |

## What is where

- [`port/`](port): device tree, kernel patches, the code that runs before the kernel (`shim.S`), build script, tools.
  Patches 2 and 3 fix mistakes in mainline's S5PV210 code and may help on other devices with that chip; patch 8 fixes a
  warning in mainline's camera driver (FIMC). Patch 9 switches on the power of the chip's camera interface, which mainline doesn't.
  Patch 10 lets the camera interface recover when a sensor refuses to start. Patch 12 gives the sound chip (WM8994, revision D) the time it
  needs when it is switched off and on. Patch 13 corrects the scale of the motion sensors BMA020, BMA023 and BMA150.
- [`dash/`](dash): the program on the screen, in Go. Draws straight to the framebuffer, no X and no browser. Reads a Grafana
  dashboard's panels; where each panel goes is fixed in `dash/pages.go`, so another dashboard needs its own layout there.
  Its Remote screen shows what another device sends over Wi-Fi: here the keys, loops and knobs of
  [a toy piano with an ESP32](https://github.com/Grigoriym/esp32-piano), or any small picture (`dash/remote.go`, `dash/remote/`).
- [`docs/port/IMPLEMENTATION_PLAN.md`](docs/port/IMPLEMENTATION_PLAN.md): **the reference**: flashing, the way back to stock,
  how everything is used, what is known about the hardware.
- [`docs/port/CHECKLIST-DONE.md`](docs/port/CHECKLIST-DONE.md): how it got here, step by step, with what went wrong.
  [`CHECKLIST.md`](docs/port/CHECKLIST.md) is what is still open.
- [`docs/port-map.md`](docs/port-map.md): the chips, their mainline drivers, and the sources used.
- `docs/patches/`: a fix for Heimdall, which otherwise hangs at 0% on this bootloader.
- `plug/`: printed plugs for the battery socket. They didn't make reliable contact, kept only as a record.

The docs are working notes. Paths under `~/firmware/`, addresses like `192.168.0.x` and "the user" are my PC, my home network and me.

## Before you try it

- **You can lose your tablet or what is on it.** No warranty. Read the reference first, and check the way back to stock
  (download mode, seen by your PC) before flashing anything. Never flash the bootloader partitions.
- Back up EFS first: it holds the IMEI and calibration.
- This tablet runs from a lab supply on the battery wires: 4.2 V, **never above**. Don't do that with a battery connected.
- Don't share an image you built: it contains your SSH host key and Wi-Fi and Bluetooth firmware files that aren't yours to publish.

## Build

There is no one-command setup. `port/build.sh` expects these in `~/firmware/p1-linux/` (or `$W`):

| Path | What |
|---|---|
| `linux-6.18.71/` | the kernel source, unpacked, from kernel.org |
| `toolchain/` | the `nolibc` `arm-linux-gnueabi` GCC 16.2.0 from kernel.org |
| `initramfs/bin/busybox.static` | from Alpine's armv7 package `busybox-static` |
| `wifi/brcmfmac4329-sdio.bin` | from linux-firmware |
| `wifi/brcmfmac4329-sdio.txt` | `nvram_net.txt` from the tablet's own `/system/etc/wifi/` |
| `wifi/BCM4329B1.hcd` | Bluetooth: `BCM4329B1_*.hcd` from the tablet's own `/system/bin/` |
| `ssh/` | made by `port/fetch-ssh.sh`, except the tablet's host key: see below |

```sh
port/fetch-ssh.sh                             # once
# once, the tablet's host key (dropbear's own format)
docker run --rm alpine sh -c 'apk add -q dropbear >&2; dropbearkey -t ed25519 -f /k >&2; cat /k' > ~/firmware/p1-linux/ssh/host_ed25519
port/build.sh                                 # makes out/p1-test.img, flashes nothing
port/make-alpine.sh --erase-sd                # Alpine on the SD card in the tablet; erases that card
port/sound-setup.sh                           # once: switches on the speakers
dash/build.sh                                 # tests and builds in Docker
dash/install.sh http://HOST:PORT/d/UID/name   # your Grafana; it must allow viewing without login
```

## License

[Apache License 2.0](LICENSE), except [`port/`](port), which is [GPL-2.0](port/LICENSE) like the Linux kernel (the screen driver
follows Samsung's published kernel source), and the Heimdall patch, which is MIT like Heimdall.
