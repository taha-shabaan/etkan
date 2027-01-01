import type { AcademyView, MeResponse } from "./api";

export type PortalKind = "dashboard" | "teachers" | "student";

export function canAccessAcademyDashboard(me: MeResponse | null | undefined): boolean {
  if (!me || me.user_type === "child_profile") return false;
  const roles = me.roles ?? [];
  const permissions = me.permissions ?? [];
  return (
    roles.includes("owner") ||
    roles.includes("manager") ||
    permissions.includes("roles.manage") ||
    permissions.includes("teachers.manage")
  );
}

export function canAccessTeacherPortal(me: MeResponse | null | undefined): boolean {
  if (!me || me.user_type === "child_profile") return false;
  const roles = me.roles ?? [];
  const permissions = me.permissions ?? [];
  return (
    roles.includes("teacher") ||
    permissions.includes("sessions.conduct") ||
    permissions.includes("logs.recitation") ||
    canAccessAcademyDashboard(me)
  );
}

export function canAccessPortal(me: MeResponse, portal: PortalKind): boolean {
  switch (portal) {
    case "dashboard":
      return canAccessAcademyDashboard(me);
    case "teachers":
      return canAccessTeacherPortal(me);
    case "student":
      return true;
  }
}

export function resolveHomePath(me: MeResponse): "/dashboard" | "/teachers" | "/student" {
  if (canAccessAcademyDashboard(me)) return "/dashboard";
  if (canAccessTeacherPortal(me)) return "/teachers";
  return "/student";
}

export function withAcademyQuery(
  path: string,
  slug: string | null,
  hostSlug: string | null
): string {
  if (hostSlug || !slug) return path;
  const separator = path.includes("?") ? "&" : "?";
  return `${path}${separator}academy=${encodeURIComponent(slug)}`;
}

export function resolveHomeUrl(
  me: MeResponse,
  slug: string | null,
  hostSlug: string | null
): string {
  return withAcademyQuery(resolveHomePath(me), slug ?? me.academy?.slug ?? null, hostSlug);
}

export function resolvePostSignupUrl(academy: AcademyView): string {
  if (typeof window === "undefined") {
    return `/dashboard?academy=${encodeURIComponent(academy.slug)}`;
  }
  const hostname = window.location.hostname.toLowerCase();
  const isLocal =
    hostname === "localhost" ||
    hostname === "127.0.0.1" ||
    hostname.endsWith(".localhost");
  if (isLocal) {
    return `/dashboard?academy=${encodeURIComponent(academy.slug)}`;
  }
  return `${window.location.protocol}//${academy.subdomain}/dashboard`;
}
