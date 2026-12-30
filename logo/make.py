# Draws the boot picture: python3 make.py > logo.html, then a 1024x768 picture of that page.
# The place of the screen and of the cursor is also in boot.go.
import random
random.seed(28)
G='#58f082'; B='#beffd0'; INK='#1a0403'
SX,SY,SW,SH=316,76,392,294

def trails():
    o=[]
    for i in range(46):
        y=random.gauss(420,150); s=random.random()
        x0=random.uniform(-250,500); w=random.uniform(280,900); h=random.choice([1.2,1.8,2.5,4,7 if s>.8 else 2])
        c=random.choice(['#ff2a1a','#ff2a1a','#ff4a1c','#ff8a3a','#e0102a','#ffd9b0' if s>.7 else '#ff2a1a'])
        bend=(y-384)*.16
        o.append(f'<path d="M{x0:.0f} {y:.0f}Q{x0+w*.55:.0f} {y+bend*.2:.0f} {x0+w:.0f} {y+bend:.0f}" stroke="{c}" stroke-width="{h}" opacity="{random.uniform(.25,.95):.2f}"/>')
    return ''.join(o)

def dots(x):
    return ''.join(f'<circle cx="{x+i*9+j*4.5}" cy="{655+j*9}" r="2.7"/>' for j in(0,1) for i in range(7))

def button(x,y,r,t):
    return f'''<circle cx="{x}" cy="{y+4}" r="{r+1}" fill="{INK}" opacity=".55"/><circle cx="{x}" cy="{y}" r="{r}" fill="url(#btn)" stroke="{INK}" stroke-width="3"/>
<path d="M{x-r*.62} {y-r*.42}A{r*.75} {r*.75} 0 0 1 {x+r*.3} {y-r*.69}" stroke="#ff8d7c" stroke-width="2.6" stroke-linecap="round" opacity=".8"/>{t}'''

def hexes(x,y,r,c):
    import math
    o=''
    for dx,dy in((0,-r),(-r*.95,r*.62),(r*.95,r*.62)):
        p=' '.join(f'{x+dx+r*.86*math.cos(math.radians(a)):.1f},{y+dy+r*.86*math.sin(math.radians(a)):.1f}' for a in range(30,390,60))
        o+=f'<polygon points="{p}" fill="{c}"/>'
    return o

def stickers():
    jp='font-family="Hiragino Sans" font-weight="900"'
    cut='stroke="#fff" stroke-width="5" paint-order="stroke" stroke-linejoin="round"'
    return f'''
<g clip-path="url(#body)">
 <path d="M292 640L470 392H502L300 674z" fill="#f4efe4"/><path d="M516 392H526L312 690H302z" fill="#f4efe4"/>
</g>
<g transform="translate(352 588) rotate(-8)"><circle r="39" fill="#f4efe4" stroke="{INK}" stroke-width="2"/><circle r="33" stroke="#17110c" stroke-width="3"/>
 <text y="15" font-size="42" text-anchor="middle" fill="#17110c" font-family="Helvetica Neue" font-weight="900" font-style="italic" letter-spacing="-2">28</text></g>
<g transform="translate(655 596) rotate(-16)"><rect x="-61" y="-24" width="122" height="48" rx="24" fill="#f4efe4"/>
 <path d="M0 -18H-37A18 18 0 0 0 -37 18H0z" fill="#1d57c4"/><path d="M0 -18H37A18 18 0 0 1 37 18H0z" fill="#d9261c"/>
 <path d="M-38 -10H38" stroke="#fff" stroke-width="4" stroke-linecap="round" opacity=".55"/><text y="10" font-size="15" text-anchor="middle" fill="#fff" {jp} letter-spacing="1">ゲーム中</text></g>
<g transform="translate(512 540) rotate(4)"><rect x="-23" y="-74" width="46" height="148" rx="3" fill="#17110c" stroke="#f4efe4" stroke-width="3"/>
 {''.join(f'<text y="{-39+i*34}" font-size="32" text-anchor="middle" fill="#f4efe4" {jp}>{c}</text>' for i,c in enumerate('ブリック'))}</g>
<g transform="translate(440 607) rotate(-5)"><path d="M0 -22L24 19H-24z" fill="#ffc91a" stroke="#17110c" stroke-width="3.5" stroke-linejoin="round"/><path d="M-3 -9H3L1.6 6H-1.6zM-2.6 9H2.6V14H-2.6z" fill="#17110c"/></g>
<g transform="translate(578 566) rotate(-3)"><rect x="-32" y="-14" width="64" height="28" rx="2" fill="#ffc91a" stroke="#17110c" stroke-width="2"/><text y="6" font-size="16" text-anchor="middle" fill="#17110c" font-family="Helvetica Neue" font-weight="900" font-style="italic">TURBO</text></g>'''

