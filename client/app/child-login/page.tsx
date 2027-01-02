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
import { resolveHomeUrl, withAcademyQuery } from "@/lib/routing";

const PIN_KEYS = ["1", "2", "3", "4", "5", "6", "7", "8", "9"];

function ChildLoginForm() {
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
  const [username, setUsername] = useState("");
  const [pin, setPin] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const isAR = locale === "ar";

  useEffect(() => {
    if (session.isAuthenticated && session.me) {
      router.replace(resolveHomeUrl(session.me, session.slug, hostSlug));
    }
  }, [session.isAuthenticated, session.me, session.slug, hostSlug, router]);

  const signInMutation = useMutation({
    mutationFn: async () => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      if (!slug) {
        throw new ApiError(
          400,
          isAR ? "أدخل اسم الأكاديمية أولًا." : "Enter your Academy name first."
        );
      }
      if (pin.length < 4 || pin.length > 6) {
        throw new ApiError(
          400,
          isAR
            ? "رمز الدخول (PIN) يجب أن يتكون من 4 إلى 6 أرقام."
            : "Your PIN must be 4 to 6 digits."
        );
      }
      await api.signInChildWithPIN({ username: username.trim().toLowerCase(), pin }, slug);
      return api.getMe(slug);
    },
    onSuccess: (me) => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      queryClient.setQueryData(queryKeys.me(slug), me);
      router.replace(withAcademyQuery("/student", slug, hostSlug));
    },
    onError: (err) => {
      setPin("");
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setErrorMsg(
            isAR
              ? "اسم المستخدم أو رمز PIN غير صحيح. حاول مرة أخرى."
              : "Wrong username or PIN. Please try again."
          );
          return;
        }
        setErrorMsg(err.message);
        return;
      }
      setErrorMsg(isAR ? "تعذّر الدخول الآن." : "Could not sign in right now.");
    },
  });

  const appendDigit = (digit: string) => {
    setErrorMsg(null);
    setPin((prev) => (prev.length < 6 ? prev + digit : prev));
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);
    signInMutation.mutate();
  };

  return (
    <AuthShell
      locale={locale}
      onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
      academySlugOverride={effectiveSlug}
      title={isAR ? "أهلًا بك يا بطل" : "Student PIN Sign In"}
      subtitle={
        isAR
          ? "اكتب اسم المستخدم ثم اضغط على أرقام رمزك السري (4 إلى 6 أرقام)."
          : "Enter your username, then tap your secret 4 to 6 digit PIN."
      }
    >
      <form onSubmit={handleSubmit} className="space-y-5">
        {!hostSlug && (
          <div>
            <label
              htmlFor="child-academy-slug"
              className="mb-1.5 block text-xs font-medium text-neutral-700"
            >
              {isAR ? "معرّف الأكاديمية" : "Academy slug"}
            </label>
            <input
              id="child-academy-slug"
              data-testid="child-academy-slug"
              type="text"
              dir="ltr"
              required
              value={academySlug}
              onChange={(e) => setAcademySlug(e.target.value)}
              placeholder="alnoor"
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
            />
          </div>
        )}

        <div>
          <label
            htmlFor="child-username"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "اسم المستخدم" : "Username"}
          </label>
          <input
            id="child-username"
            data-testid="child-username"
            type="text"
            dir="ltr"
            required
            autoComplete="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            placeholder="omar_hifz"
            className="w-full rounded-xl border border-neutral-200 bg-white px-3.5 py-2.5 text-base text-neutral-900 outline-none transition focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>

        {/* Calm PIN display slots (4-6 digits) */}
        <div className="space-y-2">
          <div className="flex items-center justify-between text-xs text-neutral-600">
            <span>{isAR ? "الرمز السري (PIN)" : "Secret PIN"}</span>
            <span className="tabular-nums text-neutral-400">{pin.length}/6</span>
          </div>
          <div
            data-testid="child-pin-display"
            dir="ltr"
            className="flex items-center justify-center gap-2.5 rounded-xl border border-neutral-200 bg-neutral-50 py-3.5"
          >
            {Array.from({ length: 6 }).map((_, idx) => {
              const filled = idx < pin.length;
              return (
                <span
                  key={idx}
                  className={`h-3.5 w-3.5 rounded-full transition duration-150 ${
                    filled
                      ? "bg-emerald-600 scale-110"
                      : idx < 4
                        ? "border-2 border-neutral-300 bg-white"
                        : "border border-dashed border-neutral-300 bg-white"
                  }`}
                />
              );
            })}
          </div>
          {/* Hidden accessible input for keyboard users & automated tests */}
          <input
            type="password"
            inputMode="numeric"
            aria-label={isAR ? "إدخال رمز PIN" : "PIN input"}
            data-testid="child-pin-input"
            value={pin}
            onChange={(e) => {
              const digits = e.target.value.replace(/\D/g, "").slice(0, 6);
              setErrorMsg(null);
              setPin(digits);
            }}
            className="sr-only"
          />
        </div>

        {/* Touch-friendly numeric keypad */}
        <div dir="ltr" className="grid grid-cols-3 gap-2.5">
          {PIN_KEYS.map((digit) => (
            <button
              key={digit}
              type="button"
              data-testid={`pin-key-${digit}`}
              onClick={() => appendDigit(digit)}
              className="tabular-nums flex h-14 items-center justify-center rounded-xl border border-neutral-200 bg-white text-xl font-semibold text-neutral-900 transition duration-150 hover:border-emerald-300 hover:bg-emerald-50/40 active:scale-[0.98] focus:outline-none focus:ring-2 focus:ring-emerald-600/20 cursor-pointer"
            >
              {digit}
            </button>
          ))}
          <button
            type="button"
            data-testid="pin-key-clear"
            onClick={() => {
              setErrorMsg(null);
              setPin("");
            }}
            className="flex h-14 items-center justify-center rounded-xl border border-neutral-200 bg-neutral-50 text-xs font-medium text-neutral-600 transition hover:bg-neutral-100 cursor-pointer"
          >
            {isAR ? "مسح" : "Clear"}
          </button>
          <button
            type="button"
            data-testid="pin-key-0"
            onClick={() => appendDigit("0")}
            className="tabular-nums flex h-14 items-center justify-center rounded-xl border border-neutral-200 bg-white text-xl font-semibold text-neutral-900 transition duration-150 hover:border-emerald-300 hover:bg-emerald-50/40 active:scale-[0.98] focus:outline-none focus:ring-2 focus:ring-emerald-600/20 cursor-pointer"
          >
            0
          </button>
          <button
            type="button"
            data-testid="pin-key-back"
            aria-label={isAR ? "حذف رقم" : "Backspace"}
            onClick={() => setPin((prev) => prev.slice(0, -1))}
            className="flex h-14 items-center justify-center rounded-xl border border-neutral-200 bg-neutral-50 text-neutral-700 transition hover:bg-neutral-100 cursor-pointer"
          >
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
              <path d="M21 4H8l-7 8 7 8h13a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2z" />
              <line x1="18" y1="9" x2="12" y2="15" />
              <line x1="12" y1="9" x2="18" y2="15" />
            </svg>
          </button>
        </div>

        {errorMsg && (
          <div
            role="alert"
            data-testid="child-login-error"
            className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800"
          >
            {errorMsg}
          </div>
        )}

        <button
          type="submit"
          data-testid="child-login-submit"
          disabled={signInMutation.isPending || pin.length < 4 || !username.trim()}
          className="flex w-full items-center justify-center rounded-xl bg-emerald-600 px-4 py-3 text-sm font-semibold text-white transition hover:bg-emerald-700 focus:outline-none focus:ring-2 focus:ring-emerald-600/30 disabled:opacity-50 cursor-pointer"
        >
          {signInMutation.isPending
            ? isAR
              ? "جارٍ الدخول..."
              : "Signing in..."
            : isAR
              ? "ادخل إلى صفحتي"
              : "Enter my portal"}
        </button>

        <div className="border-t border-neutral-100 pt-4 text-center">
          <Link
            href="/login"
            className="text-xs font-medium text-neutral-600 hover:text-neutral-900 hover:underline"
          >
            {isAR ? "دخول ولي الأمر أو المدرس بالبريد الإلكتروني" : "Guardian or Teacher email sign in"}
          </Link>
        </div>
      </form>
    </AuthShell>
  );
}

export default function ChildLoginPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#FAFAFA] text-sm text-neutral-500">
          جارٍ التحميل...
        </div>
      }
    >
      <ChildLoginForm />
    </Suspense>
  );
}
