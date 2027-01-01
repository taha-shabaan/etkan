"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/components/auth/useSession";
import { LiveChatPanel } from "@/components/communication/LiveChatPanel";
import { StudentProgressFeed } from "@/components/curriculum/StudentProgressFeed";
import { LiveGamificationPanel } from "@/components/gamification/LiveGamificationPanel";
import { DualScopeLibraryPanel } from "@/components/library/DualScopeLibraryPanel";
import { AppShell, type NavItem } from "@/components/ui/AppShell";
import {
  IconBookOpen,
  IconChat,
  IconGamepad,
  IconHome,
  IconLibrary,
  IconPlus,
} from "@/components/ui/icons";
import { AuthRequiredCard, ErrorAlert, LoadingSkeleton } from "@/components/ui/StateBlocks";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";

type StudentTab = "home" | "games" | "progress" | "chat" | "library";

export function StudentWorkspace() {
  const router = useRouter();
  const queryClient = useQueryClient();
  const session = useSession();

  const [tab, setTab] = useState<StudentTab>("home");
  const [localeOverride, setLocaleOverride] = useState<"ar" | "en" | null>(null);
  const [selectedChildId, setSelectedChildId] = useState<string>("");
  const [showAddChild, setShowAddChild] = useState(false);
  const [childFirst, setChildFirst] = useState("");
  const [childLast, setChildLast] = useState("");
  const [childUser, setChildUser] = useState("");
  const [childPin, setChildPin] = useState("");
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const isLive = session.isAuthenticated && Boolean(session.me);
  const isChildSession = session.me?.user_type === "child_profile";
  const isGuardian = isLive && !isChildSession && session.hasRole("guardian");

  const childrenQuery = useQuery({
    queryKey: queryKeys.guardianChildren(session.slug),
    queryFn: () => api.listGuardianChildren(session.slug),
    enabled: isGuardian,
  });

  const liveChildren = childrenQuery.data?.children ?? [];
  const activeChild =
    liveChildren.find((c) => c.id === selectedChildId) ?? liveChildren[0] ?? null;

  const activeStudentId = isChildSession
    ? session.me!.user.id
    : isGuardian && activeChild
      ? activeChild.id
      : session.me?.user.id;

  const sessionsQuery = useQuery({
    queryKey: queryKeys.sessions(session.slug),
    queryFn: () => api.listSessions(session.slug),
    enabled: isLive && tab === "home",
  });

  const switchChildMutation = useMutation({
    mutationFn: (childId: string) => api.switchToChildProfile(childId, session.slug),
    onSuccess: (res) => {
      setSelectedChildId(res.user.id);
      queryClient.invalidateQueries({ queryKey: queryKeys.sessions(session.slug) });
      queryClient.invalidateQueries({ queryKey: queryKeys.progressLogs(session.slug, res.user.id) });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationProfile(session.slug, res.user.id) });
      queryClient.invalidateQueries({ queryKey: queryKeys.gamificationChallenges(session.slug) });
      queryClient.invalidateQueries({ queryKey: queryKeys.conversations(session.slug, "own") });
      setNotice({
        kind: "ok",
        text: `تم التبديل إلى ملف الطفل: ${res.user.first_name} ${res.user.last_name}`,
      });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر التبديل إلى ملف الطفل.",
      });
    },
  });

  const createChildMutation = useMutation({
    mutationFn: () =>
      api.createChildProfile(
        {
          first_name: childFirst.trim(),
          last_name: childLast.trim(),
          username: childUser.trim().toLowerCase(),
          pin: childPin.trim(),
          relationship: "parent",
        },
        session.slug
      ),
    onSuccess: (created) => {
      setChildFirst("");
      setChildLast("");
      setChildUser("");
      setChildPin("");
      setShowAddChild(false);
      setNotice({
        kind: "ok",
        text: `تم إنشاء ملف الطفل "${created.first_name}" (@${created.username}) بنجاح.`,
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.guardianChildren(session.slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء ملف الطفل.",
      });
    },
  });

  const handleLogout = async () => {
    try {
      await session.logout();
    } catch {
      // Ignore already-expired session.
    }
    queryClient.clear();
    router.push(isChildSession ? "/child-login" : "/login");
  };

  const activeDisplayName = (() => {
    if (!session.me) return "الطالب";
    if (isGuardian && activeChild) {
      return `${activeChild.first_name} ${activeChild.last_name}`;
    }
    return `${session.me.user.first_name} ${session.me.user.last_name}`;
  })();

  const lang: "ar" | "en" = localeOverride ?? session.me?.academy.default_locale ?? "ar";
  const dir: "rtl" | "ltr" = lang === "en" ? "ltr" : "rtl";

  const navItems: NavItem<StudentTab>[] = [
    { key: "home", label: lang === "en" ? "Home" : "الرئيسية", icon: <IconHome /> },
    { key: "games", label: lang === "en" ? "Mini-Games" : "الألعاب التعليمية", icon: <IconGamepad /> },
    { key: "progress", label: lang === "en" ? "My Progress" : "حفظي وتقدمي", icon: <IconBookOpen /> },
    { key: "chat", label: lang === "en" ? "Messages" : "المحادثات", icon: <IconChat /> },
    { key: "library", label: lang === "en" ? "Library" : "المكتبة", icon: <IconLibrary /> },
  ];

  const upcomingSessions = sessionsQuery.data?.sessions ?? [];

  return (
    <AppShell
      dir={dir}
      lang={lang}
      testId="student-workspace-root"
      academyName={session.me?.academy.name ?? "إتقان"}
      subdomain={session.me?.academy.subdomain ?? (session.slug ? `${session.slug}.etkan.com` : "app.etkan.com")}
      portalLabel={
        lang === "en"
          ? isGuardian
            ? "Guardian & Child Portal"
            : "Student Portal"
          : isGuardian
            ? "بوابة ولي الأمر والطفل"
            : "بوابة الطالب"
      }
      navItems={navItems}
      activeKey={tab}
      onSelect={setTab}
      userName={activeDisplayName}
      userSubtitle={
        isChildSession
          ? "ملف طفل محمي برمز PIN"
          : isGuardian
            ? "حساب ولي أمر (متابعة ومراقبة)"
            : "حساب طالب بالغ"
      }
      onToggleLocale={() => setLocaleOverride(lang === "ar" ? "en" : "ar")}
      onLogout={isLive ? handleLogout : undefined}
      sidebarExtra={
        isGuardian ? (
          <div className="space-y-2 rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-3 text-xs">
            <div className="flex items-center justify-between gap-2">
              <span className="font-medium text-neutral-700">ملفات الأطفال</span>
              <button
                type="button"
                data-testid="add-child-toggle"
                onClick={() => setShowAddChild((v) => !v)}
                className="inline-flex items-center gap-1 text-[11px] font-medium text-emerald-700 hover:underline cursor-pointer"
              >
                <IconPlus /> إضافة طفل
              </button>
            </div>
            {childrenQuery.isLoading ? (
              <p className="text-[11px] text-neutral-500">جارٍ تحميل ملفات الأطفال…</p>
            ) : childrenQuery.isError ? (
              <ErrorAlert
                lang={lang}
                message="تعذّر تحميل ملفات الأطفال."
                onRetry={() => childrenQuery.refetch()}
              />
            ) : liveChildren.length > 0 ? (
              <select
                data-testid="student-profile-switcher"
                disabled={switchChildMutation.isPending}
                value={activeChild?.id ?? ""}
                onChange={(e) => {
                  const nextId = e.target.value;
                  setSelectedChildId(nextId);
                  switchChildMutation.mutate(nextId);
                }}
                className="w-full rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-sm outline-none focus:border-emerald-600 disabled:opacity-60"
              >
                {liveChildren.map((ch) => (
                  <option key={ch.id} value={ch.id}>
                    {ch.first_name} {ch.last_name} {ch.username ? `(@${ch.username})` : ""}
                  </option>
                ))}
              </select>
            ) : (
              <p className="text-[11px] text-neutral-500">لا يوجد ملف طفل مربوط بعد.</p>
            )}
          </div>
        ) : null
      }
    >
      <div className="space-y-6">
        {session.isLoading ? (
          <LoadingSkeleton rows={4} />
        ) : !isLive ? (
          <AuthRequiredCard
            title="سجّل الدخول إلى بوابة الطالب وولي الأمر"
            description="يمكن لولي الأمر أو الطالب البالغ تسجيل الدخول بالبريد الإلكتروني، ويمكن للطفل الدخول مباشرة باسم المستخدم ورمز PIN."
            showChildLogin
          />
        ) : (
          <>
            {notice && (
              <div
                className={`rounded-lg border px-4 py-2 text-xs ${
                  notice.kind === "err"
                    ? "border-rose-200 bg-rose-50 text-rose-800"
                    : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
                }`}
              >
                {notice.text}
              </div>
            )}

            {showAddChild && isGuardian && (
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  createChildMutation.mutate();
                }}
                className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5 text-xs"
              >
                <div className="flex items-center justify-between">
                  <h2 className="text-sm font-semibold text-neutral-900">
                    إنشاء ملف طفل (Child Profile) بدون بريد إلكتروني
                  </h2>
                  <button
                    type="button"
                    onClick={() => setShowAddChild(false)}
                    className="text-neutral-500 hover:text-neutral-900 cursor-pointer"
                  >
                    إغلاق
                  </button>
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <input
                    required
                    value={childFirst}
                    onChange={(e) => setChildFirst(e.target.value)}
                    placeholder="الاسم الأول"
                    className="rounded-lg border border-neutral-200 px-3 py-2 text-sm"
                  />
                  <input
                    required
                    value={childLast}
                    onChange={(e) => setChildLast(e.target.value)}
                    placeholder="اسم العائلة"
                    className="rounded-lg border border-neutral-200 px-3 py-2 text-sm"
                  />
                  <input
                    required
                    dir="ltr"
                    value={childUser}
                    onChange={(e) => setChildUser(e.target.value)}
                    placeholder="username (e.g. youssef_1)"
                    className="rounded-lg border border-neutral-200 px-3 py-2 font-mono text-sm"
                  />
                  <input
                    required
                    dir="ltr"
                    inputMode="numeric"
                    minLength={4}
                    maxLength={6}
                    value={childPin}
                    onChange={(e) => setChildPin(e.target.value)}
                    placeholder="PIN (4-6 digits)"
                    className="rounded-lg border border-neutral-200 px-3 py-2 font-mono text-sm"
                  />
                </div>
                <button
                  type="submit"
                  disabled={createChildMutation.isPending}
                  className="rounded-lg bg-emerald-600 px-4 py-2 font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                >
                  {createChildMutation.isPending ? "جارٍ الإنشاء..." : "حفظ ملف الطفل"}
                </button>
              </form>
            )}

            {/* Header greeting & attribution */}
            <div className="flex flex-wrap items-center justify-between gap-3 border-b border-neutral-200/70 pb-4">
              <div>
                <h1
                  data-testid="student-active-name"
                  className="text-xl font-semibold tracking-tight text-neutral-950"
                >
                  {activeDisplayName}
                </h1>
                {(isChildSession || isGuardian) && (
                  <p
                    data-testid="student-guardian-badge"
                    className="mt-0.5 text-xs text-emerald-700"
                  >
                    {isChildSession
                      ? "ملف طفل محمي — محادثاتك وتقدمك مرئية تلقائياً لولي الأمر"
                      : "عرض ولي الأمر — متابعة فورية للتسميع والتحديات والمحادثات"}
                  </p>
                )}
              </div>
            </div>

            {tab === "home" && (
              <div className="space-y-6">
                {/* Upcoming Live Sessions */}
                <div className="space-y-3">
                  <h2 className="text-sm font-semibold text-neutral-900">الحصص القادمة</h2>
                  {sessionsQuery.isLoading ? (
                    <LoadingSkeleton rows={2} />
                  ) : sessionsQuery.isError ? (
                    <ErrorAlert
                      lang={lang}
                      message="تعذّر تحميل الحصص القادمة."
                      onRetry={() => sessionsQuery.refetch()}
                    />
                  ) : upcomingSessions.length === 0 ? (
                    <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-5 text-xs text-neutral-500">
                      لا توجد حصص مجدولة حالياً.
                    </div>
                  ) : (
                    <div className="grid gap-3 md:grid-cols-2">
                      {upcomingSessions.slice(0, 4).map((s) => (
                        <div
                          key={s.id}
                          className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-neutral-200/80 bg-white p-4 text-xs"
                        >
                          <div>
                            <p className="font-semibold text-neutral-900">
                              حصة مباشرة
                              {s.meeting_provider ? ` (${s.meeting_provider === "zoom" ? "Zoom" : "Google Meet"})` : ""}
                            </p>
                            <p className="mt-0.5 text-neutral-500 tabular-nums">
                              {s.starts_at_local || s.starts_at}
                            </p>
                          </div>
                          {s.meeting_url && /^https?:\/\//i.test(s.meeting_url) && (
                            <a
                              href={s.meeting_url}
                              target="_blank"
                              rel="noreferrer"
                              className="rounded-lg bg-emerald-600 px-3 py-1.5 font-medium text-white hover:bg-emerald-700"
                            >
                              دخول الحصة
                            </a>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                {/* Recent Progress Feed */}
                <div className="space-y-3">
                  <h2 className="text-sm font-semibold text-neutral-900">آخر سجلات التسميع والتقدم</h2>
                  <StudentProgressFeed slug={session.slug} studentId={activeStudentId} />
                </div>
              </div>
            )}

            {tab === "games" && (
              <LiveGamificationPanel slug={session.slug} studentId={activeStudentId} />
            )}

            {tab === "progress" && (
              <div className="space-y-4">
                <h2 className="text-lg font-semibold text-neutral-950">حفظي وتقدمي</h2>
                <StudentProgressFeed slug={session.slug} studentId={activeStudentId} />
              </div>
            )}

            {tab === "chat" && (
              <LiveChatPanel
                slug={session.slug}
                currentUserId={session.me!.user.id}
                canModerateAll={false}
                canPostAnnouncements={false}
              />
            )}

            {tab === "library" && (
              <DualScopeLibraryPanel slug={session.slug} canPublish={false} />
            )}
          </>
        )}
      </div>
    </AppShell>
  );
}
