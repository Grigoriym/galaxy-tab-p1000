#!/bin/sh
# Clash check (proved with a forced clash), STL, print check, pictures.
set -e
cd "$(dirname "$0")"
t=$(mktemp -d); trap 'rm -rf "$t"' EXIT
clash() { openscad -D 'part="clash"' -D "lift=$1" -o "$t/c.stl" plug.scad 2>&1 || true; }
out=$(clash 0)
case "$out" in *ERROR*) echo "$out"; exit 1;; *"object is empty"*) echo "clash: none";; *) echo "CLASH"; exit 1;; esac
case "$(clash -0.5)" in *"object is empty"*) echo "clash check is blind"; exit 1;; *) echo "forced clash: seen";; esac
openscad -o stl/plug.stl plug.scad 2>&1 | grep -E 'ECHO|ERROR|WARN|Simple|Volumes'
grep -n ASSUMED plug.scad
python3 ~/.claude/skills/enclosure-preprint-review/check_print.py stl
pic() { openscad -D "part=\"$1\"" -D "explode=$2" --imgsize=900,650 --viewall --autocenter --camera=0,0,0,$3,60 -o "renders/$4.png" plug.scad 2>/dev/null; }
pic wired 0 35,0,150 wired
pic assembly 0 50,0,150 closed
pic assembly 8 60,0,150 exploded
