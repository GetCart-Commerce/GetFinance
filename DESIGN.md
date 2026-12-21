# GetFinance — Design System

## Visual Direction
Clean, restrained **Operate-mode** financial interface built on crisp slate neutrals and high-contrast emerald action accents, with explicit light and dark themes.

## Color Roles & Semantic Tokens
Defined in [web/src/index.css](web/src/index.css):

| Role | Light | Dark | Usage |
|---|---|---|---|
| Canvas (`--gf-bg-canvas`) | `#f8fafc` (`slate-50`) | `#020617` (`slate-950`) | Page background, PWA/browser `theme-color` |
| Surface (`--gf-bg-surface`) | `#ffffff` (`white`) | `#0f172a` (`slate-900`) | Cards, sidebar, modals, sheets |
| Primary Text (`--gf-text-primary`) | `#0f172a` (`slate-900`) | `#f1f5f9` (`slate-100`) | Headings, primary amounts, active labels |
| Muted Text (`--gf-text-muted`) | `#475569` (`slate-600`) | `#94a3b8` (`slate-400`) | Captions, secondary labels, timestamps (≥4.5:1 AA) |
| Input Placeholder (`--gf-placeholder`) | `#475569` (`slate-600`) | `#94a3b8` (`slate-400`) | Form placeholders (≥4.5:1 AA) |
| Primary Action (`--gf-accent`) | `#047857` (`emerald-700`) | `#047857` (`emerald-700`) | Primary filled buttons with `#ffffff` text (>5.3:1 AA) |
| Primary Hover (`--gf-accent-hover`) | `#065f46` (`emerald-800`) | `#065f46` (`emerald-800`) | Primary button hover state |
| Semantic Status | `emerald-700` / `amber-500` / `rose-600` | `emerald-400` / `amber-400` / `rose-400` | Income/Approve, Caution/Offline, Spend/Debt/Block |

Tailwind v4 `@theme inline` maps these variables to `bg-canvas`, `bg-surface`, `text-ink`, `text-muted`, `bg-accent`, and `hover:bg-accent-hover` so theme toggles resolve dynamically at runtime. Reusable primitives (`Card`, `Button`, `Input`, `Select`) live in [web/src/components/ui.tsx](web/src/components/ui.tsx).

## Typography
- **Body**: `Inter` (`--font-sans`)
- **Headings (`h1`, `h2`, `h3`)**: `Plus Jakarta Sans` (`--font-display`)
- **Numbers**: `.tabular-nums` (`font-variant-numeric: tabular-nums`) mandatory on all balances, amounts, dates, and table columns.

## Interaction & Accessibility Floor
- **Dialogs & Sheets**: Use [`ModalSheet`](web/src/components/ModalSheet.tsx) (`role="dialog"`, `aria-modal="true"`, `aria-labelledby`, `Escape` dismissal, Tab focus trap, focus restoration). Use [`ConfirmDialog`](web/src/components/ConfirmDialog.tsx) instead of `window.confirm()`.
- **Forms**: Every `<label>` binds to its control via `htmlFor`/`id`; error banners use `role="alert"`; toasts use `role="status" aria-live="polite"`.
- **Touch Targets**: Mobile icon buttons, sheet close buttons, and row controls use `min-h-11 min-w-11` (44×44px). Drag reordering uses Pointer Events (`touch-none` + capture cleanup) alongside 44×44px arrow fallbacks.
- **Reduced Motion**: `@media (prefers-reduced-motion: reduce)` replaces sheet slide-up with a 120ms opacity fade and disables `animate-pulse`.
