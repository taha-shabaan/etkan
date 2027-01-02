---
status: accepted
---

# Subject-Agnostic Core LMS with Pluggable Subject Extensions

Although Etkan launches with only **Quran** and **Arabic**, the platform is designed to support arbitrary future subjects (such as English, Math, or Islamic Sciences) without rewriting core workflows. We separate the domain into a subject-agnostic Core LMS (tracks, sessions, assignments, progress, gamification) and pluggable Subject Extensions, starting with `Quran` and `Arabic`.

## Considered Options

- **Subject-agnostic Core + Subject Extensions (chosen):** Keeps scheduling, assignments, progress, and mini-game templates reusable across all disciplines while still allowing domain-specific workflows (e.g., Surah/Ayah/Tajweed tracking for Quran, vocabulary/grammar drills for Arabic).
- **Quran-hardcoded core schema:** Faster for a single-subject MVP (as in the initial `quran_assignments` table in `001_init.sql`), but forces schema rewrites and duplicated modules for every new subject.

## Consequences

- The existing `quran_assignments` table in `etkan/server/migrations/001_init.sql` will be replaced or generalized into a subject-agnostic `assignments` model backed by typed subject extension payloads/tables.
- Mini-games are built on reusable, data-driven templates so new subjects can plug in content without building bespoke game engines.
