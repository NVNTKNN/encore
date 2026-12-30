import sys,os; sys.path.insert(0,os.path.dirname(os.path.abspath(__file__))); from kit import *
import numpy as np
# ---- materials ----
def pl(name,c,rough=.35,coat=.0,trans=0,metal=0):
    m=mat(name,c,rough,metal,trans=trans); b=m.node_tree.nodes["Principled BSDF"].inputs; b["Coat Weight"].default_value=coat; b["Coat Roughness"].default_value=.04; b["IOR"].default_value=1.45; return m
ART,SIDE=[],[]
def art(path,rough=.45,coat=.0):
    m=pl("art",(1,1,1),rough,coat); ART.append(m); return m
def side_paper(): m=pl("side",(1,1,1),.5,.15); SIDE.append(m); return m
def tint(ms,v):
    for m in ms: m.node_tree.nodes["Principled BSDF"].inputs["Base Color"].default_value=(v,v,v,1)
FACES=[]                                  # where the pictures are: corners of each, and its shape
ALL=[]
def keep(o): ALL.append(o); return o
def rounded(w,h,r,n=8,top=None):          # outline in x,z from (0,0) centre-bottom; top: other radius
    rt=r if top is None else top; out=[]
    for sx,sz,a0,q in ((1,1,0,rt),(-1,1,90,rt),(-1,-1,180,r),(1,-1,270,r)):
        for i in range(n+1): a=math.radians(a0+90*i/n); out.append((sx*(w/2-q)+q*math.cos(a),(h-q if sz>0 else q)+q*math.sin(a)))
    return out
def slab(m,pts,y,d,x=0,z=0,bevel=.012,arc=0):       # an outline given a thickness, front face at y
    n=len(pts); v=[(x+a,y,z+b) for a,b in pts]+[(x+a,y+d,z+b) for a,b in pts]; f=[tuple(range(n)),tuple(range(2*n-1,n-1,-1))]+[(i+n,(i+1)%n+n,(i+1)%n,i) for i in range(n)]
    d_=D.meshes.new("s"); d_.from_pydata(v,[],f); d_.update(); o=D.objects.new("s",d_); S.collection.objects.link(o); return keep(add(o,m,bevel))
def face(m,w,h,x,y,z,r=.0,crop=(0,0,1,1)):          # the picture, bottom centre at x,z
    pts=rounded(w,h,max(r,1e-4),6); v=[(x+a,y,z+b) for a,b in pts]; d_=D.meshes.new("f"); d_.from_pydata(v,[],[tuple(range(len(v)))]); uv=d_.uv_layers.new(name="UVMap")
    for l in d_.loops: a,b=pts[l.vertex_index]; uv.data[l.index].uv=(crop[0]+(a/w+.5)*(crop[2]-crop[0]),crop[1]+b/h*(crop[3]-crop[1]))
    o=D.objects.new("f",d_); S.collection.objects.link(o); d_.materials.append(m); FACES.append((o,[(x-w/2,y,z+h),(x+w/2,y,z+h),(x+w/2,y,z),(x-w/2,y,z)],w/h)); return keep(o)
def bx(m,x,y,z,w,d,h,bevel=.008): return keep(box(m,x,y+d/2,z+h/2,w,d,h,bevel))
def ratio(p): return p
def square(p,want): return (0,0,1,1)
grey,dgrey,blk,clear,white=pl("grey",(.42,.43,.42),.42),pl("dgrey",(.10,.105,.10),.4),pl("blk",(.012,.013,.012),.32,.3),pl("clear",(.96,.98,.96),.03,0,1),pl("white",(.82,.83,.80),.35,.2)
silver=pl("silver",(.80,.82,.81),.18,0,0,1); gold=pl("gold",(.85,.60,.20),.25,0,0,1)
# ---- boxes: millimetres / 100 ----
def carton(p,h):
    w=h*ratio(p); d=.26; bx(side_paper(),0,0,0,w,d,h,.006); face(art(p,.38,.25),w-.004,h-.004,0,-.0015,.002); return w,h
def jewel(p):
    h=1.25; w=1.42; bx(clear,0,0,0,w,.10,h,.008); bx(blk,0,.03,.02,w-.05,.06,h-.04,.004)
    if p>1.08: face(art(p,.35),w-.05,h-.05,0,.012,.025)
    else:
        face(art(p,.35),1.205,1.205,.085,.012,.0225); [bx(dgrey,-.605,.02,.03+k*.033,.10,.02,.016,.002) for k in range(36)]
 
    for z in (.14,1.0): bx(clear,-w/2+.01,-.004,z,.03,.02,.10,.004)
    return w,h
