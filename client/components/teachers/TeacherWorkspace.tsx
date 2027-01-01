"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useAcademySlug } from "@/components/auth/useAcademySlug";
import { useSession } from "@/components/auth/useSession";
import { LiveChatPanel } from "@/components/communication/LiveChatPanel";
import { ProgressLogComposer } from "@/components/curriculum/ProgressLogComposer";
import { StudentsPanel } from "@/components/dashboard/StudentsPanel";
import { ChallengeAssignerCard } from "@/components/gamification/ChallengeAssignerCard";
import { DualScopeLibraryPanel } from "@/components/library/DualScopeLibraryPanel";
import { LiveSessionsPanel } from "@/components/teaching/LiveSessionsPanel";
import { MeetingConnectionsCard } from "@/components/teaching/MeetingConnectionsCard";
import { AppShell, type NavItem } from "@/components/ui/AppShell";
import {
  IconChat,
  IconGamepad,
  IconGroups,
  IconLibrary,
  IconStudents,
} from "@/components/ui/icons";
import { AuthRequiredCard, LoadingSkeleton } from "@/components/ui/StateBlocks";
import {
  canAccessAcademyDashboard,
  canAccessTeacherPortal,
  resolveHomeUrl,
} from "@/lib/routing";

type TeacherSection = "sessions" | "students" | "games" | "chat" | "library";

