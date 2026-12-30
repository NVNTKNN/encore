import bpy, math, sys, random
from mathutils import Vector
bpy.ops.wm.read_factory_settings(use_empty=True); random.seed(4); S=bpy.context.scene; D=bpy.data
def mat(name,colour=(.5,.5,.5),rough=.5,metal=0,glow=0,image=None,trans=0,noise=0,scale=6):
    m=D.materials.new(name); m.use_nodes=True; t=m.node_tree; N,L=t.nodes,t.links.new; b=N["Principled BSDF"].inputs
    b["Base Color"].default_value=b["Emission Color"].default_value=(*colour,1); b["Roughness"].default_value=rough; b["Metallic"].default_value=metal; b["Emission Strength"].default_value=glow; b["Transmission Weight"].default_value=trans
    if noise:
        q,r=N.new("ShaderNodeTexNoise"),N.new("ShaderNodeMapRange"); q.inputs["Scale"].default_value=scale; q.inputs["Detail"].default_value=6; L(N.new("ShaderNodeTexCoord").outputs["Object"],q.inputs["Vector"]); L(q.outputs[0],r.inputs[0])
        r.inputs[1].default_value,r.inputs[2].default_value,r.inputs[3].default_value,r.inputs[4].default_value=.3,.7,max(.02,rough-noise),rough+noise; L(r.outputs[0],b["Roughness"])
    if image: i=N.new("ShaderNodeTexImage"); i.image=D.images.load(image); L(i.outputs[0],b["Emission Color"]); L(i.outputs[0],b["Base Color"])
    return m
def add(o,m,bevel=0,smooth=True):
    o.data.materials.append(m)
    if bevel: q=o.modifiers.new("b","BEVEL"); q.width,q.segments,q.limit_method=bevel,3,"ANGLE"
    if smooth:
        for p in o.data.polygons: p.use_smooth=True
        q=o.modifiers.new("n","WEIGHTED_NORMAL"); q.keep_sharp=True
    return o
def box(m,x,y,z,w,d,h,bevel=.01,rot=0):
    bpy.ops.mesh.primitive_cube_add(size=1,location=(x,y,z),rotation=(0,0,rot)); o=bpy.context.object; o.scale=(w,d,h); bpy.ops.object.transform_apply(location=False,rotation=False,scale=True); return add(o,m,bevel)
def cyl(m,x,y,z,r,h,rot=(0,0,0),n=48,bevel=0): bpy.ops.mesh.primitive_cylinder_add(radius=r,depth=h,location=(x,y,z),rotation=rot,vertices=n); return add(bpy.context.object,m,bevel)
def mesh(v,f,m,smooth=False): d=D.meshes.new("m"); d.from_pydata(v,[],f); d.update(); o=D.objects.new("m",d); S.collection.objects.link(o); return add(o,m,0,smooth)
def quad(m,x,y,z,w,h,rot=0,tilt=math.pi/2): bpy.ops.mesh.primitive_plane_add(size=1,location=(x,y,z),rotation=(tilt,0,rot)); o=bpy.context.object; o.scale=(w,h,1); return add(o,m,0,False)
def lamp(kind,at,to,power,colour=(1,1,1),size=1,angle=60,size_y=None):
    l=D.lights.new("l",kind); l.energy,l.color=power,colour
    if kind=="SPOT": l.spot_size,l.spot_blend,l.shadow_soft_size=math.radians(angle),.6,size
    else:
        l.size=size
        if size_y: l.shape,l.size_y="RECTANGLE",size_y
    o=D.objects.new("l",l); S.collection.objects.link(o); o.location=at; o.rotation_euler=(Vector(to)-Vector(at)).to_track_quat("-Z","Y").to_euler(); return o
def camera(at,yaw,f,shift=0,roll=0,dof=None):
    c=D.cameras.new("c"); c.sensor_width,c.lens=36,f/1024*36; c.shift_y=shift/1024; o=D.objects.new("c",c); S.collection.objects.link(o); o.location=at; o.rotation_euler=(math.pi/2,math.radians(roll),math.radians(yaw)); S.camera=o
    if dof: c.dof.use_dof=True; c.dof.focus_distance,c.dof.aperture_fstop=dof
    return o
def render(out,samples,world=(.02,.03,.025),strength=1,exposure=0,look="AgX - Medium High Contrast",blur=0,size=(1024,768)):
    w=D.worlds.new("w"); S.world=w; w.use_nodes=True; w.node_tree.nodes["Background"].inputs[0].default_value=(*world,1); w.node_tree.nodes["Background"].inputs[1].default_value=strength
    S.render.engine="CYCLES"; S.cycles.samples=samples; S.cycles.use_denoising=True; S.cycles.max_bounces=8; S.cycles.sample_clamp_indirect=6
    P=bpy.context.preferences.addons["cycles"].preferences; P.compute_device_type="METAL"; P.get_devices()
    for q in P.devices: q.use=q.type=="METAL"
    S.cycles.device="GPU"; S.render.resolution_x,S.render.resolution_y=size
    if blur: S.render.use_motion_blur=True; S.render.motion_blur_shutter=blur
    S.view_settings.view_transform="AgX" if look!="None" else "Standard"; S.view_settings.look=look; S.view_settings.exposure=exposure
    S.frame_set(1); S.render.filepath=out; bpy.ops.render.render(write_still=True)
