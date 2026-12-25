// Dummy-battery plug for the GT-P1000 battery socket.
// A comb: 5 stiff copper wires lie in its slots, along the tops of the blades.
// Readings: docs/pages/caliper.html cards 2-7 (user, 2026-12-24).
// y from the back wall to the front (battery side), z = 0 at the blades' top edge.
// Standing on the battery side looking at the socket, +x is on the LEFT, and so is +.
part = "plug";       // plug | assembly | section | clash
rib_gap = 8.25;      // between the rib tips
pitch = (6.25 - 0.30) / 4;
blade_t = 0.30;
rim = 0.6;           // back wall's top above the blades
floor_d = 0.96;      // floor below the blades' top (1.56 - 0.6)
tray = 3.85;         // back wall to front edge
wire = 0.65;         // AWG 22 solid (user, 2026-12-24): 0.64 bare
slot = 0.8;          // slot width: wire plus printing slack
side = 0.2;          // play per side between the ribs
fin_gap = 0.3;       // fins stop this far above the floor
top = 4;             // body top, something to hold
back_gap = 0.3;      // to the back wall; the front is open
blade_len = 1.1;     // ASSUMED, scaled off the photo: picture only
shift = 0;           // moves the plug sideways, to prove the clash check works
$fn = 32;
w = rib_gap - 2*side;
fin = pitch - slot;
outer = w/2 - 2*pitch - slot/2;
echo(width=w, fin=fin, outer_fin=outer);
assert(fin >= 0.6, "fin between wires too thin for a 0.4 nozzle");
assert(outer >= 0.5, "outer fin too thin for a 0.4 nozzle");
assert(side + blade_t/2 < slot/2, "a fin can land on a blade");
assert(side + (slot-wire)/2 < (blade_t+wire)/2, "a wire can miss its blade");
module slots() for (i=[-2:2]) translate([i*pitch-slot/2, -1, -5]) cube([slot, 10, 5+wire]);
module plug() difference() {
  translate([-w/2, back_gap, -floor_d+fin_gap]) cube([w, tray-back_gap, top+floor_d-fin_gap]);
  slots();
  // round dot in the top = + side
  translate([2.6, back_gap+(tray-back_gap)/2, top-1.2]) cylinder(d=1.8, h=2);
}
module blades() color("gold") for (i=[-2:2]) translate([i*pitch-blade_t/2, 0, -floor_d]) cube([blade_t, blade_len, floor_d]);
module socket() color([.25,.25,.25]) {
  translate([-11.41/2, 0, -floor_d-0.5]) cube([11.41, tray, 0.5]);
  translate([-11.41/2, -1.2, -floor_d-0.5]) cube([11.41, 1.2, floor_d+0.5+rim]);
  for (s=[-1,1]) translate([s>0?rib_gap/2:-11.41/2, 0, -floor_d]) cube([(11.41-rib_gap)/2, tray, floor_d+rim]);
}
module wires() for (i=[-2:2]) color(i>0?"red":i==0?"dodgerblue":[.1,.1,.1])
  translate([i*pitch, 0.3, wire/2]) rotate([-90,0,0]) cylinder(d=wire,h=12);  // bare part only: insulation is wider than the spacing
if (part=="plug") translate([0,0,top]) rotate([180,0,0]) plug();
if (part=="assembly") { socket(); blades(); wires(); color("orange") translate([0,0,3]) plug(); }
if (part=="section") difference() { union(){ socket(); blades(); wires(); color("orange") plug(); } translate([-20,-20,-20]) cube([40,20.8,40]); }
if (part=="clash") intersection(){ translate([shift,0,0]) plug(); union(){ socket(); blades(); wires(); } }
