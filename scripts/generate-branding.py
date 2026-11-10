#!/usr/bin/env python3
"""Render exported Figma vectors (pip install resvg-py Pillow; macOS iconutil)."""
from pathlib import Path
import math
import shutil
import subprocess
import tempfile

from PIL import Image
import resvg_py

ROOT = Path(__file__).resolve().parents[1]
BRAND = ROOT / 'resources/branding'
RUNTIME = ROOT / 'internal/app/assets/img'
SIZES = (16, 24, 32, 48, 64, 128, 256, 512, 1024)


def render(svg, output, size):
    output.write_bytes(resvg_py.svg_to_bytes(svg_string=svg, width=size,
                                             height=size, skip_system_fonts=True))


symbol = (BRAND / 'source/arilo-symbol.svg').read_text()
for tone, color in {'ink': '#111111', 'warm-white': '#F2F1F0',
                    'white': '#FFFFFF', 'muted': '#AFAFAF'}.items():
    svg = symbol.replace('#111111', color)
    (BRAND / f'source/arilo-symbol-{tone}.svg').write_text(svg)
    for size in (14, 16, 18, 20, 48):
        render(svg, BRAND / f'interface/arilo-{tone}-{size}.png', size)

for tone, color in {'black': '#000000', 'white': '#FFFFFF'}.items():
    svg = symbol.replace('#111111', color)
    (BRAND / f'source/arilo-menu-{tone}.svg').write_text(svg)
    for size in (16, 32):
        render(svg, BRAND / f'menu-bar/arilo-{tone}-{size}.png', size)

for appearance in ('light', 'dark'):
    svg = (BRAND / f'source/arilo-dock-{appearance}.svg').read_text()
    for size in SIZES:
        # The 1024px master is downloaded directly from Figma. Keep it exact.
        if size != 1024:
            render(svg, BRAND / f'dock/arilo-{appearance}-{size}.png', size)
    for size in (44, 72, 128, 176, 256):
        render(svg, BRAND / f'app/arilo-{appearance}-{size}.png', size)

shutil.copyfile(BRAND / 'dock/arilo-light-1024.png', ROOT / 'resources/icon.png')
shutil.copyfile(BRAND / 'dock/arilo-light-1024.png', RUNTIME / 'AppIcon.png')

# MyGo forces the status image to 18pt. A 32px Figma template inside a
# 36px image therefore retains its intended 16pt glyph slot at Retina.
with tempfile.TemporaryDirectory() as temp:
    temp = Path(temp)
    hi = temp / 'menu-128.png'
    render(symbol.replace('#111111', '#000000'), hi, 128)
    glyph = Image.open(hi).convert('RGBA')
    canvas = Image.new('RGBA', (144, 144))
    canvas.alpha_composite(glyph, (8, 8))
    for frame in range(17):
        scale = math.cos(2 * math.pi * frame / 16)
        image = canvas if scale >= 0 else canvas.transpose(Image.Transpose.FLIP_LEFT_RIGHT)
        width = max(4, round(144 * abs(scale)))
        image = image.resize((width, 144), Image.Resampling.LANCZOS)
        out = Image.new('RGBA', (144, 144))
        out.alpha_composite(image, ((144 - width) // 2, 0))
        out.resize((36, 36), Image.Resampling.LANCZOS).save(RUNTIME / f'StatusItem-{frame}@2x.png')
    paused = canvas.resize((36, 36), Image.Resampling.LANCZOS)
    paused.putalpha(paused.getchannel('A').point(lambda a: round(a * 0.45)))
    paused.save(RUNTIME / 'StatusItem-paused@2x.png')

    iconset = temp / 'Arilo.iconset'
    iconset.mkdir()
    for points in (16, 32, 128, 256, 512):
        for density in (1, 2):
            suffix = '@2x' if density == 2 else ''
            shutil.copyfile(BRAND / f'dock/arilo-light-{points * density}.png',
                            iconset / f'icon_{points}x{points}{suffix}.png')
    subprocess.run(['iconutil', '-c', 'icns', str(iconset), '-o',
                    str(ROOT / 'resources/icon.icns')], check=True)
