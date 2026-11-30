"""Offline authoring only; requires cairosvg. Never shipped/executed by Android."""
from pathlib import Path
import xml.etree.ElementTree as ET
import subprocess, os
root=Path(__file__).resolve().parents[2]
res=root/'voyah-iran/app/src/main/res'
source=Path(__file__).parent/'remote-icon-sources'
source.mkdir(exist_ok=True)
for f in (res/'drawable').glob('ic_remote_*.xml'):
    (source/f.name).write_bytes(f.read_bytes())
colors={'expired':('#B3261E','#FF666B'),'calendar':('#FFB640','#FFB640'),'phone':('#202732','#F7F8FB'),'edit':('#247ED4','#63B5FF'),'delete':('#B3261E','#FF666B'),'success':('#72E652','#72E652'),'clock':('#FFB640','#FFB640'),'warning':('#FFB640','#FFB640')}
for f in source.glob('ic_remote_*.xml'):
    node=ET.parse(f).getroot().find('path')
    path=node.attrib['{http://schemas.android.com/apk/res/android}pathData']
    for i,folder in enumerate(('drawable-nodpi','drawable-night-nodpi')):
        target=res/folder;target.mkdir(exist_ok=True)
        svg=f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="{path}" fill="none" stroke="{colors[f.stem[10:]][i]}" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>'
        subprocess.run(['node',str(Path(__file__).with_name('rasterize-icon.cjs')),str(target/(f.stem+'.png'))],input=svg,text=True,check=True)
    (res/'drawable'/f.name).unlink(missing_ok=True)
