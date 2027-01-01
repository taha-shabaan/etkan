"use client";

import { Suspense, useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AuthShell, type AuthLocale } from "@/components/auth/AuthShell";
import { useAcademySlug } from "@/components/auth/useAcademySlug";
import { useSession } from "@/components/auth/useSession";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { resolveHomeUrl } from "@/lib/routing";

function LoginForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();

  const [locale, setLocale] = useState<AuthLocale>(
    searchParams.get("lang") === "en" ? "en" : "ar"
  );
  const { querySlug, hostSlug } = useAcademySlug();
  const session = useSession();
  const [academySlug, setAcademySlug] = useState(querySlug ?? "");
  const effectiveSlug = hostSlug ?? academySlug;
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const isAR = locale === "ar";

  useEffect(() => {
    if (session.isAuthenticated && session.me) {
      const next = searchParams.get("next");
      if (next && next.startsWith("/")) {
        router.replace(next);
      } else {
        router.replace(resolveHomeUrl(session.me, session.slug, hostSlug));
      }
    }
  }, [session.isAuthenticated, session.me, session.slug, hostSlug, searchParams, router]);

  const loginMutation = useMutation({
    mutationFn: async () => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      if (!slug) {
        throw new ApiError(
          400,
          isAR
            ? "أدخل معرّف الأكاديمية (subdomain) أولًا."
            : "Please enter your Academy slug first."
        );
      }
      await api.loginAdult({ email: email.trim(), password }, slug);
      return api.getMe(slug);
    },
    onSuccess: (me) => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      queryClient.setQueryData(queryKeys.me(slug), me);
      const next = searchParams.get("next");
      if (next && next.startsWith("/")) {
        router.replace(next);
      } else {
        router.replace(resolveHomeUrl(me, slug, hostSlug));
      }
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setErrorMsg(
            isAR
              ? "البريد الإلكتروني أو كلمة المرور غير صحيحة."
              : "Invalid email or password."
          );
          return;
        }
        if (err.status === 403) {
          setErrorMsg(
            isAR
              ? "هذا الحساب موقوف في هذه الأكاديمية."
              : "This account is disabled in this Academy."
          );
          return;
        }
        if (err.status === 404) {
          setErrorMsg(
            isAR
              ? "لم يتم العثور على أكاديمية بهذا المعرّف."
              : "No Academy found with that slug."
          );
          return;
        }
        setErrorMsg(err.message);
        return;
      }
      setErrorMsg(isAR ? "تعذّر الاتصال بالخادم." : "Could not reach the server.");
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);
    loginMutation.mutate();
  };

  return (
    <AuthShell
      locale={locale}
      onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
      academySlugOverride={effectiveSlug}
      title={isAR ? "تسجيل الدخول إلى الأكاديمية" : "Sign in to your Academy"}
      subtitle={
        isAR
          ? "خاص بمالك الأكاديمية والمديرين والمدرسين وأولياء الأمور والطلبة البالغين."
          : "For Academy Owners, Managers, Teachers, Guardians, and adult Students."
      }
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        {!hostSlug && (
          <div>
            <label
              htmlFor="login-academy-slug"
              className="mb-1.5 block text-xs font-medium text-neutral-700"
            >
              {isAR ? "معرّف الأكاديمية (Subdomain)" : "Academy slug"}
            </label>
            <div className="flex items-center rounded-lg border border-neutral-200 bg-neutral-50/50 focus-within:border-emerald-600 focus-within:bg-white focus-within:ring-2 focus-within:ring-emerald-600/15">
              <input
                id="login-academy-slug"
                data-testid="login-academy-slug"
                type="text"
                dir="ltr"
                value={academySlug}
                onChange={(e) => setAcademySlug(e.target.value)}
                placeholder="alnoor"
                className="w-full bg-transparent px-3 py-2 text-sm text-neutral-900 outline-none placeholder:text-neutral-400"
              />
              <span
                dir="ltr"
                className="border-s border-neutral-200 px-3 py-2 font-mono text-xs text-neutral-500"
              >
                .etkan.com
              </span>
            </div>
          </div>
        )}

        <div>
          <label
            htmlFor="login-email"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "البريد الإلكتروني" : "Email address"}
          </label>
          <input
            id="login-email"
            data-testid="login-email"
            type="email"
            dir="ltr"
            required
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="name@academy.com"
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none transition placeholder:text-neutral-400 focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>

        <div>
          <label
            htmlFor="login-password"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "كلمة المرور" : "Password"}
          </label>
          <input
            id="login-password"
            data-testid="login-password"
            type="password"
            required
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none transition focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>

        {errorMsg && (
          <div
            role="alert"
            data-testid="login-error"
            className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800"
          >
            {errorMsg}
          </div>
        )}

        <button
          type="submit"
          data-testid="login-submit"
          disabled={loginMutation.isPending}
          className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 focus:outline-none focus:ring-2 focus:ring-emerald-600/30 disabled:opacity-60 cursor-pointer"
        >
          {loginMutation.isPending
            ? isAR
              ? "جارٍ التحقق..."
              : "Signing in..."
            : isAR
              ? "تسجيل الدخول"
              : "Sign in"}
        </button>

        <div className="border-t border-neutral-100 pt-4 text-center">
          <Link
            href={
              effectiveSlug.trim()
                ? `/child-login?academy=${encodeURIComponent(effectiveSlug.trim().toLowerCase())}`
                : "/child-login"
            }
            data-testid="login-child-link"
            className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-700 transition hover:text-emerald-800 hover:underline"
          >
            {isAR
              ? "طالب صغير بدون بريد إلكتروني؟ ادخل برمز PIN"
              : "Child Profile without email? Sign in with PIN"}
          </Link>
        </div>
      </form>
    </AuthShell>
  );
}

export default function LoginPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#FAFAFA] text-sm text-neutral-500">
          جارٍ التحميل...
        </div>
      }
    >
      <LoginForm />
    </Suspense>
  );
}
