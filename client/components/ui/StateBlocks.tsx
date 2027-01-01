"use client";

import Link from "next/link";

export function LoadingSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div className="space-y-3" aria-busy="true" aria-live="polite">
      {Array.from({ length: rows }).map((_, i) => (
        <div
          key={i}
          className="h-16 animate-pulse rounded-xl border border-neutral-200/60 bg-neutral-200/50"
        />
      ))}
    </div>
  );
}

export function EmptyState({
  title,
  description,
  action,
}: {
  title: string;
  description: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="rounded-xl border border-dashed border-neutral-300 bg-white px-6 py-10 text-center space-y-2">
      <p className="text-sm font-semibold text-neutral-900">{title}</p>
      <p className="mx-auto max-w-md text-xs leading-relaxed text-neutral-500">
        {description}
      </p>
      {action && <div className="pt-2">{action}</div>}
    </div>
  );
}

export function ErrorAlert({
  message,
  onRetry,
  lang = "ar",
}: {
  message: string;
  onRetry?: () => void;
  lang?: "ar" | "en";
}) {
  return (
    <div
      role="alert"
      className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-rose-200 bg-rose-50 px-4 py-3 text-xs text-rose-800"
    >
      <span>{message}</span>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="rounded-lg border border-rose-300 bg-white px-3 py-1 font-medium text-rose-800 transition hover:bg-rose-50 cursor-pointer"
        >
          {lang === "en" ? "Retry" : "إعادة المحاولة"}
        </button>
      )}
    </div>
  );
}

export function AuthRequiredCard({
  title,
  description,
  showChildLogin = false,
  lang = "ar",
}: {
  title: string;
  description: string;
  showChildLogin?: boolean;
  lang?: "ar" | "en";
}) {
  return (
    <div
      data-testid="auth-required-card"
      className="mx-auto max-w-lg rounded-2xl border border-neutral-200/80 bg-white p-8 text-center space-y-4"
    >
      <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-600 text-sm font-bold text-white">
        إ
      </div>
      <div className="space-y-1.5">
        <h2 className="text-base font-semibold text-neutral-950">{title}</h2>
        <p className="text-xs leading-relaxed text-neutral-500">{description}</p>
      </div>
      <div className="flex flex-wrap items-center justify-center gap-2 pt-1">
        <Link
          href="/login"
          className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white transition hover:bg-emerald-700"
        >
          {lang === "en" ? "Sign in" : "تسجيل الدخول"}
        </Link>
        {showChildLogin && (
          <Link
            href="/child-login"
            className="rounded-lg border border-neutral-200 bg-white px-4 py-2 text-xs font-medium text-neutral-700 transition hover:bg-neutral-50"
          >
            {lang === "en" ? "Child PIN Login" : "دخول الطفل برمز PIN"}
          </Link>
        )}
      </div>
    </div>
  );
}
