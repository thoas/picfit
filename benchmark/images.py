"""Generates the source images of the benchmark: python3 benchmark/images.py DIR

Photo-like images (multi-octave noise, gradients, shapes, blur), seeded so
that every run gets the same pixels. Requires Pillow and numpy. The animated
GIF is tests/fixtures/giphy.gif, copied by benchmark/run.py.
"""

import random
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

rng = np.random.default_rng(42)


def photo(w, h):
    img = np.zeros((h, w, 3), dtype=np.float32)
    for octave, amp in [(8, 90), (32, 50), (128, 30), (512, 15)]:
        small = rng.random((max(2, h * octave // w // 4 + 2), octave // 4 + 2, 3)).astype(np.float32)
        layer = Image.fromarray((small * 255).astype(np.uint8)).resize((w, h), Image.BICUBIC)
        img += np.asarray(layer, dtype=np.float32) / 255 * amp
    yy = np.linspace(0, 1, h)[:, None, None]
    img += np.concatenate([yy * 60, yy * 30 + 20, (1 - yy) * 80], axis=2)
    img += rng.normal(0, 6, (h, w, 3))
    im = Image.fromarray(np.clip(img, 0, 255).astype(np.uint8))
    draw = ImageDraw.Draw(im)
    r = random.Random(1)
    for _ in range(60):
        x, y, s = r.randrange(w), r.randrange(h), r.randrange(w // 40, w // 8)
        draw.ellipse([x, y, x + s, y + s], fill=tuple(r.randrange(256) for _ in range(3)))
    return im.filter(ImageFilter.GaussianBlur(1.2))


def main(out):
    big = photo(6000, 4000)

    # Sensor-like grain: without it a 24 MP JPEG compresses to 1.6 MB, a quarter
    # of a camera photo's size, and decodes faster.
    big.save(f"{out}/large.jpg", quality=90)
    grainy = np.asarray(Image.open(f"{out}/large.jpg"), dtype=np.float32)
    grainy += np.random.default_rng(1).normal(0, 7, grainy.shape)
    Image.fromarray(np.clip(grainy, 0, 255).astype(np.uint8)).save(f"{out}/large.jpg", quality=92)  # 6.9 MB

    big.resize((1920, 1280), Image.LANCZOS).save(f"{out}/medium.jpg", quality=88)
    big.resize((2400, 1600), Image.LANCZOS).save(f"{out}/source.webp", quality=85)

    square = big.crop((0, 0, 2000, 2000)).convert("RGBA")
    alpha = Image.new("L", (2000, 2000), 0)
    ImageDraw.Draw(alpha).ellipse([100, 100, 1900, 1900], fill=255)
    square.putalpha(alpha)
    square.save(f"{out}/alpha.png", optimize=False)


if __name__ == "__main__":
    main(sys.argv[1])
