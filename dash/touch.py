#!/usr/bin/env python3
"""Touches the tablet's screen from the PC and takes pictures of it. Places are pixels as the eye sees them (tall: 600 x 1024).
dash/touch.py [--wifi] STEP...    a step: app:NAME  tap:X,Y  swipe:X1,X2,Y  wait:SECONDS  shot:FILE.png
Example: dash/touch.py app:System wait:1 shot:/tmp/live.png
app: opens it by its tile's name, whichever way up the tablet is (someone may have turned it: a place that was right before can be another tile now)"""
import os, re, struct, subprocess, sys, time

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


def tile(name):  # its middle; the same as homeTiles() in screens.go
    with open(os.path.join(os.path.dirname(os.path.abspath(__file__)), "screens.go")) as f:
        names = re.findall(r'^\t\{"([^"]+)", screen', f.read(), re.M)
    if name not in names:
        sys.exit("no such app: %s, only %s" % (name, ", ".join(names)))
    w, h, head, columns, gap = (1024, 600, 44, 4, 24) if turn in (0, 180) else (600, 1024, 80, 2, 24)
    i, wide = names.index(name), (w - gap * (columns + 1)) // columns
    rows = -(-len(names) // columns)
    high = min(230, (h - head - gap * (rows + 1)) // rows)
    return gap + i % columns * (wide + gap) + wide // 2, head + gap + i // columns * (high + gap) + high // 2


def send(*events):
    pipe.stdin.write(b"".join(struct.pack("<IIHHi", 0, 0, *e) for e in events + ((0, 0, 0),)))
    pipe.stdin.flush()


pipe = subprocess.Popen(SSH + ["cat > /dev/input/event0"], stdin=subprocess.PIPE)
for step in steps:
    kind, _, rest = step.partition(":")
    if kind in ("tap", "app"):
        # an app: the header twice, the first tap may only wake the screen
        for at in [tuple(map(int, rest.split(",")))] if kind == "tap" else [(300, 20), (300, 20), tile(rest)]:
            send((1, 0x14A, 1), *place(*at))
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
