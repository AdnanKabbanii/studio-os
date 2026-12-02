# Studio OS — design spec

The visual rules for the web app. The tokens live in `web/src/styles.css`; this file explains how to use them.

## Principles

- **Quiet, dense, functional.** The interface is greyscale. Colour carries meaning, never decoration.
- **One accent.** The accent blue marks links, focus and the active item. Nothing else is blue.
- **Status as dots.** Status colours appear as small (about 10px) indicator dots or short labels, never as large fills.
- **Spacing separates.** Use spacing and surface changes between sections, not divider lines.
- **Dark by default**, with a light theme selected through `data-theme="light"`.
- **Bidirectional.** Logical CSS only (`margin-inline-start`, `ps-*`, `text-start`), so Arabic right-to-left works without overrides.

## Colour

Always use the semantic token, never a raw hex value.

| Token | Dark | Light | Use |
|---|---|---|---|
| `background` | `#000000` | `#fafafa` | Page canvas |
| `surface` | `#0a0a0a` | `#ffffff` | Cards, panels, dialogs |
| `recessed` | `#111111` | `#f2f2f2` | Inputs, toggle tracks |
| `hover` | `#1a1a1a` | `#ebebeb` | Hover fill |
| `line` | white 10% | black 8% | Borders (as shadows) |
| `fg` | `#ededed` | `#171717` | Primary text |
| `fg-secondary` | `#a1a1a1` | `#4d4d4d` | Secondary text, navigation |
| `fg-muted` | `#8f8f8f` | `#6f6f6f` | Hints, disabled |
| `accent` | `#52a8ff` | `#0072f5` | Links, active state |
| `focus` | `#52a8ff` | `#005fcc` | Focus ring |

Status: `status-green` (done, passed), `status-orange` (needs attention), `status-red` (failed, blocked), `status-blue` (in progress), `status-gray` (inactive).

## Typography

- **Geist** for interface text, with **Noto Sans Arabic** for Arabic. **Geist Mono** for code and IDs.
- Three weights only: 400 (body), 500 (labels, emphasis), 600 (headings). Never 700; the class check rejects `font-bold`.
- Tighten letter-spacing on large headings (about −4% at 32px and above); normal tracking at body sizes.
- Body text 14px in dense views, 16px for reading. Captions 12px.

## Borders, elevation and focus

- Draw borders as shadows (`shadow-border`, `shadow-border-small`, `shadow-border-medium`) so they never shift layout.
- Header and list separators use `shadow-header` and `shadow-divider`.
- Keyboard focus uses `shadow-focus`: a ring in the background colour, then a ring in the focus colour, so it shows on any surface.

## Shape and spacing

- Radius: 6px for controls, 8px for small panels, 12px for cards and dialogs; full round only for badges and avatars.
- Spacing on a 4px grid: 4, 8, 12, 16, 24, 32, 48.
- Control heights: 32px (small), 40px (default), 48px (large).

## Motion

- Hover and press change colour only; no scale or movement on controls.
- Overlays and loaders use `ease-out` and `ease-in-out` from the theme, kept short (200–300ms).
- Respect `prefers-reduced-motion`.

## Language and content

- Every visible string is a key in `web/src/i18n/en.ts` with an Arabic entry in `ar.ts`. Arabic strings are drafts until a native speaker reviews them.
- Dates are Gregorian with Western digits.
- The wordmark is the product name; the small mark is `SO`.
