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

function isLocalHost(host: string | null): boolean {
  if (!host) return true;
  const hostname = host.split(":")[0].toLowerCase();
  return (
    hostname === "localhost" ||
    hostname === "127.0.0.1" ||
    hostname.endsWith(".localhost")
  );
}

function rewriteSetCookie(raw: string, isHttps: boolean, stripDomain: boolean): string {
  let parts = raw.split(";").map((p) => p.trim());
  if (stripDomain) {
    // Bind cookies strictly to the current local browser origin.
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
            const stripDomain = isLocalHost(req.headers.get("host"));
            for (const ck of setCookies) {
              headers.append("set-cookie", rewriteSetCookie(ck, isHttps, stripDomain));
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
