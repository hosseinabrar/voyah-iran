"""Derive opening variants from the approved icons; preserve their frame pixels."""
from pathlib import Path
from PIL import Image, ImageDraw
ROOT = Path(__file__).resolve().parents[1] / 'client/vi-remote/assets/shortcuts'
SCALE = 4
window = Image.open(ROOT / 'windows-open.png').convert('RGBA').resize((256,256), Image.Resampling.LANCZOS)
roof = Image.open(ROOT / 'sunroof-open.png').convert('RGBA').resize((256,256), Image.Resampling.LANCZOS)

def window_variant(top, winds, filename):
    image = window.resize((1024, 1024), Image.Resampling.LANCZOS)
    # Work strictly inside the original aperture; the exterior frame is untouched.
    mask = Image.new('L', (1024,1024))
    d = ImageDraw.Draw(mask)
    d.polygon([(x*SCALE,y*SCALE) for x,y in [(22,184),(118,74),(235,74),(235,184)]], fill=255)
    image.paste((0,0,0,0), (0,0,1024,1024), mask)
    glass = Image.new('RGBA', image.size)
    gd = ImageDraw.Draw(glass)
    # The original glass remains a separate panel, with the original bottom gap.
    left = 26 + (184-top)*.91
    gd.rounded_rectangle((left*SCALE,top*SCALE,234*SCALE,184*SCALE),radius=4*SCALE,fill='white')
    gd.polygon([(26*SCALE,184*SCALE),(left*SCALE,(top+3)*SCALE),(left*SCALE,184*SCALE)],fill='white')
    # Preserve the existing diagonal inset and lower/right edge from the source.
    image.alpha_composite(glass)
    wave = window.crop((130,80,214,103))
    for x,y,w,h in winds:
        image.alpha_composite(wave.resize((w*SCALE,h*SCALE),Image.Resampling.LANCZOS),(x*SCALE,y*SCALE))
    result=image.resize((256,256),Image.Resampling.LANCZOS)
    # Exact source pixels outside the edit area, including the complete frame.
    exact_mask=mask.resize((256,256),Image.Resampling.LANCZOS)
    result=Image.composite(result,window,exact_mask)
    result.resize((128,128),Image.Resampling.LANCZOS).save(ROOT / filename,optimize=True)

window_variant(169, [(132,86,76,18),(132,111,76,18),(132,136,76,18)], 'windows-full-open.png')
window_variant(112, [(151,80,53,11),(151,95,53,11)], 'windows-vent.png')
# Keep the same roof panel and its two transparent reflection strokes. Only its
# top edge extends upward by16px, halving the original32px opening.
vent=roof.copy()
vent.paste((0,0,0,0),(90,111,162,141))
cap=roof.crop((90,127,162,141))
vent.paste(cap,(90,111))
strip=roof.crop((90,140,162,141)).resize((72,16))
vent.paste(strip,(90,125))
vent.resize((128,128),Image.Resampling.LANCZOS).save(ROOT / 'sunroof-vent.png',optimize=True)
