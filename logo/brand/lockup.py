# The name beside the mark. python3 lockup.py <dark|light> [tagline] > page.html, from this folder
import base64, sys
b = lambda p: base64.b64encode(open(p, "rb").read()).decode()
dark, tag = sys.argv[1] == "dark", "One more song. One more game."
back = "radial-gradient(ellipse 70% 90% at 27% 50%,#24262c 0,#131418 48%,#0a0b0d 100%)" if dark else "transparent"
print(f"""<!doctype html><meta charset=utf-8><style>
@font-face{{font-family:M;src:url(data:font/ttf;base64,{b("Michroma-Regular.ttf")})}}
body{{margin:0;width:1920px;height:800px;background:{back};display:flex;align-items:center;font-family:M;color:{"#f3f3f1" if dark else "#141519"}}}
img{{height:760px;margin:0 6px 0 30px}} b{{display:block;font-weight:400;font-size:138px;letter-spacing:14px;line-height:1;-webkit-text-stroke:3px}}
p{{margin:44px 0 0 8px;font-size:30px;letter-spacing:2px;color:{"#a5a7ad" if dark else "#5a5c62"}}}</style>
<img src="data:image/png;base64,{b("mark.png")}"><div><b>ENCORE</b><p>{tag}</p></div>""")
