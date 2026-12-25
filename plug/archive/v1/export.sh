#!/bin/sh
# Clash check (proved with a forced clash), STL, print check, pictures.
set -e
cd "$(dirname "$0")"
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
clash() { openscad -D 'part="clash"' -D "shift=$1" -o "$t/c.stl" plug.scad 2>&1 || true; }
out=$(clash 0)
case "$out" in *ERROR*) echo "$out"; exit 1;; *"object is empty"*) echo "clash: none";; *) echo "CLASH"; exit 1;; esac
case "$(clash 0.4)" in *"object is empty"*) echo "clash check is blind"; exit 1;; *) echo "forced clash: seen";; esac
openscad -o stl/plug.stl plug.scad 2>&1 | grep -E 'ECHO|ERROR|WARN|Simple'
bclash() { openscad -D 'part="clash"' -D "lift=$1" -o "$t/b.stl" bar.scad 2>&1 || true; }
out=$(bclash 0)
case "$out" in *ERROR*) echo "$out"; exit 1;; *"object is empty"*) echo "bar clash: none";; *) echo "BAR CLASH"; exit 1;; esac
case "$(bclash -0.5)" in *"object is empty"*) echo "bar clash check is blind"; exit 1;; *) echo "bar forced clash: seen";; esac
openscad -o stl/bar.stl bar.scad 2>&1 | grep -E 'ECHO|ERROR|WARN|Simple'
grep -n ASSUMED plug.scad bar.scad
python3 ~/.claude/skills/enclosure-preprint-review/check_print.py stl
openscad -D 'part="assembly"' --imgsize=900,650 --viewall --autocenter --camera=0,0,0,50,0,150,60 -o renders/assembly.png plug.scad 2>/dev/null
openscad -D 'part="section"' --imgsize=900,650 --viewall --autocenter --camera=0,0,0,90,0,180,40 --projection=o -o renders/section.png plug.scad 2>/dev/null
openscad --render --imgsize=900,650 --viewall --autocenter --camera=0,0,0,60,0,30,40 -o renders/plug.png plug.scad 2>/dev/null
openscad -D 'part="assembly"' --imgsize=900,700 --viewall --autocenter --camera=0,0,0,50,0,150,60 -o renders/bar-closed.png bar.scad 2>/dev/null
openscad -D 'part="assembly"' -D explode=7 --imgsize=900,700 --viewall --autocenter --camera=0,0,0,60,0,150,60 -o renders/bar-exploded.png bar.scad 2>/dev/null
openscad --render --imgsize=900,700 --viewall --autocenter --camera=0,0,0,45,0,30,40 -o renders/bar.png bar.scad 2>/dev/null
