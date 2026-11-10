# Arilo logo assets

Source: [Arilo Figma library](https://www.figma.com/design/xoRBvM96znZ65pTZkytCbz/Arilo).

The SVG files in `source/` are exported Figma vectors. The two 1024px Dock PNGs are direct Figma exports. Smaller PNGs are rendered from those SVGs with resvg; the path, colors, gradients, corner radius, and transparent margins match the design.

| Directory | Sizes in pixels | Variants |
| --- | --- | --- |
| `interface/` | 14, 16, 18, 20, 48 | Ink, warm white, white, muted |
| `menu-bar/` | 16, 32 | Black, white; transparent templates |
| `dock/` | 16, 24, 32, 48, 64, 128, 256, 512, 1024 | Light, dark |
| `app/` | 44, 72, 128, 176, 256 | Light, dark; existing app display sizes |

Runtime integration:

- `resources/icon.png` and `internal/app/assets/img/AppIcon.png` use the light 1024px Dock export. The embedded image feeds the Settings sidebar, About, onboarding, cards, and tips through the existing bitmap loader.
- `resources/icon.icns` supplies the macOS bundle with 16/32, 32/64, 128/256, 256/512, and 512/1024 pixel representations. `mygo.json` selects it explicitly.
- `internal/app/assets/img/StatusItem-0@2x.png` through `StatusItem-16@2x.png` preserve the copy flip animation using the Arilo symbol. MyGo fixes tray images at 18pt, so each 36px Retina canvas contains a 32px template centered with 2px padding. Do not crop this padding.
- `StatusItem-paused@2x.png` uses the same silhouette at 45% opacity to indicate paused recording. macOS template tinting handles light/dark menu bars.
- Dark Dock and app assets are included for future appearance selection; the current app uses the light icon as its default.

To regenerate derived sizes and runtime copies on macOS:

```sh
python3 -m pip install resvg-py Pillow
python3 scripts/generate-branding.py
```

The generator keeps the direct 1024px Figma PNG exports intact. To update the branding, replace those two masters and the SVG exports first, then regenerate. No temporary Figma asset URLs are required at runtime.