x,y,w,l=386,482,20,58
pad=f'M{x-w} {y-l}h{2*w}v{l-w}h{l-w}v{2*w}h-{l-w}v{l-w}h-{2*w}v-{l-w}h-{l-w}v-{2*w}h{l-w}z'
body='M296 54H728Q732 54 732 58V674Q732 714 692 714H332Q292 714 292 674V58Q292 54 296 54z'
letters=''.join(button(632+dx,484+dy,23,f'<text x="{632+dx}" y="{484+dy+8}" font-size="22" text-anchor="middle" fill="#ffb3a6" font-family="Helvetica Neue" font-weight="800">{t}</text>') for dx,dy,t in((0,-43,'X'),(43,0,'A'),(0,43,'B'),(-43,0,'Y')))
small=button(452,665,17,hexes(452,665,5.4,'#ffb3a6'))+button(512,665,17,'<rect x="504.5" y="660" width="15" height="10" rx="2" fill="#ffb3a6"/>')+button(572,665,17,'<path d="M567 657.5L580 665L567 672.5z" fill="#ffb3a6"/>')
keys=''.join(f'<rect x="{a}" y="409" width="46" height="17" rx="8.5"/>' for a in(456,520))
T=f'<g font-size="34" fill="{B}" font-family="G" font-weight="bold"><text x="439" y="318">encore</text><rect x="566" y="290" width="20" height="36"/></g>'
print(f'''<!doctype html><meta charset="utf-8"><style>@font-face{{font-family:G;src:url(f.ttf)}}body{{margin:0;background:#000}}</style>
<svg width="1024" height="768" viewBox="0 0 1024 768" fill="none">
<defs><filter id="a" x="-20%" y="-20%" width="140%" height="140%"><feGaussianBlur stdDeviation="5"/></filter>
<filter id="t" x="-20%" y="-20%" width="140%" height="140%"><feGaussianBlur stdDeviation="9"/></filter>
<filter id="h" x="-40%" y="-40%" width="180%" height="180%"><feGaussianBlur stdDeviation="30"/></filter>
<linearGradient id="red" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#e2342a"/><stop offset=".55" stop-color="#c4231d"/><stop offset="1" stop-color="#921310"/></linearGradient>
<linearGradient id="btn" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#b3201a"/><stop offset="1" stop-color="#7a0e0c"/></linearGradient>
<radialGradient id="s" cx="50%" cy="50%" r="70%"><stop offset="0" stop-color="#0b4a22"/><stop offset="1" stop-color="#021a0a"/></radialGradient>
<pattern id="l" width="4" height="4" patternUnits="userSpaceOnUse"><rect width="4" height="1.6" fill="#000"/></pattern>
<clipPath id="body"><path d="{body}"/></clipPath></defs>
<rect width="1024" height="768" fill="#050103"/>
<g filter="url(#t)" opacity=".9">{(tr:=trails())}</g>{tr}
<path d="{body}" fill="#ff2a1a" filter="url(#h)" opacity=".5"/>
<g fill="{G}"><rect x="372" y="40" width="280" height="20" rx="8" filter="url(#h)"/><rect x="392" y="45" width="240" height="12" rx="5" filter="url(#a)"/></g><rect x="392" y="47" width="240" height="10" rx="4" fill="#d8ffe4"/>
<path d="{body}" fill="url(#red)" stroke="{INK}" stroke-width="5"/>
{stickers()}
<path d="M296 58V672Q297 709 332 710" stroke="#ff8d7c" stroke-width="2.5" opacity=".75"/>
<rect x="301" y="61" width="422" height="326" rx="3" fill="#050706" stroke="{INK}" stroke-width="2"/>
<path d="{pad}" fill="{INK}" opacity=".55" transform="translate(0 5)"/><path d="{pad}" fill="url(#btn)" stroke="{INK}" stroke-width="3.5" stroke-linejoin="round"/>
<path d="M{x-w+4} {y-w-2}V{y-l+4}H{x+w-6}" stroke="#ff8d7c" stroke-width="2.5" stroke-linecap="round" opacity=".7"/>
<circle cx="{x}" cy="{y}" r="15" fill="#8d1512" stroke="{INK}" stroke-width="2"/>{hexes(x,y,5,'#ffb3a6')}
{letters}{small}<g fill="{INK}">{dots(334)}{dots(631)}</g>
<g fill="{G}" filter="url(#a)">{keys}</g><g fill="#d8ffe4" stroke="{INK}" stroke-width="2">{keys}</g>
<rect x="{SX}" y="{SY}" width="{SW}" height="{SH}" fill="url(#s)"/><g filter="url(#a)" opacity=".75">{T}</g>{T}
<image href="brand/icon.png" x="422" y="90" width="180" height="180" style="filter:brightness(1.7)"/>
<rect x="{SX}" y="{SY}" width="{SW}" height="{SH}" fill="url(#l)" opacity=".33"/>
</svg>''')
