# Cecap Marketplace design system

The source of truth for the visual tokens. The values live in `frontend/src/index.css` (CSS variables in `:root`) and get Tailwind names in `frontend/tailwind.config.ts`. Components use the Tailwind names, never loose hex values nor the default Tailwind colors (`gray-*`, `red-*`).

Visual direction: the "neighborhood modernism" of the brief (`docs/ux-ui/cecap-visual-ux-ui-brief-en.md`). The content (listing photos and titles) is the protagonist; the interface is calm, warm and precise. References for principle, not layout: strong typographic hierarchy (Stripe, Vercel), exact spacing and discreet animation (Linear), friendly corners and components (Airbnb, Notion).

## Color

### Neutrals (warm, slightly greenish)

| Token | Hex | Use |
| --- | --- | --- |
| `neutral-50` = `canvas` | #F7F6F2 | Page background |
| `neutral-100` | #EFEDE7 | Background of an area with no photo, hover over canvas |
| `neutral-200` | #E3E0D7 | Skeletons, soft dividers |
| `neutral-300` = `line` | #D8D5CB | Card border and divider |
| `neutral-400` | #B4B5AC | Disabled icon, decoration |
| `neutral-500` = `line-strong` | #8A9088 | Field outline (3:1, the minimum for a component). **Never text.** |
| `neutral-600` = `ink-muted` | #5E655E | Secondary text, metadata |
| `neutral-700` | #454B45 | Heavier secondary text |
| `neutral-800` | #333833 | Reserved |
| `neutral-900` = `ink` | #252925 | Main text |
| `surface` | #FFFFFF | Cards, header, fields |

Use the roles (`canvas`, `surface`, `ink`, `ink-muted`, `line`, `line-strong`) in code. The numbers are for rare intermediate tones (a no-photo background, a skeleton).

### Primary and semantic

| Token | Hex | Use |
| --- | --- | --- |
| `primary` | #245B46 | Main action, selection, brand |
| `primary-hover` | #1B4636 | Hover/pressed of the primary |
| `primary-light` | #E6F0EB | Soft highlight background, hover of a secondary button |
| `primary-soft` | #B7D2C5 | Highlight border, decoration |
| `success` / `success-light` | #1F6B3A / #E7F3EA | Confirmations |
| `danger` / `danger-hover` / `danger-light` | #B3261E / #8F1D17 / #FCEBEA | Errors, destructive actions |
| `warning` / `warning-light` / `warning-line` | #6B4200 / #FFF4DB / #E8C66A | Notices (`warning-line` only as a border) |
| `whatsapp` / `whatsapp-hover` | #157A3B / #0F6230 | The chat-on-WhatsApp button |
| `chart-*` | see config | Series of the admin charts, never text |

The brief's terracotta (#BC6548) and yellow (#E8C66A) only enter as a graphic accent, never in text.

### Contrast (WCAG 2.1, checked on 2026-11-20)

| Text / background | Ratio | AA normal text (4.5) |
| --- | --- | --- |
| `ink` / `canvas` | 13.65 | Passes |
| `ink-muted` / `canvas` | 5.55 | Passes |
| `ink-muted` / `surface` | 6.00 | Passes |
| `ink-muted` / `neutral-100` | 5.13 | Passes |
| white / `primary` | 7.90 | Passes |
| `primary` / `canvas` | 7.30 | Passes |
| `primary` / `primary-light` | 6.78 | Passes |
| `success` / `success-light` | 5.71 | Passes |
| `danger` / `danger-light` | 5.67 | Passes |
| `danger` / `surface` | 6.54 | Passes |
| `warning` / `warning-light` | 7.99 | Passes |
| white / `whatsapp` | 5.41 | Passes |
| `line-strong` / `surface` | 3.27 | Component only (3:1) |

State is never color alone: a selection carries a check icon or `aria-pressed`, an error carries text.

## Typography

