"use client";

import { Suspense, useState, type FormEvent } from "react";
import Link from "next/link";
import { useParams, useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AuthShell, type AuthLocale } from "@/components/auth/AuthShell";
import { GuardianFirstChildStep } from "@/components/auth/GuardianFirstChildStep";
import { useAcademySlug } from "@/components/auth/useAcademySlug";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { resolveHomeUrl, withAcademyQuery } from "@/lib/routing";

function JoinForm() {
  const params = useParams<{ code: string }>();
  const searchParams = useSearchParams();
  const router = useRouter();
  const queryClient = useQueryClient();

  const inviteCode = params.code ?? "";
  const [locale, setLocale] = useState<AuthLocale>(
    searchParams.get("lang") === "en" ? "en" : "ar"
  );
  const { querySlug, hostSlug } = useAcademySlug();
  const [academySlug, setAcademySlug] = useState(querySlug ?? "");
  const effectiveSlug = hostSlug ?? academySlug;
  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [guardianPendingSlug, setGuardianPendingSlug] = useState<string | null>(null);

  const isAR = locale === "ar";

  const joinMutation = useMutation({
    mutationFn: async () => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      if (!slug) {
        throw new ApiError(
          400,
          isAR ? "أدخل معرّف الأكاديمية أولًا." : "Enter the Academy slug first."
        );
      }
      await api.joinByInvitation(
        inviteCode,
        {
          email: email.trim(),
          password,
          first_name: firstName.trim(),
          last_name: lastName.trim(),
        },
        slug
      );
      return api.getMe(slug);
    },
    onSuccess: (me) => {
      const slug = effectiveSlug.trim().toLowerCase() || null;
      queryClient.setQueryData(queryKeys.me(slug), me);
      const isGuardianOnly =
        me.roles.includes("guardian") &&
        !me.roles.some((r) => ["owner", "manager", "teacher"].includes(r));
      if (isGuardianOnly) {
        setGuardianPendingSlug(slug ?? me.academy.slug);
        return;
      }
      router.replace(resolveHomeUrl(me, slug, hostSlug));
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        setErrorMsg(err.message);
        return;
      }
      setErrorMsg(
        isAR
          ? "تعذّر قبول الدعوة. تأكد من صلاحية الرابط."
          : "Could not redeem invitation. Check that the link is valid."
      );
    },
  });

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    setErrorMsg(null);
    joinMutation.mutate();
  };

  if (guardianPendingSlug !== null) {
    return (
      <AuthShell
        locale={locale}
        onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
        academySlugOverride={effectiveSlug}
        title={isAR ? "إضافة ملف طفلك الأول" : "Add your first Child Profile"}
        subtitle={
          isAR
            ? "خطوة سريعة ليتمكن طفلك من الدخول باسم المستخدم ورمز PIN"
            : "A quick step so your child can sign in with a username and PIN."
        }
      >
        <GuardianFirstChildStep
          slug={guardianPendingSlug}
          locale={locale}
          onDone={() =>
            router.replace(withAcademyQuery("/student", guardianPendingSlug, hostSlug))
          }
        />
      </AuthShell>
    );
  }

  return (
    <AuthShell
      locale={locale}
      onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
      academySlugOverride={effectiveSlug}
      title={isAR ? "قبول دعوة الانضمام" : "Accept Academy invitation"}
      subtitle={
        isAR
          ? "أكمل بياناتك للانضمام. إن كان لديك حساب إتقان بنفس البريد فاستخدم نفس كلمة المرور."
          : "Complete your details to join. If you already hold an Etkan account with this email, enter your existing password."
      }
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div className="rounded-lg border border-neutral-200/80 bg-neutral-50 px-3 py-2 text-xs text-neutral-600">
          <span>{isAR ? "رمز الدعوة:" : "Invite code:"} </span>
          <span dir="ltr" className="font-mono font-medium text-neutral-900">
            {inviteCode}
          </span>
        </div>

        {!hostSlug && (
          <div>
            <label
              htmlFor="join-academy-slug"
              className="mb-1.5 block text-xs font-medium text-neutral-700"
            >
              {isAR ? "معرّف الأكاديمية (Subdomain)" : "Academy slug"}
            </label>
            <input
              id="join-academy-slug"
              data-testid="join-academy-slug"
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

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div>
            <label
              htmlFor="join-first-name"
              className="mb-1.5 block text-xs font-medium text-neutral-700"
            >
              {isAR ? "الاسم الأول" : "First name"}
            </label>
            <input
              id="join-first-name"
              data-testid="join-first-name"
              type="text"
              value={firstName}
              onChange={(e) => setFirstName(e.target.value)}
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
            />
          </div>
          <div>
            <label
              htmlFor="join-last-name"
              className="mb-1.5 block text-xs font-medium text-neutral-700"
            >
              {isAR ? "اسم العائلة" : "Last name"}
            </label>
            <input
              id="join-last-name"
              data-testid="join-last-name"
              type="text"
              value={lastName}
              onChange={(e) => setLastName(e.target.value)}
              className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
            />
          </div>
        </div>

        <div>
          <label
            htmlFor="join-email"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "البريد الإلكتروني" : "Email address"}
          </label>
          <input
            id="join-email"
            data-testid="join-email"
            type="email"
            dir="ltr"
            required
            autoComplete="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="name@example.com"
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>

        <div>
          <label
            htmlFor="join-password"
            className="mb-1.5 block text-xs font-medium text-neutral-700"
          >
            {isAR ? "كلمة المرور" : "Password"}
          </label>
          <input
            id="join-password"
            data-testid="join-password"
            type="password"
            required
            minLength={8}
            autoComplete="new-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
          />
        </div>

        {errorMsg && (
          <div
            role="alert"
            data-testid="join-error"
            className="rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-xs text-red-800"
          >
            {errorMsg}
          </div>
        )}

        <button
          type="submit"
          data-testid="join-submit"
          disabled={joinMutation.isPending}
          className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 focus:outline-none focus:ring-2 focus:ring-emerald-600/30 disabled:opacity-60 cursor-pointer"
        >
          {joinMutation.isPending
            ? isAR
              ? "جارٍ الانضمام..."
              : "Joining..."
            : isAR
              ? "انضم إلى الأكاديمية"
              : "Join Academy"}
        </button>

        <div className="border-t border-neutral-100 pt-4 text-center text-xs text-neutral-500">
          <span>{isAR ? "لديك حساب بالفعل؟ " : "Already joined? "}</span>
          <Link href="/login" className="font-medium text-emerald-700 hover:underline">
            {isAR ? "تسجيل الدخول" : "Sign in"}
          </Link>
        </div>
      </form>
    </AuthShell>
  );
}

export default function JoinPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#FAFAFA] text-sm text-neutral-500">
          جارٍ التحميل...
        </div>
      }
    >
      <JoinForm />
    </Suspense>
  );
}
