# The red Brick, for the demo film. Units: 1 = 10 mm; front at z=0, looking down -z; y up.
# blender -b --python scene.py -- <folder> <samples> <what...>
import bpy, math, sys, os, random
from mathutils import Vector, Matrix
args = sys.argv[sys.argv.index("--") + 1:]
out, samples, what = args[0], int(args[1]), args[2:]
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
bpy.ops.preferences.addon_enable(module="cycles")
p = bpy.context.preferences.addons["cycles"].preferences
p.compute_device_type = "METAL"; p.get_devices()
for d in p.devices: d.use = d.type == "METAL"
sc.render.engine = "CYCLES"; sc.cycles.device = "GPU"; sc.cycles.samples = samples; sc.cycles.use_denoising = True
sc.cycles.max_bounces = 6; sc.cycles.seed = 5; sc.render.use_persistent_data = True
sc.view_settings.view_transform = "Standard"
im = sc.render.image_settings; im.file_format = "OPEN_EXR"; im.color_depth = "16"

def mat(name, c, rough=0.4, metal=0.0, coat=0.0):
    m = bpy.data.materials.new(name); m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"].inputs
    b["Base Color"].default_value = (*c, 1); b["Roughness"].default_value = rough
    b["Metallic"].default_value = metal; b["Coat Weight"].default_value = coat
    return m
def lit(m, c, k):
    b = m.node_tree.nodes["Principled BSDF"].inputs
    b["Emission Color"].default_value = (*c, 1); b["Emission Strength"].default_value = k
def link(o, parent=None):
    sc.collection.objects.link(o)
    if parent: o.parent = parent
    return o
def outline(c, x0, y0, x1, y1, r):
    """r: one radius, or top left, top right, bottom right, bottom left"""
    r = r if isinstance(r, tuple) else (r,) * 4
    s = c.splines.new("POLY"); pts = []
    for cx, cy, a, q in ((x1 - r[1], y1 - r[1], 0, r[1]), (x0 + r[0], y1 - r[0], 90, r[0]), (x0 + r[3], y0 + r[3], 180, r[3]), (x1 - r[2], y0 + r[2], 270, r[2])):
        for i in range(13):
            t = math.radians(a + i * 7.5); pts.append((cx + q * math.cos(t), cy + q * math.sin(t)))
    s.points.add(len(pts) - 1); s.use_cyclic_u = True
    for q, (x, y) in zip(s.points, pts): q.co = (x, y, 0, 1)
def poly(c, pts):
    s = c.splines.new("POLY"); s.points.add(len(pts) - 1); s.use_cyclic_u = True
    for q, (x, y) in zip(s.points, pts): q.co = (x, y, 0, 1)
