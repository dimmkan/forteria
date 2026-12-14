# Forteria brand assets

Единственный источник — `source/forteria-master.png` (2880×2880, SHA-256 `d9ff3883dfe42ebbfb7e9bb20bdf4cd08d95efcedec2c7cd29b0d3fcf1be4362`). Он не перезаписывается. Все файлы в `assets/` и установленные `web/public` icons производятся `generate.py` из этого мастера.

## Варианты

- `forteria-logo.svg`, `forteria-logo-on-dark.svg` и соответствующие PNG — полный вертикальный logo для светлого/тёмного фона.
- `forteria-horizontal.svg`, `forteria-horizontal-on-dark.svg`, `forteria-horizontal-on-{light,dark}.png` — горизонтальный lockup symbol + слово **Forteria** для navigation; monochrome variants также доступны в SVG/PNG.
- `forteria-mark.svg`, `forteria-mark-on-{light,dark}.png` — отдельный detailed symbol.
- `forteria-mark-small.svg`, `forteria-mark-small-on-dark.svg` — упрощённый F/circuit mark без мелких neon-деталей для favicon и малых controls.
- `forteria-mark-monochrome-{dark,light}.svg` — одноцветные варианты для светлого/тёмного фона соответственно.
- `favicon.ico` (16/32/48), favicon PNG (16/32/48), `apple-touch-icon.png` (180), `icon-192.png`, `icon-512.png`, `icon-maskable-512.png`.
- `brand-review.png` — контрольный лист light/dark, малые размеры и maskable.

## Использование

Clear space вокруг logo или symbol — не менее 25% высоты mark. Минимальная высота полного logo — 120 px, horizontal lockup — 24 px; ниже 24 px используется только small symbol без wordmark. Допустимые фоны: светлый нейтральный для `on-light`/monochrome dark и глубокий тёмный для `on-dark`/monochrome light. Maskable symbol занимает 58% canvas и находится внутри центральной safe area.

Не меняйте цвета, геометрию и пропорции, не поворачивайте, не растягивайте, не добавляйте тени и не собирайте icons из разных исходников. Не используйте wordmark в favicon или small-size icons.

## Воспроизведение

```bash
python -m pip install --target .cache/brand-python -r brand/requirements.txt
python brand/generate.py
```

`generate.py` проверяет checksum мастера, генерирует `brand/assets`, устанавливает production icons/manifest в `web/public` и не изменяет исходник.
