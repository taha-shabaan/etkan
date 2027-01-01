"use client";

import { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { PrototypePortalBar } from "@/components/prototype/PrototypePortalBar";
import {
  INITIAL_AR_STATE,
  type ArProtoActions,
  type EtkanArState,
  type NavSection,
} from "./mock-data-ar";
import { VariantA } from "./VariantA";

export type WorkspaceLocale = "ar" | "en";

const VALID_SECTIONS: NavSection[] = [
  "home",
  "groups",
  "students",
  "teachers",
  "chat",
  "library",
  "tuition",
  "roles",
];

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

const API_BASE =
  process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, "") ?? "http://localhost:8080";

function extractSubdomainSlug(hostname: string): string | null {
  const host = hostname.toLowerCase().split(":")[0];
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

export function DashboardPrototypeShell() {
  const searchParams = useSearchParams();
  const rawSection = searchParams.get("section") as NavSection | null;
  const initialSection: NavSection =
    rawSection && VALID_SECTIONS.includes(rawSection) ? rawSection : "home";

  const queryLang = searchParams.get("lang");
  const [locale, setLocale] = useState<WorkspaceLocale>(
    queryLang === "en" ? "en" : "ar"
  );
  const [state, setState] = useState<EtkanArState>(() => {
    const slugFromQuery = searchParams.get("academy")?.trim().toLowerCase() || null;
    if (slugFromQuery) {
      return { ...INITIAL_AR_STATE, subdomain: `${slugFromQuery}.etkan.com` };
    }
    return INITIAL_AR_STATE;
  });

  // Hydrate Academy workspace from subdomain (Host or ?academy=<slug>) against /api/v1/academy/current when available.
  useEffect(() => {
    const slugFromQuery = searchParams.get("academy")?.trim().toLowerCase() || null;
    const slugFromHost =
      typeof window !== "undefined"
        ? extractSubdomainSlug(window.location.hostname)
        : null;
    const activeSlug = slugFromQuery ?? slugFromHost;
    if (!activeSlug) return;

    const controller = new AbortController();
    fetch(`${API_BASE}/api/v1/academy/current`, {
      headers: {
        "X-Academy-Slug": activeSlug,
        ...(queryLang === "en" || queryLang === "ar"
          ? { "X-Locale": queryLang }
          : {}),
      },
      signal: controller.signal,
    })
      .then(async (res) => {
        if (!res.ok) return;
        const data = (await res.json()) as {
          academy?: {
            name?: string;
            subdomain?: string;
            default_locale?: string;
          };
          request_locale?: string;
        };
        if (data.academy) {
          setState((prev) => ({
            ...prev,
            academyName: data.academy?.name || prev.academyName,
            subdomain: data.academy?.subdomain || `${activeSlug}.etkan.com`,
          }));
        }
        if (data.request_locale === "en" || data.request_locale === "ar") {
          setLocale(data.request_locale);
        }
      })
      .catch(() => {
        // Offline / static E2E fallback keeps local workspace state responsive.
      });

    return () => controller.abort();
  }, [searchParams, queryLang]);

  const handleRegisterAcademy = async (input: {
    name: string;
    slug: string;
    defaultLocale: WorkspaceLocale;
  }): Promise<{ ok: boolean; error?: string }> => {
    const name = input.name.trim();
    const slug = input.slug.trim().toLowerCase();
    if (!name) {
      return {
        ok: false,
        error: locale === "en" ? "Academy name is required" : "اسم الأكاديمية مطلوب",
      };
    }
    if (!/^[a-z0-9](?:[a-z0-9-]{1,46}[a-z0-9])$/.test(slug)) {
      return {
        ok: false,
        error:
          locale === "en"
            ? "Subdomain must be 3-48 lowercase letters, digits, or hyphens"
            : "النطاق الفرعي يجب أن يتكون من 3 إلى 48 حرفًا إنجليزيًا صغيرًا أو رقمًا",
      };
    }
    if (RESERVED_SLUGS.has(slug)) {
      return {
        ok: false,
        error:
          locale === "en"
            ? "This subdomain is reserved"
            : "هذا النطاق الفرعي محجوز للنظام",
      };
    }

    try {
      const res = await fetch(`${API_BASE}/api/v1/academies`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          name,
          slug,
          default_locale: input.defaultLocale,
        }),
      });
      if (res.ok) {
        const created = (await res.json()) as {
          name: string;
          subdomain: string;
          default_locale: WorkspaceLocale;
        };
        setState((prev) => ({
          ...prev,
          academyName: created.name,
          subdomain: created.subdomain,
          toastNote:
            input.defaultLocale === "en"
              ? `Academy "${created.name}" registered at ${created.subdomain}`
              : `تم تسجيل «${created.name}» بنجاح على النطاق ${created.subdomain}`,
        }));
        setLocale(created.default_locale === "en" ? "en" : "ar");
        return { ok: true };
      }
      if (res.status === 409 || res.status === 400) {
        const errBody = (await res.json().catch(() => ({}))) as { error?: string };
        return { ok: false, error: errBody.error ?? "Registration rejected" };
      }
    } catch {
      // Graceful local fallback when Go API server is not running during standalone UI smoke checks.
    }

    const subdomain = `${slug}.etkan.com`;
    setState((prev) => ({
      ...prev,
      academyName: name,
      subdomain,
      toastNote:
        input.defaultLocale === "en"
          ? `Academy "${name}" ready at ${subdomain}`
          : `تم تجهيز «${name}» على النطاق ${subdomain}`,
    }));
    setLocale(input.defaultLocale);
    return { ok: true };
  };

  const actions: ArProtoActions = {
    notify: (msg: string) => {
      setState((prev) => ({ ...prev, toastNote: msg }));
    },

    markPaid: (id: string) => {
      setState((prev) => {
        const target = prev.tuition.find((t) => t.id === id);
        return {
          ...prev,
          tuition: prev.tuition.map((t) =>
            t.id === id
              ? { ...t, status: "مدفوع", detail: "تم تسجيل السداد اليوم" }
              : t
          ),
          toastNote: target
            ? `تم تسجيل مصاريف «${target.student}» كمدفوعة.`
            : "تم تحديث السجل.",
        };
      });
    },

    sendMessage: (chatId: string, text: string) => {
      const time = new Date().toLocaleTimeString("ar-EG", {
        hour: "2-digit",
        minute: "2-digit",
      });
      setState((prev) => ({
        ...prev,
        chats: prev.chats.map((c) =>
          c.id === chatId
            ? {
                ...c,
                unread: 0,
                lastMessage: text,
                lastTime: "الآن",
                messages: [
                  ...c.messages,
                  {
                    id: `m_${Date.now()}`,
                    sender: "أنت",
                    fromMe: true,
                    text,
                    time,
                  },
                ],
              }
            : c
        ),
        toastNote: null,
      }));
    },
  };

  const dir = locale === "en" ? "ltr" : "rtl";

  return (
    <div dir={dir} lang={locale} data-testid="academy-workspace-root">
      <VariantA
        state={state}
        actions={actions}
        initialSection={initialSection}
        locale={locale}
        onToggleLocale={() =>
          setLocale((prev) => (prev === "ar" ? "en" : "ar"))
        }
        onRegisterAcademy={handleRegisterAcademy}
      />
      <PrototypePortalBar />
    </div>
  );
}
