# Etkan Design System (`DESIGN.md`)

> Committed Visual World: **Variant A — Calm Linear Arabic RTL** (`Operate` mode)

## Visual Direction

Etkan is a focused B2B SaaS workspace for Quran & Arabic Academies, Teachers, Students, and Guardians. The interface disappears into the teaching workflow: crisp hierarchy, quiet neutral surfaces, restrained emerald accents for primary actions and active state, and symmetrical Arabic RTL / English LTR mirroring.

## Color Tokens

| Token | Value | Role |
|---|---|---|
| `--bg-canvas` | `#FAFAFA` | Primary workspace canvas |
| `--bg-surface` | `#FFFFFF` | Cards, sidebar, inputs, panels |
| `--bg-subtle` | `#F4F4F5` | Secondary chrome, hover fills, muted badges |
| `--border-subtle` | `#E5E5E5` | 1px card & divider borders (preferred over shadows) |
| `--ink-primary` | `#0A0A0A` | Headings & primary data (`>= 15:1` on `#FFFFFF`) |
| `--ink-secondary` | `#525252` | Body & secondary copy (`>= 7:1` on `#FFFFFF`) |
| `--ink-muted` | `#737373` | Metadata & timestamps (`>= 4.6:1` on `#FFFFFF`) |
| `--accent` | `#059669` | Primary CTA, active nav indicator, focus ring |
| `--accent-strong` | `#047857` | Primary CTA hover |
| `--accent-soft` | `#ECFDF5` | Selected pills, positive feedback |
| `--danger` | `#DC2626` | Destructive actions & inline validation errors |
| `--warning` | `#B45309` | Read-only observer / moderation / grace notices |

## Typography & Direction

- **Font Family:** `IBM Plex Sans Arabic` (400, 500, 600, 700) for both Arabic and Latin UI; monospace reserved strictly for subdomain slugs, invite codes, and numeric metrics (`tabular-nums`).
- **Default Direction:** `dir="rtl"` (`lang="ar"`), dynamically switchable to `dir="ltr"` (`lang="en"`).
- **Logical CSS Only:** Always use `ms-*`, `me-*`, `ps-*`, `pe-*`, `start-*`, `end-*`, `text-start`, `text-end`, `border-s`, `border-e`. Never use physical `left`/`right`/`ml`/`mr`/`pl`/`pr`.
- **Input Floor:** Interactive inputs keep `text-sm` (14px) on desktop and `text-base` (16px) on touch viewports (`max-sm`) to prevent iOS Safari zoom.

## Elevation, Motion & States

- **Elevation:** Single 1px border (`border-neutral-200/80`) on `#FFFFFF` cards (`rounded-xl`); avoid stacking borders under large drop shadows.
- **Motion:** Functional state transitions (`150ms–200ms` ease-out) only — no decorative choreography or page-load animations.
- **Mandatory Component States:** Every data surface provides skeleton loading, honest empty states with next-action guidance, inline error recovery with Retry, disabled pending states on mutations, and visible emerald keyboard focus rings.
