"""Reuse launcher pixels; lossless WebP atlases retain all OEM animation frames."""
from pathlib import Path
from PIL import Image
import json, math
root=Path(__file__).resolve().parents[5]
src=root/'voyah-iran/app/src/main/assets/passenger'
out=root/'voyah-iran-remote/client/web-app/vi-remote/src/assets/climate';out.mkdir(exist_ok=True)
manifest={}
def still(folder,name):
 im=Image.open(src/folder/(name+'.png')).convert('RGBA')
 # Both states use exactly the same OEM silhouette and optical center.
 if name.startswith(('air_ic_switch_','air_ic_ac_','air_ic_front_defrost_')):
  off=Image.open(src/folder/(name.replace('_on_','_off_')+'.png')).convert('RGBA')
  box=off.getbbox();glyph=off.crop(box)
  if '_on_' in name:
   alpha=glyph.getchannel('A');glyph=Image.new('RGBA',glyph.size,(56,166,255,255));glyph.putalpha(alpha)
  aligned=Image.new('RGBA',(80,80))
  aligned.paste(glyph,((80-glyph.width)//2,39-glyph.height//2))
  if '_on_' in name:aligned.paste(im.crop((0,60,80,80)),(0,60))
  im=aligned
 im.save(out/(name+'.webp'),lossless=True)
def atlas(folder,prefix,n):
 frames=[Image.open(src/folder/(prefix+str(i)+'.png')).convert('RGBA') for i in range(n)]
 w,h=frames[0].size;sheet=Image.new('RGBA',(w*10,h*math.ceil(n/10)))
 for i,im in enumerate(frames):sheet.paste(im,((i%10)*w,(i//10)*h))
 sheet.save(out/(prefix+'atlas.webp'),lossless=True)
 manifest[prefix]={'width':w,'height':h,'count':n,'columns':10}
for name in ['climate-dark']:still('baked',name)
still('oem-x','seat_dark_baked')
for side in ['left','right']:
 for mode in ['hot','vent']:still('oem-x',f'seat_effect_{mode}_{side}')
 for mode in ['heat','vent']:
  for level in range(4):still('oem-x',f'seat_{side}_{mode}_{level}_normal')
 atlas('oem-x',f'seat_vent_{side}_',89)
for side in ['left','center','right']:atlas('baked',f'air-dark-face-{side}-',75)
for name in ['front_defrost','switch','ac']:
 for state in ['on','off']:still('oem-ac',f'air_ic_{name}_{state}_normal')
(out/'atlases.json').write_text(json.dumps(manifest))
print(sum(p.stat().st_size for p in out.iterdir()),'bytes')

still('oem-ac','air_bg_operation')
