# Five screens of their time, front on. The picture is drawn on the glass afterwards; hole<N>.png says where the glass is.
# blender -b --python screens.py -- <folder> <samples> <era 1-5> <year> <folder with Poly Haven (CC0) textures>
import bpy, math, sys, random
from mathutils import Vector
out, samples, era, year, tex = sys.argv[sys.argv.index("--") + 1:][:5]; samples, era, year = int(samples), int(era), int(year)
bpy.ops.wm.read_factory_settings(use_empty=True); random.seed(4)
S = bpy.context.scene
F, H, HORIZON, FACE, EDGE = 1000, 1.26, 384, 6.9, 4.2      # the face stands 6.9 away, the ledge ends 4.2 away
U = FACE / F                                                # one pixel on the face
def X(x, d=FACE): return (x - 512) * d / F
def Z(y, d=FACE): return H - (y - HORIZON) * d / F
def now(v): return 70 + (v - 1978) / 32 * 400
cam = bpy.data.cameras.new("c"); cam.sensor_width, cam.lens, cam.shift_y = 36, F / 1024 * 36, -(384 - HORIZON) / 1024
c = bpy.data.objects.new("c", cam); S.collection.objects.link(c); c.location, c.rotation_euler = (0, 0, H), (math.pi / 2, 0, 0); S.camera = c

def mat(name, colour=(.5, .5, .5), rough=.5, metal=0, glow=0, coat=0, clear=0, brushed=None, grain=0, stain=0, sss=0):
    m = bpy.data.materials.new(name); m.use_nodes = True; t = m.node_tree; N, L = t.nodes, t.links.new; n = N["Principled BSDF"]; b = n.inputs
    colour = tuple(x ** 2.2 for x in colour)
    b["Base Color"].default_value = b["Emission Color"].default_value = (*colour, 1)
    b["Roughness"].default_value, b["Metallic"].default_value, b["Emission Strength"].default_value = rough, metal, glow
    b["Coat Weight"].default_value, b["Transmission Weight"].default_value, b["Coat Roughness"].default_value = coat, clear, .06
    def noise(scale, detail=4):
        g, mp, q = N.new("ShaderNodeNewGeometry"), N.new("ShaderNodeMapping"), N.new("ShaderNodeTexNoise")
        mp.inputs["Scale"].default_value = scale; q.inputs["Scale"].default_value = 1; q.inputs["Detail"].default_value = detail
        L(g.outputs["Position"], mp.inputs[0]); L(mp.outputs[0], q.inputs["Vector"]); return q.outputs[0]
    def spread(v, a, z): q = N.new("ShaderNodeMapRange"); q.inputs[1].default_value, q.inputs[2].default_value, q.inputs[3].default_value, q.inputs[4].default_value = .3, .7, a, z; L(v, q.inputs[0]); return q.outputs[0]
    def bump(v, k, dist): q = N.new("ShaderNodeBump"); q.inputs["Strength"].default_value, q.inputs["Distance"].default_value = k, dist; L(v, q.inputs["Height"]); L(q.outputs[0], b["Normal"])
    if brushed: v = noise(brushed, 3); bump(v, .16, .004); L(spread(v, rough - .07, rough + .09), b["Roughness"])
    elif grain: bump(noise((170, 170, 170), 2), grain, .004); L(spread(noise((2.2, 2.2, 2.2), 8), rough - .09, rough + .07), b["Roughness"])
    else: L(spread(noise((3, 3, 3), 8), max(rough - .03, 0), rough + .05), b["Roughness"])      # handled, not new
    if stain:
        r = N.new("ShaderNodeValToRGB"); L(noise((.55, .55, .8), 5), r.inputs[0]); r.color_ramp.elements[0].position, r.color_ramp.elements[1].position = .3, .7
        r.color_ramp.elements[0].color = (*colour, 1); r.color_ramp.elements[1].color = (colour[0] * (1 + stain * .2), colour[1] * (1 - stain * .3), colour[2] * (1 - stain), 1); L(r.outputs[0], b["Base Color"])
    return m
