# python3 develop.py <the pictures of photograph.py> things
# Turns the photographs into what the app uses: for each thing, itself with black paper (k), and how
# brightly white paper shines in it: the picture (a) and the sides (s).
import json,glob,os,sys
import numpy as np
from PIL import Image
src,dst=sys.argv[1:3]; os.makedirs(dst,exist_ok=True); lines=[]
enc=lambda v: np.where(v<.0031308,v*12.92,1.055*np.clip(v,0,None)**(1/2.4)-.055)
for j in sorted(glob.glob(src+"/*.json")):
    n=os.path.basename(j)[:-5]; d=json.load(open(j)); k=np.load(f"{src}/{n}_k.npy").astype(float); g={}
    for w in "as":
        if os.path.exists(f"{src}/{n}_{w}.npy"): g[w]=np.clip((np.load(f"{src}/{n}_{w}.npy").astype(float)-k)[...,:3].mean(-1),0,None)
    A=np.clip(k[...,3],0,1); H,W=A.shape; solid=A>.95; ys,xs=np.where(solid)
    if not n.startswith("front"):                                      # only the shadow near its foot
        yy,xx=np.mgrid[0:H,0:W]; far=np.maximum(np.maximum(xs.min()-xx,xx-xs.max()),yy-ys.max())/46; soft=np.clip((A-.10)/.90,0,1)*np.clip(1-far,0,1)
        A=np.where(A>.6,A,soft*np.where(A>.5,1+(A/np.maximum(soft,.01)-1)*(A-.5)*10,1)).clip(0,1); k[...,:3]*=(A>.02)[...,None]
    ys,xs=np.where(A>.02); x0,x1,y0,y1=xs.min(),xs.max()+1,ys.min(),ys.max()+1
    m=g["a"][g["a"]>.25]; scale=.94/np.median(m)                       # a picture looks as bright as it is
    rgb=np.clip(k[...,:3]*scale,0,1); out=np.dstack([enc(rgb),A])[y0:y1,x0:x1]; Image.fromarray((out*255+.5).clip(0,255).astype("uint8"),"RGBA").save(f"{dst}/{n}_k.png",optimize=True)
    for w in g: Image.fromarray((np.clip(g[w]*scale/1.25,0,1)[y0:y1,x0:x1]*255+.5).astype("uint8")).save(f"{dst}/{n}_{w}.png",optimize=True)
    c=" ".join(f"{x-x0:.2f} {y-y0:.2f}" for x,y in d["corners"]); lines.append(f"{n} {x0} {y0} {d['ratio']:.4f} {c}"); print(n,x1-x0,y1-y0,round(scale,2))
open(dst+"/things.txt","w").write("\n".join(lines)+"\n")