One family: **Inter** variable (weights 100–900), served by the site itself in `frontend/public/fonts/` (Latin subset, 47 KB, OFL license alongside), with `font-display: swap` and a `preload` in `index.html`. No Google Fonts: no request to third parties (LGPD, Brazil's data protection law). If Inter does not load, it falls back to the system font. The `cv11` feature is on (the single-story a).

Modular scale (~1.2) over 16 px; line height in multiples of 4 px; large sizes with negative letter spacing.

| Class | Size / line | Use |
| --- | --- | --- |
| `text-xs` | 12 / 16 | Counters, badges. Avoid for sentences. |
| `text-sm` | 14 / 20 | Metadata, field help, footer, admin tables |
| `text-base` | 16 / 24 | Body, form fields (16 px avoids zoom on iPhone), large buttons |
| `text-lg` | 18 / 28 | Card title, subtitle |
| `text-xl` | 20 / 28 | Price on the card, section title |
| `text-2xl` | 24 / 32 | Page title on mobile, price on the detail |
| `text-3xl` | 30 / 36 | Page title on desktop |
| `text-4xl` | 36 / 40 | Home opening on mobile |
| `text-5xl` | 44 / 48 | Home opening on desktop |

Weights: 400 body; 500 labels, buttons and links; 600 card and section titles; 700 page titles and price. Price numbers with `tabular-nums`.

## Spacing

A 4 px grid (the Tailwind scale: `1` = 4 px). Layout and breathing room between blocks in multiples of 8 px (`2`, `4`, `6`, `8`, `12`, `16`); fine adjustment inside components in 4 px (`1`, `3`). Avoid half steps (`0.5`, `1.5`, `2.5`) in new code.

Rhythm: more space between sections (32–48 px) than between related items (8–16 px). Card padding 16 px (12 px on narrow mobile). Page gutter 16 px on mobile, 24 px from `md`.

## Radius

| Class | Value | Use |
| --- | --- | --- |
| `rounded-control` | 10 px | Buttons, fields, selects, square chips |
| `rounded-card` | 14 px | Cards, panels, images inside a card |
| `rounded-sheet` | 20 px | Dialogs, sheets, large menus |
| `rounded-full` | — | Filter chips, badges, avatars |

The default Tailwind classes (`rounded-lg`, `rounded-xl`) still exist in the code and migrate to the semantic ones in phase 3.

## Elevation

| Class | Token | Use |
| --- | --- | --- |
| `shadow-sm` / `shadow` | `--shadow-1` | Card at rest, header |
| `shadow-md` | `--shadow-2` | Card on hover, menus, toasts |
| `shadow-lg` / `shadow-xl` | `--shadow-3` | Dialogs, sheets |

Layered shadows, tinted from the text color (`ink`), never pure black.

## Motion

| Token | Value | Use |
| --- | --- | --- |
| `duration-fast` | 150 ms | Hover, color, focus |
| `duration-base` (the `transition` default) | 200 ms | Card elevation, opening a menu |
| `duration-slow` | 250 ms | A dialog or toast entering |
| `ease-standard` (default) | cubic-bezier(0.2, 0, 0, 1) | Almost everything |
| `ease-emphasized` | cubic-bezier(0.3, 0, 0, 1.15) | Dialog and toast entrance (a slight overshoot) |

Only `transform`, `opacity`, `box-shadow` and colors animate (no layout). `prefers-reduced-motion: reduce` zeroes transitions and animations in `index.css`.

## Focus

`focusRing` (`frontend/src/lib/ui.ts`): a 2 px outline in the `primary` color, offset by 2 px, only on `:focus-visible`. Every interactive element uses it.

## Base components

Classes in `frontend/src/lib/ui.ts`, components in `frontend/src/components/`. A page does not rebuild a button, field or card.

| Component | Where | Variants and states |
| --- | --- | --- |
| `Button` | `Button.tsx`, `buttonClass(variant, size)` for `<Link>`/`<a>` | Variants `primary`, `secondary`, `ghost`, `danger`, `whatsapp`, `link`; sizes `sm` 36 px, `md` 44 px (default), `lg` 48 px. Hover, visible focus, sinks 1 px when pressed, disabled at 55%, `loading` with a spinning icon and `aria-busy`. |
| `IconButton` | `Button.tsx` | An icon-only button, square, with a required `label` (accessible name). |
| Field | `inputClass` / `inputClassSemMargem`, `FormField`, `Checkbox` | 16 px, 44 px tall, `rounded-control`; hover darkens the border, focus with a primary border and halo; error through `aria-invalid` (red border) and `FieldError` with an icon, linked by `aria-describedby`. Label `labelClass` (14 px, medium weight, text color); help `hintClass`. Checkbox and radio of 20 px in the primary color. |
| `Card` | `Card.tsx`, `surfaceClass` | White surface, `rounded-card`, `line` border, `shadow-sm`; padding 16/24 px. `cardInteractive` for a clickable card (rises 2 px, `shadow-md`). |
| `ConfirmDialog` | `ConfirmDialog.tsx` | A modal with `role="dialog"`, trapped focus, Esc cancels, focus returns to whoever opened it. Darkened background with a slight blur; a sheet at the bottom of the screen on mobile (stacked buttons, action on top), centered from `sm`. |
| Navbar | `Layout.tsx` | A fixed 64 px header, translucent with blur. Account links with `aria-current="page"` marked by a background; a menu collapsed on mobile with a short entrance. |
| Table/list | `admin/AdminTable.tsx` | A table on desktop (small uppercase header, row hover), cards on mobile. |
| `Badge` | `Badge.tsx` | Tones `neutral`, `primary`, `success`, `warning`, `danger`; the text always says the state. |
| `Toast` | `Toaster.tsx` (in `Layout`), `toast(text)` in `store/toastStore.ts` | Only passing success; an error stays next to the field or the action. 4 s on screen, a "Fechar aviso" (close notice) button, at most two, an `aria-live` region always mounted. Current use: "Dados salvos." (data saved) in My account. |
| `Skeleton` | `Skeleton.tsx` | A decorative block (`aria-hidden`); whatever wraps it has `role="status"` and a name. It pulses, except with reduced motion. |

## Screen patterns

- **Page title:** `text-2xl sm:text-3xl font-bold text-ink mb-6`.
- **Home opening:** a `rounded-sheet` surface with a `primary-light → surface` gradient and the Cecap lines on the right; for the visitor, a `text-3xl sm:text-5xl` title and a single main action ("Criar conta", create account); signed in, a compact version with only a title and the search.
- **Cecap lines** (`.bg-cecap-lines`, `index.css`): thin horizontal bands in `neutral-200` over `neutral-100`, a nod to the facade. Decoration only: the no-photo area of the card and the home opening.
- **Listing card:** a 4:3 photo (zooms 3% on hover), a 16 px semibold title on up to 2 lines, an 18 px bold price with `tabular-nums`, category · neighborhood and date in `ink-muted`. With no photo: the Cecap lines and the category icon in a white circle.
- **Detail:** the pattern of the most-used classifieds (Airbnb, OLX, Marketplace). A wide column with the photo (over its own blurred photo) and, below, a card with badges, title, price in `primary` and the **Description** at 16 px with 28 px line height. A narrow column with the "Fale com quem anuncia" (talk to the seller) card (WhatsApp as the main action, a discreet phone, a safety tip and Share), which follows the scroll. On mobile the description comes right after the title and the contact after it, with a fixed "Falar com quem anuncia" bar that leads to it.
- **States:** empty with an icon in a circle, a `text-lg` semibold sentence and an action; error on a surface with a short explanation and "Tentar de novo" (try again); loading with a `Skeleton` in the final shape.
- **Long forms:** groups by task (`fieldset` with a 16 px semibold `legend`) separated by a divider.

## Dark theme

It does not exist yet (decision of 2026-11-20). The tokens are already ready for it: a dark theme redefines only the variable block of `:root` in a selector of its own (for example `@media (prefers-color-scheme: dark)`), without touching the components, as long as they use the roles (`surface` instead of `white`, `canvas`, `ink`). Before turning it on: migrate `bg-white` to `bg-surface`, review the admin charts and the `bg-black/*` overlays on photos, and check contrasts again.

## Rules

- Color only through tokens. No hex in a component nor `gray-*`/`red-*`.
- One primary button per screen area.
- Base components (phase 3) hold the classes; pages do not rebuild a button, field or card.
- Changed a token: update this page and the contrast table.
