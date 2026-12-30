import sys,os; sys.path.insert(0,os.path.dirname(os.path.abspath(__file__))); from kit import *
# The white room: blender -b --python room.py -- room.png 256
out,samples=sys.argv[sys.argv.index("--")+1:][:2]
def cyc(m,depth=9,r=4,w=60):                       # floor and wall in one sweep
    v,f=[],[]; pts=[(-14,0)]+[(depth-r+r*math.sin(a*math.pi/48),r-r*math.cos(a*math.pi/48)) for a in range(25)]+[(depth,30)]
    for y,z in pts: v+=[(-w/2,y,z),(w/2,y,z)]
    mesh(v,[(2*i,2*i+1,2*i+3,2*i+2) for i in range(len(pts)-1)],m,True)
def blade(m,x,y,h,bend,thick=.05,width=2.4,side=1): # a tall curved sheet
    v,f=[],[]; n=40
    for i in range(n+1):
        z=-.02+h*i/n; b=bend*math.sin(math.pi*(i/n))**1.2
        for xx,yy in ((x+side*b,y),(x+side*(b+width),y+.9),(x+side*(b+width),y+.9+thick),(x+side*b,y+thick)): v.append((xx,yy,z))
        if i:
            k=4*(i-1)
            for e in range(4): f.append((k+e,k+(e+1)%4,k+4+(e+1)%4,k+4+e))
    f+=[(0,1,2,3),(4*n+3,4*n+2,4*n+1,4*n)]; o=mesh(v,f,m,True); q=o.modifiers.new("b","BEVEL"); q.width,q.segments,q.limit_method=.018,3,"ANGLE"; return o

def soft(*a,**k): o=lamp(*a,**k); o.visible_transmission=o.visible_glossy=o.visible_camera=False; return o
def plastic(name,c,trans=.35,rough=.2,glow=.12):
    m=mat(name,c,rough,trans=trans,glow=glow); b=m.node_tree.nodes["Principled BSDF"].inputs; b["Coat Weight"].default_value=.6; b["Coat Roughness"].default_value=.05; b["IOR"].default_value=1.35; return m
cyc(mat("w",(.90,.93,.88),.22))
for k in range(3):
    c=((.27,.56,.05),(.45,.70,.18),(.70,.85,.50))[2-k]
    for s in (-1,1): blade(plastic("b%d%d"%(k,s),c,.3,.2,.12),s*(3.75+k*.40)-s*.75,2.6-k*.6,8,.62,.07,3.0,s)
soft("AREA",(0,-3,8),(0,3,0),520,(1,1,.98),6); lamp("AREA",(0,1,9),(0,4,2),90,(1,1,1),3)
camera((0,-6.2,1.55),0,900,shift=-60); render(out,int(samples),(.90,.95,.88),.62,0,"None")
