"""Bake colour variants; preserve all source atlas frames and alpha exactly."""
from pathlib import Path
from PIL import Image, ImageOps
root=Path(__file__).resolve().parents[1]/'client/vi-remote/assets/climate'
for side in ('left','center','right'):
    source=Image.open(root/f'air-dark-face-{side}-atlas.webp').convert('RGBA')
    luminance=ImageOps.grayscale(source)
    for mode,colour in [('heat','#ff8b26'),('cool','#19aaff')]:
        tinted=ImageOps.colorize(luminance,'#000000',colour).convert('RGBA')
        tinted.putalpha(source.getchannel('A'))
        tinted.save(root/f'air-{mode}-face-{side}-atlas.webp',lossless=True,method=6)
