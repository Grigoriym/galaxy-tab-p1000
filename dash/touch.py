#!/usr/bin/env python3
"""Touches the tablet's screen from the PC and takes pictures of it. Places are pixels as the eye sees them (tall: 600 x 1024).
dash/touch.py [--wifi] STEP...    a step: tap:X,Y  swipe:X1,X2,Y  wait:SECONDS  shot:FILE.png
Example: dash/touch.py tap:300,30 tap:150,470 wait:1 shot:/tmp/live.png     (header, then the System tile)"""
import os, struct, subprocess, sys, time

steps = sys.argv[1:]
host = "tab"
if steps[:1] == ["--wifi"]:
    host, steps = "tab-wifi", steps[1:]
if not steps:
    sys.exit(__doc__)
SSH = ["ssh", "-F", os.path.join(os.path.dirname(os.path.abspath(__file__)), "../port/ssh_config"), host]
turn = int(subprocess.run(SSH + ["cat /etc/dash-turn 2>/dev/null || echo 0"], check=True, capture_output=True).stdout)


def place(x, y):  # the touchscreen counts in the panel's pixels, 0-1023 and 0-599; the same as spot() in dash_test.go
    px, py = {0: (1023 - x, 599 - y), 90: (y, 599 - x), 180: (x, y), 270: (1023 - y, x)}[turn]
    return (3, 0, px), (3, 1, py)


def send(*events):
    pipe.stdin.write(b"".join(struct.pack("<IIHHi", 0, 0, *e) for e in events + ((0, 0, 0),)))
    pipe.stdin.flush()


pipe = subprocess.Popen(SSH + ["cat > /dev/input/event0"], stdin=subprocess.PIPE)
for step in steps:
    kind, _, rest = step.partition(":")
    if kind == "tap":
        send((1, 0x14A, 1), *place(*map(int, rest.split(","))))
        time.sleep(0.1)
        send((1, 0x14A, 0))
        time.sleep(0.5)
    elif kind == "swipe":
        x1, x2, y = map(int, rest.split(","))
        send((1, 0x14A, 1), *place(x1, y))
        for i in range(1, 16):
            time.sleep(0.015)
            send(*place(x1 + (x2 - x1) * i // 15, y))
        send((1, 0x14A, 0))
        time.sleep(0.6)
    elif kind == "wait":
        time.sleep(float(rest))
    elif kind == "shot":
        raw = subprocess.run(SSH + ["cat /dev/fb0"], check=True, capture_output=True).stdout
        way = {0: "hflip,vflip", 90: "transpose=1", 180: "null", 270: "transpose=2"}[turn]
        subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "bgr0", "-s", "1024x600", "-i", "-",
                        "-vf", way, "-frames:v", "1", rest], input=raw, check=True)
    else:
        sys.exit("unknown step: " + step)
pipe.stdin.close()
sys.exit(pipe.wait())
