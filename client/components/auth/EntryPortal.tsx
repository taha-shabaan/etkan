"use client";

import { useEffect, useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { AuthShell, type AuthLocale } from "@/components/auth/AuthShell";
import { GuardianFirstChildStep } from "@/components/auth/GuardianFirstChildStep";
import { useAcademySlug } from "@/components/auth/useAcademySlug";
import { useSession } from "@/components/auth/useSession";
import { LoadingSkeleton } from "@/components/ui/StateBlocks";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { resolveHomeUrl, resolvePostSignupUrl, withAcademyQuery } from "@/lib/routing";
import { RESERVED_SUBDOMAIN_SLUGS } from "@/lib/subdomain";

type EntryMode = "login" | "create" | "register";

export function EntryPortal() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { querySlug, hostSlug } = useAcademySlug();
  const session = useSession();

  const initialMode: EntryMode =
    !hostSlug && searchParams.get("mode") === "create" ? "create" : "login";

  const [mode, setMode] = useState<EntryMode>(initialMode);
  const [locale, setLocale] = useState<AuthLocale>(
    searchParams.get("lang") === "en" ? "en" : "ar"
  );

  // Sign-in state
  const [loginSlug, setLoginSlug] = useState(querySlug ?? "");
  const [loginEmail, setLoginEmail] = useState("");
  const [loginPassword, setLoginPassword] = useState("");
  const [loginError, setLoginError] = useState<string | null>(null);

  // Create Academy + Owner state
  const [academyName, setAcademyName] = useState("");
  const [academySlug, setAcademySlug] = useState("");
  const [defaultLocale, setDefaultLocale] = useState<"ar" | "en">("ar");
  const [firstName, setFirstName] = useState("");
  const [lastName, setLastName] = useState("");
  const [ownerEmail, setOwnerEmail] = useState("");
  const [ownerPassword, setOwnerPassword] = useState("");
  const [signupError, setSignupError] = useState<string | null>(null);

  // Subdomain Student / Guardian Self-Registration state
  const [regRole, setRegRole] = useState<"student" | "guardian">("student");
  const [regFirstName, setRegFirstName] = useState("");
  const [regLastName, setRegLastName] = useState("");
  const [regEmail, setRegEmail] = useState("");
  const [regPassword, setRegPassword] = useState("");
  const [regError, setRegError] = useState<string | null>(null);
  const [guardianPendingSlug, setGuardianPendingSlug] = useState<string | null>(null);

  const isAR = locale === "ar";
  const effectiveLoginSlug = hostSlug ?? loginSlug;

  // On an Academy subdomain, load its public brand info for the header.
  const subdomainAcademyQuery = useQuery({
    queryKey: queryKeys.academyCurrent(hostSlug),
    queryFn: () => api.getCurrentAcademy(hostSlug),
    enabled: Boolean(hostSlug),
    retry: false,
  });

  const allowSelfRegistration =
    Boolean(hostSlug) &&
    subdomainAcademyQuery.data?.academy.allow_self_registration === true;

  // Auto-redirect already-authenticated users straight to their role's dashboard.
  useEffect(() => {
    if (!guardianPendingSlug && session.isAuthenticated && session.me) {
      router.replace(resolveHomeUrl(session.me, session.slug, hostSlug));
    }
  }, [guardianPendingSlug, session.isAuthenticated, session.me, session.slug, hostSlug, router]);

  const loginMutation = useMutation({
    mutationFn: async () => {
      const slug = effectiveLoginSlug.trim().toLowerCase() || null;
      if (!slug) {
        throw new ApiError(
          400,
          isAR
            ? "أدخل معرّف الأكاديمية (subdomain) أولاً."
            : "Please enter your Academy slug first."
        );
      }
      await api.loginAdult({ email: loginEmail.trim(), password: loginPassword }, slug);
      return api.getMe(slug);
    },
    onSuccess: (me) => {
      const slug = effectiveLoginSlug.trim().toLowerCase() || null;
      queryClient.setQueryData(queryKeys.me(slug), me);
      router.replace(resolveHomeUrl(me, slug, hostSlug));
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 401) {
          setLoginError(
            isAR
              ? "البريد الإلكتروني أو كلمة المرور غير صحيحة."
              : "Invalid email or password."
          );
          return;
        }
        if (err.status === 403) {
          setLoginError(
            isAR
              ? "هذا الحساب موقوف في هذه الأكاديمية."
              : "This account is disabled in this Academy."
          );
          return;
        }
        if (err.status === 404) {
          setLoginError(
            isAR
              ? "لم يتم العثور على أكاديمية بهذا المعرّف."
              : "No Academy found with that slug."
          );
          return;
        }
        setLoginError(err.message);
        return;
      }
      setLoginError(isAR ? "تعذّر الاتصال بالخادم." : "Could not reach the server.");
    },
  });

  const signupMutation = useMutation({
    mutationFn: async () => {
      const cleanName = academyName.trim();
      const cleanSlug = academySlug.trim().toLowerCase();
      if (!cleanName) {
        throw new ApiError(
          400,
          isAR ? "اسم الأكاديمية مطلوب." : "Academy name is required."
        );
      }
      if (!/^[a-z0-9](?:[a-z0-9-]{1,46}[a-z0-9])$/.test(cleanSlug)) {
        throw new ApiError(
          400,
          isAR
            ? "النطاق الفرعي يجب أن يتكون من 3 إلى 48 حرفاً إنجليزياً صغيراً أو رقماً."
            : "Subdomain must be 3–48 lowercase letters, digits, or hyphens."
        );
      }
      if (RESERVED_SUBDOMAIN_SLUGS.has(cleanSlug)) {
        throw new ApiError(
          400,
          isAR ? "هذا النطاق محجوز للنظام." : "This subdomain is reserved."
        );
      }
      if (ownerPassword.trim().length < 8) {
        throw new ApiError(
          400,
          isAR
            ? "كلمة المرور يجب أن تتكون من 8 أحرف على الأقل."
            : "Password must be at least 8 characters."
        );
      }
      return api.signupAcademyOwner({
        academy_name: cleanName,
        academy_slug: cleanSlug,
        default_locale: defaultLocale,
        first_name: firstName.trim(),
        last_name: lastName.trim(),
        email: ownerEmail.trim(),
        password: ownerPassword,
      });
    },
    onSuccess: (res) => {
      const target = resolvePostSignupUrl(res.academy);
      if (target.startsWith("http://") || target.startsWith("https://")) {
        window.location.assign(target);
        return;
      }
      router.replace(target);
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 409) {
          setSignupError(
            isAR
              ? "هذا النطاق الفرعي مستخدم بالفعل. اختر معرّفاً آخر."
              : "This subdomain is already taken. Choose another slug."
          );
          return;
        }
        if (err.status === 401) {
          setSignupError(
            isAR
              ? "هذا البريد مسجّل مسبقاً بكلمة مرور مختلفة. أدخل كلمة مرورك الحالية لربط الأكاديمية الجديدة بحسابك."
              : "This email already exists with a different password. Enter your existing password to link the new Academy."
          );
          return;
        }
        setSignupError(err.message);
        return;
      }
      setSignupError(
        isAR ? "تعذّر إنشاء الأكاديمية حالياً." : "Could not create your Academy right now."
      );
    },
  });

  const handleLoginSubmit = (e: FormEvent) => {
    e.preventDefault();
    setLoginError(null);
    loginMutation.mutate();
  };

  const selfRegisterMutation = useMutation({
    mutationFn: async () => {
      if (!hostSlug) {
        throw new ApiError(400, isAR ? "النطاق الفرعي مطلوب." : "Academy subdomain required.");
      }
      if (regPassword.trim().length < 8) {
        throw new ApiError(
          400,
          isAR
            ? "كلمة المرور يجب أن تتكون من 8 أحرف على الأقل."
            : "Password must be at least 8 characters."
        );
      }
      await api.selfRegister(
        {
          role_code: regRole,
          first_name: regFirstName.trim(),
          last_name: regLastName.trim(),
          email: regEmail.trim(),
          password: regPassword,
        },
        hostSlug
      );
      return api.getMe(hostSlug);
    },
    onSuccess: (me) => {
      queryClient.setQueryData(queryKeys.me(hostSlug), me);
      if (regRole === "guardian") {
        setGuardianPendingSlug(hostSlug);
        return;
      }
      router.replace(resolveHomeUrl(me, hostSlug, hostSlug));
    },
    onError: (err) => {
      if (err instanceof ApiError) {
        if (err.status === 403) {
          setRegError(
            isAR
              ? "التسجيل الذاتي مغلق حالياً في هذه الأكاديمية. تواصل مع الإدارة للحصول على رابط دعوة."
              : "Self-registration is currently closed for this Academy. Ask your Academy for an invite link."
          );
          return;
        }
        if (err.status === 401) {
          setRegError(
            isAR
              ? "هذا البريد مسجّل مسبقاً بكلمة مرور مختلفة. أدخل كلمة مرورك الحالية للانضمام."
              : "This email already exists with a different password. Enter your existing password to join."
          );
          return;
        }
        setRegError(err.message);
        return;
      }
      setRegError(isAR ? "تعذّر إتمام التسجيل حالياً." : "Could not complete registration.");
    },
  });

  const handleSignupSubmit = (e: FormEvent) => {
    e.preventDefault();
    setSignupError(null);
    signupMutation.mutate();
  };

  const handleSelfRegisterSubmit = (e: FormEvent) => {
    e.preventDefault();
    setRegError(null);
    selfRegisterMutation.mutate();
  };

  if (guardianPendingSlug !== null) {
    return (
      <AuthShell
        locale={locale}
        onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
        academySlugOverride={effectiveLoginSlug}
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

  // While checking active session or redirecting an authenticated user, avoid flashing the auth form.
  if (session.isLoading || (session.isAuthenticated && session.me)) {
    return (
      <AuthShell
        locale={locale}
        onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
        academySlugOverride={effectiveLoginSlug}
        title={isAR ? "جارٍ التوجيه إلى لوحتك..." : "Opening your dashboard..."}
        subtitle={
          isAR
            ? "نتحقق من جلستك الحالية لنقلك مباشرة إلى المساحة المخصصة لدورك."
            : "Verifying your session and routing you to your role workspace."
        }
      >
        <LoadingSkeleton rows={2} />
      </AuthShell>
    );
  }

  const brandName = subdomainAcademyQuery.data?.academy.name;
  const activeMode: EntryMode = hostSlug
    ? allowSelfRegistration && mode === "register"
      ? "register"
      : "login"
    : mode === "create"
      ? "create"
      : "login";

  const title = hostSlug
    ? activeMode === "register"
      ? brandName
        ? isAR
          ? `انضم إلى ${brandName}`
          : `Join ${brandName}`
        : isAR
          ? "تسجيل طالب أو ولي أمر"
          : "Student & Guardian Registration"
      : brandName
        ? isAR
          ? `تسجيل الدخول إلى ${brandName}`
          : `Sign in to ${brandName}`
        : isAR
          ? "تسجيل الدخول إلى الأكاديمية"
          : "Sign in to your Academy"
    : activeMode === "create"
      ? isAR
        ? "إنشاء أكاديمية جديدة"
        : "Create a new Academy"
      : isAR
        ? "تسجيل الدخول إلى حسابك"
        : "Sign in to your account";

  const subtitle = hostSlug
    ? activeMode === "register"
      ? isAR
        ? "أنشئ حسابك كطالب بالغ أو ولي أمر للبدء فوراً في الحلقات والمتابعة."
        : "Register as an adult Student or Guardian to join right away."
      : isAR
        ? "سجّل الدخول بحسابك وسيتم توجيهك تلقائياً إلى لوحتك المخصصة."
        : "Sign in and you will be routed automatically to your role's dashboard."
    : activeMode === "create"
      ? isAR
        ? "أنشئ أكاديميتك القرآنية أو العربية بنطاقها الخاص وابدأ الإدارة فوراً."
        : "Launch your private Quran & Arabic Academy on its own subdomain."
      : isAR
        ? "أدخل معرّف أكاديميتك وبياناتك للانتقال مباشرة إلى لوحتك."
        : "Enter your Academy slug and credentials to open your dashboard.";

  const childLoginHref = effectiveLoginSlug
    ? `/child-login?academy=${encodeURIComponent(effectiveLoginSlug.trim().toLowerCase())}`
    : "/child-login";

  return (
    <AuthShell
      locale={locale}
      onToggleLocale={() => setLocale((l) => (l === "ar" ? "en" : "ar"))}
      academySlugOverride={effectiveLoginSlug}
      title={title}
      subtitle={subtitle}
    >
      <div data-testid="entry-portal-card" className="space-y-5">
        {/* Root-domain segmented switcher: Sign In | Create Academy */}
        {!hostSlug && (
          <div
            role="tablist"
            aria-label={isAR ? "اختيار طريقة الدخول" : "Entry mode"}
            className="grid grid-cols-2 gap-1 rounded-xl border border-neutral-200/80 bg-neutral-100/70 p-1"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeMode === "login"}
              data-testid="entry-tab-login"
              onClick={() => {
                setMode("login");
                setSignupError(null);
              }}
              className={`rounded-lg px-3 py-2 text-xs font-medium transition cursor-pointer ${
                activeMode === "login"
                  ? "bg-white text-neutral-950 shadow-2xs"
                  : "text-neutral-600 hover:text-neutral-900"
              }`}
            >
              {isAR ? "تسجيل الدخول" : "Sign In"}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeMode === "create"}
              data-testid="entry-tab-create"
              onClick={() => {
                setMode("create");
                setLoginError(null);
              }}
              className={`rounded-lg px-3 py-2 text-xs font-medium transition cursor-pointer ${
                activeMode === "create"
                  ? "bg-white text-neutral-950 shadow-2xs"
                  : "text-neutral-600 hover:text-neutral-900"
              }`}
            >
              {isAR ? "إنشاء أكاديمية" : "Create Academy"}
            </button>
          </div>
        )}

        {/* Subdomain segmented switcher (only when Academy has self-registration enabled) */}
        {hostSlug && allowSelfRegistration && (
          <div
            role="tablist"
            aria-label={isAR ? "الدخول أو التسجيل في الأكاديمية" : "Academy access mode"}
            className="grid grid-cols-2 gap-1 rounded-xl border border-neutral-200/80 bg-neutral-100/70 p-1"
          >
            <button
              type="button"
              role="tab"
              aria-selected={activeMode === "login"}
              data-testid="entry-tab-login"
              onClick={() => {
                setMode("login");
                setRegError(null);
              }}
              className={`rounded-lg px-3 py-2 text-xs font-medium transition cursor-pointer ${
                activeMode === "login"
                  ? "bg-white text-neutral-950 shadow-2xs"
                  : "text-neutral-600 hover:text-neutral-900"
              }`}
            >
              {isAR ? "تسجيل الدخول" : "Sign In"}
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeMode === "register"}
              data-testid="entry-tab-self-register"
              onClick={() => {
                setMode("register");
                setLoginError(null);
              }}
              className={`rounded-lg px-3 py-2 text-xs font-medium transition cursor-pointer ${
                activeMode === "register"
                  ? "bg-white text-neutral-950 shadow-2xs"
                  : "text-neutral-600 hover:text-neutral-900"
              }`}
            >
              {isAR ? "تسجيل جديد" : "Register"}
            </button>
          </div>
        )}

        {activeMode === "login" ? (
          <form onSubmit={handleLoginSubmit} className="space-y-4">
            {!hostSlug && (
              <div>
                <label
                  htmlFor="entry-academy-slug"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "معرّف الأكاديمية (Subdomain)" : "Academy slug"}
                </label>
                <div className="flex items-center rounded-lg border border-neutral-200 bg-neutral-50/50 focus-within:border-emerald-600 focus-within:bg-white focus-within:ring-2 focus-within:ring-emerald-600/15">
                  <input
                    id="entry-academy-slug"
                    data-testid="entry-login-slug"
                    type="text"
                    dir="ltr"
                    required
                    value={loginSlug}
                    onChange={(e) => setLoginSlug(e.target.value)}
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
                htmlFor="entry-login-email"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "البريد الإلكتروني" : "Email address"}
              </label>
              <input
                id="entry-login-email"
                data-testid="entry-login-email"
                type="email"
                dir="ltr"
                required
                autoComplete="email"
                value={loginEmail}
                onChange={(e) => setLoginEmail(e.target.value)}
                placeholder="name@academy.com"
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none transition placeholder:text-neutral-400 focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            <div>
              <label
                htmlFor="entry-login-password"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "كلمة المرور" : "Password"}
              </label>
              <input
                id="entry-login-password"
                data-testid="entry-login-password"
                type="password"
                required
                autoComplete="current-password"
                value={loginPassword}
                onChange={(e) => setLoginPassword(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none transition focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            {loginError && (
              <div
                role="alert"
                data-testid="entry-login-error"
                className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800"
              >
                {loginError}
              </div>
            )}

            <button
              type="submit"
              data-testid="entry-login-submit"
              disabled={loginMutation.isPending}
              className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
            >
              {loginMutation.isPending
                ? isAR
                  ? "جارٍ التحقق..."
                  : "Signing in..."
                : isAR
                  ? "تسجيل الدخول"
                  : "Sign In"}
            </button>
          </form>
        ) : activeMode === "register" ? (
          <form onSubmit={handleSelfRegisterSubmit} className="space-y-4">
            <div className="space-y-1.5">
              <span className="block text-xs font-medium text-neutral-700">
                {isAR ? "نوع الحساب" : "Account type"}
              </span>
              <div className="grid grid-cols-2 gap-2">
                <button
                  type="button"
                  data-testid="self-reg-role-student"
                  onClick={() => setRegRole("student")}
                  className={`rounded-lg border px-3 py-2 text-xs font-medium transition cursor-pointer ${
                    regRole === "student"
                      ? "border-emerald-600 bg-emerald-50/80 text-emerald-950"
                      : "border-neutral-200 bg-white text-neutral-600 hover:bg-neutral-50"
                  }`}
                >
                  {isAR ? "طالب بالغ" : "Adult Student"}
                </button>
                <button
                  type="button"
                  data-testid="self-reg-role-guardian"
                  onClick={() => setRegRole("guardian")}
                  className={`rounded-lg border px-3 py-2 text-xs font-medium transition cursor-pointer ${
                    regRole === "guardian"
                      ? "border-emerald-600 bg-emerald-50/80 text-emerald-950"
                      : "border-neutral-200 bg-white text-neutral-600 hover:bg-neutral-50"
                  }`}
                >
                  {isAR ? "ولي أمر (لأطفالي)" : "Guardian (for children)"}
                </button>
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="self-reg-first-name"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "الاسم الأول" : "First name"}
                </label>
                <input
                  id="self-reg-first-name"
                  data-testid="self-reg-first-name"
                  type="text"
                  required
                  value={regFirstName}
                  onChange={(e) => setRegFirstName(e.target.value)}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600"
                />
              </div>
              <div>
                <label
                  htmlFor="self-reg-last-name"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "اسم العائلة" : "Last name"}
                </label>
                <input
                  id="self-reg-last-name"
                  data-testid="self-reg-last-name"
                  type="text"
                  required
                  value={regLastName}
                  onChange={(e) => setRegLastName(e.target.value)}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600"
                />
              </div>
            </div>

            <div>
              <label
                htmlFor="self-reg-email"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "البريد الإلكتروني" : "Email address"}
              </label>
              <input
                id="self-reg-email"
                data-testid="self-reg-email"
                type="email"
                dir="ltr"
                required
                autoComplete="email"
                value={regEmail}
                onChange={(e) => setRegEmail(e.target.value)}
                placeholder="name@example.com"
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none placeholder:text-neutral-400 focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            <div>
              <label
                htmlFor="self-reg-password"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "كلمة المرور (8 أحرف على الأقل)" : "Password (8+ characters)"}
              </label>
              <input
                id="self-reg-password"
                data-testid="self-reg-password"
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                value={regPassword}
                onChange={(e) => setRegPassword(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            {regError && (
              <div
                role="alert"
                data-testid="self-reg-error"
                className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800"
              >
                {regError}
              </div>
            )}

            <button
              type="submit"
              data-testid="self-reg-submit"
              disabled={selfRegisterMutation.isPending}
              className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
            >
              {selfRegisterMutation.isPending
                ? isAR
                  ? "جارٍ إنشاء الحساب..."
                  : "Creating account..."
                : regRole === "guardian"
                  ? isAR
                    ? "إنشاء حساب ولي الأمر"
                    : "Create Guardian Account"
                  : isAR
                    ? "إنشاء حساب طالب بالغ"
                    : "Create Adult Student Account"}
            </button>
          </form>
        ) : (
          <form onSubmit={handleSignupSubmit} className="space-y-4">
            <div>
              <label
                htmlFor="signup-academy-name"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "اسم الأكاديمية" : "Academy name"}
              </label>
              <input
                id="signup-academy-name"
                data-testid="signup-academy-name"
                type="text"
                required
                value={academyName}
                onChange={(e) => setAcademyName(e.target.value)}
                placeholder={isAR ? "أكاديمية النور للقرآن" : "Al-Noor Quran Academy"}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none transition placeholder:text-neutral-400 focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            <div className="grid gap-3 sm:grid-cols-3">
              <div className="sm:col-span-2">
                <label
                  htmlFor="signup-academy-slug"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "النطاق الفرعي" : "Subdomain"}
                </label>
                <div className="flex items-center rounded-lg border border-neutral-200 bg-neutral-50/50 focus-within:border-emerald-600 focus-within:bg-white focus-within:ring-2 focus-within:ring-emerald-600/15">
                  <input
                    id="signup-academy-slug"
                    data-testid="signup-academy-slug"
                    type="text"
                    dir="ltr"
                    required
                    value={academySlug}
                    onChange={(e) => setAcademySlug(e.target.value)}
                    placeholder="alnoor"
                    className="w-full bg-transparent px-3 py-2 font-mono text-sm text-neutral-900 outline-none placeholder:text-neutral-400"
                  />
                  <span
                    dir="ltr"
                    className="border-s border-neutral-200 px-2.5 py-2 font-mono text-[11px] text-neutral-500"
                  >
                    .etkan.com
                  </span>
                </div>
              </div>
              <div>
                <label
                  htmlFor="signup-academy-locale"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "اللغة" : "Locale"}
                </label>
                <select
                  id="signup-academy-locale"
                  data-testid="signup-academy-locale"
                  value={defaultLocale}
                  onChange={(e) => setDefaultLocale(e.target.value as "ar" | "en")}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-2.5 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600"
                >
                  <option value="ar">العربية</option>
                  <option value="en">English</option>
                </select>
              </div>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label
                  htmlFor="signup-first-name"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "الاسم الأول للمالك" : "Owner first name"}
                </label>
                <input
                  id="signup-first-name"
                  data-testid="signup-first-name"
                  type="text"
                  required
                  value={firstName}
                  onChange={(e) => setFirstName(e.target.value)}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600"
                />
              </div>
              <div>
                <label
                  htmlFor="signup-last-name"
                  className="mb-1.5 block text-xs font-medium text-neutral-700"
                >
                  {isAR ? "اسم العائلة" : "Last name"}
                </label>
                <input
                  id="signup-last-name"
                  data-testid="signup-last-name"
                  type="text"
                  required
                  value={lastName}
                  onChange={(e) => setLastName(e.target.value)}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600"
                />
              </div>
            </div>

            <div>
              <label
                htmlFor="signup-email"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "البريد الإلكتروني" : "Email address"}
              </label>
              <input
                id="signup-email"
                data-testid="signup-email"
                type="email"
                dir="ltr"
                required
                autoComplete="email"
                value={ownerEmail}
                onChange={(e) => setOwnerEmail(e.target.value)}
                placeholder="owner@academy.com"
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none placeholder:text-neutral-400 focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            <div>
              <label
                htmlFor="signup-password"
                className="mb-1.5 block text-xs font-medium text-neutral-700"
              >
                {isAR ? "كلمة المرور (8 أحرف على الأقل)" : "Password (8+ characters)"}
              </label>
              <input
                id="signup-password"
                data-testid="signup-password"
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                value={ownerPassword}
                onChange={(e) => setOwnerPassword(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm text-neutral-900 outline-none focus:border-emerald-600 focus:ring-2 focus:ring-emerald-600/15"
              />
            </div>

            {signupError && (
              <div
                role="alert"
                data-testid="signup-error"
                className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800"
              >
                {signupError}
              </div>
            )}

            <button
              type="submit"
              data-testid="signup-submit"
              disabled={signupMutation.isPending}
              className="flex w-full items-center justify-center rounded-lg bg-emerald-600 px-4 py-2.5 text-sm font-medium text-white transition hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
            >
              {signupMutation.isPending
                ? isAR
                  ? "جارٍ إنشاء الأكاديمية..."
                  : "Creating Academy..."
                : isAR
                  ? "إنشاء الأكاديمية والدخول للوحة"
                  : "Create Academy & Open Dashboard"}
            </button>
          </form>
        )}

        {/* Quiet footer link for Child Profile PIN sign-in */}
        <div className="border-t border-neutral-100 pt-4 text-center">
          <Link
            href={childLoginHref}
            data-testid="entry-child-login-link"
            className="text-xs font-medium text-emerald-700 hover:text-emerald-800 hover:underline"
          >
            {isAR
              ? "هل أنت طالب طفل؟ سجّل الدخول برمز PIN"
              : "Student with a PIN? Sign in here"}
          </Link>
        </div>
      </div>
    </AuthShell>
  );
}
