# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Independent Quran & Arabic Teachers / Solo Academies:** Educators who already have students but lack a dedicated platform to run schedules, live sessions, recitation tracking, communication, library resources, and manual tuition tracking.
- **Multi-Teacher Academies (`Academy Owner` & `Academy Manager`):** Small-to-medium teaching organizations managing multiple Teachers, strict teacher-to-teacher student isolation, custom Roles & permissions, ClassGroups, and reassignment when a Teacher leaves.
- **Students & Child Profiles (`Guardian`):** Adult learners and children (ages 5–14, often without email addresses) studying Quran and Arabic, plus Guardians who manage linked Child Profiles, monitor progress, and communicate safely with Teachers.

## Product Purpose

Etkan is a private, multi-tenant B2B SaaS (`{slug}.etkan.com`) — Bring Your Own Students, with no public marketplace in v1 — that gives every Quran & Arabic teacher or academy a calm, Arabic-first RTL workspace (with English LTR support) covering roster management, RBAC, invitations, live ClassGroups & Sessions, Recitation Logs, child-safe chat, dual-scope libraries, reusable mini-games, and manual tuition ledgers.

## Operating Context

- Desktop-first workspace for `Academy Owner`, `Academy Manager`, and `Teacher` managing daily ClassGroups and rosters.
- Mobile- and tablet-friendly portal for `Guardian` and email-less `Child Profiles` (4–6 digit PIN sign-in).
- Arabic RTL (`dir="rtl"`, `IBM Plex Sans Arabic`) by default, seamlessly switchable to English LTR (`dir="ltr"`).

## Capabilities and Constraints

- Subdomain tenancy per Academy (`{slug}.etkan.com` / `{slug}.localhost`).
- Strict PostgreSQL RLS tenant isolation and teacher-to-teacher roster isolation by default.
- Built-in protected Roles (`owner`, `manager`, `teacher`, `guardian`, `student`) plus Custom Roles with a fixed 19-permission catalog.
- Email-less `Child Profiles` strictly linked to an active `Guardian` and signed in via Academy-scoped `Username + PIN`.
- Strict domain vocabulary defined in `GLOSSARY.md`.
- Visual identity committed to Variant A calm Linear Arabic RTL (`#FAFAFA` / `#FFFFFF` surfaces, restrained emerald accent, logical Tailwind CSS).

## Accessibility & Inclusion

- Minimum 4.5:1 contrast on body/control text; large touch targets on child-facing PIN entry.
- Complete RTL/LTR symmetry using CSS logical properties (`ms-*`, `me-*`, `ps-*`, `pe-*`, `start-*`, `end-*`).
- Full keyboard focus, loading skeletons, clear inline error recovery, and honest empty states.
