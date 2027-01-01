"use client";

import { useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { PrototypePortalBar } from "@/components/prototype/PrototypePortalBar";
import { ApiError, api, detectAcademySlug } from "@/lib/api";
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

  // Hydrate Academy workspace via same-origin /api/v1 proxy when an Academy subdomain is active.
  useEffect(() => {
    const slugFromQuery = searchParams.get("academy")?.trim().toLowerCase() || null;
    const activeSlug = slugFromQuery ?? detectAcademySlug();
    if (!activeSlug) return;

    let cancelled = false;
    api
      .getCurrentAcademy(
        activeSlug,
        queryLang === "en" || queryLang === "ar" ? queryLang : undefined
      )
      .then((data) => {
        if (cancelled) return;
        if (data.academy) {
          setState((prev) => ({
            ...prev,
            academyName: data.academy.name || prev.academyName,
            subdomain: data.academy.subdomain || `${activeSlug}.etkan.com`,
          }));
        }
        if (data.request_locale === "en" || data.request_locale === "ar") {
          setLocale(data.request_locale);
        }
      })
      .catch(() => {
        // Offline / static E2E fallback keeps local workspace state responsive.
      });

    return () => {
      cancelled = true;
    };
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
      const created = await api.registerAcademy({
        name,
        slug,
        default_locale: input.defaultLocale,
      });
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
    } catch (err) {
      if (err instanceof ApiError && (err.status === 409 || err.status === 400)) {
        return { ok: false, error: err.message };
      }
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
