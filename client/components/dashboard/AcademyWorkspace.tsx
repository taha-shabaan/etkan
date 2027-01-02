"use client";

import { useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useAcademySlug } from "@/components/auth/useAcademySlug";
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
import { api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { canAccessAcademyDashboard, resolveHomeUrl } from "@/lib/routing";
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
    switchLang: "English (LTR)",
    statStudents: "الطلبة النشطون",
    statTeachers: "المعلمون",
    statGroups: "الحلقات",
    statSessions: "الحصص المجدولة",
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
    switchLang: "العربية (RTL)",
    statStudents: "Active Students",
    statTeachers: "Teachers",
    statGroups: "ClassGroups",
    statSessions: "Scheduled Sessions",
  },
} as const;

export function AcademyWorkspace() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const searchParams = useSearchParams();
  const { hostSlug } = useAcademySlug();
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

  const currentAcademyQuery = useQuery({
    queryKey: queryKeys.academyCurrent(session.slug),
    queryFn: () => api.getCurrentAcademy(session.slug),
    enabled: Boolean(session.slug),
    retry: false,
  });

  const isLive = session.isAuthenticated && Boolean(session.me);
  const allowedHere = !isLive || canAccessAcademyDashboard(session.me!);

  useEffect(() => {
    if (isLive && session.me && !canAccessAcademyDashboard(session.me)) {
      router.replace(resolveHomeUrl(session.me, session.slug, hostSlug));
    }
  }, [isLive, session.me, session.slug, hostSlug, router]);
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
    session.me?.academy.name ??
    currentAcademyQuery.data?.academy.name ??
    "أكاديمية إتقان";
  const subdomain =
    session.me?.academy.subdomain ??
    currentAcademyQuery.data?.academy.subdomain ??
    (session.slug ? `${session.slug}.etkan.com` : "app.etkan.com");

  const locale: "ar" | "en" =
    localeOverride ??
    session.me?.academy.default_locale ??
    currentAcademyQuery.data?.request_locale ??
    "ar";
  const dir: "rtl" | "ltr" = locale === "en" ? "ltr" : "rtl";
  const t = LABELS[locale];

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
        { href: "/chat", label: locale === "en" ? "Full-Screen Chat →" : "المحادثات بملء الشاشة ←" },
      ]}
    >
      <div className="space-y-6">
        {session.isLoading || !allowedHere ? (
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

            {section === "students" && (
              <StudentsPanel
                slug={session.slug}
                canInviteStudents={canInviteStudents || canManageRoles}
                canManageGroups={canManageGroups}
                allowSelfRegistration={session.me?.academy.allow_self_registration ?? true}
              />
            )}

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
