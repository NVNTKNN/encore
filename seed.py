# Turn NextUI's play log into the starting history for pick.
import sqlite3,json,sys
db,games,out=sys.argv[1:4]
paths={l.split('|')[1] for l in open(games) if not l.startswith('#') and l.count('|')==3}
c=sqlite3.connect(f'file:{db}?mode=ro',uri=True); s={}
for p,t,at in c.execute('select r.file_path,p.play_time,p.created_at from play_activity p join rom r on r.id=p.rom_id order by p.created_at'):
    if p not in paths or not t or not 0<t<6*3600: continue   # one row holds a nonsense 57-year session
    e=s.setdefault(p,dict(plays=0,minutes=0,last=0,last_min=0,skips=0))
    e['plays']+=1; e['minutes']+=t/60; e['last']=at; e['last_min']=t/60
json.dump(s,open(out,'w'),indent=1)
for p,e in sorted(s.items(),key=lambda x:-x[1]['minutes']): print(f"{e['minutes']:5.0f} min {e['plays']}x  {p}")
