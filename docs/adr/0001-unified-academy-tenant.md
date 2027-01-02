---
status: accepted
---

# Unified Academy Tenant Model for Solo Teachers and Multi-Teacher Academies

Etkan serves both independent solo teachers and multi-teacher academies as a private B2B SaaS (Bring Your Own Students, no public marketplace in v1). We model both using a single tenant concept—**Academy**—where a solo teacher operates as a one-teacher Academy and can invite additional teachers without migrating accounts or data.

## Considered Options

- **Unified `Academy` tenant (chosen):** One tenancy model, one RBAC hierarchy, and seamless growth from solo teacher to multi-teacher academy.
- **Separate Solo Teacher and Academy models:** Simpler solo onboarding initially, but duplicates scheduling, billing, and authorization logic and forces a painful migration when a teacher hires a second teacher.
- **Public Marketplace + Academy hybrid:** Higher acquisition potential, but introduces cross-tenant student discovery, marketplace payouts, and review/dispute complexity out of scope for v1.

## Consequences

- Existing `organizations` references in `etkan/server` represent the `Academy` tenant boundary and should align with `Academy` terminology in domain and product documentation.
- Students join an Academy exclusively via invitation link/code and are isolated from other Academies; one user identity may still hold memberships in multiple Academies if invited separately.
