# The tape deck that is the now-playing screen, drawn by Blender.
# plate-up and plate-down are the whole front with all keys up, and all down. The numbered pictures
# are only the door, each taken twice, with a black and with a white cassette, so that the Brick can
# put the colours of any album on it afterwards.
# blender -b --python scene.py -- <folder> <samples> [plate | frame ...]
import bpy, math, sys, os
from mathutils import Matrix, Vector

args = sys.argv[sys.argv.index("--") + 1:]
out, samples = args[0], int(args[1])
N = 30                         # pictures from the closed door to the cassette being gone
frames = [int(a) for a in args[2:] if a != "plate"] if args[2:] else range(N)
plates = "plate" in args or not args[2:]
W, H, AXIS = 1024, 768, 236    # the screen, and the line that the camera looks at
ZONE = (150, 0, 874, 470)      # the part around the door; the same as zone in deck.go
FAR = 22                       # from the cassette to the camera; 1 is 100 pixels
OPEN, LIFT = math.radians(25), 5.0
HINGE = (446, -0.35)

def at(x, y): return ((x - W / 2) / 100, (AXIS - y) / 100)

bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
bpy.ops.preferences.addon_enable(module="cycles")
p = bpy.context.preferences.addons["cycles"].preferences
p.compute_device_type = "METAL"; p.get_devices()
for d in p.devices: d.use = d.type == "METAL"
sc.render.engine = "CYCLES"
sc.cycles.device = "GPU"
sc.cycles.samples = samples
sc.cycles.use_denoising = True
sc.cycles.seed = 7
sc.cycles.max_bounces = 6
sc.cycles.transparent_max_bounces = 12
sc.render.resolution_x, sc.render.resolution_y = W, H
sc.render.film_transparent = True
sc.render.use_persistent_data = True
sc.render.image_settings.file_format = "PNG"
sc.render.image_settings.color_mode = "RGBA"
sc.render.image_settings.color_depth = "16"
sc.view_settings.view_transform = "Standard"

def material(name, colour, rough=0.4, metal=0.0, coat=0.0, glow=0.0):
    m = bpy.data.materials.new(name); m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"].inputs
    b["Base Color"].default_value = (*colour, 1)
    b["Roughness"].default_value, b["Metallic"].default_value = rough, metal
    b["Coat Weight"].default_value, b["Coat Roughness"].default_value = coat, 0.08
    if glow: b["Emission Color"].default_value, b["Emission Strength"].default_value = (*colour, 1), glow
    return m

def outline(curve, x0, y0, x1, y1, r):
    s = curve.splines.new("POLY"); pts = []
    for cx, cy, a in ((x1 - r, y0 + r, -90), (x1 - r, y1 - r, 0), (x0 + r, y1 - r, 90), (x0 + r, y0 + r, 180)):
        for i in range(17):
            t = math.radians(a + i * 90 / 16)
            pts.append((cx + r * math.cos(t), cy + r * math.sin(t)))
    s.points.add(len(pts) - 1)
    for q, (x, y) in zip(s.points, pts): q.co = (*at(x, y), 0, 1)
    s.use_cyclic_u = True

