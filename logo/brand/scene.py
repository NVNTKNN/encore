# The Encore mark, drawn by Blender: a console's D-pad in a music player's wheel, open so that it reads as an e.
# blender -b --python scene.py -- <out.png> <size> <samples> <red|silver> <hero|front>
import bpy, math, sys
from mathutils import Vector

out, size, samples, colour, view = sys.argv[sys.argv.index("--") + 1:]
bpy.ops.wm.read_factory_settings(use_empty=True)
sc = bpy.context.scene
bpy.ops.preferences.addon_enable(module="cycles")
p = bpy.context.preferences.addons["cycles"].preferences
p.compute_device_type = "METAL"; p.get_devices()
for d in p.devices: d.use = d.type == "METAL"
sc.render.engine = "CYCLES"
sc.cycles.device, sc.cycles.samples, sc.cycles.use_denoising = "GPU", int(samples), True
sc.render.resolution_x = sc.render.resolution_y = int(size)
sc.render.film_transparent = True
sc.render.image_settings.color_mode = "RGBA"
sc.view_settings.view_transform = "AgX"
sc.view_settings.look = "AgX - Medium High Contrast"

R, r = 2.0, 1.36                # the wheel
GAP = (-47, -13)                # its opening, in degrees, under the right arm
ARM, WIDE = 1.02, 0.335         # the D-pad

def material(name, colour, rough, metal=0, coat=0, spun=False):
    m = bpy.data.materials.new(name); m.use_nodes = True
    t = m.node_tree; b = t.nodes["Principled BSDF"]; i = b.inputs
    i["Base Color"].default_value = (*colour, 1)
    i["Roughness"].default_value, i["Metallic"].default_value = rough, metal
    i["Coat Weight"].default_value, i["Coat Roughness"].default_value = coat, 0.04
    if spun:                    # turned on a lathe: the light runs out from the middle in rays
        i["Anisotropic"].default_value = 0.85
        g = t.nodes.new("ShaderNodeTangent"); g.direction_type, g.axis = "RADIAL", "Z"
        t.links.new(g.outputs[0], i["Tangent"])
    return m

def solid(name, pts, low, high, bevel, mat):
    c = bpy.data.curves.new(name, "CURVE"); c.dimensions, c.fill_mode = "2D", "BOTH"
    s = c.splines.new("POLY"); s.points.add(len(pts) - 1)
    for q, (x, y) in zip(s.points, pts): q.co = (x, y, 0, 1)
    s.use_cyclic_u = True
    c.extrude, c.bevel_depth, c.bevel_resolution, c.offset = (high - low) / 2 - bevel, bevel, 8, -bevel
    o = bpy.data.objects.new(name, c); o.location.z = (high + low) / 2
    sc.collection.objects.link(o); c.materials.append(mat)
    return o

def soft(corners):              # corners: x, y, radius
    pts, n = [], len(corners)
    for k, (x, y, rad) in enumerate(corners):
        P = Vector((x, y)); a = (Vector(corners[k - 1][:2]) - P).normalized(); b = (Vector(corners[(k + 1) % n][:2]) - P).normalized()
        turn = math.acos(max(-1, min(1, a.dot(b)))); far = rad / math.tan(turn / 2)
        A, B = P + a * far, P + b * far; C = P + (a + b).normalized() * (rad / math.sin(turn / 2))
        u, v = math.atan2(*(A - C).yx), math.atan2(*(B - C).yx); d = (v - u + math.pi) % (2 * math.pi) - math.pi
        pts += [(C.x + rad * math.cos(u + d * j / 14), C.y + rad * math.sin(u + d * j / 14)) for j in range(15)]
    return pts

def wheel(R, r, a0, a1, round_):
    n = 220; arc = lambda q, s, e: [(q * math.cos(math.radians(s + (e - s) * k / n)), q * math.sin(math.radians(s + (e - s) * k / n))) for k in range(n + 1)]
    ends = lambda q: math.degrees(round_ / q)
    def corner(q, a, inward, first):   # rounded corners where the wheel is cut
        P = Vector((q * math.cos(math.radians(a)), q * math.sin(math.radians(a))))
        A = Vector((math.cos(math.radians(a)), math.sin(math.radians(a)))) * (q + inward * round_)
        b = a + (ends(q) if a == a0 else -ends(q))
        B = Vector((q * math.cos(math.radians(b)), q * math.sin(math.radians(b))))
        c = [tuple(A.lerp(P, t).lerp(P.lerp(B, t), t)) for t in [k / 12 for k in range(13)]]
        return c if first else c[::-1]
    return corner(R, a0, -1, True) + arc(R, a0 + ends(R), a1 - ends(R))[1:-1] + corner(R, a1, -1, False) + corner(r, a1, 1, True) + arc(r, a1 - ends(r), a0 + ends(r))[1:-1] + corner(r, a0, 1, False)