def umdcase(p):
    h=1.77; w=1.04; slab(pl("pspcase",(.86,.88,.87),.12,.6,.35),rounded(w,h,.05),0,.145,bevel=.02); face(art(p,.35,.8),w-.06,h-.06,0,-.004,.03,.02); return w,h
def clam(p,c=blk):
    h=1.80; w=h*ratio(p); slab(c,rounded(w+.10,h+.10,.045),0,.27,bevel=.03); face(art(p,.30,.7),w-.01,h,0,-.004,.05,.01); return w+.1,h+.1
def dscase(p):
    h=1.24; w=1.36; slab(blk,rounded(w,h,.03),0,.16,bevel=.02); face(art(p,.3,.7),w-.07,h-.07,0,-.004,.035,.01); return w,h
# ---- what is inside ----
def disc(p,x,y,z,back=silver):
    R_=.60; o=keep(cyl(silver,x,y,z+R_,R_,.012,(math.pi/2,0,0),160)); pts=[]; n=140; m=art(p,.16,.9); v,f=[],[]
    for i in range(n): a=2*math.pi*i/n; v+=[(x+.575*math.cos(a),y-.0085,z+R_+.575*math.sin(a)),(x+.22*math.cos(a),y-.0085,z+R_+.22*math.sin(a))]
    f=[(2*i,2*((i+1)%n),2*((i+1)%n)+1,2*i+1) for i in range(n)]; d_=D.meshes.new("d"); d_.from_pydata(v,[],f); uv=d_.uv_layers.new(name="UVMap"); c=square(p,1)
    for l in d_.loops: a=v[l.vertex_index]; uv.data[l.index].uv=(c[0]+((a[0]-x)/1.15+.5)*(c[2]-c[0]),c[1]+((a[2]-z-R_)/1.15+.5)*(c[3]-c[1]))
    o=D.objects.new("d",d_); S.collection.objects.link(o); d_.materials.append(m); keep(o); FACES.append((o,[(x-.575,y-.0085,z+R_+.575),(x+.575,y-.0085,z+R_+.575),(x+.575,y-.0085,z+R_-.575),(x-.575,y-.0085,z+R_-.575)],1.0)); keep(cyl(blk,x,y-.0095,z+R_,.075,.003,(math.pi/2,0,0),64)); return R_*2
def n64(p,x,y,z):
    w,h=1.16,.75; pts=[(-w/2,0),(w/2,0),(w/2,.58)]+[(w/2*math.cos(t)*1.0,.58+.17*math.sin(t)) for t in [math.pi*i/24 for i in range(1,24)]]+[(-w/2,.58)]; slab(grey,pts,y,.19,x,z,.03); face(art(p,.35,.2),.70,.46,x,y-.004,z+.13,.05,square(p,.70/.46)); 
    for s in (-1,1): bx(dgrey,x+s*.48,y-.003,z,.012,.02,.5,.003)
    return w
def snes(p,x,y,z):
    w,h=1.27,.86; slab(grey,rounded(w,h,.03,6,.07),y,.19,x,z,.025); face(art(p,.35,.2),.80,.47,x,y-.004,z+.31,.03,square(p,.80/.47)); bx(dgrey,x,y-.004,z+.17,.74,.02,.035,.006)
    for s in (-1,1):
        for k in range(4): bx(dgrey,x+s*.535,y-.004,z+.16+k*.15,.12,.02,.045,.008)
    return w
def nes(p,x,y,z):
    w,h=1.20,1.33; slab(grey,rounded(w,h,.02),y,.165,x,z,.02); face(art(p,.35,.2),.66,.98,x+.14,y-.004,z+.30,.01,square(p,.66/.98))
    for k in range(7): bx(dgrey,x-.42,y-.004,z+.42+k*.115,.24,.02,.03,.006)
    return w
def gb(p,x,y,z,c=None,gba=False):
    w,h=(.57,.35) if gba else (.57,.65); s=1.55; w*=s; h*=s; slab(c or grey,rounded(w,h,.03,6,.05),y,.10,x,z,.02); lw,lh=(w*.80,h*.60) if gba else (w*.76,h*.56); face(art(p,.3,.4),lw,lh,x,y-.004,z+h*(.17 if gba else .14),.03,square(p,lw/lh))
    if not gba: bx(dgrey,x,y-.004,z+h*.84,w*.62,.02,.06,.02)
    return w
