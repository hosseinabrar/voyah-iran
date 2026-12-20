"""Static scanner artwork matching onboarding-fa-v2; UI and live preview remain native DOM."""
from pathlib import Path
from PIL import Image,ImageDraw
root=Path(__file__).resolve().parents[2]
s=3
im=Image.new('RGBA',(440*s,332*s));d=ImageDraw.Draw(im)
d.rounded_rectangle((1*s,1*s,439*s,331*s),radius=23*s,fill='#171e26',outline='#4b5865',width=3*s)
surface=im.copy()
im=Image.new("RGBA",im.size)
# Four identical blue scan corners, baked once; no runtime icon drawing.
for x,y,flipx,flipy in [(67,26,1,1),(380,26,-1,1),(67,304,1,-1),(380,304,-1,-1)]:
 # quarter curve + horizontal, mirrored from common local geometry
 corner=Image.new('RGBA',(44*s,44*s));c=ImageDraw.Draw(corner)
 c.rounded_rectangle((0,0,84*s,84*s),radius=16*s,outline='#159ffb',width=6*s)
 if flipx==-1:corner=corner.transpose(Image.Transpose.FLIP_LEFT_RIGHT)
 if flipy==-1:corner=corner.transpose(Image.Transpose.FLIP_TOP_BOTTOM)
 # Crop gives the L from a single rounded rectangle.
 im.alpha_composite(corner,((x if flipx==1 else x-44)*s,(y if flipy==1 else y-44)*s))
im.resize((880,664),Image.Resampling.LANCZOS).save(root/"voyah-iran-remote/client/web-app/vi-remote/src/assets/scan-corners.png",optimize=True)
surface.alpha_composite(im)
surface.resize((880,664),Image.Resampling.LANCZOS).save(root/'voyah-iran-remote/client/web-app/vi-remote/src/assets/scan-frame.png',optimize=True)
