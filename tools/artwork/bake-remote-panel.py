"""Bake the decorative panel surface offline; labels/inputs/buttons stay native."""
from pathlib import Path
from PIL import Image,ImageDraw
import math
res=Path(__file__).resolve().parents[2]/'voyah-iran/app/src/main/res'

# One surface palette for all panels; geometry and edge illumination remain per asset.
PANEL_PALETTE = {
    True: ((34,43,58), (24,31,44)),
    False: ((250,252,255), (235,237,243)),
}
def panel_base(night, t):
    top, bottom = PANEL_PALETTE[night]
    return [a*(1-t)+b*t for a,b in zip(top,bottom)]

w,h=960,320
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    im=Image.new('RGBA',(w,h));px=im.load()
    for y in range(h):
        for x in range(w):
            t=y/(h-1)
            base=panel_base(night,t)
            light=math.exp(-((x-w*.48)/(w*.30))**2)*(math.exp(-y/9)+.65*math.exp(-(h-1-y)/7))
            px[x,y]=tuple(min(255,int(v+light*(12 if night else 3))) for v in base)+(255,)
    mask=Image.new('L',(w,h));ImageDraw.Draw(mask).rounded_rectangle((0,0,w-1,h-1),radius=22,fill=255)
    im.putalpha(mask);ImageDraw.Draw(im).rounded_rectangle((0,0,w-1,h-1),radius=22,outline=(87,104,130,255) if night else (199,207,219,255),width=1)
    im.save(res/folder/'remote_form_panel.png',optimize=True)

# Input bezel: a baked light rim and soft inner reflection, not a runtime effect.
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    w,h=730,68
    im=Image.new('RGBA',(w,h));px=im.load()
    for y in range(h):
        t=y/(h-1)
        for x in range(w):
            shade=2*math.exp(-((x-w*.5)/(w*.4))**2)
            base=[(36,45,59)[c]*(1-t)+(29,37,50)[c]*t+shade for c in range(3)] if night else [255-9*t]*3
            px[x,y]=tuple(int(v) for v in base)+(255,)
    mask=Image.new('L',(w,h));ImageDraw.Draw(mask).rounded_rectangle((0,0,w-1,h-1),radius=18,fill=255)
    im.putalpha(mask)
    draw=ImageDraw.Draw(im)
    draw.rounded_rectangle((1,1,w-2,h-2),radius=17,outline=(139,152,173,255) if night else (159,171,187,255),width=1)
    draw.rounded_rectangle((2,2,w-3,h-3),radius=16,outline=(79,90,107,255) if night else (228,233,240,255),width=1)
    im.save(res/folder/'remote_form_input.png',optimize=True)

# QR uses the same surface palette as the form.
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    w,h=960,320
    im=Image.new('RGBA',(w,h));px=im.load()
    for y in range(h):
        t=y/(h-1)
        for x in range(w):
            edge=math.exp(-((x-w*.48)/(w*.30))**2)*(math.exp(-y/9)+.65*math.exp(-(h-1-y)/7))
            base=panel_base(night,t)
            px[x,y]=tuple(min(255,int(v+edge*(12 if night else 3))) for v in base)+(255,)
    mask=Image.new('L',(w,h));ImageDraw.Draw(mask).rounded_rectangle((0,0,w-1,h-1),radius=22,fill=255)
    im.putalpha(mask);ImageDraw.Draw(im).rounded_rectangle((0,0,w-1,h-1),radius=22,outline=(66,81,102,255) if night else (199,207,219,255),width=1)
    im.save(res/folder/'remote_qr_panel.png',optimize=True)

# Success reference: soft broad top/bottom edge lighting, baked into the surface.
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    w,h=960,320
    im=Image.new('RGBA',(w,h));px=im.load()
    for y in range(h):
        t=y/(h-1)
        for x in range(w):
            spread=math.exp(-((x-w*.5)/(w*.39))**2)
            edge=spread*(math.exp(-y/15)+.85*math.exp(-(h-1-y)/12))
            base=panel_base(night,t)
            px[x,y]=tuple(min(255,int(v+edge*(23 if night else 4))) for v in base)+(255,)
    mask=Image.new('L',(w,h));ImageDraw.Draw(mask).rounded_rectangle((0,0,w-1,h-1),radius=22,fill=255)
    im.putalpha(mask);ImageDraw.Draw(im).rounded_rectangle((0,0,w-1,h-1),radius=22,outline=(80,96,120,255) if night else (199,207,219,255),width=1)
    im.save(res/folder/'remote_success_panel.png',optimize=True)

# Timeout modal: reference aspect ratio and restrained edge highlights.
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    w,h=780,456
    im=Image.new('RGBA',(w,h));px=im.load()
    for y in range(h):
        t=y/(h-1)
        for x in range(w):
            edge=math.exp(-((x-w*.48)/(w*.39))**2)*(math.exp(-y/16)+.8*math.exp(-(h-1-y)/16))
            base=panel_base(night,t)
            px[x,y]=tuple(min(255,int(v+edge*(22 if night else 3))) for v in base)+(255,)
    mask=Image.new('L',(w,h));ImageDraw.Draw(mask).rounded_rectangle((0,0,w-1,h-1),radius=38,fill=255)
    im.putalpha(mask);ImageDraw.Draw(im).rounded_rectangle((1,1,w-2,h-2),radius=37,outline=(116,136,165,255) if night else (185,199,218,255),width=2)
    im.save(res/folder/'remote_timeout_panel.png',optimize=True)

# Owner notice uses the same palette/edge illumination at its own display size.
for night,folder in [(True,'drawable-night-nodpi'),(False,'drawable-nodpi')]:
    for name,w,h,radius in [("remote_notice_panel",1208,680,38),("remote_renewal_panel",1208,610,38),("remote_device_card",508,560,32)]:
        im=Image.new('RGBA',(w,h));px=im.load()
        for y in range(h):
            for x in range(w):
                edge=math.exp(-((x-w*.48)/(w*.39))**2)*(math.exp(-y/20)+.8*math.exp(-(h-1-y)/20))
                px[x,y]=tuple(min(255,int(v+edge*(22 if night else 3))) for v in panel_base(night,y/(h-1)))+(255,)
        mask=Image.new('L',(w*3,h*3));ImageDraw.Draw(mask).rounded_rectangle((0,0,w*3-1,h*3-1),radius=radius*3,fill=255)
        im.putalpha(mask.resize((w,h),Image.Resampling.LANCZOS))
        edge=Image.new('RGBA',(w*3,h*3));ImageDraw.Draw(edge).rounded_rectangle((3,3,w*3-4,h*3-4),radius=(radius-1)*3,outline=(116,136,165,255) if night else (185,199,218,255),width=4)
        im.alpha_composite(edge.resize((w,h),Image.Resampling.LANCZOS))
        im.save(res/folder/(name+'.png'),optimize=True)
