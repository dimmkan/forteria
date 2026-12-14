from __future__ import annotations

import base64
import hashlib
import io
import json
import os
import shutil
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / ".cache" / "brand-python"))

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "brand" / "source" / "forteria-master.png"
OUT = ROOT / "brand" / "assets"
PUBLIC = ROOT / "web" / "public"
EXPECTED_SHA256 = "d9ff3883dfe42ebbfb7e9bb20bdf4cd08d95efcedec2c7cd29b0d3fcf1be4362"
DARK = (4, 12, 24, 255)
LIGHT = (246, 248, 250, 255)


def transparent(image: Image.Image, light: bool) -> Image.Image:
    image = image.convert("RGBA")
    result = []
    for red, green, blue, _ in image.getdata():
        brightest = max(red, green, blue)
        threshold = 88 if light else 26
        alpha = max(0, min(255, (brightest - threshold) * 3))
        if alpha == 0:
            result.append((0, 0, 0, 0))
            continue
        if not light:
            result.append((red, green, blue, alpha))
            continue
        orange = red > green * 1.04 and red > blue * 1.4 and green > blue * 1.15
        if orange:
            result.append((174, 79, 0, alpha))
        else:
            result.append((0, 103, 137, alpha))
    image.putdata(result)
    return image


def save(image: Image.Image, name: str) -> None:
    image.save(OUT / name, optimize=True)


def png_data(image: Image.Image) -> str:
    buffer = io.BytesIO()
    image.save(buffer, format="PNG", optimize=True)
    return base64.b64encode(buffer.getvalue()).decode("ascii")


def embedded_svg(image: Image.Image, title: str) -> str:
    width, height = image.size
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {width} {height}" role="img" aria-labelledby="title">
  <title id="title">{title}</title>
  <image width="{width}" height="{height}" href="data:image/png;base64,{png_data(image)}"/>
</svg>
'''


def small_svg(light: bool = True, monochrome: str | None = None) -> str:
    if monochrome == "dark":
        cyan = orange = "#17233c"
    elif monochrome == "light":
        cyan = orange = "#f8fafc"
    elif light:
        cyan, orange = "#007c9c", "#b65300"
    else:
        cyan, orange = "#17dcf5", "#ffad32"
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" role="img" aria-labelledby="title">
  <title id="title">Forteria</title>
  <path d="M14 4H56L51 17H29V29H47L43 41H29V51L14 59Z" fill="none" stroke="{cyan}" stroke-width="2.4" stroke-linejoin="round"/>
  <path d="M20 52V38C20 33 24 29 29 29H32V21C32 15 37 11 43 11H48M32 29H43" fill="none" stroke="{cyan}" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/>
  <circle cx="20" cy="52" r="4" fill="{cyan}"/>
  <circle cx="48" cy="11" r="4" fill="{cyan}"/>
  <path d="M32 29H43" stroke="{orange}" stroke-width="2.4" stroke-linecap="round"/>
  <circle cx="32" cy="29" r="5" fill="{orange}"/>
  <circle cx="43" cy="29" r="4" fill="{orange}"/>
</svg>
'''


def horizontal_svg(wordmark: Image.Image, light: bool, monochrome: str | None = None) -> str:
    data = png_data(wordmark)
    mark = small_svg(light=light, monochrome=monochrome).split("\n", 1)[1].rsplit("</svg>", 1)[0]
    return f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 360 80" role="img" aria-labelledby="title">
  <title id="title">Forteria</title>
  <svg x="4" y="8" width="64" height="64" viewBox="0 0 64 64">{mark}</svg>
  <image x="86" y="14" width="256" height="52" href="data:image/png;base64,{data}"/>
