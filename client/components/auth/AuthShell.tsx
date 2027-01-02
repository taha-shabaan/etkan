"use client";

import { type ReactNode } from "react";
import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { useAcademySlug } from "./useAcademySlug";

export type AuthLocale = "ar" | "en";

interface AuthShellProps {
  children: ReactNode;
  locale: AuthLocale;
  onToggleLocale: () => void;
  title: string;
  subtitle: string;
  academySlugOverride?: string | null;
}

export function AuthShell({
  children,
  locale,
  onToggleLocale,
  title,
  subtitle,
  academySlugOverride,
}: AuthShellProps) {
  const { activeSlug: detectedSlug } = useAcademySlug();
  const activeSlug = academySlugOverride?.trim().toLowerCase() || detectedSlug;
  const dir = locale === "ar" ? "rtl" : "ltr";

  const academyQuery = useQuery({
    queryKey: queryKeys.academyCurrent(activeSlug),
    queryFn: () => api.getCurrentAcademy(activeSlug, locale),
    enabled: Boolean(activeSlug),
    staleTime: 60_000,
  });

  const academyName =
    academyQuery.data?.academy?.name ||
    (activeSlug
      ? activeSlug
      : locale === "ar"
        ? "منصة إتقان"
        : "Etkan Platform");

  const subdomain =
    academyQuery.data?.academy?.subdomain ||
    (activeSlug ? `${activeSlug}.etkan.com` : null);

  return (
    <div
      dir={dir}
      lang={locale}
      className="flex min-h-screen flex-col justify-between bg-[#FAFAFA] px-4 py-6 text-neutral-900 sm:px-6"
    >
      <header className="mx-auto flex w-full max-w-5xl items-center justify-between">
        <Link href="/" className="flex items-center gap-2.5">
          <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-600 text-sm font-bold text-white">
            إ
          </span>
          <span className="flex flex-col text-start">
            <span className="text-sm font-semibold leading-tight text-neutral-950">
              {academyName}
            </span>
            {subdomain && (
              <span className="font-mono text-[11px] leading-tight text-neutral-500">
                {subdomain}
              </span>
            )}
          </span>
        </Link>

        <button
          type="button"
          data-testid="auth-locale-toggle"
          onClick={onToggleLocale}
          className="rounded-lg border border-neutral-200 bg-white px-3 py-1.5 text-xs font-medium text-neutral-700 transition hover:border-neutral-300 hover:text-neutral-950 focus:outline-none focus:ring-2 focus:ring-emerald-600/20 cursor-pointer"
        >
          {locale === "ar" ? "English" : "العربية"}
        </button>
      </header>

      <main className="mx-auto my-8 w-full max-w-md">
        <div className="rounded-2xl border border-neutral-200/80 bg-white p-6 sm:p-8">
          <div className="mb-6 text-start">
            <h1 className="text-xl font-semibold tracking-tight text-neutral-950">
              {title}
            </h1>
            <p className="mt-1.5 text-sm leading-relaxed text-neutral-500">
              {subtitle}
            </p>
          </div>
          {children}
        </div>
      </main>

      <footer className="mx-auto flex w-full max-w-5xl flex-wrap items-center justify-between gap-2 text-xs text-neutral-500">
        <span>
          {locale === "ar"
            ? "دخول خاص للأكاديمية عبر الدعوات فقط"
            : "Private invite-only Academy workspace"}
        </span>
        <div className="flex items-center gap-4">
          <Link href="/dashboard" className="hover:text-neutral-900">
            {locale === "ar" ? "لوحة الأكاديمية" : "Dashboard"}
          </Link>
          <Link href="/student" className="hover:text-neutral-900">
            {locale === "ar" ? "بوابة الطالب" : "Student Portal"}
          </Link>
        </div>
      </footer>
    </div>
  );
}
