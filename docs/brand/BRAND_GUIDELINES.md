# GetFinance — Brand & Logo Guidelines

## 1. The Mark — *Zero-Sum Seal*
GetFinance's symbol consists of two identical opposing modular brackets locked in exact **180° rotational symmetry** around the optical center. It expresses the core truth of double-entry accounting (`SUM(base_amount_minor) == 0`) — every credit balanced by an equal debit, and shared family finances held in calm equilibrium — without literal finance clichés.

## 2. Approved Lockups & Files (`docs/brand/` & `web/public/`)
| Variant | File | When to use |
|---|---|---|
| Primary Symbol (Light) | `docs/brand/getfinance-symbol-color.svg` | Light surfaces (`#FFFFFF`, `#F8FAFC`), avatars, badges |
| Primary Symbol (Dark) | `docs/brand/getfinance-symbol-on-dark.svg` | Dark surfaces (`#0F172A`, `#020617`) — optically thinned 2 units for irradiation |
| Small-Size Cut | `docs/brand/getfinance-symbol-small.svg` | 16–24 px favicons and micro UI badges (opened 32-unit channels) |
| App Icon / PWA Tile | `web/public/icon.svg` (`docs/brand/getfinance-app-icon.svg`) | Browser SVG favicon, app sidebar, Auth hero, PWA/iOS icons (`icon-192.png`, `icon-512.png`, `apple-touch-icon.png`, `favicon.ico`) |
| Horizontal Lockup | `docs/brand/getfinance-horizontal-color.svg` / `*-on-dark.svg` | Primary web headers, docs, README, email signatures |
| Stacked Lockup | `docs/brand/getfinance-stacked-color.svg` | Square cards, splash screens, social covers, print |
| Monochrome / One-Colour | `*-black.svg`, `*-white.svg`, `*-mono-047857.svg` | Single-ink print, embossing, monochrome badges |

> All master SVGs contain **zero live `<text>`**, zero embedded rasters, and zero filters/gradients, scoring **99–100/100** on `svg_audit.py`.

## 3. Colour Palette
Anchored directly to GetFinance's design tokens ([`DESIGN.md`](../../DESIGN.md)):

| Role | Name | HEX | RGB | Contrast | Usage |
|---|---|---|---|---|---|
| Brand Accent (Light) | Emerald 700 | `#047857` | `4, 120, 87` | 5.4:1 on `#FFFFFF` | Upper-left bracket (Credit / Inflow) on light backgrounds; mono brand variant |
| Brand Ink / Tile | Slate 900 | `#0F172A` | `15, 23, 42` | 17.8:1 on `#FFFFFF` | Lower-right bracket (Debit / Outflow), wordmark on light, app-icon tile background |
| Brand Accent (Dark) | Emerald 400 | `#34D399` | `52, 211, 153` | 9.6:1 on `#0F172A` | Upper-left bracket on dark surfaces and app-icon tile |
| Reversed Ink | Pure White | `#FFFFFF` | `255, 255, 255` | 17.8:1 on `#0F172A` | Lower-right bracket and wordmark on dark surfaces |

## 4. Clear Space & Minimum Sizes
- **Clear space**: Maintain at least **1× the outer bar thickness** (equivalent to `1/6` of the symbol's height) of unobstructed space around all four sides of the symbol or lockup.
- **Minimum sizes**:
  - Symbol (standard): **24 px** digital / **8 mm** print.
  - Symbol (small-size cut): **16 px** digital (`favicon.ico` / `getfinance-symbol-small.svg`).
  - Horizontal lockup: **120 px** wide digital / **30 mm** wide print.

## 5. Typography
- **Wordmark**: Custom geometric vector outlines built directly into the master SVGs (never substitute live `<text>` in logo files).
- **Product UI & Headings**: `Plus Jakarta Sans` (SemiBold 600 / Bold 700 / ExtraBold 800, tight tracking).
- **Body & Controls**: `Inter` (400 / 500 / 600 / 700).
- **Figures**: Mandatory `font-variant-numeric: tabular-nums` on all balances, amounts, and dates.

## 6. Misuse (Do Not)
- Do not rotate, skew, stretch, or break the 180° rotational symmetry of the two brackets.
- Do not apply gradients, drop shadows, glows, or outlines to the symbol.
- Do not swap the bracket colours to low-contrast combinations (e.g., `#047857` on `#0F172A` — always use `#34D399` on dark tiles).
- Do not recreate the wordmark in an unapproved font or alter its letter spacing.

## 7. Handover Notes
- **Trademark clearance**: Automated design checks cannot guarantee trademark availability; run a formal trademark search and reverse-image check before public commercial launch.
- **Vector editing**: All paths are clean, flat, integer/1-decimal geometry (`256×256` symbol grid) ready for direct web use or import into Figma/Illustrator/Inkscape.
