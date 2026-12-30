import re,sys
paths={}
for l in open(sys.argv[1],encoding='utf-8',errors='replace'):
    m=re.match(r'^\S+\s+\d+\s+\d+\s+\d+\s+(\d+)\s+\w+\s+\d+\s+[\d:]+\s+\./Roms/(.*)$',l.rstrip('\n'))
    if m: paths[m[2]]=int(m[1])
n=0
for l in open(sys.argv[2],encoding='utf-8'):
    if l.startswith('#') or not l.strip(): continue
    g,p,t,h=l.rstrip('\n').split('|'); n+=1
    if p not in paths: print('NO GAME',p)
    d,f=p.rsplit('/',1); a=f"{d}/.media/{f.rsplit('.',1)[0]}.png"
    if a not in paths: print('NO ART ',a)
print(n,'games checked')
