import http from "node:http";
import https from "node:https";
import { NextRequest, NextResponse } from "next/server";

export const runtime = "nodejs";
export const dynamic = "force-dynamic";

const RESERVED_SLUGS = new Set([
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

function extractSubdomainSlug(hostHeader: string | null): string | null {
  if (!hostHeader) return null;
  const host = hostHeader.toLowerCase().split(":")[0].replace(/\.$/, "");
  for (const suffix of [".etkan.com", ".localhost"]) {
    if (host.endsWith(suffix)) {
      const sub = host.slice(0, -suffix.length);
      if (sub && !sub.includes(".") && !RESERVED_SLUGS.has(sub)) {
        return sub;
      }
    }
  }
  return null;
}

function getBackendBaseUrl(): URL {
  const raw =
    process.env.BACKEND_URL ||
    process.env.NEXT_PUBLIC_API_URL ||
    "http://localhost:8080";
  return new URL(raw);
}

function rewriteSetCookie(raw: string, isHttps: boolean): string {
  let parts = raw.split(";").map((p) => p.trim());
  // Bind cookies strictly to the current browser origin (same-origin proxy).
  parts = parts.filter((p) => !/^domain=/i.test(p));
  if (!isHttps) {
    parts = parts.filter((p) => !/^secure$/i.test(p));
  }
  return parts.join("; ");
}

async function proxyRequest(
  req: NextRequest,
  context: { params: Promise<{ path: string[] }> }
): Promise<NextResponse> {
  const { path } = await context.params;
  const backend = getBackendBaseUrl();
  const baseDomain = (process.env.APP_BASE_DOMAIN || "etkan.com").toLowerCase();

  const headerSlug = req.headers.get("x-academy-slug")?.trim().toLowerCase() || null;
  const hostSlug = extractSubdomainSlug(req.headers.get("host"));
  const activeSlug = headerSlug || hostSlug;

  const targetPath = `/api/v1/${path.join("/")}${req.nextUrl.search}`;
  const isHttps = req.nextUrl.protocol === "https:" || req.headers.get("x-forwarded-proto") === "https";

  const outgoingHeaders: Record<string, string> = {};
  for (const key of [
    "accept",
    "accept-language",
    "authorization",
    "content-type",
    "cookie",
    "x-locale",
    "x-request-id",
  ]) {
    const val = req.headers.get(key);
    if (val) outgoingHeaders[key] = val;
  }

  if (activeSlug) {
    outgoingHeaders["host"] = `${activeSlug}.${baseDomain}`;
    outgoingHeaders["x-academy-slug"] = activeSlug;
  } else {
    outgoingHeaders["host"] = baseDomain;
  }

  const hasBody = !["GET", "HEAD"].includes(req.method.toUpperCase());
  const bodyBuffer = hasBody ? Buffer.from(await req.arrayBuffer()) : undefined;
  if (bodyBuffer && bodyBuffer.length > 0) {
    outgoingHeaders["content-length"] = String(bodyBuffer.length);
  }

  const transport = backend.protocol === "https:" ? https : http;

  return new Promise<NextResponse>((resolve) => {
    const upstream = transport.request(
      {
        protocol: backend.protocol,
        hostname: backend.hostname,
        port: backend.port || (backend.protocol === "https:" ? 443 : 80),
        method: req.method,
        path: targetPath,
        headers: outgoingHeaders,
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (chunk: Buffer) => chunks.push(chunk));
        res.on("end", () => {
          const payload = Buffer.concat(chunks);
          const status = res.statusCode ?? 502;
          const headers = new Headers();

          const contentType = res.headers["content-type"];
          if (contentType) headers.set("content-type", contentType);

          const setCookies = res.headers["set-cookie"];
          if (Array.isArray(setCookies)) {
            for (const ck of setCookies) {
              headers.append("set-cookie", rewriteSetCookie(ck, isHttps));
            }
          }

          if (status === 204 || status === 304) {
            resolve(new NextResponse(null, { status, headers }));
            return;
          }
          resolve(new NextResponse(payload, { status, headers }));
        });
      }
    );

    upstream.on("error", () => {
      resolve(
        NextResponse.json(
          { error: "backend_unavailable" },
          { status: 503 }
        )
      );
    });

    if (bodyBuffer && bodyBuffer.length > 0) {
      upstream.write(bodyBuffer);
    }
    upstream.end();
  });
}

export const GET = proxyRequest;
export const POST = proxyRequest;
export const PUT = proxyRequest;
export const PATCH = proxyRequest;
export const DELETE = proxyRequest;