def md(p,x,y,z,c=blk):
    w,h=1.12,.74; slab(c,rounded(w,h,.03,8,.20),y,.17,x,z,.03); face(art(p,.35,.2),.76,.50,x,y-.004,z+.15,.03,square(p,.76/.50)); return w
def slot(p,x,y,z,w,h,c=blk,lw=.8,lh=.6,lz=.25): slab(c,rounded(w,h,.03),y,.12,x,z,.02); face(art(p,.35,.2),w*lw,h*lh,x,y-.004,z+h*lz,.015,square(p,w*lw/h/lh)); return w
def hucard(p,x,y,z): w,h=.72,1.12; slab(white,rounded(w,h,.04),y,.03,x,z,.006); face(art(p,.3,.4),w*.92,h*.62,x,y-.003,z+h*.32,.02,square(p,w*.92/h/.62)); [bx(gold,x-.28+k*.08,y-.003,z+.03,.04,.004,.16,.001) for k in range(8)]; return w
def umd(p,x,y,z): w=.78; slab(white,rounded(w,w*1.0,.10,8,.34),y,.05,x,z,.012); face(art(p,.15,.9),w*.80,w*.80,x,y-.004,z+w*.10,w*.399,square(p,1)); keep(cyl(silver,x,y-.006,z+w*.5,.07,.004,(math.pi/2,0,0),48)); return w
def floppy(p,x,y,z):
    w,h=.90*1.2,.94*1.2; pts=[(-w/2,0),(w/2,0),(w/2,h-.07),(w/2-.07,h),(-w/2,h)]; slab(pl("fl",(.05,.20,.07),.35,.3),pts,y,.04,x,z,.008); face(art(p,.5),w*.78,h*.54,x,y-.003,z+h*.03,.02,square(p,w*.78/h/.54)); bx(silver,x+.03,y-.012,z+h*.66,w*.52,.06,h*.335,.006); bx(blk,x+.13,y-.014,z+h*.70,w*.13,.01,h*.25,.002); return w
def pcb(p,x,y,z):
    w,h=1.55,1.0; bx(pl("pcb",(.01,.16,.05),.35,.4),x,y,z,w,.025,h,.004); r=random.Random(5)
    for a,b,c,d in ((-.62,.55,.42,.20),(-.12,.55,.42,.20),(.38,.55,.34,.34),(-.62,.26,.30,.16),(-.25,.24,.30,.20),(.12,.22,.2,.2),(.45,.20,.26,.22)): bx(blk,x+a+c/2-.05,y-.05,z+b,c,.05,d,.004)
    for k in range(26): bx(gold,x-.62+k*.05,y-.003,z+.01,.03,.004,.10,.001)
    face(art(p,.5),.40,.26,x+.55,y-.053,z+.60,.01,square(p,.4/.26)); return w
def lynx(p,x,y,z): w,h=.95,.88; slab(dgrey,rounded(w,h,.04),y,.05,x,z,.012); face(art(p,.35,.2),w*.86,h*.62,x,y-.003,z+h*.30,.02); [bx(gold,x-.36+k*.09,y-.003,z+.02,.05,.004,.12,.001) for k in range(9)]; return w
def dscard(p,x,y,z): w,h=.60,.64; slab(blk,[(-w/2,0),(w/2,0),(w/2,h-.08),(w/2-.08,h),(-w/2,h)],y,.05,x,z,.012); face(art(p,.35,.2),w*.82,h*.56,x,y-.003,z+h*.30,.02); return w
def ws(p,x,y,z): w,h=.86,.62; slab(pl("wsc",(.30,.33,.34),.3,.3),rounded(w,h,.03,6,.08),y,.10,x,z,.02); face(art(p,.35,.2),w*.72,h*.62,x,y-.003,z+h*.22,.02); return w
def sms(p,x,y,z):
    w=1.05; slab(blk,rounded(w,.70,.03,8,.05),y,.16,x,z,.03); face(art(p,.35,.2),.80,.42,x,y-.004,z+.18,.01); return w