def plate(name, mat, back, front, *rects, bevel=0.03, parent=None):
    """a rounded plate in pixels; the second rect is a hole in the first"""
    c = bpy.data.curves.new(name, "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"
    for r in rects: outline(c, *r)
    c.extrude = max((front - back) / 2 - bevel, 0)
    c.bevel_depth, c.bevel_resolution, c.offset = bevel, 5, -bevel
    o = bpy.data.objects.new(name, c); sc.collection.objects.link(o)
    o.location.z = (front + back) / 2
    c.materials.append(mat)
    if parent: o.parent = parent; o.matrix_parent_inverse = parent.matrix_world.inverted()
    return o

def rod(mat, x, y, r, back, front, sides=48, parent=None):
    bpy.ops.mesh.primitive_cylinder_add(vertices=sides, radius=r / 100, depth=front - back, location=(*at(x, y), (front + back) / 2))
    o = bpy.context.object; o.data.materials.append(mat)
    if sides > 12: bpy.ops.object.shade_auto_smooth()
    b = o.modifiers.new("b", "BEVEL"); b.width, b.segments = 0.02, 3
    return o

chrome = material("chrome", (0.80, 0.85, 0.90), 0.16, 1.0)
dark = material("well", (0.035, 0.055, 0.075), 0.45)
steel = material("steel", (0.45, 0.5, 0.55), 0.3, 1.0)
pale = material("spindle", (0.75, 0.8, 0.84), 0.35)
rail = material("rail", (0.10, 0.14, 0.18), 0.35)
aqua = material("light", (0.12, 0.55, 1.0), glow=5.0)

# the front of the machine: brushed metal with holes for the door, the display, the keys and the sound
face = material("face", (0.47, 0.50, 0.53), 0.34, 0.85)
t = face.node_tree; b = t.nodes["Principled BSDF"]
place, grain, ramp = (t.nodes.new("ShaderNode" + k) for k in ("TexCoord", "TexNoise", "MapRange"))
stretch = t.nodes.new("ShaderNodeMapping"); stretch.inputs["Scale"].default_value = (0.5, 70, 1)
grain.inputs["Scale"].default_value, grain.inputs["Detail"].default_value = 3, 4
ramp.inputs["To Min"].default_value, ramp.inputs["To Max"].default_value = 0.27, 0.44
bump = t.nodes.new("ShaderNodeBump"); bump.inputs["Strength"].default_value = 0.035
for a, c in ((place.outputs["Object"], stretch.inputs[0]), (stretch.outputs[0], grain.inputs[0]), (grain.outputs[0], ramp.inputs[0]),
             (ramp.outputs[0], b.inputs["Roughness"]), (grain.outputs[0], bump.inputs["Height"]), (bump.outputs[0], b.inputs["Normal"])):
    t.links.new(a, c)
DOOR, SHOW, KEYS = (190, 23, 834, 445, 53), (120, 464, 904, 598, 20), (120, 636, 904, 750, 20)
dots = []
for left in (30, 878):                         # the sound comes out here
    for row in range(26):
        for col in range(8 - row % 2):
            x, y = left + 8 + col * 14.4 + row % 2 * 7.2, 40 + row * 15.4
            dots.append((x - 4, y - 4, x + 4, y + 4, 3.99))
plate("face", face, -1.7, 0.06, (-90, -90, W + 90, H + 90, 5), DOOR, SHOW, KEYS, *dots, bevel=0.03)
plate("behind", dark, -1.75, -0.5, (-90, -90, 172, H, 5), bevel=0)
plate("behind", dark, -1.75, -0.5, (852, -90, W + 90, H, 5), bevel=0)
plate("floor", dark, -1.75, -1.35, (150, 10, 874, 460, 50))
plate("light", aqua, -1.34, -1.28, (300, 32, 724, 38, 3), bevel=0.0)
for x in (512 - 108, 512 + 108):               # the spindles that turn the reels
    rod(steel, x, 230, 30, -1.36, -1.05)
    rod(pale, x, 230, 15, -1.36, -0.25)
    for i in range(3):
        o = rod(pale, x, 230, 4, -0.9, -0.3, 12)
        a = i * 2 * math.pi / 3; o.location.x += 0.165 * math.cos(a); o.location.y += 0.165 * math.sin(a)
plate("heads", steel, -1.36, -0.75, (440, 354, 584, 414, 12))
plate("head", chrome, -0.9, -0.6, (482, 342, 542, 384, 8))
for x in (404, 620): rod(rail, x, 376, 22, -1.36, -0.6)

# the display: dark glass in a chrome frame; the Brick writes on it
night = material("night", (0.003, 0.010, 0.016), 0.10)
night.node_tree.nodes["Principled BSDF"].inputs["Specular IOR Level"].default_value = 0.10
plate("glass", night, -0.5, -0.04, (118, 462, 906, 600, 20), bevel=0)
plate("frame", chrome, -0.04, 0.13, (114, 458, 910, 604, 26), (122, 466, 902, 596, 18), bevel=0.03)

# the keys, in a dark slot
plate("slot", dark, -1.6, -0.62, (110, 626, 914, 760, 5), bevel=0)
key = material("key", (0.74, 0.78, 0.81), 0.30, coat=0.5)
sign = material("sign", (0.03, 0.06, 0.10), 0.5)
lit = material("lit", (0.01, 0.30, 1.0), glow=1.6)
keys = []
def polygon(name, mat, pts, z, parent):
    c = bpy.data.curves.new(name, "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"
    for ps in pts:
        q = c.splines.new("POLY"); q.points.add(len(ps) - 1); q.use_cyclic_u = True
        for p0, (x, y) in zip(q.points, ps): p0.co = (*at(x, y), 0, 1)
    o = bpy.data.objects.new(name, c); sc.collection.objects.link(o); c.materials.append(mat)
    o.location.z = z; o.parent = parent
    return o
def arrow(x, y, d, w=20, h=13): return [(x - d * w / 2, y - h), (x + d * w / 2, y), (x - d * w / 2, y + h)]
def post(x, y, w=5, h=13): return [(x - w / 2, y - h), (x + w / 2, y - h), (x + w / 2, y + h), (x - w / 2, y + h)]
for n in range(5):
    x0 = 125 + n * 155.2; x, y = x0 + 76.6, 693
    k = plate("key", key, -0.55, 0.36, (x0, 641, x0 + 153.2, 745, 14), bevel=0.06)
    signs = [[arrow(x - 1, y, -1), arrow(x + 17, y, -1), post(x - 16, y)], [arrow(x - 9, y, -1), arrow(x + 10, y, -1)],
             [arrow(x - 13, y, 1, 24, 14), post(x + 9, y, 6, 14), post(x + 19, y, 6, 14)],
             [arrow(x - 10, y, 1), arrow(x + 9, y, 1)], [arrow(x - 17, y, 1), arrow(x + 1, y, 1), post(x + 16, y)]][n]
    s = polygon("sign", sign, signs, 0.36 + 0.004 - k.location.z, k)
    keys.append((k, s, n))
def press(down):
    for k, s, n in keys:
        k.location.z = (-0.55 + 0.36) / 2 - (0.30 if down else 0)
        s.data.materials[0] = lit if down and n == 2 else sign   # Play lights up
    bpy.context.view_layer.update()

# the door, on its hinge
hinge = bpy.data.objects.new("hinge", None); sc.collection.objects.link(hinge)
hinge.location = (0, at(0, HINGE[0])[1], HINGE[1])
bpy.context.view_layer.update()
plate("ring", chrome, -0.02, 0.20, (193, 26, 831, 442, 50), (203, 36, 821, 432, 40), bevel=0.04, parent=hinge)
for x in (194, 822): plate("rail", rail, -0.85, -0.03, (x, 244, x + 8, 438, 3), bevel=0.01, parent=hinge)
plate("lip", rail, -0.85, -0.03, (200, 432, 824, 439, 3), bevel=0.01, parent=hinge)
glass = bpy.data.materials.new("glass"); glass.use_nodes = True
t = glass.node_tree; t.nodes.clear()
o, m, a, b, f = (t.nodes.new("ShaderNode" + k) for k in ("OutputMaterial", "MixShader", "BsdfTransparent", "BsdfGlossy", "Fresnel"))
a.inputs["Color"].default_value = (0.96, 0.985, 1, 1)
b.inputs["Roughness"].default_value = 0.03
f.inputs["IOR"].default_value = 1.6
weak = t.nodes.new("ShaderNodeMath"); weak.operation = "MULTIPLY"; weak.inputs[1].default_value = 0.22 # clear, or covers look grey
t.links.new(f.outputs[0], weak.inputs[0]); t.links.new(weak.outputs[0], m.inputs[0]); t.links.new(a.outputs[0], m.inputs[1]); t.links.new(b.outputs[0], m.inputs[2]); t.links.new(m.outputs[0], o.inputs[0])
plate("glass", glass, 0.12, 0.12, (200, 33, 824, 435, 43), bevel=0.0, parent=hinge).visible_shadow = False

SHELL = (207, 40, 817, 428)
tape = material("cassette", (0, 0, 0), 0.42)
tape.node_tree.nodes["Principled BSDF"].inputs["Specular IOR Level"].default_value = 0.08
cassette = plate("cassette", tape, -0.72, 0, (*SHELL, 36), bevel=0.03, parent=hinge)

# light: a wide soft box above, a weak one below, and stripes behind the camera for the glass
world = bpy.data.worlds.new("w"); sc.world = world; world.use_nodes = True
world.node_tree.nodes["Background"].inputs[0].default_value = (0.80, 0.90, 1.0, 1)
world.node_tree.nodes["Background"].inputs[1].default_value = 0.62
def lamp(where, to, size, power, colour=(1, 1, 1)):
    l = bpy.data.lights.new("l", "AREA"); l.shape, l.size, l.size_y, l.energy, l.color = "RECTANGLE", *size, power, colour
    o = bpy.data.objects.new("l", l); sc.collection.objects.link(o)
    o.location = where; o.rotation_euler = (Vector(to) - Vector(where)).to_track_quat("-Z", "Y").to_euler()
    return o
lamp((-5, 11, 13), (0, 0, 0), (12, 6), 1500, (1, 0.98, 0.95))
stripe = bpy.data.materials.new("stripe"); stripe.use_nodes = True
t = stripe.node_tree; t.nodes.clear()
e, o = t.nodes.new("ShaderNodeEmission"), t.nodes.new("ShaderNodeOutputMaterial")
e.inputs[1].default_value = 5; t.links.new(e.outputs[0], o.inputs[0])
for x, w in ((-5.2, 3.0), (-2.6, 0.7)):
    bpy.ops.mesh.primitive_plane_add(size=1, location=(x, 0, 30), rotation=(math.pi, 0, math.radians(24)))
    o = bpy.context.object; o.scale = (w, 160, 1); o.data.materials.append(stripe)
    o.visible_diffuse = o.visible_shadow = False

cam = bpy.data.cameras.new("c"); cam.angle = 2 * math.atan(W / 200 / FAR)
c = bpy.data.objects.new("c", cam); c.location = (0, 0, FAR); cam.shift_y = (AXIS - H / 2) / W; sc.collection.objects.link(c); sc.camera = c

def smooth(x): x = max(0, min(x, 1)); return x * x * (3 - 2 * x)

rest = cassette.location.copy()
def pose(n):
    u = n / (N - 1)
    hinge.rotation_euler.x = OPEN * smooth(u / 0.56)
    cassette.location.y = rest.y + LIFT * max(0, (u - 0.40) / 0.60) ** 1.8
    bpy.context.view_layer.update()

def corners():
    """where the four corners of the cassette's front are on the screen, in pixels"""
    res = []
    turn = hinge.matrix_world @ cassette.matrix_parent_inverse @ Matrix.Translation((0, cassette.location.y - rest.y, 0))
    for x, y in ((SHELL[0], SHELL[1]), (SHELL[2], SHELL[1]), (SHELL[2], SHELL[3]), (SHELL[0], SHELL[3])):
        v = turn @ Vector((*at(x, y), 0)); k = 100 * FAR / (FAR - v.z)
        res += [W / 2 + v.x * k, AXIS - v.y * k]
    return res

def shoot(name, box=None):
    r = sc.render
    r.use_border = r.use_crop_to_border = box is not None
    if box: r.border_min_x, r.border_max_x, r.border_min_y, r.border_max_y = box[0] / W, box[2] / W, 1 - box[3] / H, 1 - box[1] / H
    r.filepath = os.path.join(out, name + ".png")
    bpy.ops.render.render(write_still=True)

press(False)
if plates:
    pose(0)
    shoot("plate-up")
    press(True); shoot("plate-down", (0, 610, W, H)); press(False)
for n in frames:
    pose(n)
    with open(os.path.join(out, "%02d.txt" % n), "w") as f: f.write(" ".join("%.4f" % v for v in corners()))
    for name, v in (("black", 0.0), ("white", 1.0)):
        tape.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value = (v, v, v, 1)
        shoot("%02d-%s" % (n, name), ZONE)
