// Bar that holds the printed plug down: cap over the plug, screwed to the metal
// ring where the battery's tab was. Printed upside down (top on the bed).
// Readings: docs/pages/caliper.html cards 8-11. x, y as in plug.scad; z = 0 at the BOARD here.
use <plug.scad>
part = "bar";        // bar | assembly | clash
lift = 0;            // for the forced clash
blade_z = 1.86 - 0.6;            // blades' top above the board
plug_top = blade_z + 4;          // plug.scad: top = 4
press = 0.2;                     // cap sits this much lower than the plug's top, to press
plate = 2;
fit = 0.25;                      // cap round the plug, per side
wall = 1.6;
cap_down = 1.8;                  // how far the cap's walls come down over the plug
pw = 8.25 - 0.4; py0 = 0.3; py1 = 3.85;
// screw hole: corner to hole edge 10.52, direction and hole radius off the photo (ASSUMED +-0.8)
hx = 7.15; hy = 15.7; travel = 0.8;
thread = 1.30; head = 2.31; len = 2.61;
web = 1.0;                       // plastic under the screw's head
hole = thread + 0.35;
well = 4.6;                      // room for the head and a 4 mm screwdriver
relief = 0.3;                    // only the middle of the foot touches the ring
skin = 0.24;                     // two layers bridged under the head, pierced with the screw
part_h = 2;                      // ASSUMED: height of the small parts near the ring
z0 = plug_top - press;
yf = hy + 1.8;                   // foot's end, battery side
$fn = 48;
echo(thread_in_metal = len - web, head_overlap = (head-hole)/2, under_plate = z0);
assert(len - web >= 1.5, "too little thread in the metal");
assert((head-hole)/2 >= 0.3, "head pulls through the slot");
assert(well >= head + 2*0.5, "head does not fit the well");
module capbox(g) translate([-pw/2-g, py0-g]) square([pw+2*g, py1-py0+2*g]);
module slot2(d) hull() for (s=[-1,1]) translate([hx, hy+s*travel]) circle(d=d);
module bar() difference() {
  union() {
    translate([0,0,z0]) linear_extrude(plate) hull() { capbox(fit+wall); translate([hx-well/2-wall, 11.4]) square([well+2*wall, yf-11.4]); }
    translate([0,0,z0-cap_down]) linear_extrude(cap_down+0.01) capbox(fit+wall);
    for (x=[hx-well/2-wall, hx+well/2]) translate([x, 12.6, relief]) cube([wall, yf-12.6, z0+0.01-relief]);
    translate([hx-well/2-wall, 11.4, part_h+0.5]) cube([well+2*wall, wall, z0-part_h-0.49]);
    translate([hx-well/2-0.01, 13, relief]) cube([well+0.02, yf-13, web-relief]);
    linear_extrude(web) intersection() { slot2(4); translate([0,13]) square([20, yf-13]); }
  }
  translate([0,0,z0-cap_down-1]) linear_extrude(cap_down+1) capbox(fit);
  // well over the screw, open to the battery side
  translate([hx-well/2, 13, web]) cube([well, 10, 20]);
  translate([0,0,-1]) linear_extrude(1+web-skin) slot2(hole);
  // window over the plug's + dot
  translate([2.6, (py0+py1)/2, 0]) cylinder(d=2.6, h=20);
}
module board() {
  color("steelblue") difference() { translate([-10,-6,-1]) cube([26,22,1]); translate([hx,hy,-2]) cylinder(d=5,h=4); }
  color("silver") translate([hx,hy,-1]) difference() { cylinder(d=4.05,h=1); translate([0,0,-1]) cylinder(d=1.1,h=3); }
}
// off the photo: chip, its small parts, the 1R0 coil
module parts() color([.3,.3,.3]) { translate([7.6,9.6,0]) cube([2.1,2.2,part_h]); translate([10.6,9.4,0]) cube([1,3,part_h]); translate([7.1,-4.6,0]) cube([7,7.1,part_h+1]); }
module sock() translate([0,0,blade_z]) { socket(); blades(); }
module wires2() translate([0,0,blade_z]) wires();
if (part=="bar") translate([0,0,z0+plate]) rotate([180,0,0]) bar();
if (part=="assembly") { board(); parts(); sock(); wires2(); translate([0,0,blade_z]) color("orange") plug(); translate([0,0,explode]) color("limegreen",0.85) bar(); color("gold") translate([hx,hy,web+explode*1.6]) { cylinder(d=head,h=0.6); translate([0,0,-len]) cylinder(d=thread,h=len); } }
explode = 0;
if (part=="clash") intersection() { translate([0,0,lift]) bar(); union() { parts(); sock(); wires2(); translate([0,0,-1.01]) linear_extrude(1) square(60,center=true); translate([0,0,blade_z-press-0.001]) plug(); } }
