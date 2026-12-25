#!/usr/bin/env python3
"""Draw the disk image window background: <out>/background.png (660x400) and background@2x.png.

Needs Pillow. Icon centres in dmg-settings.py (170,200 and 490,200) line up with the arrow.
Usage: make-dmg-background.py <out-dir> "<Title>" "<Subtitle>" "<Footer>"
"""
import sys
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

W, H, S = 660, 400, 2
FROM, TO = (92, 130, 242), (58, 75, 200)  # arrow gradient: the blues of AppIcon.icns
INK, MUTED = (28, 36, 74), (94, 104, 140)
FONT = "/System/Library/Fonts/Helvetica.ttc"


def face(size, bold=False):
    return ImageFont.truetype(FONT, size * S, index=1 if bold else 0)


def lerp(a, b, t):
    return tuple(round(a[i] + (b[i] - a[i]) * t) for i in range(3))


def centered(d, y, text, f, fill):
    d.text(((W * S - d.textlength(text, font=f)) / 2, y * S), text, font=f, fill=fill)


def render(title, subtitle, footer):
    img = Image.new("RGB", (W * S, H * S))
    d = ImageDraw.Draw(img)
    for y in range(H * S):  # light background: Finder draws the icon labels in black
        d.line([(0, y), (W * S, y)], fill=lerp((248, 250, 255), (224, 231, 252), y / (H * S - 1)))
    centered(d, 34, title, face(30, True), INK)
    centered(d, 76, subtitle, face(15), MUTED)
    y, x0, x1, t = 200 * S, 262 * S, 398 * S, 10 * S
    for i in range(x1 - x0):
        d.line([(x0 + i, y), (x0 + i + 1, y)], fill=lerp(FROM, TO, i / (x1 - x0)), width=t)
    d.ellipse([x0 - t // 2, y - t // 2, x0 + t // 2, y + t // 2], fill=FROM)
    head = 22 * S
    d.polygon([(x1 - head // 2, y - head), (x1 + head, y), (x1 - head // 2, y + head)], fill=TO)
    centered(d, 352, footer, face(11), MUTED)
    return img


out = Path(sys.argv[1])
out.mkdir(parents=True, exist_ok=True)
big = render(*sys.argv[2:5])
big.save(out / "background@2x.png", dpi=(144, 144))  # the dpi tag is what makes the pair a Retina set
big.resize((W, H), Image.LANCZOS).save(out / "background.png", dpi=(72, 72))