def wood(name, dark=1, rough=None, scale=.42, turn=0, coat=.15, warm=(1, 1, 1), flat=False):
    m = bpy.data.materials.new(name); m.use_nodes = True; t = m.node_tree; N, L = t.nodes, t.links.new; b = N["Principled BSDF"].inputs; b["Coat Weight"].default_value, b["Coat Roughness"].default_value = coat, .18
    g, mp = N.new("ShaderNodeTexCoord"), N.new("ShaderNodeMapping"); mp.inputs["Scale"].default_value = (scale,) * 3; mp.inputs["Rotation"].default_value = (0, 0, turn); 
    if flat: a, b_, p = N.new("ShaderNodeSeparateXYZ"), N.new("ShaderNodeCombineXYZ"), N.new("ShaderNodeNewGeometry"); L(p.outputs["Position"], a.inputs[0]); L(a.outputs[0], b_.inputs[0]); L(a.outputs[2], b_.inputs[1]); L(b_.outputs[0], mp.inputs[0])
    else: L(g.outputs["UV"], mp.inputs[0])
    for k in "drn":
        i = N.new("ShaderNodeTexImage"); i.image = bpy.data.images.load("%s/%s_%s.jpg" % (tex, name, k)); L(mp.outputs[0], i.inputs[0])
        if k != "d": i.image.colorspace_settings.name = "Non-Color"
        if k == "d":
            q = N.new("ShaderNodeMix"); q.data_type, q.blend_type = "RGBA", "MULTIPLY"; q.inputs[0].default_value = 1; q.inputs[7].default_value = (dark * warm[0], dark * warm[1], dark * warm[2], 1); L(i.outputs[0], q.inputs[6]); L(q.outputs[2], b["Base Color"])
        if k == "r": L(i.outputs[0], b["Roughness"])
        if k == "n": q = N.new("ShaderNodeNormalMap"); q.inputs[0].default_value = .5; L(i.outputs[0], q.inputs[1]); L(q.outputs[0], b["Normal"])
    if rough is not None: [t.links.remove(l) for l in list(t.links) if l.to_socket == b["Roughness"]]; b["Roughness"].default_value = rough
    return m
def bevel(o, w, seg=4):
    v = o.modifiers.new("b", "BEVEL"); v.width, v.segments, v.limit_method, v.angle_limit = w, seg, "ANGLE", math.radians(40); v.harden_normals = False
    for p in o.data.polygons: p.use_smooth = True
    return o
def box(m, x0, y0, x1, y1, out=0, deep=.1, r=.012, d=FACE):
    """pixels on the face; out = how far it stands out of it"""
    bpy.ops.mesh.primitive_cube_add(size=1, location=((X(x0, d) + X(x1, d)) / 2, d - out + deep / 2, (Z(y0, d) + Z(y1, d)) / 2)); o = bpy.context.object
    o.scale = (X(x1, d) - X(x0, d), deep, Z(y0, d) - Z(y1, d)); bpy.ops.object.transform_apply(location=False, rotation=False)
    if m: o.data.materials.append(m)
    return bevel(o, r) if r else o
def disc(m, x, y, R, out=0, deep=.1, r=.01, n=96):
    bpy.ops.mesh.primitive_cylinder_add(vertices=n, radius=R * U, depth=deep, location=(X(x), FACE - out + deep / 2, Z(y)), rotation=(math.pi / 2, 0, 0)); o = bpy.context.object
    if m: o.data.materials.append(m)
    return bevel(o, r) if r else o
def face(m, holes, r=.010):
    o = box(m, -500, -500, 1500, 1300, 0, .9, 0)
    if holes:
        for h in holes: h.select_set(True)
        k = bpy.data.collections.new("holes")
        for h in holes: k.objects.link(h); h.hide_render = True
        v = o.modifiers.new("h", "BOOLEAN"); v.operand_type, v.collection, v.solver = "COLLECTION", k, "EXACT"
    return bevel(o, r, 3) if r else o
