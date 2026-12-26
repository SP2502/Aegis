# Draws the Aegis mark: first light over the horizon.
# Usage: python render_logo.py OUT_DIR   ->  logo.png, logo_small.png, app_icon.ico
import sys, numpy as np
from PIL import Image, ImageDraw
N = 2048
c = lambda h: np.array([int(h[i:i+2], 16) for i in (0, 2, 4)], np.float32) / 255
def mask(m):
    # A soft square, like the other icons on the desktop.
    v = (np.mgrid[0:N, 0:N].astype(np.float32) + .5) / N * 2 - 1
    r = (np.abs(v[0] / (.94 * m)) ** 5 + np.abs(v[1] / (.94 * m)) ** 5) ** .2
    return np.clip((1 - r) * N * .47 + .5, 0, 1)
def draw(size, small=None):
    small = size <= 32 if small is None else small
    y, x = np.mgrid[0:N, 0:N].astype(np.float32) / N
    limb, R = (.60 if small else .605), (.62 if small else .74)
    d = np.hypot(x - .5, y - (limb + R)) - R
    h = np.clip(d, 0, None)
    t = np.clip(h / .47, 0, 1)
    stops = [(0, 'FFF3DC'), (.05, 'FFD19A'), (.17, 'FF9A62'), (.38, 'D9617F'), (.64, '6A4FA6'), (1, '26346F')]
    sky = np.stack([np.interp(t, [s[0] for s in stops], [c(s[1])[k] for s in stops]) for k in range(3)], -1).astype(np.float32)
    side = np.clip(np.abs(x - .5) / .46, 0, 1)[..., None] ** 2 * (.20 if small else .34)
    sky = sky * (1 - side) + c('3A3A7E') * side
    r = np.hypot(x - .5, y - limb)
    sun = np.clip((.150 if small else .118) - r, 0, .004) / .004
    halo = np.exp(-(r / .20) ** 2)[..., None] * .75
    sky = sky * (1 - halo) + c('FFE9C6') * halo
    sky = sky * (1 - sun[..., None]) + c('FFFDF6') * sun[..., None]
    depth = np.clip(-d / .36, 0, 1)[..., None]
    land = c('46589F' if small else '1B2550') * (1 - depth) + c('2C3A78' if small else '0C1330') * depth
    land = land + c('FF9A62') * (np.exp(-np.clip(-d, 0, None) / .03) * np.exp(-((x - .5) / .22) ** 2) * .5)[..., None]
    edge = np.clip(d / .0015 + .5, 0, 1)[..., None]
    img = land * (1 - edge) + sky * edge
    w = .016 if small else .0065
    img = img + (c('FFF6E4') - img) * (np.exp(-(d / w) ** 2) * np.exp(-((x - .5) / .40) ** 4))[..., None]
    outer = mask(1.0)
    ring = outer - mask(.955 if small else .972)          # a lit rim keeps it readable on dark
    glow = np.clip(1.05 - y * .9, .25, 1)[..., None]
    img = img + (c('FFFFFF') - img) * (ring[..., None] * (.42 if small else .30) * glow)
    out = np.dstack([np.clip(img, 0, 1), outer])
    big = Image.fromarray((out * 255 + .5).astype(np.uint8), 'RGBA')
    return big.resize((size, size), Image.LANCZOS)
if __name__ == '__main__':
    out = sys.argv[1]
    sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256]
    large = draw(1024)
    fine = {n: (draw(n) if n <= 32 else large.resize((n, n), Image.LANCZOS)) for n in sizes}
    large.resize((256, 256), Image.LANCZOS).save(f'{out}/logo.png', optimize=True)
    draw(104, small=True).save(f'{out}/logo_small.png', optimize=True)   # sidebar
    fine[256].save(f'{out}/app_icon.ico', sizes=[(n, n) for n in sizes], append_images=[fine[n] for n in sizes[:-1]])
    if len(sys.argv) > 2:                                  # a sheet for judging it at real sizes
        sheet = Image.new('RGB', (1500, 760), '#0B0E17'); ImageDraw.Draw(sheet).rectangle((750, 0, 1500, 760), fill='#F3F5FB')
        for ox in (0, 750):
            sheet.paste(large.resize((460, 460), Image.LANCZOS), (ox + 145, 40), large.resize((460, 460), Image.LANCZOS)); px = ox + 60
            for n in (128, 64, 48, 32, 24, 16): sheet.paste(fine[n], (px, 610 - n // 2), fine[n]); px += n + 44
        sheet.save(sys.argv[2])
