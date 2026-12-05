"""Offline static connection badge. Runtime uses the PNG, never draws this icon."""
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter
root=Path(__file__).resolve().parents[2]
s=4
im=Image.new('RGBA',(128*s,128*s));glow=Image.new('RGBA',im.size)
d=ImageDraw.Draw(glow);d.ellipse((20*s,20*s,108*s,108*s),outline=(65,217,255,200),width=8*s)
im.alpha_composite(glow.filter(ImageFilter.GaussianBlur(7*s)))
d=ImageDraw.Draw(im);d.ellipse((22*s,22*s,106*s,106*s),fill=(24,41,56,255),outline=(82,222,250,255),width=3*s)
chain=Image.new('RGBA',im.size);d=ImageDraw.Draw(chain)
for y in [40,59]:d.rounded_rectangle((53*s,y*s,75*s,(y+31)*s),radius=10*s,outline='white',width=3*s)
chain=chain.rotate(-40,resample=Image.Resampling.BICUBIC)
im.alpha_composite(chain)
output=root/'voyah-iran/app/src/main/res/drawable-nodpi/ic_remote_connection.png'
im.resize((128,128),Image.Resampling.LANCZOS).save(output,optimize=True)
