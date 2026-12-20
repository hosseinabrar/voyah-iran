from pathlib import Path
from PIL import Image,ImageDraw
import shutil
root=Path(__file__).resolve().parents[2]/'voyah-iran-remote/client/web-app/vi-remote/src/assets/feedback'
root.mkdir(parents=True,exist_ok=True)
# Reuse the actual map-card artwork, preserving its gradient and geometry.
shutil.copyfile(Path(__file__).resolve().parents[2]/'voyah-iran/app/src/main/assets/passenger/baked/loading-dark.png',root/'pending.png')
for state in ['success','error']:
 im=Image.new('RGBA',(192,192));d=ImageDraw.Draw(im)
 if state=='success':
  d.ellipse((8,8,184,184),fill='#24c76a');d.line([(50,98),(83,130),(144,65)],fill='white',width=15,joint='curve')
 else:
  d.ellipse((8,8,184,184),fill='#ed4554');d.rounded_rectangle((89,45,103,115),radius=7,fill='white');d.ellipse((88,133,104,149),fill='white')
 im.resize((96,96),Image.Resampling.LANCZOS).save(root/(state+'.png'),optimize=True)
