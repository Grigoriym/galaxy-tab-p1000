// Dummy-battery plug v2 for the GT-P1000: contacts, wire grips and screw foot in one part.
// Readings: docs/pages/caliper.html; wire 1.60 / 0.70 (user, 2026-12-25). v1 (plug + bar): archive/v1.
// x: + side is +x (the screw side). y: from the socket's back wall towards the battery. z = 0 at the board.
// Printed upside down: flat top on the bed, grooves up, wires pressed in from above.
part = "plug";      // plug | assembly | clash
lift = 0; explode = 0;
pitch = (6.25-0.30)/4; blade_t = 0.30;
blade_z = 1.86-0.6; floor_z = 1.86-1.56;
bare = 0.70; ins = 1.60;
press = 0.25;                   // contacts sit this much low, so the screw presses them on
slot = 0.8; side = 0.2; w = 8.25-2*side;
ceil_z = blade_z+bare-press;    // slot ceiling = top of the bare wire
cz = ceil_z-bare/2;             // wire centre
low = 0.7;                      // underside above the bare board
top = 5;
grip_w = 1.5; grip_p = 2.1; grip_x0 = 2.2;  // grooves squeeze the insulation by 0.1
y_teeth = 5.1; y_grip = 9; y_end = 14.5;
hx = 7.15; hy = 15.7; travel = 0.8;         // as v1 (ASSUMED +-0.8, v1 went on)
thread = 1.30; head = 2.31; len = 2.61;
web = 1.0; hole = thread+0.35; well = 4.6; wall = 1.6; relief = 0.3; skin = 0.24;
part_h = 2;                     // ASSUMED: height of the small parts near the ring
yf = hy+1.8; $fn = 48;
function tx(i) = i*pitch;               // i = -2..2
function gx(i) = grip_x0-(2-i)*grip_p;
gl = gx(-2)-grip_w/2-0.8; gr = hx-well/2-wall;
echo(fin=pitch-slot, outer_fin=w/2-2*pitch-slot/2, grip_wall=grip_p-grip_w, thread_in_metal=len-web, strip=norm([tx(-2)-gx(-2), y_grip-5])+4.7);
assert(pitch-slot >= 0.6); assert(w/2-2*pitch-slot/2 >= 0.5); assert(grip_p-grip_w >= 0.6);
assert(side+blade_t/2 < slot/2, "a fin can land on a blade");
assert(gx(2)+grip_w/2 <= gr, "wire runs into the screw foot");
assert(len-web >= 1.5); assert((head-hole)/2 >= 0.3);
module slot2(d) hull() for (s=[-1,1]) translate([hx,hy+s*travel]) circle(d=d);
module lowplan() polygon([[-w/2,y_teeth-0.01],[gl,y_grip-0.5],[gl,y_end],[gr+0.01,y_end],[gr+0.01,y_grip-0.5],[w/2,y_teeth-0.01]]);
module plug() difference() {
  union() {
    translate([-w/2,0.3,floor_z+0.3]) cube([w,3.55,top-floor_z-0.3]);
    translate([-w/2,3.8,low]) cube([w,y_teeth-3.8,top-low]);
    translate([0,0,low]) linear_extrude(top-low) lowplan();
    translate([0,0,part_h+0.5]) linear_extrude(top-part_h-0.5) hull() { translate([-w/2,0.3]) square([w,3.5]); lowplan(); translate([gr,11.4]) square([well+2*wall,yf-11.4]); }
    for (x=[gr,hx+well/2]) translate([x,12.6,relief]) cube([wall,yf-12.6,top-relief]);
    translate([gr+0.01,13,relief]) cube([well+2*wall-0.02,yf-13,web-relief]);
    linear_extrude(web) intersection() { slot2(4); translate([0,13]) square([20,yf-13]); }
  }
  for (i=[-2:2]) {
    translate([tx(i)-slot/2,-1,-1]) cube([slot,6,1+ceil_z]);
    translate([0,0,-1]) linear_extrude(1+ceil_z) hull() { translate([tx(i),5]) circle(d=slot); translate([gx(i),y_grip]) circle(d=slot+0.1); }
    translate([gx(i)-grip_w/2,y_grip,-1]) cube([grip_w,20,1+cz+ins/2]);
  }
  translate([hx-well/2,13,web]) cube([well,10,20]);
  translate([0,0,-1]) linear_extrude(1+web-skin) slot2(hole);
}
module socket() { color([.25,.25,.25]) {
  translate([-5.705,0,0]) cube([11.41,3.85,floor_z]);
  translate([-5.705,-2,0]) cube([11.41,2,1.86]);
  for (s=[0,1]) mirror([s,0,0]) { translate([4.125,0,0]) cube([1.58,4.92,1.86]); } }
  color("gold") for (i=[-2:2]) translate([tx(i)-blade_t/2,0,0]) cube([blade_t,1.1,blade_z]); }
module board() { color("steelblue") difference() { translate([-12,-6,-1]) cube([28,22,1]); translate([hx,hy,-2]) cylinder(d=5,h=4); }
  color("silver") translate([hx,hy,-1]) cylinder(d=4.05,h=1); }
module parts() color([.35,.35,.35]) { translate([7.6,9.6,0]) cube([2.1,2.2,part_h]); translate([10.6,9.4,0]) cube([1,3,part_h]); translate([7.1,-4.6,0]) cube([7,7.1,3]);
  translate([-11.2,3.2,0]) cube([3,3.4,1.2]); translate([-11,8.4,0]) cube([2.9,1.1,1.2]); }
module wire(i) color(i>0?"red":i==0?"white":[.1,.1,.1]) translate([0,0,cz]) {
  hull() { translate([tx(i),0.4,0]) sphere(d=bare); translate([tx(i),5,0]) sphere(d=bare); }
  hull() { translate([tx(i),5,0]) sphere(d=bare); translate([gx(i),y_grip,0]) sphere(d=bare); }
  translate([gx(i),y_grip+0.2,0]) rotate([-90,0,0]) cylinder(d=ins,h=16); }
if (part=="plug") translate([0,0,top]) rotate([180,0,0]) plug();
if (part=="wired") translate([0,0,top]) rotate([180,0,0]) { color("orange") plug(); for(i=[-2:2]) wire(i); }
if (part=="assembly") { board(); parts(); socket(); translate([0,0,explode]) { color("orange",0.8) plug(); for(i=[-2:2]) wire(i); color("gold") translate([hx,hy,web+explode*0.6]) { cylinder(d=head,h=0.6); translate([0,0,-len]) cylinder(d=thread,h=len); } } }
if (part=="clash") intersection() { translate([0,0,lift]) plug(); union() { socket(); parts(); translate([-30,-30,-1.01]) cube([60,60,1]); } }