def solid(name, m, back, front, *shapes, bevel=0.03, parent=None):
    c = bpy.data.curves.new(name, "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"
    for s in shapes: outline(c, *s) if len(s) == 5 and not isinstance(s[0], tuple) else poly(c, s)
    c.extrude = max((front - back) / 2 - bevel, 0); c.bevel_depth, c.bevel_resolution, c.offset = bevel, 5, -bevel
    o = link(bpy.data.objects.new(name, c), parent); o.location.z = (front + back) / 2; c.materials.append(m)
    return o
def words(t, m, x, y, z, size, parent=None, font=None, rot=0, shear=0):
    c = bpy.data.curves.new(t, "FONT"); c.body, c.size, c.align_x, c.align_y, c.extrude, c.shear = t, size, "CENTER", "CENTER", 0.002, shear
    if font: c.font = bpy.data.fonts.load(font, check_existing=True)
    o = link(bpy.data.objects.new(t, c), parent); o.location = (x, y, z); o.rotation_euler.z = rot; c.materials.append(m)
    return o

RED = (0.47, 0.020, 0.013)
body = mat("body", RED, 0.42); keyred = mat("keys", (0.27, 0.010, 0.008), 0.36, coat=0.15)
mark = mat("mark", (0.55, 0.10, 0.08), 0.5); black = mat("black", (0.004, 0.004, 0.005), 0.12, coat=0.5)
hole = mat("hole", (0.01, 0.003, 0.003), 0.8); grey = mat("grey", (0.16, 0.16, 0.17), 0.45)

# the case: 73 x 110 x 20 mm, square at the top, round at the bottom
HW, HH, DEEP = 3.65, 5.5, 2.0
GL = (-3.38, 0.28, 3.38, 5.28)                       # the glass
SCR = (-3.12, 0.55, 3.12, 5.23 - 0.0)                # the lit part, 4:3
SCR = (-3.12, 0.44, 3.12, 5.12)
def ring(x, y, r): return [(x + r * math.cos(i * math.pi / 32), y + r * math.sin(i * math.pi / 32)) for i in range(64)]
PADX, PADY, a, l = -2.12, -1.28, 0.31, 0.98
def cross(g):
    A, L = a + g, l + g
    return [(-A + PADX, L + PADY), (-A + PADX, A + PADY), (-L + PADX, A + PADY), (-L + PADX, -A + PADY), (-A + PADX, -A + PADY), (-A + PADX, -L + PADY),
            (A + PADX, -L + PADY), (A + PADX, -A + PADY), (L + PADX, -A + PADY), (L + PADX, A + PADY), (A + PADX, A + PADY), (A + PADX, L + PADY)]
AX, AY, AR = 2.02, -1.28, 0.36
FACE = {"X": (AX, AY + .72), "A": (AX + .72, AY), "B": (AX, AY - .72), "Y": (AX - .72, AY)}
LOW = {"MENU": (-.98, -4.45), "SELECT": (0, -4.45), "START": (.98, -4.45)}
FK = {"F1": (-.52, -.18), "F2": (.52, -.18)}
dots = [ring(sx * 2.45 + (i - 3) * .17 + (j - .5) * .085, -4.36 - j * .17, .048) for sx in (-1, 1) for j in (0, 1) for i in range(7)]
cuts = [cross(.05)] + [ring(x, y, AR + .04) for x, y in FACE.values()] + [ring(x, y, .27) for x, y in LOW.values()] + \
       [(x - .40, y - .155, x + .40, y + .155, .15) for x, y in FK.values()] + dots
GAP = 0.02
SLY = 3.55                                           # the slider's slot on the right side
solid("front", body, -0.55, 0, (-HW, -HH, HW, HH, (.06, .06, .62, .62)), (GL[0] - GAP, GL[1] - GAP, GL[2] + GAP, GL[3] + GAP, .10), *cuts, bevel=0.05)
solid("floor", hole, -0.62, -0.5, (-HW + .1, -HH + .1, HW - .1, HH - .1, (.06, .06, .6, .6)), bevel=0)
back = solid("back", body, -DEEP, -0.5, (-HW, -HH, HW, HH, (.06, .06, .62, .62)), bevel=0.05)
bpy.context.view_layer.update()
bpy.context.view_layer.objects.active = back; back.select_set(True); bpy.ops.object.convert(target="MESH"); back = bpy.context.object
for f in back.data.polygons: f.use_smooth = False
def slot(y, h, w, x0=HW - .28, z=-1.0):
    c = bpy.data.curves.new("cut", "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"; outline(c, -w / 2, -h / 2, w / 2, h / 2, w / 2 - .001); c.extrude = .3
    o = link(bpy.data.objects.new("cut", c)); o.rotation_euler = (0, math.pi / 2, 0); o.location = (x0 + .3, y, z)
    bpy.context.view_layer.update(); bpy.ops.object.select_all(action="DESELECT"); o.select_set(True); bpy.context.view_layer.objects.active = o; bpy.ops.object.convert(target="MESH")
    k = back.modifiers.new("cut", "BOOLEAN"); k.object = bpy.context.object; k.solver = "EXACT"; bpy.context.object.hide_render = True
slot(SLY, 1.15, .36)
slot(1.95, .82, .36, HW - .1)
def side(name, m, y, h, w, x, z=-1.0, deep=.2, bevel=.04):
    c = bpy.data.curves.new(name, "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"; outline(c, -w / 2, -h / 2, w / 2, h / 2, w / 2 - .001)
    c.extrude = deep / 2 - bevel; c.bevel_depth, c.bevel_resolution, c.offset = bevel, 4, -bevel
    o = link(bpy.data.objects.new(name, c)); o.rotation_euler = (0, math.pi / 2, 0); o.location = (x - deep / 2, y, z); c.materials.append(m); return o
pit = side("pit", hole, SLY, 1.1, .33, HW - .22, deep=.06, bevel=0.005)
knob = side("knob", grey, SLY, .62, .31, HW - .02, deep=.18)
for i in range(7):
    r = side("rib", grey, (i - 3) * .066, .03, .24, .0, z=0, deep=.03, bevel=.008); r.rotation_euler = (0, 0, 0); r.parent = knob; r.location = (0, (i - 3) * .066, .1)
    r.scale = (1, 1, 1)
power = side("power", mat("power", (0.015, .28, .24), .35), 1.95, .76, .31, HW + .03)

solid("glass", black, -0.4, 0.012, (*GL, .08), bevel=0.012)
S = bpy.data.materials.new("screen"); S.use_nodes = True; n = S.node_tree; n.nodes.clear()
emi, o = n.nodes.new("ShaderNodeEmission"), n.nodes.new("ShaderNodeOutputMaterial"); n.links.new(emi.outputs[0], o.inputs[0]); emi.inputs[1].default_value = 0
SG = solid("screen", S, 0.0135, 0.0135, (*SCR, .001), bevel=0); SG.visible_shadow = False

# keys that move
keys = {}
pad = link(bpy.data.objects.new("pad", None)); pad.location = (PADX, PADY, -.25)
o = solid("cross", keyred, -.5, .17, cross(0), bevel=.07); bpy.context.view_layer.update(); o.location = (-PADX, -PADY, -.165 + .25); o.parent = pad
def tri(x, y, r): return [(x + r * math.cos(math.radians(t)), y + r * math.sin(math.radians(t))) for t in range(30, 390, 60)]
def trio(z, x, y, r, parent, m=mark):
    for dx, dy in ((0, r), (-r * .95, -r * .62), (r * .95, -r * .62)):
        t = solid("hex", m, z, z, tri(x + dx, y + dy, r * .82), bevel=0, parent=parent)
trio(.43, 0, 0, .10, pad)
F = "/System/Library/Fonts/Supplemental/Arial Bold.ttf"
def button(name, x, y, r, z):
    e = link(bpy.data.objects.new(name, None)); e.location = (x, y, 0)
    o = solid(name, keyred, -.5, z, ring(0, 0, r), bevel=.09, parent=e); keys[name] = e; return e
for k, (x, y) in FACE.items(): words(k, mark, 0, 0, .132, .36, button(k, x, y, AR, .13), F)
trio(.082, 0, 0, .07, button("MENU", *LOW["MENU"], .235, .08))
solid("sel", mark, .082, .082, (-.10, -.06, .10, .06, .03), bevel=0, parent=button("SELECT", *LOW["SELECT"], .235, .08))
solid("play", mark, .082, .082, [(-.07, -.1), (.1, 0), (-.07, .1)], bevel=0, parent=button("START", *LOW["START"], .235, .08))
words("TRIMUI ▲ BRICK".replace("▲ ", ""), mat("print", (.30, .012, .008), .5), -2.3, .07, .003, .19, None, F)

# lights: F keys, the bar on the top edge, and the triggers at the back
lamps = []
for i in range(8):
    m = mat(f"bar{i}", (.7, .7, .7), .5); w = 5.0 / 8
    o = solid("bar", m, -.35, .0, (-2.5 + i * w, 0, -2.5 + (i + 1) * w - .015, .10, .02), bevel=.01); o.location = (0, HH + .0, -.85); lamps.append(m)
for k in ("F2", "F1"):
    x, y = FK[k]; m = mat(k, (.75, .72, .72), .4); e = link(bpy.data.objects.new(k, None)); e.location = (x, y, 0)
    solid(k, m, -.4, .05, (-.36, -.12, .36, .12, .118), bevel=.03, parent=e); keys[k] = e; lamps.append(m)
for x0, x1, z in ((-3.4, -1.9, -2.15), (-1.85, -1.0, -2.15), (1.0, 1.85, -2.15), (1.9, 3.4, -2.15)):  # L1 L2 R2 R1
    m = mat("t", (.7, .7, .7), .5); solid("t", m, -.3, 0, (x0, 4.35, x1, 5.62, .1), bevel=.04).location.z = z; lamps.append(m)

# stickers, as on the boot picture
cream, ink = mat("cream", (.86, .82, .72), .45), mat("ink", (.012, .009, .008), .45)
blue, red2, yellow = mat("blue", (.02, .09, .52), .4), mat("red", (.62, .02, .012), .4), mat("yellow", (.95, .52, .01), .45)
JP = "/System/Library/Fonts/ヒラギノ角ゴシック W8.ttc"
def group(x, y, r, s=1):
    e = link(bpy.data.objects.new("sticker", None)); e.location = (x, y, 0); e.rotation_euler.z = math.radians(r); e.scale = (s, s, 1); return e
Z = .004
g = group(-2.35, -3.28, 8); solid("s", cream, Z, Z, ring(0, 0, .62), bevel=0, parent=g); solid("s", ink, Z * 2, Z * 2, ring(0, 0, .55), ring(0, 0, .49), bevel=0, parent=g); words("28", ink, 0, 0, Z * 2, .72, g, F, shear=.25)
g = group(2.45, -3.45, 14); solid("s", cream, Z, Z, (-.95, -.36, .95, .36, .355), bevel=0, parent=g)
solid("s", blue, Z * 2, Z * 2, (-.87, -.28, 0, .28, (.275, .001, .001, .275)), bevel=0, parent=g); solid("s", red2, Z * 2, Z * 2, (0, -.28, .87, .28, (.001, .275, .275, .001)), bevel=0, parent=g)
words("ゲーム中", cream, 0, -.02, Z * 3, .30, g, JP)
g = group(0, -2.45, -4); solid("s", cream, Z, Z, (-.37, -1.12, .37, 1.12, .05), bevel=0, parent=g); solid("s", ink, Z * 2, Z * 2, (-.33, -1.08, .33, 1.08, .04), bevel=0, parent=g)
for i, c in enumerate("ブリック"): words(c, cream, 0, .76 - i * .51, Z * 3, .48, g, JP)
g = group(-1.12, -3.35, 5); solid("s", ink, Z, Z, [(0, .40), (.43, -.33), (-.43, -.33)], bevel=0, parent=g); solid("s", yellow, Z * 2, Z * 2, [(0, .31), (.35, -.28), (-.35, -.28)], bevel=0, parent=g); words("!", ink, 0, -.05, Z * 3, .46, g, F)
g = group(1.12, -3.02, 3); solid("s", yellow, Z, Z, (-.52, -.20, .52, .20, .03), bevel=0, parent=g); words("TURBO", ink, 0, 0, Z * 2, .27, g, F, shear=.25)

# a dark desk far behind, and light
desk = mat("desk", (.018, .017, .022), .5)
bpy.ops.mesh.primitive_plane_add(size=200, location=(0, 0, -2.75)); bpy.context.object.data.materials.append(desk)
w = bpy.data.worlds.new("w"); sc.world = w; w.use_nodes = True
w.node_tree.nodes["Background"].inputs[0].default_value = (.55, .7, 1, 1); w.node_tree.nodes["Background"].inputs[1].default_value = .10
suns = []
def lamp(at, to, size, power, c):
    l = bpy.data.lights.new("l", "AREA"); l.shape, l.size, l.size_y, l.energy, l.color = "RECTANGLE", *size, power, c
    o = link(bpy.data.objects.new("l", l)); o.location = at; o.rotation_euler = (Vector(to) - Vector(at)).to_track_quat("-Z", "Y").to_euler(); suns.append(l)
lamp((-9, 9, 13), (0, 0, 0), (9, 5), 2700, (1, .95, .88)); lamp((11, 2, 7), (0, 0, 0), (2, 12), 800, (.65, .8, 1)); lamp((0, -13, 9), (0, -2, 0), (10, 3), 450, (1, .75, .6))
power_of = [l.energy for l in suns]

cam = bpy.data.cameras.new("c"); co = link(bpy.data.objects.new("c", cam)); sc.camera = co
def front():
    sc.render.resolution_x, sc.render.resolution_y = 1620, 2025
    co.location = (0, 0, 46); co.rotation_euler = (0, 0, 0); cam.sensor_fit = "VERTICAL"; cam.angle_y = 2 * math.atan(6.75 / 46)
def close():
    sc.render.resolution_x, sc.render.resolution_y = 1080, 1350
    co.location = (15.5, 5.2, 13.0); to = Vector((2.55, 3.05, -.6)); f = (to - co.location).normalized(); rt = f.cross(Vector((.10, 1, 0))).normalized(); up = rt.cross(f)
    co.rotation_euler = Matrix((rt, up, -f)).transposed().to_euler()
    cam.sensor_fit = "VERTICAL"; cam.angle_y = math.radians(23)
def corners():
    from bpy_extras.object_utils import world_to_camera_view as see
    r = sc.render; bpy.context.view_layer.update(); res = []
    for x, y in ((SCR[0], SCR[3]), (SCR[2], SCR[3]), (SCR[2], SCR[1]), (SCR[0], SCR[1])):
        v = see(sc, co, Vector((x, y, .0135))); res += [v.x * r.resolution_x, (1 - v.y) * r.resolution_y]
    return res
def shoot(name, box=None):
    r = sc.render; r.use_border = r.use_crop_to_border = bool(box)
    if box: r.border_min_x, r.border_max_x, r.border_min_y, r.border_max_y = box
    r.filepath = os.path.join(out, name + ".exr"); bpy.ops.render.render(write_still=True)
def daylight(on):
    for l, e in zip(suns, power_of): l.energy = e if on else 0
    w.node_tree.nodes["Background"].inputs[1].default_value = .10 if on else 0
def slide(v): knob.location.y = SLY + v * .22
for name, view in (("front", front), ("close", close)):
    view(); open(os.path.join(out, name + ".txt"), "w").write(" ".join("%.3f" % v for v in corners()))
    daylight(True); slide(-1)
    if name in what: shoot(name)
    if name == "close" and name in what:
        for i in range(1, 7): slide(-1 + i / 3); shoot("close-%d" % i)
        slide(-1)
    if name == "front" and "keys" in what:
        def press(k): keys[k].location.z = -.10
        for k in ("A", "B", "START", "SELECT"):
            keys[k].location.z = -.10; shoot("key-" + k); keys[k].location.z = 0
        for k, (rx, ry) in {"LEFT": (0, -1), "RIGHT": (0, 1), "UP": (-1, 0), "DOWN": (1, 0)}.items():
            pad.rotation_euler = (math.radians(5 * rx), math.radians(5 * ry), 0); shoot("key-" + k); pad.rotation_euler = (0, 0, 0)
    if name + "-lights" in what:              # each light alone, white, in the dark
        daylight(False)
        for i, m in enumerate(lamps if "screen-only" not in what or name == "close" else []): lit(m, (1, 1, 1), 6); shoot("%s-light-%02d" % (name, i)); lit(m, (0, 0, 0), 0)
        emi.inputs[1].default_value = 1; shoot(name + "-light-screen"); emi.inputs[1].default_value = 0