</svg>
'''


def horizontal_png(mark: Image.Image, wordmark: Image.Image) -> Image.Image:
    canvas = Image.new("RGBA", (1440, 320), (0, 0, 0, 0))
    canvas.alpha_composite(mark.resize((256, 256), Image.Resampling.LANCZOS), (16, 32))
    canvas.alpha_composite(wordmark.resize((1024, 208), Image.Resampling.LANCZOS), (344, 56))
    return canvas


def recolored(image: Image.Image, color: tuple[int, int, int]) -> Image.Image:
    result = image.copy()
    result.putdata([(*color, alpha) for _, _, _, alpha in result.getdata()])
    return result


def draw_small(size: int, light: bool, monochrome: str | None = None, background=None, ratio: float = 1.0) -> Image.Image:
    canvas = Image.new("RGBA", (1024, 1024), background or (0, 0, 0, 0))
    draw = ImageDraw.Draw(canvas)
    if monochrome == "dark":
        cyan = orange = "#17233c"
    elif monochrome == "light":
        cyan = orange = "#f8fafc"
    elif light:
        cyan, orange = "#007c9c", "#b65300"
    else:
        cyan, orange = "#17dcf5", "#ffad32"
    scale = 1024 / 64 * ratio
    offset = (1024 - 1024 * ratio) / 2

    def point(x, y):
        return (offset + (x - 8) * scale, offset + y * scale)

    width = max(2, round(2.4 * scale))
    f_points = [(14, 4), (56, 4), (51, 17), (29, 17), (29, 29), (47, 29), (43, 41), (29, 41), (29, 51), (14, 59), (14, 4)]
    draw.line([point(x, y) for x, y in f_points], fill=cyan, width=width, joint="curve")
    circuit = [(20, 52), (20, 38), (24, 31), (29, 29), (32, 29), (32, 21), (35, 15), (40, 12), (43, 11), (48, 11)]
    draw.line([point(x, y) for x, y in circuit], fill=cyan, width=width, joint="curve")
    for x, y, radius, color in [(20, 52, 4, cyan), (48, 11, 4, cyan)]:
        cx, cy = point(x, y)
        r = radius * scale
        draw.ellipse((cx - r, cy - r, cx + r, cy + r), fill=color)
    draw.line([point(32, 29), point(43, 29)], fill=orange, width=width)
    for x, y, radius in [(32, 29, 5), (43, 29, 4)]:
        cx, cy = point(x, y)
        r = radius * scale
        draw.ellipse((cx - r, cy - r, cx + r, cy + r), fill=orange)
    return canvas.resize((size, size), Image.Resampling.LANCZOS)


def main() -> None:
    OUT.mkdir(parents=True, exist_ok=True)
    (PUBLIC / "brand").mkdir(parents=True, exist_ok=True)
    source_bytes = SOURCE.read_bytes()
    if hashlib.sha256(source_bytes).hexdigest() != EXPECTED_SHA256:
        raise RuntimeError("master logo checksum differs from the approved source")
    master = Image.open(io.BytesIO(source_bytes)).convert("RGBA")
    if master.size != (2880, 2880):
        raise RuntimeError(f"unexpected master dimensions: {master.size}")

    full = master.crop((560, 420, 2320, 2530))
    symbol = master.crop((780, 440, 2200, 2070))
    wordmark = master.crop((600, 2120, 2270, 2460))
    full_dark = transparent(full, False)
    full_light = transparent(full, True)
    symbol_dark = transparent(symbol, False)
    symbol_light = transparent(symbol, True)
    wordmark_dark = transparent(wordmark, False)
    wordmark_light = transparent(wordmark, True)

    save(full_dark, "forteria-logo-on-dark.png")
    save(full_light, "forteria-logo-on-light.png")
    save(symbol_dark, "forteria-mark-on-dark.png")
    save(symbol_light, "forteria-mark-on-light.png")
    for name, image, background in [
        ("forteria-logo-dark-background.png", full_dark, DARK),
        ("forteria-logo-light-background.png", full_light, LIGHT),
    ]:
        preview = Image.new("RGBA", image.size, background)
        preview.alpha_composite(image)
        save(preview, name)

    (OUT / "forteria-logo.svg").write_text(embedded_svg(full_light, "Forteria"), encoding="utf-8")
    (OUT / "forteria-logo-on-dark.svg").write_text(embedded_svg(full_dark, "Forteria"), encoding="utf-8")
    (OUT / "forteria-mark.svg").write_text(embedded_svg(symbol_light, "Forteria symbol"), encoding="utf-8")
    (OUT / "forteria-horizontal.svg").write_text(horizontal_svg(wordmark_light, True), encoding="utf-8")
    (OUT / "forteria-horizontal-on-dark.svg").write_text(horizontal_svg(wordmark_dark, False), encoding="utf-8")
    (OUT / "forteria-horizontal-monochrome-dark.svg").write_text(horizontal_svg(recolored(wordmark_light, (23, 35, 60)), True, "dark"), encoding="utf-8")
    (OUT / "forteria-horizontal-monochrome-light.svg").write_text(horizontal_svg(recolored(wordmark_dark, (248, 250, 252)), False, "light"), encoding="utf-8")
    save(horizontal_png(draw_small(1440, True), wordmark_light), "forteria-horizontal-on-light.png")
    save(horizontal_png(draw_small(1440, False), wordmark_dark), "forteria-horizontal-on-dark.png")
    save(horizontal_png(draw_small(1440, True, "dark"), recolored(wordmark_light, (23, 35, 60))), "forteria-horizontal-monochrome-dark.png")
    save(horizontal_png(draw_small(1440, False, "light"), recolored(wordmark_dark, (248, 250, 252))), "forteria-horizontal-monochrome-light.png")
    (OUT / "forteria-mark-small.svg").write_text(small_svg(), encoding="utf-8")
    (OUT / "forteria-mark-small-on-dark.svg").write_text(small_svg(False), encoding="utf-8")
    (OUT / "forteria-mark-monochrome-dark.svg").write_text(small_svg(monochrome="dark"), encoding="utf-8")
    (OUT / "forteria-mark-monochrome-light.svg").write_text(small_svg(monochrome="light"), encoding="utf-8")

    for name, light, background, ratio in [
        ("favicon-16.png", False, DARK, 0.94),
        ("favicon-32.png", False, DARK, 0.94),
        ("favicon-48.png", False, DARK, 0.94),
        ("apple-touch-icon.png", False, DARK, 0.76),
        ("icon-192.png", False, DARK, 0.76),
        ("icon-512.png", False, DARK, 0.76),
        ("icon-maskable-512.png", False, DARK, 0.58),
    ]:
        size = int(name.split("-")[1].split(".")[0]) if name.startswith("favicon-") else (180 if name.startswith("apple") else (192 if name == "icon-192.png" else 512))
        save(draw_small(size, light, background=background, ratio=ratio), name)

    icon = draw_small(256, False, background=DARK, ratio=0.94)
    icon.save(OUT / "favicon.ico", format="ICO", sizes=[(16, 16), (32, 32), (48, 48)])
    (OUT / "favicon.svg").write_text(small_svg(False), encoding="utf-8")

    manifest = {
        "name": "Forteria",
        "short_name": "Forteria",
        "description": "Ваша разработка. Ваша инфраструктура.",
        "start_url": "/",
        "display": "standalone",
        "theme_color": "#040c18",
        "background_color": "#040c18",
        "icons": [
            {"src": "/icon-192.png", "sizes": "192x192", "type": "image/png"},
            {"src": "/icon-512.png", "sizes": "512x512", "type": "image/png"},
            {"src": "/icon-maskable-512.png", "sizes": "512x512", "type": "image/png", "purpose": "maskable"},
        ],
    }
    (PUBLIC / "manifest.webmanifest").write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    for name in ["favicon.svg", "favicon.ico", "favicon-16.png", "favicon-32.png", "favicon-48.png", "apple-touch-icon.png", "icon-192.png", "icon-512.png", "icon-maskable-512.png"]:
        shutil.copyfile(OUT / name, PUBLIC / name)
    for source, target in [
        ("forteria-logo.svg", "logo.svg"),
        ("forteria-horizontal.svg", "wordmark.svg"),
    ]:
        shutil.copyfile(OUT / source, PUBLIC / target)
    for name in ["forteria-logo.svg", "forteria-logo-on-dark.svg", "forteria-mark.svg", "forteria-mark-small.svg", "forteria-mark-small-on-dark.svg", "forteria-mark-monochrome-dark.svg", "forteria-mark-monochrome-light.svg", "forteria-horizontal.svg", "forteria-horizontal-on-dark.svg", "forteria-horizontal-on-light.png", "forteria-horizontal-on-dark.png", "forteria-horizontal-monochrome-dark.svg", "forteria-horizontal-monochrome-light.svg", "forteria-horizontal-monochrome-dark.png", "forteria-horizontal-monochrome-light.png"]:
        shutil.copyfile(OUT / name, PUBLIC / "brand" / name)

    review = Image.new("RGBA", (1400, 900), LIGHT)
    review.alpha_composite(full_light.resize((360, 430), Image.Resampling.LANCZOS), (40, 30))
    dark_panel = Image.new("RGBA", (620, 500), DARK)
    dark_panel.alpha_composite(full_dark.resize((360, 430), Image.Resampling.LANCZOS), (130, 30))
    review.alpha_composite(dark_panel, (730, 20))
    review.alpha_composite(draw_small(32, False, background=DARK, ratio=0.94), (50, 560))
    review.alpha_composite(draw_small(24, False, background=DARK, ratio=0.94), (100, 564))
    review.alpha_composite(draw_small(16, False, background=DARK, ratio=0.94), (150, 568))
    review.alpha_composite(draw_small(512, False, background=DARK, ratio=0.58).resize((256, 256), Image.Resampling.LANCZOS), (500, 570))
    save(review, "brand-review.png")


if __name__ == "__main__":
    main()
