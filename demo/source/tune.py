# Two short original loops: a square-wave one for games, a mellow one for music. 48 kHz stereo.
import numpy as np, sys
R=48000
def f(n): return 440*2**((n-69)/12)
def env(n,a,d): t=np.arange(n)/R; return np.minimum(t/a,1)*np.exp(-t/d)
def add(b,at,x,pan=0.0,g=1.0):
    i=int(at*R); x=x[:max(0,len(b)-i)]
    b[i:i+len(x),0]+=x*g*(1-pan)**.5; b[i:i+len(x),1]+=x*g*(1+pan)**.5
def kick(): t=np.arange(int(.28*R))/R; return np.sin(2*np.pi*(48*t+14*(1-np.exp(-t*32))))*np.exp(-t*13)
rng=np.random.default_rng(3)
def noise(d,k):
    n=int(d*R); x=rng.standard_normal(n); x=x-np.convolve(x,np.ones(k)/k,'same'); return x*np.exp(-np.arange(n)/R/(d/5))
def game(sec):
    b=np.zeros((int(sec*R),2)); s=60/138/4
    ch=[(57,60,64),(53,57,60),(48,52,55),(55,59,62)]; lead=[76,0,79,76,81,0,79,76,74,0,76,72,74,0,71,0]
    for i in range(int(sec/s)):
        c=ch[i//16%4]; t=i*s; n=int(s*R*.95); ph=np.arange(n)/R
        add(b,t,np.sign(np.sin(2*np.pi*f(c[i%3]+12)*ph)+.5)*env(n,.002,.05),-.35,.07)
        if i%2==0: add(b,t,(2/np.pi)*np.arcsin(np.sin(2*np.pi*f(c[0]-12)*np.arange(int(s*1.8*R))/R))*env(int(s*1.8*R),.003,.2),0,.26)
        l=lead[i%16]
        if l and i//64%2==1 or l and i>=32: 
            m=int(s*1.7*R); q=np.arange(m)/R; add(b,t,np.sign(np.sin(2*np.pi*(f(l-[0,4,0,2][i//16%4])*q+.004*np.sin(2*np.pi*6*q))))*env(m,.004,.16),.25,.075)
        if i%4==0: add(b,t,kick(),0,.42)
        if i%8==4: add(b,t,noise(.14,6),.1,.12)
        if i%2==1: add(b,t,noise(.04,3),-.1,.05)
    return b
def mellow(sec,shift=0,bpm=98,order=0):
    b=np.zeros((int(sec*R),2)); s=60/bpm/4
    ch=[[(50,57,60,64,65),(55,59,62,65,69),(48,55,59,62,64),(57,60,64,67,71)],[(53,57,60,64,67),(52,55,59,62,67),(50,53,57,60,64),(55,59,62,65,69)]][order]
    for bar in range(int(sec/(16*s))+1):
        c=[x+shift for x in ch[bar%4]]; t=bar*16*s; n=int(16*s*R*1.05); q=np.arange(n)/R
        for k,x in enumerate(c[1:]):
            w=sum(np.sin(2*np.pi*f(x)*q*h*(1+.0015*d))/h**1.7 for h in(1,2,3) for d in(-1,1))
            add(b,t,w*np.minimum(q/.03,1)*(np.exp(-q/1.1)*.8+.2)*np.minimum((n-np.arange(n))/2400,1)*(1+.18*np.sin(2*np.pi*4.6*q)),(-.6,.6,-.3,.3)[k],.055)
        for i in range(16):
            tt=t+i*s+(s*.16 if i%2 else 0)
            if i in(0,6,10): m=int(s*3*R); p=np.arange(m)/R; add(b,tt,np.tanh(1.8*np.sin(2*np.pi*f(c[0]-12+(12 if i==10 else 0))*p))*env(m,.004,.33),0,.30)
            if i in(0,7,8): add(b,tt,kick(),0,.6)
            if i in(4,12): add(b,tt,noise(.2,5),.05,.24)
            if i%2==0: add(b,tt,noise(.05,3),.25,.06)
            mel=[[76,0,74,72,0,69,0,0,72,0,74,0,76,0,0,79],[0,79,0,77,76,0,72,0,74,0,0,72,69,0,72,0]][order]
            if mel[i] and bar%4 in(1,2,3): m=int(.6*R); p=np.arange(m)/R; add(b,tt,np.sin(2*np.pi*f(mel[i]+shift)*p+1.6*np.sin(2*np.pi*f(mel[i]+shift)*2*p)*np.exp(-p*7))*env(m,.004,.28),-.15 if i%3 else .3,.13)
    return b
def out(b,name):
    b=np.tanh(b*1.15/ max(1e-9,np.percentile(abs(b),99.9))*.8); (b*30000).astype('<i2').tofile(name)
out(game(75),'out/game.pcm'); out(mellow(120),'out/m0.pcm'); out(mellow(120,3,112,1),'out/m1.pcm'); out(mellow(120,-2,90,0),'out/m2.pcm')