smoke=pl("smoke",(.16,.05,.30),.25,.5,.35)
BOX={"p":lambda:carton(.71,1.8),"s":lambda:carton(1.0,1.26),"l":lambda:carton(1.38,1.32),"jewel":lambda:jewel(1.0),"jewelw":lambda:jewel(1.14),"psp":lambda:umdcase(1),"clam":lambda:clam(.70),"ds":lambda:dscase(1)}
HIGH={"p":2.75,"s":2.45,"l":2.10,"jewel":2.30,"jewelw":2.30,"psp":2.85,"clam":2.80,"ds":2.45}                      # metres, in the room
IN={"disc":(disc,"jewel"),"umd":(umd,"psp"),"n64":(n64,"l"),"snes":(snes,"l"),"nes":(nes,"p"),"gba":(lambda *a:gb(*a,c=dgrey,gba=True),"s"),"gb":(gb,"s"),"gbc":(lambda *a:gb(*a,c=smoke),"s"),"md":(md,"clam"),"sms":(sms,"clam"),
 "gg":(lambda p,x,y,z:slot(p,x,y,z,.95,.98,blk,.78,.45,.32),"p"),"atari":(lambda p,x,y,z:slot(p,x,y,z,.95,1.0,blk,.74,.66,.2),"p"),"lynx":(lynx,"p"),"ds":(dscard,"ds"),"hucard":(hucard,"jewel"),"pcb":(pcb,"p"),"ws":(ws,"p"),"floppy":(floppy,"p")}
out,samples=sys.argv[sys.argv.index("--")+1:][:2]; only=sys.argv[sys.argv.index("--")+3:]
import json
from bpy_extras.object_utils import world_to_camera_view as wcv
def clean():
    ART.clear(); SIDE.clear(); FACES.clear(); ALL.clear()
    for o in list(D.objects): D.objects.remove(o)
def group(k,at,turn,tip=0):
    g=D.objects.new("g",None); S.collection.objects.link(g)
    for o in ALL: o.parent=g
    g.scale=(k,)*3; g.location=at; g.rotation_euler=(tip,0,turn); bpy.context.view_layer.update()
def lights():
    for a in ((("AREA",(0,-3,8),(0,3,0),520),(1,1,.98),6),(("AREA",(-3.5,-5,4.5),(-1,0,1),260),(1,1,.98),3),(("AREA",(4.5,-3,3.5),(-.5,0,1),90),(.93,1,.86),3)): lamp(*a[0],*a[1:])
def shoot(name,W,H):
    S.render.film_transparent=True; S.cycles.film_transparent_glass=True; S.render.image_settings.file_format="OPEN_EXR"; S.render.image_settings.color_mode="RGBA"; S.render.image_settings.color_depth="32"
    for what,a,s_ in (("k",0,0),("a",1,0))+((("s",0,1),) if SIDE else ()):
        tint(ART,a); tint(SIDE,s_); f=f"{out}/{name}_{what}.exr"; render(f,int(samples),(.90,.95,.88),.62,0,"None",size=(W,H)); im=D.images.load(f); px=np.empty(W*H*4,"f"); im.pixels.foreach_get(px); np.save(f[:-4]+".npy",px.reshape(H,W,4)[::-1].astype("f2")); D.images.remove(im); os.remove(f)
    o,c,r=FACES[0]; q=[wcv(S,S.camera,o.matrix_world@Vector(p)) for p in c]; json.dump(dict(corners=[[p.x*W,(1-p.y)*H] for p in q],ratio=r),open(f"{out}/{name}.json","w"))
CAMX=.0
def ground():
    o=mesh([(-30,-10,0),(30,-10,0),(30,40,0),(-30,40,0)],[(0,1,2,3)],mat("w",(.90,.93,.88),.5)); o.is_shadow_catcher=True
for n,f in BOX.items():                       # once turned a little, in the room, and once from the front
    if only and n not in only: continue
    clean(); w,h=f(); group(HIGH[n]/h,(-1.72,0,0),math.radians(-20)); ground(); lights(); camera((0,-6.2,1.55),0,900,shift=-60); shoot("turned_"+n,1024,768)
    clean(); w,h=f(); k=2.45/h; group(k,(0,0,0),0); lights(); W=340 if w*360/h>340 else round(w*360/h); H=round(W*h/w); o=camera((0,-8,2.45/2),0,900); o.data.type="ORTHO"; o.data.ortho_scale=max(w,h)*k; shoot("front_"+n,W,H)
for n,(f,b) in IN.items():
    if only and n not in only: continue
    clean(); w,h=BOX[b](); k=HIGH[b]/h
    for l in (ART,SIDE,FACES): l.clear()
    for o in list(D.objects): D.objects.remove(o)
    ALL.clear(); iw=f(1,0,0,0); group(k,(-.62,-.62,0),math.radians(-13),math.radians(-7)); ground(); lights(); camera((0,-6.2,1.55),0,900,shift=-60); shoot("in_"+n,1024,768)
