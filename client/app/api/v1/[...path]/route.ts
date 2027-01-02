import http from "node:http";
import https from "node:https";
import { NextRequest, NextResponse } from "next/server";
import { extractSubdomainFromHost } from "@/lib/subdomain";


export const runtime = "nodejs";
export const dynamic = "force-dynamic";

function getBackendBaseUrl(): URL {
  const raw =
    process.env.BACKEND_URL ||
    process.env.NEXT_PUBLIC_API_URL ||
    "http://localhost:8090";
  return new URL(raw);
}

function shouldKeepCookieDomain(rawCookie: string, reqHost: string | null, baseDomain: string): boolean {
  if (!reqHost) return false;
  const host = reqHost.split(":")[0].toLowerCase();
  if (host === "localhost" || host === "127.0.0.1" || host.endsWith(".localhost")) {
    return false;
  }
  const domainPart = rawCookie
    .split(";")
    .map((p) => p.trim())
    .find((p) => /^domain=/i.test(p));
  if (!domainPart) return true;
  const domainVal = domainPart.slice("domain=".length).replace(/^\./, "").toLowerCase();
  return host === domainVal || host.endsWith("." + domainVal) || host.endsWith("." + baseDomain);
}

function rewriteSetCookie(raw: string, isHttps: boolean, keepDomain: boolean): string {
  let parts = raw.split(";").map((p) => p.trim());
  if (!keepDomain) {
    // Bind cookies strictly to the current browser origin (e.g. localhost or *.vercel.app).
    parts = parts.filter((p) => !/^domain=/i.test(p));
  }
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
  const hostSlug = extractSubdomainFromHost(req.headers.get("host"));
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
  outgoingHeaders["x-forwarded-proto"] = isHttps ? "https" : "http";

  if (activeSlug) {
    outgoingHeaders["x-academy-slug"] = activeSlug;
  }

  const backendIsLocal =
    backend.hostname === "localhost" || backend.hostname === "127.0.0.1";
  if (backendIsLocal) {
    outgoingHeaders["host"] = activeSlug ? `${activeSlug}.${baseDomain}` : baseDomain;
  } else {
    // Remote PaaS backends (Render, Koyeb, Cloud Run) require their own Host header for TLS/routing;
    // pass tenant via X-Academy-Slug authenticated with X-Proxy-Secret.
    outgoingHeaders["host"] = backend.host;
  }

  const proxySecret = process.env.PROXY_SHARED_SECRET?.trim();
  if (proxySecret) {
    outgoingHeaders["x-proxy-secret"] = proxySecret;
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
            const reqHost = req.headers.get("host");
            for (const ck of setCookies) {
              const keepDomain = shouldKeepCookieDomain(ck, reqHost, baseDomain);
              headers.append("set-cookie", rewriteSetCookie(ck, isHttps, keepDomain));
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
