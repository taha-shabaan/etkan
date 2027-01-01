"use client";

import { useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/components/auth/useSession";
import { LiveChatPanel } from "@/components/communication/LiveChatPanel";
import { DualScopeLibraryPanel } from "@/components/library/DualScopeLibraryPanel";
import { LiveSessionsPanel } from "@/components/teaching/LiveSessionsPanel";
import { AppShell, type NavItem } from "@/components/ui/AppShell";
import {
  IconChat,
  IconGroups,
  IconHome,
  IconLibrary,
  IconShield,
  IconStudents,
  IconTeachers,
  IconWallet,
} from "@/components/ui/icons";
import { AuthRequiredCard, EmptyState, ErrorAlert, LoadingSkeleton } from "@/components/ui/StateBlocks";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { RESERVED_SUBDOMAIN_SLUGS } from "@/lib/subdomain";
import { RolesPanel } from "./RolesPanel";
import { StudentsPanel } from "./StudentsPanel";
import { TeachersPanel } from "./TeachersPanel";

type NavSection =
  | "home"
  | "groups"
  | "students"
  | "teachers"
  | "chat"
  | "library"
  | "roles"
  | "tuition";

const VALID_SECTIONS: NavSection[] = [
  "home",
  "groups",
  "students",
  "teachers",
  "chat",
  "library",
  "roles",
  "tuition",
];

const LABELS = {
  ar: {
    portal: "مساحة إدارة الأكاديمية",
    home: "الرئيسية",
    groups: "الحلقات",
    students: "الطلبة",
    teachers: "المعلمون",
    chat: "المحادثات",
    library: "المكتبة",
    roles: "الأدوار والصلاحيات",
    tuition: "سجل المصاريف",
    newAcademy: "+ تسجيل أكاديمية",
    switchLang: "English (LTR)",
    statStudents: "الطلبة النشطون",
    statTeachers: "المعلمون",
    statGroups: "الحلقات",
    statSessions: "الحصص المجدولة",
    modalTitle: "تسجيل أكاديمية جديدة",
    modalName: "اسم الأكاديمية",
    modalSlug: "النطاق الفرعي (Subdomain)",
    modalLocale: "اللغة الافتراضية",
    modalSubmit: "إنشاء الأكاديمية",
    modalCancel: "إلغاء",
  },
  en: {
    portal: "Academy Dashboard",
    home: "Home",
    groups: "ClassGroups",
    students: "Students",
    teachers: "Teachers",
    chat: "Messages",
    library: "Library",
    roles: "Roles & Permissions",
    tuition: "Tuition Ledger",
    newAcademy: "+ Register Academy",
    switchLang: "العربية (RTL)",
    statStudents: "Active Students",
    statTeachers: "Teachers",
    statGroups: "ClassGroups",
    statSessions: "Scheduled Sessions",
    modalTitle: "Register New Academy",
    modalName: "Academy Name",
    modalSlug: "Subdomain Slug",
    modalLocale: "Default Locale",
    modalSubmit: "Create Academy",
    modalCancel: "Cancel",
  },
} as const;

export function AcademyWorkspace() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const searchParams = useSearchParams();
  const session = useSession();

  const rawSection = searchParams.get("section") as NavSection | null;
  const section: NavSection =
    rawSection && VALID_SECTIONS.includes(rawSection) ? rawSection : "home";

  const handleSelectSection = (next: NavSection) => {
    const params = new URLSearchParams(searchParams.toString());
    if (next === "home") {
      params.delete("section");
    } else {
      params.set("section", next);
    }
    const qs = params.toString();
    router.replace(qs ? `/dashboard?${qs}` : "/dashboard", { scroll: false });
  };
  const [localeOverride, setLocaleOverride] = useState<"ar" | "en" | null>(() => {
    const q = searchParams.get("lang");
    return q === "en" || q === "ar" ? q : null;
  });
  const [academyOverride, setAcademyOverride] = useState<{
    name: string;
    subdomain: string;
    locale: "ar" | "en";
  } | null>(null);

  const [showRegister, setShowRegister] = useState(false);
  const [regName, setRegName] = useState("");
  const [regSlug, setRegSlug] = useState("");
  const [regLocale, setRegLocale] = useState<"ar" | "en">("ar");
  const [regError, setRegError] = useState<string | null>(null);
  const [regSaving, setRegSaving] = useState(false);

  const currentAcademyQuery = useQuery({
    queryKey: queryKeys.academyCurrent(session.slug),
    queryFn: () => api.getCurrentAcademy(session.slug),
    enabled: Boolean(session.slug),
    retry: false,
  });

  const isLive = session.isAuthenticated && Boolean(session.me);
  const canManageRoles = session.hasPermission("roles.manage");
  const canManageTeachers = session.hasPermission("teachers.manage");
  const canManageGroups = session.hasPermission("groups.manage");
  const canInviteStudents = session.hasPermission("students.invite");
  const canViewStudents =
    session.hasPermission("students.view_own") ||
    session.hasPermission("students.view_all") ||
    canManageGroups;
  const canSchedule = canManageGroups || session.hasPermission("sessions.conduct");
  const canMarkAttendance = canManageGroups || session.hasPermission("sessions.attendance");
  const canPublishLibrary = session.hasPermission("library.publish");
  const canModerateAll = session.hasPermission("chat.moderate_all");

  const studentsSummary = useQuery({
    queryKey: queryKeys.students(session.slug),
    queryFn: () => api.listStudents(session.slug),
    enabled: isLive && section === "home" && canViewStudents,
  });
  const teachersSummary = useQuery({
    queryKey: queryKeys.teachers(session.slug),
    queryFn: () => api.listTeachers(session.slug),
    enabled: isLive && section === "home" && canManageTeachers,
  });
  const groupsSummary = useQuery({
    queryKey: queryKeys.classGroups(session.slug),
    queryFn: () => api.listClassGroups(session.slug),
    enabled: isLive && section === "home",
  });
  const sessionsSummary = useQuery({
    queryKey: queryKeys.sessions(session.slug),
    queryFn: () => api.listSessions(session.slug),
    enabled: isLive && section === "home",
  });

  const academyName =
    academyOverride?.name ??
    session.me?.academy.name ??
    currentAcademyQuery.data?.academy.name ??
    "أكاديمية إتقان";
  const subdomain =
    academyOverride?.subdomain ??
    session.me?.academy.subdomain ??
    currentAcademyQuery.data?.academy.subdomain ??
    (session.slug ? `${session.slug}.etkan.com` : "app.etkan.com");

  const locale: "ar" | "en" =
    localeOverride ??
    academyOverride?.locale ??
    session.me?.academy.default_locale ??
    currentAcademyQuery.data?.request_locale ??
    "ar";
  const dir: "rtl" | "ltr" = locale === "en" ? "ltr" : "rtl";
  const t = LABELS[locale];

  const handleRegisterSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setRegError(null);
    const name = regName.trim();
    const slug = regSlug.trim().toLowerCase();
    if (!name) {
      setRegError(locale === "en" ? "Academy name is required" : "اسم الأكاديمية مطلوب");
      return;
    }
    if (!/^[a-z0-9](?:[a-z0-9-]{1,46}[a-z0-9])$/.test(slug)) {
      setRegError(
        locale === "en"
          ? "Subdomain must be 3–48 lowercase letters, digits, or hyphens"
          : "النطاق الفرعي يجب أن يتكون من 3 إلى 48 حرفًا إنجليزيًا صغيرًا أو رقمًا"
      );
      return;
    }
    if (RESERVED_SUBDOMAIN_SLUGS.has(slug)) {
      setRegError(
        locale === "en" ? "This subdomain is reserved" : "هذا النطاق محجوز للنظام"
      );
      return;
    }

    setRegSaving(true);
    try {
      const created = await api.registerAcademy({
        name,
        slug,
        default_locale: regLocale,
      });
      setAcademyOverride({
        name: created.name,
        subdomain: created.subdomain,
        locale: created.default_locale,
      });
      setLocaleOverride(created.default_locale);
      setShowRegister(false);
      setRegName("");
      setRegSlug("");
    } catch (err) {
      setRegError(
        err instanceof ApiError
          ? err.message
          : locale === "en"
            ? "Could not register academy"
            : "تعذّر تسجيل الأكاديمية حالياً"
      );
    } finally {
      setRegSaving(false);
    }
  };

  const handleLogout = async () => {
    try {
      await session.logout();
    } catch {
      // Clear local cache even if session already expired.
    }
    queryClient.clear();
    router.push("/login");
  };

  const navItems: NavItem<NavSection>[] = [
    { key: "home", label: t.home, icon: <IconHome /> },
    { key: "groups", label: t.groups, icon: <IconGroups /> },
    { key: "students", label: t.students, icon: <IconStudents /> },
    { key: "teachers", label: t.teachers, icon: <IconTeachers /> },
    { key: "chat", label: t.chat, icon: <IconChat /> },
    { key: "library", label: t.library, icon: <IconLibrary /> },
    { key: "roles", label: t.roles, icon: <IconShield /> },
    { key: "tuition", label: t.tuition, icon: <IconWallet /> },
  ];

  return (
    <AppShell
      dir={dir}
      lang={locale}
      testId="academy-workspace-root"
      academyName={academyName}
      subdomain={subdomain}
      portalLabel={t.portal}
      navItems={navItems}
      activeKey={section}
      onSelect={handleSelectSection}
      userName={
        session.me ? `${session.me.user.first_name} ${session.me.user.last_name}` : null
      }
      userSubtitle={session.me?.roles.join(" · ") ?? null}
      onToggleLocale={() => setLocaleOverride(locale === "ar" ? "en" : "ar")}
      localeLabel={t.switchLang}
      onLogout={isLive ? handleLogout : undefined}
      portalLinks={[
        { href: "/teachers", label: locale === "en" ? "Teacher Portal →" : "بوابة المعلم ←" },
        { href: "/student", label: locale === "en" ? "Student & Guardian →" : "بوابة الطالب وولي الأمر ←" },
      ]}
      headerActions={
        <button
          type="button"
          data-testid="open-register-academy"
          onClick={() => setShowRegister((v) => !v)}
          className="rounded-lg bg-emerald-600 px-3.5 py-1.5 text-xs font-medium text-white transition hover:bg-emerald-700 cursor-pointer"
        >
          {t.newAcademy}
        </button>
      }
    >
      <div className="space-y-6">
        {/* Inline Academy Registration Panel */}
        {showRegister && (
          <form
            onSubmit={handleRegisterSubmit}
            className="rounded-xl border border-neutral-200 bg-white p-5 space-y-4"
          >
            <div className="flex items-center justify-between">
              <h2 className="text-sm font-semibold text-neutral-950">{t.modalTitle}</h2>
              <button
                type="button"
                onClick={() => setShowRegister(false)}
                className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
              >
                {t.modalCancel}
              </button>
            </div>
            {regError && (
              <div className="rounded-lg border border-rose-200 bg-rose-50 px-3 py-2 text-xs text-rose-800">
                {regError}
              </div>
            )}
            <div className="grid gap-3 md:grid-cols-3">
              <label className="space-y-1 text-xs">
                <span className="font-medium text-neutral-700">{t.modalName}</span>
                <input
                  data-testid="register-academy-name"
                  value={regName}
                  onChange={(e) => setRegName(e.target.value)}
                  placeholder="أكاديمية النور"
                  className="w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
                  required
                />
              </label>
              <label className="space-y-1 text-xs">
                <span className="font-medium text-neutral-700">{t.modalSlug}</span>
                <input
                  data-testid="register-academy-slug"
                  dir="ltr"
                  value={regSlug}
                  onChange={(e) => setRegSlug(e.target.value)}
                  placeholder="alnoor"
                  className="w-full rounded-lg border border-neutral-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
                  required
                />
              </label>
              <label className="space-y-1 text-xs">
                <span className="font-medium text-neutral-700">{t.modalLocale}</span>
                <select
                  data-testid="register-academy-locale"
                  value={regLocale}
                  onChange={(e) => setRegLocale(e.target.value as "ar" | "en")}
                  className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
                >
                  <option value="ar">العربية (RTL)</option>
                  <option value="en">English (LTR)</option>
                </select>
              </label>
            </div>
            <div className="flex justify-end gap-2">
              <button
                type="submit"
                data-testid="register-academy-submit"
                disabled={regSaving}
                className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
              >
                {regSaving ? "..." : t.modalSubmit}
              </button>
            </div>
          </form>
        )}

        {session.isLoading ? (
          <LoadingSkeleton rows={4} />
        ) : !isLive ? (
          <AuthRequiredCard
            title={
              locale === "en"
                ? `Sign in to ${academyName}`
                : `سجّل الدخول إلى ${academyName}`
            }
            description={
              locale === "en"
                ? "Your Academy dashboard is protected by tenant-isolated HttpOnly sessions."
                : "لوحة الأكاديمية محمية بجلسة آمنة ومعزولة بالكامل — سجّل دخولك لإدارة الحلقات والمعلمين والأدوار."
            }
            showChildLogin
            lang={locale}
          />
        ) : (
          <>
            {section === "home" && (
              <div className="space-y-6">
                <div>
                  <h1 className="text-xl font-semibold tracking-tight text-neutral-950">
                    {locale === "en"
                      ? `Welcome, ${session.me!.user.first_name}`
                      : `أهلاً، ${session.me!.user.first_name}`}
                  </h1>
                  <p className="mt-1 text-xs text-neutral-500">
                    {academyName} · {subdomain}
                  </p>
                </div>

                {(studentsSummary.isError ||
                  teachersSummary.isError ||
                  groupsSummary.isError ||
                  sessionsSummary.isError) && (
                  <ErrorAlert
                    lang={locale}
                    message={
                      locale === "en"
                        ? "Some Academy summary metrics could not be loaded."
                        : "تعذّر تحميل بعض ملخصات الأكاديمية."
                    }
                    onRetry={() => {
                      studentsSummary.refetch();
                      teachersSummary.refetch();
                      groupsSummary.refetch();
                      sessionsSummary.refetch();
                    }}
                  />
                )}

                <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
                    <p className="text-xs text-neutral-500">{t.statStudents}</p>
                    <p className="tabular-nums mt-1.5 text-2xl font-semibold text-neutral-950">
                      {!canViewStudents
                        ? "—"
                        : studentsSummary.isLoading
                          ? "…"
                          : (studentsSummary.data?.students.length ?? 0)}
                    </p>
                  </div>
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
                    <p className="text-xs text-neutral-500">{t.statTeachers}</p>
                    <p className="tabular-nums mt-1.5 text-2xl font-semibold text-neutral-950">
                      {!canManageTeachers
                        ? "—"
                        : teachersSummary.isLoading
                          ? "…"
                          : (teachersSummary.data?.teachers.length ?? 0)}
                    </p>
                  </div>
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
                    <p className="text-xs text-neutral-500">{t.statGroups}</p>
                    <p className="tabular-nums mt-1.5 text-2xl font-semibold text-neutral-950">
                      {groupsSummary.isLoading ? "…" : (groupsSummary.data?.class_groups.length ?? 0)}
                    </p>
                  </div>
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-4">
                    <p className="text-xs text-neutral-500">{t.statSessions}</p>
                    <p className="tabular-nums mt-1.5 text-2xl font-semibold text-emerald-700">
                      {sessionsSummary.isLoading ? "…" : (sessionsSummary.data?.sessions.length ?? 0)}
                    </p>
                  </div>
                </div>

                <LiveSessionsPanel
                  slug={session.slug}
                  canSchedule={canSchedule}
                  canMarkAttendance={canMarkAttendance}
                  heading={locale === "en" ? "Live Sessions" : "الحصص المجدولة"}
                  subtitle={
                    locale === "en"
                      ? "Schedule ClassGroup sessions and mark per-student attendance."
                      : "جدولة حصص الحلقات المباشرة وتسجيل الحضور لكل طالب بشكل مستقل."
                  }
                />
              </div>
            )}

            {section === "groups" && (
              <LiveSessionsPanel
                slug={session.slug}
                canSchedule={canSchedule}
                canMarkAttendance={canMarkAttendance}
                heading={locale === "en" ? "ClassGroups & Live Sessions" : "الحلقات والحصص المباشرة"}
              />
            )}

            {section === "students" && <StudentsPanel slug={session.slug} />}

            {section === "teachers" && (
              <TeachersPanel
                slug={session.slug}
                canManageTeachers={canManageTeachers}
                canManageGroups={canManageGroups}
                canInviteStudents={canInviteStudents}
              />
            )}

            {section === "chat" && (
              <LiveChatPanel
                slug={session.slug}
                currentUserId={session.me!.user.id}
                canModerateAll={canModerateAll}
                canPostAnnouncements={canModerateAll || canManageGroups || canSchedule}
              />
            )}

            {section === "library" && (
              <DualScopeLibraryPanel slug={session.slug} canPublish={canPublishLibrary} />
            )}

            {section === "roles" &&
              (canManageRoles ? (
                <RolesPanel slug={session.slug} />
              ) : (
                <EmptyState
                  title={
                    locale === "en"
                      ? "Role Management Permission Required"
                      : "يتطلب صلاحية إدارة الأدوار"
                  }
                  description={
                    locale === "en"
                      ? "Your account does not hold roles.manage. Contact the Academy Owner to update permissions."
                      : "لا يمتلك حسابك صلاحية roles.manage. تواصل مع مالك الأكاديمية لتعديل الصلاحيات."
                  }
                />
              ))}

            {section === "tuition" && (
              <EmptyState
                title={
                  locale === "en"
                    ? "Tuition Ledger & Session Packs"
                    : "سجل المصاريف وباقات الحصص (Tuition Ledger)"
                }
                description={
                  locale === "en"
                    ? "Manual tuition ledger entries and automatic session pack decrements will be connected in Ticket 11 with zero placeholder numbers."
                    : "سيتم ربط سجل المصاريف اليدوي وخصم باقات الحصص التلقائي في تذكرة 11 القادمة بدون أي أرقام تقديرية."
                }
              />
            )}
          </>
        )}
      </div>
    </AppShell>
  );
}
