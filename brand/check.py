from pathlib import Path
import hashlib
import json
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / ".cache" / "brand-python"))
from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
PUBLIC = ROOT / "web" / "public"
EXPECTED_SHA256 = "d9ff3883dfe42ebbfb7e9bb20bdf4cd08d95efcedec2c7cd29b0d3fcf1be4362"

assert hashlib.sha256((ROOT / "brand/source/forteria-master.png").read_bytes()).hexdigest() == EXPECTED_SHA256
for name, expected in {
    "favicon-16.png": 16,
    "favicon-32.png": 32,
    "favicon-48.png": 48,
    "apple-touch-icon.png": 180,
    "icon-192.png": 192,
    "icon-512.png": 512,
    "icon-maskable-512.png": 512,
}.items():
    with Image.open(PUBLIC / name) as image:
        assert image.size == (expected, expected), (name, image.size)
        assert image.format == "PNG", (name, image.format)

with Image.open(PUBLIC / "favicon.ico") as icon:
    assert icon.info["sizes"] == {(16, 16), (32, 32), (48, 48)}, icon.info["sizes"]

with Image.open(PUBLIC / "icon-maskable-512.png").convert("RGBA") as icon:
    background = icon.getpixel((0, 0))
    points = []
    for y in range(icon.height):
        for x in range(icon.width):
            pixel = icon.getpixel((x, y))
            if max(abs(pixel[index] - background[index]) for index in range(3)) > 12:
                points.append((x, y))
    left = min(point[0] for point in points) / icon.width
    right = max(point[0] for point in points) / icon.width
    top = min(point[1] for point in points) / icon.height
    bottom = max(point[1] for point in points) / icon.height
    assert left >= 0.15 and top >= 0.15 and right <= 0.85 and bottom <= 0.85, (left, top, right, bottom)

manifest = json.loads((PUBLIC / "manifest.webmanifest").read_text(encoding="utf-8"))
assert manifest["name"] == manifest["short_name"] == "Forteria"
assert len(manifest["icons"]) == 3
for path in (PUBLIC / "brand").glob("*.svg"):
    content = path.read_text(encoding="utf-8")
    assert "Forteria" in content
    assert "GitLab" not in content

print("brand asset dimensions, ICO frames, maskable bounds, manifest and SVG checks passed")