export function TeacherWorkspace() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const queryClient = useQueryClient();
  const { hostSlug } = useAcademySlug();
  const session = useSession();
  const [section, setSection] = useState<TeacherSection>("sessions");
  const [localeOverride, setLocaleOverride] = useState<"ar" | "en" | null>(null);

  const isLive = session.isAuthenticated && Boolean(session.me);
  const allowedHere = !isLive || canAccessTeacherPortal(session.me!);

  useEffect(() => {
    if (isLive && session.me && !canAccessTeacherPortal(session.me)) {
      router.replace(resolveHomeUrl(session.me, session.slug, hostSlug));
    }
  }, [isLive, session.me, session.slug, hostSlug, router]);
  const canManageGroups = session.hasPermission("groups.manage");
  const canPublishLibrary = session.hasPermission("library.publish");
  const canAssignGames = session.hasPermission("games.assign") || canManageGroups;
  const canViewAllGroups = session.hasPermission("groups.view_all");
  const canSchedule = canManageGroups || session.hasPermission("sessions.conduct");
  const canMarkAttendance = canManageGroups || session.hasPermission("sessions.attendance");
  const canLogProgress =
    session.hasPermission("logs.recitation") || canSchedule || canManageGroups;
  const canModerateAll = session.hasPermission("chat.moderate_all");

  const oauthBanner = (() => {
    if (!isLive) return null;
    const connected = searchParams.get("meeting_connected");
    if (connected) {
      return {
        kind: "ok" as const,
        text: `تم ربط حساب ${connected === "google_meet" ? "Google Meet" : "Zoom"} بنجاح.`,
      };
    }
    const oauthErr = searchParams.get("meeting_error");
    if (oauthErr) {
      const errorLabels: Record<string, string> = {
        access_denied: "تم إلغاء صلاحية الربط",
        missing_code: "لم يصل رمز التحقق",
        exchange_failed: "تعذّر إكمال تبادل التوكن",
        invalid_scope: "صلاحيات الحساب غير مكتملة",
        temporarily_unavailable: "الخدمة غير متاحة مؤقتاً",
      };
      return {
        kind: "err" as const,
        text: `لم يكتمل ربط حساب البث (${errorLabels[oauthErr] ?? "خطأ غير متوقع"}) — يمكنك المحاولة مجدداً أو إدخال رابط يدوي.`,
      };
    }
    return null;
  })();

  const lang: "ar" | "en" = localeOverride ?? session.me?.academy.default_locale ?? "ar";
  const dir: "rtl" | "ltr" = lang === "en" ? "ltr" : "rtl";

  const handleLogout = async () => {
    try {
      await session.logout();
    } catch {
      // Ignore already-expired session.
    }
    queryClient.clear();
    router.push("/login");
  };

  const navItems: NavItem<TeacherSection>[] = [
    { key: "sessions", label: lang === "en" ? "Sessions & Recitation" : "الحصص والتسميع", icon: <IconGroups /> },
    { key: "students", label: lang === "en" ? "My Students Only" : "طلبتي فقط", icon: <IconStudents /> },
    { key: "games", label: lang === "en" ? "Mini-Games" : "تحديات الألعاب", icon: <IconGamepad /> },
    { key: "chat", label: lang === "en" ? "Messages" : "المحادثات", icon: <IconChat /> },
    { key: "library", label: lang === "en" ? "Library" : "المكتبة", icon: <IconLibrary /> },
  ];

  return (
    <AppShell
      dir={dir}
      lang={lang}
      testId="teacher-workspace-root"
      academyName={session.me?.academy.name ?? "إتقان"}
      subdomain={session.me?.academy.subdomain ?? (session.slug ? `${session.slug}.etkan.com` : "app.etkan.com")}
      portalLabel={lang === "en" ? "Teacher Portal" : "بوابة المعلم"}
      navItems={navItems}
      activeKey={section}
      onSelect={setSection}
      userName={
        session.me ? `${session.me.user.first_name} ${session.me.user.last_name}` : null
      }
      userSubtitle={
        session.me
          ? lang === "en"
            ? `Active permissions: ${session.me.permissions.length}`
            : `الصلاحيات المفعّلة: ${session.me.permissions.length}`
          : null
      }
      onToggleLocale={() => setLocaleOverride(lang === "ar" ? "en" : "ar")}
      onLogout={isLive ? handleLogout : undefined}
      portalLinks={[
        ...(isLive && session.me && canAccessAcademyDashboard(session.me)
          ? [{ href: "/dashboard", label: lang === "en" ? "Academy Dashboard →" : "لوحة الأكاديمية ←" }]
          : []),
        { href: "/chat", label: lang === "en" ? "Full-Screen Chat →" : "المحادثات بملء الشاشة ←" },
      ]}
      sidebarExtra={
        isLive ? (
          <div className="rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-2.5">
            <MeetingConnectionsCard slug={session.slug} />
          </div>
        ) : null
      }
    >
      <div className="space-y-6">
        {session.isLoading || !allowedHere ? (
          <LoadingSkeleton rows={4} />
        ) : !isLive ? (
          <AuthRequiredCard
            title="سجّل الدخول إلى بوابة المعلم"
            description="بوابة المعلم تعرض حلقاتك وطلبتك المعزولين فقط وتتيح تسجيل التسميع وإسناد الألعاب التعليمية."
          />
        ) : (
          <>
            {/* Live RBAC Scope Awareness Bar */}
            <div
              data-testid="teacher-scope-bar"
              className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-neutral-200/80 bg-white px-4 py-2.5 text-xs"
            >
              <div className="flex flex-wrap items-center gap-2 text-neutral-600">
                <span className="font-medium text-neutral-900">نطاق الرؤية:</span>
                <span>
                  {canViewAllGroups
                    ? "كل حلقات الأكاديمية (بفضل دور إضافي)"
                    : "حلقاتك وطلبتك فقط (عزل كامل بين المعلمين)"}
                </span>
                <span className="text-neutral-300">|</span>
                <span className="tabular-nums">
                  الصلاحيات المفعّلة: {session.me!.permissions.length}
                </span>
              </div>
              {session.hasPermission("roles.manage") && (
                <Link
                  href="/dashboard?section=roles"
                  className="font-medium text-emerald-700 hover:underline"
                >
                  إدارة الأدوار والصلاحيات ←
                </Link>
              )}
            </div>

            {oauthBanner && (
              <div
                data-testid="meeting-oauth-banner"
                className={`rounded-lg border px-4 py-2 text-xs ${
                  oauthBanner.kind === "err"
                    ? "border-rose-200 bg-rose-50 text-rose-800"
                    : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
                }`}
              >
                {oauthBanner.text}
              </div>
            )}

            {section === "sessions" && (
              <div className="space-y-6">
                <LiveSessionsPanel
                  slug={session.slug}
                  canSchedule={canSchedule}
                  canMarkAttendance={canMarkAttendance}
                  heading="حصصي اليوم"
                  subtitle="افتح رابط الحصة، بدّل المنطقة الزمنية (DST)، وسجّل الحضور لكل طالب بشكل مستقل"
                />
                <ProgressLogComposer slug={session.slug} canLog={canLogProgress} />
              </div>
            )}

            {section === "students" && (
              <StudentsPanel
                slug={session.slug}
                heading="طلبتي فقط"
                subtitle={
                  canViewAllGroups
                    ? "تعرض جميع طلبة الأكاديمية وفق صلاحية الإشراف"
                    : "يعرض فقط الطلبة المسجلين في حلقاتك (عزل كامل عن باقي المعلمين)"
                }
              />
            )}

            {section === "games" && (
              <ChallengeAssignerCard slug={session.slug} canAssign={canAssignGames} />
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
          </>
        )}
      </div>
    </AppShell>
  );
}