def hole(x0, y0, x1, y1, deep=.3, round=0):
    o = box(None, x0, y0, x1, y1, .05, deep + .05, 0)
    if round:      # rounded ends: bevel only the four long edges
        for e in o.data.edges:
            a, b = (o.data.vertices[i].co for i in e.vertices)
            if abs(a.x - b.x) < 1e-5 and abs(a.z - b.z) < 1e-5:
                w = o.data.attributes.get("bevel_weight_edge") or o.data.attributes.new("bevel_weight_edge", "FLOAT", "EDGE"); w.data[e.index].value = 1
        v = o.modifiers.new("r", "BEVEL"); v.width, v.segments, v.limit_method = round * U, 8, "WEIGHT"
    return o
def dot(x, y, R, deep=.25, n=24): return disc(None, x, y, R, .05, deep + .05, 0, n)
def picture(path, x0, y0, x1, y1, back, glow):
    o = box(None, x0, y0, x1, y1, -back, .01, 0); m = mat("pic" + path, (0, 0, 0), .5); t = m.node_tree; i = t.nodes.new("ShaderNodeTexImage"); i.image = bpy.data.images.load(path)
    b = t.nodes["Principled BSDF"].inputs; t.links.new(i.outputs[0], b["Base Color"]); t.links.new(i.outputs[0], b["Emission Color"]); b["Emission Strength"].default_value = glow
    me = bpy.data.meshes.new("q"); yy = FACE + back; me.from_pydata([(X(x0), yy, Z(y1)), (X(x1), yy, Z(y1)), (X(x1), yy, Z(y0)), (X(x0), yy, Z(y0))], [], [(0, 1, 2, 3)]); u = me.uv_layers.new()
    for k, p in enumerate(((0, 0), (1, 0), (1, 1), (0, 1))): u.data[k].uv = p
    bpy.data.objects.remove(o); me.materials.append(m); o = bpy.data.objects.new("q", me); S.collection.objects.link(o); return o
def glass(x0, y0, x1, y1, back=.01, tint=(1, 1, 1), rough=.0):
    m = bpy.data.materials.new("glass"); m.use_nodes = True; t = m.node_tree; N, L = t.nodes, t.links.new; N.clear()
    a, g, x, f, q = (N.new("ShaderNode" + k) for k in ("BsdfTransparent", "BsdfGlossy", "MixShader", "Fresnel", "OutputMaterial")); a.inputs[0].default_value = (*tint, 1); g.inputs["Roughness"].default_value = .04; f.inputs[0].default_value = 1.45
    k = N.new("ShaderNodeMath"); k.operation = "MULTIPLY"; k.inputs[1].default_value = .10; L(f.outputs[0], k.inputs[0]); L(k.outputs[0], x.inputs[0]); L(a.outputs[0], x.inputs[1]); L(g.outputs[0], x.inputs[2]); L(x.outputs[0], q.inputs[0]); box(m, x0, y0, x1, y1, -back, .004, 0)
def rod(m, p, q, r):
    k = bpy.data.curves.new("t", "CURVE"); k.dimensions, k.bevel_depth, k.bevel_resolution = "3D", r, 4; s = k.splines.new("POLY"); s.points.add(1)
    for a, v in zip(s.points, (p, q)): a.co = (*v, 1)
    k.materials.append(m); o = bpy.data.objects.new("t", k); S.collection.objects.link(o); return o
def area(at, to, size, power, colour):
    l = bpy.data.lights.new("a", "AREA"); l.shape, l.size, l.size_y, l.energy, l.color = "RECTANGLE", *size, power, colour
    o = bpy.data.objects.new("a", l); S.collection.objects.link(o); o.location = at; o.rotation_euler = (Vector(to) - Vector(at)).to_track_quat("-Z", "Y").to_euler(); o.visible_camera = False; return o
