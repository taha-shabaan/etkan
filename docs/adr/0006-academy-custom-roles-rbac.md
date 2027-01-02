---
status: accepted
---

# Academy-Scoped RBAC with Built-In and Custom Roles

Inside each Academy, authorization is governed strictly by Roles and Permissions—permissions are attached to Roles, and members are assigned one or more Roles. Every Academy starts with 5 protected built-in Roles (`Academy Owner`, `Academy Manager`, `Teacher`, `Guardian`, `Student`), and the Academy Owner may also define Custom Roles assembled from a fixed system permission catalog.

## Considered Options

- **Built-in Roles + Academy Custom Roles + multi-role membership (chosen):** Lets solo teachers hold both `Academy Owner` and `Teacher` cleanly, and lets larger academies model bespoke staff (e.g., Quran Supervisor, Accountant) without ad-hoc per-user permission flags.
- **Single fixed `role` string per membership (as in `001_init.sql`):** Simplest schema, but cannot express a solo Owner who also teaches or flexible Manager permissions without hardcoding edge cases.
- **Per-user permission overrides:** Flexible, but makes auditing who can see which students, chats, or tuition records brittle and error-prone.

## Consequences

- The single `role text` column on `organization_memberships` in `etkan/server/migrations/001_init.sql` will be replaced by normalized `academy_roles`, `academy_role_permissions`, and `academy_member_roles` tables.
- Built-in Roles cannot be deleted, and `Academy Owner` permissions cannot be stripped so an Academy can never lock itself out.
