"""Reuse the exact launcher card surface, including its baked bottom highlight."""
from pathlib import Path
from PIL import Image
root=Path(__file__).resolve().parents[5]
source=root/'voyah-iran/app/src/main/assets/passenger/baked/seats-dark.png'
target=root/'voyah-iran-remote/client/web-app/vi-remote/src/assets/launcher-card-dark.webp'
Image.open(source).save(target,lossless=True)