metal = material("wheel", {"red": (0.86, 0.018, 0.02), "silver": (0.80, 0.81, 0.83)}[colour], 0.25, 1, spun=True)
# never a red pad: a red cross is the Red Cross's
black = material("pad", (0.022, 0.023, 0.027), 0.26, 0, 1)
solid("wheel", wheel(R, r, GAP[1], 360 + GAP[0], 0.10), 0, 0.62, 0.075, metal)
w = WIDE; a = ARM; h = r + 0.12; top = 0.56   # the bar of the e runs into the wheel
c, k = 0.13, 0.09
pad = solid("pad", soft([(h, -w, c), (h, w, c), (w, w, k), (w, a, c), (-w, a, c), (-w, w, k), (-h, w, c), (-h, -w, c), (-w, -w, k), (-w, -a, c), (w, -a, c), (w, -w, k)]), 0.05, top, 0.07, black)
# the dimple under your thumb
bpy.ops.mesh.primitive_uv_sphere_add(segments=96, ring_count=48, radius=0.62, location=(0, 0, top + 0.53))
ball = bpy.context.object; ball.hide_render = True
bpy.context.view_layer.objects.active = pad; pad.select_set(True); ball.select_set(False)
bpy.ops.object.convert(target="MESH")
m = bpy.context.object.modifiers.new("dimple", "BOOLEAN"); m.object, m.operation, m.solver = ball, "DIFFERENCE", "EXACT"
for f in ball.data.polygons: f.use_smooth = True
# an arrow cut into each arm
for turn in range(4):
    t = turn * math.pi / 2; v = [(0.88, 0, 0.03), (0.68, 0.125, 0.03), (0.68, -0.125, 0.03)]
    cut = solid("arrow", [(x * math.cos(t) - y * math.sin(t), x * math.sin(t) + y * math.cos(t)) for x, y in soft(v)], top - 0.05, top + 0.2, 0.001, black)
    bpy.ops.object.select_all(action="DESELECT"); cut.select_set(True); bpy.context.view_layer.objects.active = cut
    bpy.ops.object.convert(target="MESH"); cut = bpy.context.object; cut.hide_render = True
    m = bpy.data.objects["pad"].modifiers.new("arrow", "BOOLEAN"); m.object, m.operation, m.solver = cut, "DIFFERENCE", "EXACT"

def lamp(at, size, power, colour=(1, 1, 1), y=None):
    l = bpy.data.lights.new("lamp", "AREA"); l.energy, l.color, l.size, l.shape = power, colour, size, "RECTANGLE"; l.size_y = y or size
    o = bpy.data.objects.new("lamp", l); o.location = at; o.rotation_euler = (Vector((0, 0, 0.3)) - Vector(at)).to_track_quat("-Z", "Y").to_euler(); sc.collection.objects.link(o)
lamp((-4.5, 4.5, 5), 1.1, 560, (1, 1, 1), 4.5)
lamp((5.2, 3.5, 3.6), 0.7, 330, (1, 0.94, 0.88), 6)
lamp((-3, -6, 3), 5, 170, (0.74, 0.85, 1), 0.7)
lamp((6, -4, 2.2), 0.6, 120, (0.8, 0.88, 1), 5)
wd = bpy.data.worlds.new("w"); sc.world = wd; wd.use_nodes = True
wd.node_tree.nodes["Background"].inputs[0].default_value = (0.21, 0.21, 0.23, 1)

cam = bpy.data.cameras.new("cam"); o = bpy.data.objects.new("cam", cam); sc.collection.objects.link(o); sc.camera = o
if view == "front":
    cam.type, cam.ortho_scale = "ORTHO", 4.3; o.location = (0, 0, 12)
else:
    cam.lens = 85; o.location = (-3.3, -3.7, 10.6); o.rotation_euler = (Vector((0, -0.02, 0.25)) - o.location).to_track_quat("-Z", "Y").to_euler()
    o.location *= 1.09
    # keep the wheel upright in the picture
    f = (Vector((0, 0, 0.25)) - o.location).normalized(); right = f.cross(Vector((0, 1, 0))).normalized(); up = right.cross(f)
    from mathutils import Matrix
    o.rotation_euler = Matrix((right, up, -f)).transposed().to_euler()
sc.render.filepath = out
bpy.ops.render.render(write_still=True)
