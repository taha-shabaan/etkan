---
status: accepted
---

# Email-Less Child Profiles Managed Under Guardians

Young students (ages 5–14) rarely have personal email addresses, yet still need to join live Sessions and play learning Mini-Games. We relax the existing `users.email NOT NULL` constraint in `001_init.sql` to support **Child Profiles** linked to a `Guardian`, authenticated either by switching profiles inside the Guardian's session or via an Academy-scoped `Username + PIN` login.

## Considered Options

- **First-class `Student` identity with nullable email + `Guardian` link + scoped `Username + PIN` (chosen):** Keeps enrollment, attendance, progress, XP, and chat uniform across all Students while letting children sign in safely without email.
- **Require an email for every Student:** Forces parents to create fake or alias emails and causes high onboarding drop-off for families with multiple kids.
- **Separate `children` table outside `users`:** Complicates every foreign key in scheduling, attendance, assignments, chat, and gamification with polymorphic `user_id / child_id` references.

## Consequences

- `users.email` becomes nullable (still unique when present), enforced by a check constraint ensuring every user has either an email (adults/staff/guardians) or an Academy-scoped `username + pin_hash` plus an active `Guardian` link (Child Profiles).
- Child Profiles cannot change account settings, initiate Student-to-Student DMs, or modify billing; Guardians retain automatic visibility over their chats and schedules.
