"""Reject static runtime artwork in remote UI. QR encoding is dynamic data."""
from pathlib import Path
import re
root=Path(__file__).resolve().parents[2]
source=root/'voyah-iran/app/src/main/java/com/abrar/voyahiran/feature/remote'
errors=[]
for p in source.glob('*.kt'):
    for n,line in enumerate(p.read_text().splitlines(),1):
        if re.search(r'Canvas\(|clipPath\(|setColorFilter\(|drawBitmap\(|Bitmap\.createBitmap\(original',line):
            errors.append(f'{p.relative_to(root)}:{n}: static artwork must be baked offline')
for p in (root/'voyah-iran/app/src/main/res').glob('drawable*/ic_remote_*.xml'):
    if '<vector' in p.read_text(): errors.append(f'{p.relative_to(root)}: remote icons must be raster assets')
if errors: raise SystemExit('\n'.join(errors))
print('Remote static artwork checks passed (dynamic QR encoding allowed).')
