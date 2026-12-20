"""Fetch official browser/help artwork; never redraw platform icons.
Sources and extracted bounds are recorded alongside this script.
"""
from pathlib import Path
from io import BytesIO
import json, urllib.request, math
from PIL import Image, ImageDraw
root=Path(__file__).resolve().parents[2]
out=root/'voyah-iran-remote/client/web-app/vi-remote/src/assets/install'
sources=json.loads(Path(__file__).with_name('install-icon-sources.json').read_text())
def white_symbol(image, background=None):
    # Bake the owner's monochrome treatment into pixels, not runtime CSS filters.
    alpha=image.getchannel('A')
    if background is not None:
        gray=image.convert('L')
        alpha=gray.point(lambda v: max(0,min(255,round((background-v)*255/background))))
    # Ignore nearly invisible source padding when measuring visible artwork.
    bounds=alpha.point(lambda v:255 if v>=24 else 0).getbbox()
    if bounds:
        alpha=alpha.crop(bounds)
    # Optical normalization: equal visible white area, capped by a common envelope.
    # Bounding-box-only sizing makes a dense download glyph dominate a thin menu.
    ink=sum(alpha.getdata())/255
    scale=min(math.sqrt(1100/max(1,ink)),76/max(alpha.size))
    alpha=alpha.resize((round(alpha.width*scale),round(alpha.height*scale)),Image.Resampling.LANCZOS)
    result=Image.new('RGBA',(96,96),(255,255,255,0))
    mask=Image.new('L',(96,96))
    mask.paste(alpha,((96-alpha.width)//2,(96-alpha.height)//2))
    result.putalpha(mask)
    return result

for name,url in sources.items():
    data=urllib.request.urlopen(url).read()
    image=Image.open(BytesIO(data)).convert('RGBA')
    if name=='add':
        # Exact Add to Home Screen symbol from Apple's published Safari screenshot.
        image=image.crop((60,778,92,810))
    if name not in ('safari','chrome'):
        image=white_symbol(image,235 if name=='add' else None)
    image.save(out/(name+'.png'),optimize=True)

# Reuse the existing app mark, removing its opaque navy tile offline.
app=Image.open(out.parent/'icon-192.png').convert('RGBA')
mask=app.convert('L').point(lambda v:max(0,min(255,round((v-100)*255/155))))
app.putalpha(mask)
white_symbol(app).save(out/'app.png',optimize=True)
# Static instruction-card surface, authored offline.
im=Image.new('RGBA',(400,120));draw=ImageDraw.Draw(im)
for y in range(120):
    t=y/119
    draw.line((0,y,399,y),fill=tuple(int(a*(1-t)+b*t) for a,b in zip((35,43,51),(28,36,44)))+(255,))
mask=Image.new('L',im.size)
ImageDraw.Draw(mask).rounded_rectangle((0,0,399,119),radius=16,fill=255)
im.putalpha(mask)
im.save(out/'card.png',optimize=True)
