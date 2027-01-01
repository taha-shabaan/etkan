export const RESERVED_SUBDOMAIN_SLUGS = new Set([
  "www",
  "admin",
  "api",
  "auth",
  "app",
  "mail",
  "static",
  "assets",
  "cdn",
]);

export function extractSubdomainFromHost(hostHeader: string | null | undefined): string | null {
  if (!hostHeader) return null;
  const host = hostHeader.toLowerCase().split(":")[0].replace(/\.$/, "");
  for (const suffix of [".etkan.com", ".localhost"]) {
    if (host.endsWith(suffix)) {
      const sub = host.slice(0, -suffix.length);
      if (sub && !sub.includes(".") && !RESERVED_SUBDOMAIN_SLUGS.has(sub)) {
        return sub;
      }
    }
  }
  return null;
}
