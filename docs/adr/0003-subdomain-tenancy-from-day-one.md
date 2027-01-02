---
status: accepted
---

# Subdomain Multi-Tenancy from Day One

Every Academy is accessed on its own subdomain (`{slug}.etkan.com`) starting in v1 rather than under a shared path prefix. This gives solo teachers and small academies an immediate, branded professional identity for their students and guardians.

## Considered Options

- **Subdomain per Academy from Day 1 (`{slug}.etkan.com`) (chosen):** Strong brand identity for teachers and academies from launch, cleaner tenant isolation in routing and UI, and a straightforward upgrade path to custom domains later.
- **Shared domain with path prefix (`app.etkan.com/{slug}`):** Simpler cookie and OAuth setup, but weakens the white-label feel that motivates independent teachers to adopt the platform.

## Consequences

- Infrastructure requires wildcard DNS (`*.etkan.com`), wildcard TLS certificates, and subdomain-based tenant resolution middleware on both the Next.js client and Go API.
- Third-party OAuth integrations (Zoom and Google Meet per-teacher OAuth) cannot register dynamic wildcard redirect URIs; OAuth callbacks must terminate on a single central callback host (e.g., `auth.etkan.com` or `api.etkan.com`) carrying a signed state payload that redirects back to `{slug}.etkan.com`.
