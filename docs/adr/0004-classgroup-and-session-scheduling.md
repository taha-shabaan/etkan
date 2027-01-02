---
status: accepted
---

# ClassGroup and Session Model Replacing 1-on-1 Bookings

Etkan supports both 1-on-1 teaching and configurable small groups (1 to N students, managed by Academy staff based on permissions). We replace the existing 1-on-1-only `scheduling_bookings` design (single `student_id` column in `001_init.sql` and `scheduling/domain/booking.go`) with a two-level **ClassGroup + Session** model.

## Considered Options

- **`ClassGroup` (1..N students) + `Session` with per-student attendance (chosen):** Unifies 1-on-1 (`max_students = 1`) and group classes (`max_students = N`) under one model, supports recurring schedules, and handles single-student absences without cancelling a live group session.
- **Keep 1-on-1 `Booking` and bolt on a separate Group table:** Preserves migration `001_init.sql` as-is, but duplicates conflict detection, meeting-link generation, chat channels, and attendance logic across two parallel subsystems.

## Consequences

- `scheduling_bookings` in `001_init.sql` must be superseded by `class_groups`, `class_group_members`, `sessions`, and `session_attendance` (retaining teacher time-overlap exclusion constraints on `sessions` and student overlap checks across enrolled sessions).
- Cancelling or excusing one student's attendance in a multi-student `Session` leaves the `Session` active for the remaining enrolled students, whereas cancelling the `Session` itself cancels it for everyone.