def knob(m, cap, x, y, R, tall, ridges=60, turn=.6):
    disc(mat("shadowring", (.05, .05, .05), .6), x, y, R + 3, .004, .01, 0)
    o = disc(m, x, y, R, tall, tall, .012, 128); disc(cap, x, y, R * .84, tall + .006, .02, .004, 128)
    for i in range(ridges):
        a = i * 2 * math.pi / ridges; rod(m, (X(x) + R * U * math.cos(a), FACE - tall * .92, Z(y) + R * U * math.sin(a)), (X(x) + R * U * math.cos(a), FACE - .02, Z(y) + R * U * math.sin(a)), .006)
    k = mat("mark", (.10, .09, .08), .5); a = math.pi / 2 + turn
    rod(k, (X(x) + R * U * .45 * math.cos(a), FACE - tall - .006, Z(y) + R * U * .45 * math.sin(a)), (X(x) + R * U * .78 * math.cos(a), FACE - tall - .006, Z(y) + R * U * .78 * math.sin(a)), .008)
def ledge(m, r=.03):
    bpy.ops.mesh.primitive_cube_add(size=1, location=(0, (EDGE + 8) / 2, -.5)); o = bpy.context.object; o.scale = (16, 8 - EDGE, 1); bpy.ops.object.transform_apply(location=False, rotation=False); o.data.materials.append(m)
    u = o.data.uv_layers[0]
    for p in o.data.polygons:
        for k in p.loop_indices: v = o.data.vertices[o.data.loops[k].vertex_index].co + o.location; u.data[k].uv = (v.x, v.y - EDGE if p.normal.z > .5 else v.z)
    bevel(o, r)
Y = now(year)
black = mat("black", (.07, .07, .075), .42); dark = mat("dark", (.03, .03, .032), .7)

def art(m, loops, out=.012, deep=.05, r=.006, cut=False):
    """a flat piece set into the face; loops of pixels, further loops are holes"""
    k = bpy.data.curves.new("a", "CURVE"); k.dimensions, k.fill_mode, k.extrude, k.bevel_depth, k.bevel_resolution, k.offset = "2D", "BOTH", deep / 2 - r, r, 3, -r
    for l in loops:
        q = k.splines.new("POLY"); q.points.add(len(l) - 1); q.use_cyclic_u = True
        for a, (x, y) in zip(q.points, l): a.co = (X(x), Z(y), 0, 1)
    o = bpy.data.objects.new("a", k); S.collection.objects.link(o); o.rotation_euler = (math.pi / 2, 0, 0); o.location = (0, FACE - out + deep / 2, 0)
    if m: k.materials.append(m)
    if cut: bpy.context.view_layer.update(); bpy.ops.object.select_all(action="DESELECT"); o.select_set(True); bpy.context.view_layer.objects.active = o; bpy.ops.object.convert(target="MESH"); o = bpy.context.object
    return o
def circle(x, y, R, n=128): return [(x + R * math.cos(i * 2 * math.pi / n), y + R * math.sin(i * 2 * math.pi / n)) for i in range(n)]
def wave(f, x0=-60, x1=1084, step=6): return [(x, f(x)) for x in range(x0, x1 + 1, step)]
def rise(f, a=150, w=210): return lambda x: 524 - (524 - f(x)) * (lambda t: t * t * (3 - 2 * t))(min(max((x - a) / w, 0), 1))      # grows out of the ledge
def slider(m, line, w=22, h=16, out=.12): box(m, 74 - w, Y - h, 74 + w, Y + h, out, out + .03, .014); box(line, 75 - w, Y - 1.5, 73 + w, Y + 1.5, out + .004, .01, 0)

