# Renders the two horizon scenes: night, and first light over the same world.
import sys, numpy as np
from PIL import Image, ImageFilter
W, H = 2080, 900
rng = np.random.default_rng(11)
y, x = np.mgrid[0:H, 0:W].astype(np.float32)
c = lambda h: np.array([int(h[i:i+2], 16) for i in (0, 2, 4)], np.float32) / 255
def ramp(t, stops):
    t = np.clip(t, 0, 1); out = np.zeros(t.shape + (3,), np.float32)
    for k in range(3): out[..., k] = np.interp(t, [s[0] for s in stops], [c(s[1])[k] for s in stops])
    return out
sunx, limb, R = W * .76, H * .60, W * 2.25
d = np.hypot(x - sunx, y - (limb + R)) - R          # height above the surface, px
above = d > 0
def noise(cell):
    g = rng.random((H // cell + 3, W // cell + 3)).astype(np.float32)
    return np.asarray(Image.fromarray(g).resize((W, H), Image.BICUBIC), np.float32)
grain = rng.normal(0, 1, (H, W, 1)).astype(np.float32)
cloud = (noise(90) * .5 + noise(38) * .3 + noise(15) * .2)
def stars(amount):
    a = np.zeros((H, W), np.float32)
    n = 330; sx = rng.integers(0, W, n); sy = (rng.random(n) ** 1.3 * H * .62).astype(int)
    b = rng.random(n) ** 3
    for i in range(n): a[sy[i], sx[i]] = .25 + b[i]
    im = Image.fromarray((np.clip(a, 0, 1) * 255).astype(np.uint8))
    soft = np.asarray(im.filter(ImageFilter.GaussianBlur(.9)), np.float32) / 255
    return np.clip(soft * 3.0, 0, 1) * amount
state = rng.bit_generator.state
def scene(light):
    rng.bit_generator.state = state
    side = np.exp(-((x - sunx) / (W * .30)) ** 2)            # brightest where the sun is near
    wide = np.exp(-((x - sunx) / (W * .62)) ** 2)
    sky = ramp(y / H, [(0, '070A14'), (.5, '0C1122'), (1, '121A30')])
    if light:
        sky = ramp(y / H, [(0, '080E22'), (.3, '101C42'), (.6, '22306A'), (1, '3A3E7C')])
        h = np.clip(d, 0, None)
        def add(img, col, a): return img * (1 - a[..., None]) + c(col) * a[..., None]
        sky = add(sky, '5A4A92', .72 * wide * np.exp(-h / 250))
        sky = add(sky, 'C25A86', .70 * wide * np.exp(-h / 135))
        sky = add(sky, 'FF8A5C', .86 * side * np.exp(-h / 78))
        sky = add(sky, 'FFC48A', .90 * side ** 1.4 * np.exp(-h / 36))
        sky = add(sky, 'FFF3DE', .96 * side ** 2.4 * np.exp(-h / 13))
        core = np.exp(-(((x - sunx) / 190) ** 2 + (h / 58) ** 2))
        sky = add(sky, 'FFF1DA', .85 * core)
    else:
        sky = sky + (c('33406A') * (.30 * wide * np.exp(-np.clip(d, 0, None) / 60))[..., None])
    st = stars(1.0 if not light else .8) * (1 - (wide * np.exp(-np.clip(d, 0, None) / 260) if light else 0))
    sky = sky + st[..., None] * (np.where(np.isfinite(sky), .85, 0))
    depth = np.clip(-d, 0, None)
    land = ramp(depth / (H * .5), [(0, '0C1226' if light else '0A0F1D'), (.25, '090D1A'), (1, '070A13')])
    if light:
        lit = side * np.exp(-depth / 40) * (.35 + .9 * np.clip(cloud - .42, 0, 1) * 2)
        land = land + c('FF9A6A') * (.42 * lit)[..., None]
        land = land + c('5C6BB8') * (.10 * wide * np.exp(-depth / 120) * cloud)[..., None]
    edge = np.clip(d / 1.6 + .5, 0, 1)[..., None]
    img = land * (1 - edge) + sky * edge
    rim = np.exp(-(d / 2.0) ** 2) * (side * 1.0 if light else wide * .30)
    img = img + (c('FFF6E6') if light else c('6F82B8')) * rim[..., None]
    img = img + grain * .0075                                 # hides banding
    return Image.fromarray((np.clip(img, 0, 1) * 255 + .5).astype(np.uint8))
out = sys.argv[1]
for name, light in (('night', 0), ('dawn', 1)):
    scene(light).save(f'{out}/{name}.jpg', quality=90, subsampling=0, optimize=True)