def screen(bulge, n=40):
    """outline of the picture tube: straight for a flat panel, swollen for an old tube"""
    x0, y0, x1, y1 = SCR; cx, cy, a, b = (x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / 2, (y1 - y0) / 2; R = RAD; pts = []
    for sx, sy, s0 in ((1, -1, -90), (1, 1, 0), (-1, 1, 90), (-1, -1, 180)):
        for i in range(n + 1): t = math.radians(s0 + i * 90 / n); pts.append((sx * (a - R) + R * math.cos(t), sy * (b - R) + R * math.sin(t)))
    more = []
    for i, p in enumerate(pts):
        q = pts[(i + 1) % len(pts)]; k = max(1, int(math.dist(p, q) / 12)); more += [(p[0] + (q[0] - p[0]) * j / k, p[1] + (q[1] - p[1]) * j / k) for j in range(k)]
    return [(cx + x * (1 - bulge * (y / b) ** 2), cy + y * (1 - bulge * (x / a) ** 2)) for x, y in more]
def tube_glass(back, bulge, rough=.03):
    global GLASS
    x0, y0, x1, y1 = SCR; m = mat("tubeglass", (.03, .032, .035), rough, coat=1); N = 48; v, f = [], []
    for j in range(N + 1):
        for i in range(N + 1):
            u, w = i / N * 2 - 1, j / N * 2 - 1; v.append((X((x0 + x1) / 2 + u * (x1 - x0) * .56), FACE + back + bulge * (u * u + w * w), Z((y0 + y1) / 2 + w * (y1 - y0) * .56)))
            if i < N and j < N: a = j * (N + 1) + i; f.append((a, a + N + 1, a + N + 2, a + 1))
    me = bpy.data.meshes.new("g"); me.from_pydata(v, [], f); me.materials.append(m)
    for p in me.polygons: p.use_smooth = True
    S.collection.objects.link(bpy.data.objects.new("g", me)); GLASS = m
def shrink(l, k): cx, cy = sum(p[0] for p in l) / len(l), sum(p[1] for p in l) / len(l); W_, H_ = (SCR[2] - SCR[0]) / 2, (SCR[3] - SCR[1]) / 2; return [(cx + (x - cx) * (1 - k / W_), cy + (y - cy) * (1 - k / H_)) for x, y in l]
SCR, RAD = ((66, 46, 958, 640), (66, 46, 958, 640), (52, 38, 972, 652), (70, 50, 954, 640), (50, 40, 974, 656))[era - 1], (70, 46, 26, 10, 3)[era - 1]
B = (.045, .035, .015, 0, 0)[era - 1]; line = screen(B)

if era == 1:      # a small black-and-white set in a walnut cabinet
    face(wood("american_walnut_veneer", .72, warm=(1, .72, .50), coat=.12, flat=True), [art(None, [shrink(line, -24)], .05, .5, .0005, True)] + [hole(70 + i * 15, 700, 77 + i * 15, 744, .3, 3) for i in range(22)], .012)
    art(mat("mask", (.80, .76, .68), .42, grain=.3), [shrink(line, -23), line[::-1]], -.03, .12, .02); art(mat("trim", (.88, .85, .80), .18, 1), [shrink(line, -26), shrink(line, -21)[::-1]], .02, .05, .008)
    tube_glass(.10, .16); k = mat("bk", (.88, .85, .80), .2, 1)
    for x, R, t in ((776, 26, .5), (846, 26, -.8), (916, 26, 1.4)): knob(mat("kb%d" % x, (.09, .08, .075), .35), k, x, 722, R, .16, 40, t)
if era == 2:      # a green computer monitor in moulded beige
    abs_ = mat("abs", (.80, .775, .71), .50, grain=.55, stain=.14); face(abs_, [art(None, [shrink(line, -26)], .05, .5, .0005, True), hole(70, 716, 250, 728, .3, 5), hole(276, 716, 456, 728, .3, 5)], .016)
    art(mat("mask", (.20, .20, .195), .55, grain=.5), [shrink(line, -25), line[::-1]], -.05, .16, .03); tube_glass(.13, .13)
    for x in (712, 772): box(dark, x, 712, x + 40, 734, .001, .01, 0); [box(mat("whl%d%d" % (x, i), (.30, .29, .27), .5), x + 2 + i * 4, 714, x + 4.6 + i * 4, 732, .03, .05, .004) for i in range(9)]
    box(mat("pw", (.70, .67, .60), .45, grain=.4), 860, 706, 916, 740, .05, .08, .014); box(mat("led", (.30, 1, .35), .3, glow=1.8), 936, 720, 950, 726, .006, .02, .003)
if era == 3:      # a black colour television of the nineties, with sockets on the front
    blk = mat("tv", (.115, .115, .12), .42, grain=.5); face(blk, [art(None, [shrink(line, -20)], .05, .5, .0005, True)], .012)
    art(mat("mask", (.055, .055, .058), .30), [shrink(line, -19), line[::-1]], -.02, .12, .02); tube_glass(.08, .07)
    for x, c in ((92, (.90, .74, .10)), (132, (.88, .88, .86)), (172, (.80, .10, .10))): disc(mat("rca%d" % x, c, .35), x, 718, 13, .05, .08, .008, 48); disc(mat("rcm%d" % x, (.80, .80, .80), .25, 1), x, 718, 8.5, .075, .05, .004, 48); disc(dark, x, 718, 4, .076, .01, 0, 24)
    for i in range(5): box(mat("b%d" % i, (.16, .16, .165), .35), 560 + i * 50, 712, 600 + i * 50, 724, .03, .05, .008)
    box(mat("ir", (.12, .02, .03), .08, coat=1), 850, 706, 900, 730, .004, .02, .004); disc(mat("led", (1, .10, .06), .3, glow=2.4), 928, 718, 4.5, .01, .02, .003, 32)
if era == 4:      # a colour LCD behind a smoked window, in see-through plastic
    pcb = mat("pcb", (.12, .62, .40), .38, coat=.4); box(pcb, -500, -500, 1500, 1300, -.42, .05, 0); tin, chip, tr = mat("tin", (.80, .80, .82), .28, 1), mat("chip", (.09, .09, .10), .5), mat("trace", (.45, .88, .62), .4)
    for i in range(260):
        x, y, w = random.randrange(-20, 1050, 9), random.randrange(-20, 790, 9), random.choice((40, 90, 160)); box(tr, x, y, x + (w if i % 2 else 3), y + (3 if i % 2 else w), -.417, .006, 0)
    for x, y, w in ((180, 694, 150), (520, 700, 90), (700, 690, 120)):
        box(chip, x, y, x + w, y + 50, -.34, .08, .008); [box(tin, x + 6 + k * 9, yy, x + 10 + k * 9, yy + 7, -.40, .02, 0) for k in range(w // 9 - 1) for yy in (y - 7, y + 50)]
    for i in range(80): x, y = random.choice((random.randrange(0, 46), random.randrange(980, 1020), random.randrange(0, 1020))), random.randrange(0, 768); box(random.choice((tin, chip, tin)), x, y, x + 10, y + 6, -.40, .03, 0)
    shell = bpy.data.materials.new("shell"); shell.use_nodes = True; N, L = shell.node_tree.nodes, shell.node_tree.links.new; N.clear()
    a, d, g, x, y_, fr, q = (N.new("ShaderNode" + k) for k in ("BsdfTransparent", "BsdfDiffuse", "BsdfGlossy", "MixShader", "MixShader", "Fresnel", "OutputMaterial"))
    a.inputs[0].default_value = (.74, .52, .93, 1); d.inputs[0].default_value = (.34, .15, .60, 1); g.inputs["Roughness"].default_value = .12; x.inputs[0].default_value = .07; fr.inputs[0].default_value = 1.35
    L(a.outputs[0], x.inputs[1]); L(d.outputs[0], x.inputs[2]); L(fr.outputs[0], y_.inputs[0]); L(x.outputs[0], y_.inputs[1]); L(g.outputs[0], y_.inputs[2]); L(y_.outputs[0], q.inputs[0])
    RAD = 34; o_ = SCR; SCR = (34, 20, 990, 672); lens = screen(0); SCR, RAD = o_, 10
    o = box(shell, -500, -500, 1500, 1300, 0, .05, 0); k = bpy.data.collections.new("holes"); h = art(None, [shrink(lens, 6)], .05, .3, .0005, True); k.objects.link(h); h.hide_render = True
    v = o.modifiers.new("h", "BOOLEAN"); v.operand_type, v.collection, v.solver = "COLLECTION", k, "EXACT"
    art(mat("lens", (.10, .10, .115), .10, coat=1), [lens, line[::-1]], .03, .08, .012); tube_glass(.03, 0, .22); disc(mat("led", (1, .12, .08), .3, glow=2.2), 52, 330, 5, .034, .02, .003, 32)
    for x, y in ((18, 740), (1006, 740)): disc(tin, x, y, 11, -.02, .3, .006, 48); box(dark, x - 7, y - 1.4, x + 7, y + 1.4, -.0195, .004, 0); box(dark, x - 1.4, y - 7, x + 1.4, y + 7, -.0195, .004, 0)
if era == 5:      # a flat LCD: thin glossy black, on brushed aluminium
    alu = mat("alu", (.84, .85, .865), .34, 1, brushed=(1.2, 1.2, 240)); face(alu, [art(None, [shrink(line, -13)], .05, .5, .0005, True)], .010)
    art(mat("edge", (.03, .03, .033), .25), [shrink(line, -12.5), line[::-1]], -.012, .05, .004); tube_glass(.03, 0, .16); disc(mat("led", (.80, .92, 1), .3, glow=2.2), 512, 716, 4, .002, .01, 0, 32)
    [disc(mat("tb%d" % x, (.80, .81, .82), .22, 1), x, 716, 9, .012, .03, .006, 64) for x in (880, 916, 952)]

w = bpy.data.worlds.new("w"); S.world = w; w.use_nodes = True; N, L = w.node_tree.nodes, w.node_tree.links.new
i, mp, co = N.new("ShaderNodeTexEnvironment"), N.new("ShaderNodeMapping"), N.new("ShaderNodeTexCoord"); i.image = bpy.data.images.load(tex + "/lythwood_room.hdr"); mp.inputs["Rotation"].default_value = (0, 0, math.radians(200))
L(co.outputs["Generated"], mp.inputs[0]); L(mp.outputs[0], i.inputs[0]); q = N.new("ShaderNodeHueSaturation"); q.inputs["Saturation"].default_value = (.45, .20, .15, .15, .10)[era - 1]; L(i.outputs[0], q.inputs["Color"]); L(q.outputs[0], N["Background"].inputs[0]); N["Background"].inputs[1].default_value = (.60, .42, .45, .6, .55)[era - 1]
warm = ((1, .88, .74), (1, .97, .93), (1, .96, .95), (1, .99, .97), (1, 1, 1))[era - 1]
area((-4.2, 2.2, 4.4), (.6, 6.9, .9), (2.2, 2.2), (300, 330, 330, 400, 330)[era - 1], warm).visible_glossy = True

S.render.engine = "CYCLES"; S.cycles.samples = samples; S.cycles.use_denoising = True; S.cycles.max_bounces = 10; S.cycles.transparent_max_bounces = 12; S.cycles.sample_clamp_indirect = 6
P = bpy.context.preferences.addons["cycles"].preferences; P.compute_device_type = "METAL"; P.get_devices()
for q in P.devices: q.use = q.type == "METAL"
S.cycles.device = "GPU"; S.render.resolution_x, S.render.resolution_y = 1024, 768
S.view_settings.view_transform = "AgX"; S.view_settings.look = "AgX - Medium High Contrast"; S.view_settings.exposure = (.35, .25, .45, .35, .25)[era - 1]
S.render.filepath = out + "/set%d.png" % era; bpy.ops.render.render(write_still=True)
# the same again as a stencil: where the glass is seen
for m in bpy.data.materials:
    N, L = m.node_tree.nodes, m.node_tree.links; q = next(n for n in N if n.type == "OUTPUT_MATERIAL"); e = N.new("ShaderNodeEmission"); v = 1 if m == GLASS else 0; e.inputs[0].default_value = (v, v, v, 1)
    if m.name != "glass": L.new(e.outputs[0], q.inputs[0])
w.node_tree.nodes["Background"].inputs[1].default_value = 0
for o in bpy.data.objects:
    if o.type == "LIGHT": o.hide_render = True
S.cycles.samples = 16; S.view_settings.view_transform, S.view_settings.look, S.view_settings.exposure = "Standard", "None", 0
S.render.filepath = out + "/hole%d.png" % era; bpy.ops.render.render(write_still=True)
