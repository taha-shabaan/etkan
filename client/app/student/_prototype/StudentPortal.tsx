"use client";

import { useState } from "react";
import Link from "next/link";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSession } from "@/components/auth/useSession";
import { StudentProgressFeed } from "@/components/curriculum/StudentProgressFeed";
import { LiveGamificationPanel } from "@/components/gamification/LiveGamificationPanel";
import { DualScopeLibraryPanel } from "@/components/library/DualScopeLibraryPanel";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import {
  protoStoreActions,
  useEtkanProtoStore,
} from "@/components/prototype/etkanProtoStore";
import { PrototypePortalBar } from "@/components/prototype/PrototypePortalBar";
import {
  IconBookOpen,
  IconChat,
  IconCheck,
  IconGamepad,
  IconHome,
  IconLibrary,
  IconMic,
  IconVideo,
} from "@/app/dashboard/_prototype/icons";
import { INITIAL_AR_STATE } from "@/app/dashboard/_prototype/mock-data-ar";
import { MiniGamesPlayable } from "./MiniGamesPlayable";

type StudentTab = "home" | "games" | "progress" | "chat" | "library";

export function StudentPortal() {
  const queryClient = useQueryClient();
  const session = useSession();
  const store = useEtkanProtoStore();
  const [tab, setTab] = useState<StudentTab>("home");
  const [showAddChild, setShowAddChild] = useState(false);
  const [childFirst, setChildFirst] = useState("");
  const [childLast, setChildLast] = useState("");
  const [childUser, setChildUser] = useState("");
  const [childPin, setChildPin] = useState("");
  const [portalNotice, setPortalNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const isLiveGuardian =
    session.isAuthenticated &&
    session.me?.user_type !== "child_profile" &&
    session.hasRole("guardian");

  const childrenQuery = useQuery({
    queryKey: queryKeys.guardianChildren(session.slug),
    queryFn: () => api.listGuardianChildren(session.slug),
    enabled: isLiveGuardian,
  });

  const switchChildMutation = useMutation({
    mutationFn: (childId: string) => api.switchToChildProfile(childId, session.slug),
    onSuccess: (res) => {
      queryClient.invalidateQueries({ queryKey: queryKeys.me(session.slug) });
      setPortalNotice({
        kind: "ok",
        text: `تم التبديل إلى ملف الطفل: ${res.user.first_name} ${res.user.last_name}`,
      });
    },
    onError: (err) => {
      setPortalNotice({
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
      setPortalNotice({
        kind: "ok",
        text: `تم إنشاء ملف الطفل "${created.first_name}" (@${created.username}) بنجاح.`,
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.guardianChildren(session.slug) });
    },
    onError: (err) => {
      setPortalNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء ملف الطفل.",
      });
    },
  });

  const liveChildren = childrenQuery.data?.children ?? [];
  const activeDisplayName = session.isAuthenticated && session.me
    ? `${session.me.user.first_name} ${session.me.user.last_name}`
    : null;

  const student =
    store.students.find((s) => s.id === store.activeStudentId) ?? store.students[0];

  // Library automatically filters out "للمدرسين فقط" items for students!
  const studentLibrary = INITIAL_AR_STATE.library.filter(
    (item) => item.audience === "الجميع"
  );

  const nav: { key: StudentTab; label: string; icon: React.ReactNode }[] = [
    { key: "home", label: "الرئيسية", icon: <IconHome /> },
    { key: "games", label: "الألعاب التعليمية", icon: <IconGamepad /> },
    { key: "progress", label: "حفظي وتقدمي", icon: <IconBookOpen /> },
    { key: "chat", label: "المحادثات", icon: <IconChat /> },
    { key: "library", label: "المكتبة", icon: <IconLibrary /> },
  ];

  const handleGameWin = (tpl: "sequence" | "match" | "quiz", xp: number) => {
    const matchChallenge = student.assignedChallenges.find(
      (c) => c.template === tpl && !c.completed
    );
    protoStoreActions.completeChallenge(
      student.id,
      matchChallenge?.id ?? `free_${tpl}`,
      xp
    );
  };

  return (
    <div className="flex min-h-screen bg-[#FAFAFA] text-neutral-900">
      {/* Winning Variant A Calm RTL Sidebar */}
      <aside className="sticky top-0 flex h-screen w-56 shrink-0 flex-col justify-between border-e border-neutral-200/80 bg-white px-3 py-4">
        <div>
          <div className="flex items-center gap-2.5 px-2 pb-4">
            <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-600 text-xs font-bold text-white">
              إ
            </div>
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold text-neutral-900">
                أكاديمية النور
              </p>
              <p className="truncate text-[11px] text-emerald-700 font-medium">
                بوابة الطالب
              </p>
            </div>
          </div>

          <nav className="mt-1 space-y-0.5">
            {nav.map((item) => {
              const active = tab === item.key;
              const pendingGames = student.assignedChallenges.filter(
                (c) => !c.completed
              ).length;
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => setTab(item.key)}
                  className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-[13px] transition cursor-pointer ${
                    active
                      ? "bg-neutral-100 font-medium text-neutral-950"
                      : "text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900"
                  }`}
                >
                  <span className="flex items-center gap-2.5">
                    <span className={active ? "text-emerald-700" : "text-neutral-400"}>
                      {item.icon}
                    </span>
                    {item.label}
                  </span>
                  {item.key === "games" && pendingGames > 0 && (
                    <span className="rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] font-medium text-white">
                      {pendingGames}
                    </span>
                  )}
                </button>
              );
            })}
          </nav>

          {/* Compact XP / Streak Summary */}
          <div className="mt-5 rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-3 text-xs space-y-1.5">
            <div className="flex items-center justify-between">
              <span className="text-neutral-500">المستوى {student.level}</span>
              <span className="font-semibold text-emerald-700">{student.xp} XP</span>
            </div>
            <div className="h-1.5 rounded-full bg-neutral-200">
              <div
                className="h-1.5 rounded-full bg-emerald-600 transition-all"
                style={{ width: `${Math.min(100, (student.xp % 500) / 5)}%` }}
              />
            </div>
            <p className="text-[11px] text-neutral-500">
              🔥 التزام {student.streakDays} يوم متواصل
            </p>
          </div>
        </div>

        {/* Child Profile / Adult Student Switcher */}
        <div className="border-t border-neutral-100 px-2 pt-3 space-y-2">
          <div>
            <p
              data-testid="student-active-name"
              className="text-xs font-medium text-neutral-900"
            >
              {activeDisplayName ?? student.name}
            </p>
            <p className="text-[11px] text-neutral-400">
              {session.isAuthenticated
                ? session.me?.user.is_child
                  ? `ملف طفل · @${session.me.user.username ?? ""}`
                  : session.me?.user.email ?? ""
                : student.ageLabel}
            </p>
            {((session.isAuthenticated && session.me?.user.is_child) ||
              (!session.isAuthenticated && student.isChild)) && (
              <p
                data-testid="student-guardian-badge"
                className="mt-0.5 text-[10px] text-emerald-700"
              >
                {session.isAuthenticated
                  ? "مرتبط بحساب ولي الأمر"
                  : `ولي الأمر: ${student.guardianName}`}
              </p>
            )}
          </div>
          {isLiveGuardian ? (
            <div className="space-y-1.5">
              {liveChildren.length > 0 && (
                <select
                  data-testid="student-profile-switcher"
                  defaultValue=""
                  onChange={(e) => {
                    if (e.target.value) switchChildMutation.mutate(e.target.value);
                  }}
                  className="w-full rounded-md border border-neutral-200 bg-neutral-50 px-2 py-1 text-[11px] text-neutral-600"
                >
                  <option value="">التبديل لملف طفل...</option>
                  {liveChildren.map((ch) => (
                    <option key={ch.id} value={ch.id}>
                      {ch.first_name} {ch.last_name} (@{ch.username})
                    </option>
                  ))}
                </select>
              )}
              <button
                type="button"
                onClick={() => setShowAddChild((v) => !v)}
                className="w-full rounded-md border border-emerald-200 bg-emerald-50/70 px-2 py-1 text-[11px] font-medium text-emerald-800 hover:bg-emerald-100/70 cursor-pointer"
              >
                + إضافة ملف طفل
              </button>
            </div>
          ) : !session.isAuthenticated ? (
            <select
              data-testid="student-profile-switcher"
              value={student.id}
              onChange={(e) => protoStoreActions.setActiveStudent(e.target.value)}
              className="w-full rounded-md border border-neutral-200 bg-neutral-50 px-2 py-1 text-[11px] text-neutral-600"
            >
              {store.students.map((s) => (
                <option key={s.id} value={s.id}>
                  تبديل البروفايل: {s.name}
                </option>
              ))}
            </select>
          ) : null}
          {session.isAuthenticated && (
            <button
              type="button"
              onClick={() => session.logout()}
              className="w-full rounded-md border border-neutral-200 px-2 py-1 text-[11px] text-neutral-600 hover:bg-neutral-50 cursor-pointer"
            >
              تسجيل الخروج
            </button>
          )}
        </div>
      </aside>

      {/* Main Student Canvas */}
      <main className="flex-1 px-8 py-8 pb-28">
        <div className="mx-auto max-w-4xl space-y-6">
          {!session.isAuthenticated && (
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-neutral-200/80 bg-white px-4 py-2.5 text-xs text-neutral-600">
              <span>وضع المعاينة المحلية</span>
              <div className="flex items-center gap-3">
                <Link href="/login" className="font-medium text-emerald-700 hover:underline">
                  دخول ولي الأمر / الطالب
                </Link>
                <Link href="/child-login" className="font-medium text-emerald-700 hover:underline">
                  دخول الطفل (PIN)
                </Link>
              </div>
            </div>
          )}

          {portalNotice && (
            <div
              className={`rounded-lg border px-4 py-2 text-xs ${
                portalNotice.kind === "ok"
                  ? "border-emerald-200 bg-emerald-50/70 text-emerald-900"
                  : "border-red-200 bg-red-50 text-red-800"
              }`}
            >
              {portalNotice.text}
            </div>
          )}

          {isLiveGuardian && showAddChild && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createChildMutation.mutate();
              }}
              className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5"
            >
              <h2 className="text-sm font-semibold text-neutral-900">
                إنشاء ملف طفل بدون بريد إلكتروني
              </h2>
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
                <input
                  type="text"
                  required
                  placeholder="الاسم الأول"
                  value={childFirst}
                  onChange={(e) => setChildFirst(e.target.value)}
                  className="rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-emerald-600"
                />
                <input
                  type="text"
                  required
                  placeholder="اسم العائلة"
                  value={childLast}
                  onChange={(e) => setChildLast(e.target.value)}
                  className="rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-emerald-600"
                />
                <input
                  type="text"
                  dir="ltr"
                  required
                  placeholder="username"
                  value={childUser}
                  onChange={(e) => setChildUser(e.target.value)}
                  className="rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-emerald-600"
                />
                <input
                  type="password"
                  inputMode="numeric"
                  required
                  minLength={4}
                  maxLength={6}
                  placeholder="PIN (4-6 digits)"
                  value={childPin}
                  onChange={(e) => setChildPin(e.target.value.replace(/\D/g, "").slice(0, 6))}
                  className="tabular-nums rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-emerald-600"
                />
              </div>
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setShowAddChild(false)}
                  className="rounded-lg border border-neutral-200 px-3 py-1.5 text-xs text-neutral-600 cursor-pointer"
                >
                  إلغاء
                </button>
                <button
                  type="submit"
                  disabled={createChildMutation.isPending}
                  className="rounded-lg bg-emerald-600 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 cursor-pointer"
                >
                  {createChildMutation.isPending ? "جارٍ الإنشاء..." : "حفظ ملف الطفل"}
                </button>
              </div>
            </form>
          )}
          {store.lastEvent && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50/70 px-4 py-2 text-xs text-emerald-900">
              {store.lastEvent}
            </div>
          )}

          {/* TAB 1: Student Home */}
          {tab === "home" && (
            <div className="space-y-7">
              <div className="flex flex-wrap items-end justify-between gap-4 border-b border-neutral-200/70 pb-5">
                <div>
                  <h1 className="text-2xl font-semibold tracking-tight text-neutral-950">
                    أهلاً يا {student.name.split(" ")[0]}
                  </h1>
                  <p className="mt-1 text-xs text-neutral-500">
                    {student.loginHint}
                  </p>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {student.badges.map((b) => (
                    <span
                      key={b}
                      className="rounded-full border border-emerald-200/70 bg-emerald-50/60 px-2.5 py-1 text-[11px] font-medium text-emerald-800"
                    >
                      ★ {b}
                    </span>
                  ))}
                </div>
              </div>

              {/* Next Live Session Card */}
              <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-emerald-200/80 bg-white px-6 py-5">
                <div className="space-y-1">
                  <div className="flex items-center gap-2 text-xs font-medium text-emerald-700">
                    {student.nextSession.isLive && (
                      <span className="h-2 w-2 rounded-full bg-emerald-500" />
                    )}
                    {student.nextSession.isLive ? "حلقتك شغالة الآن" : "حلقتك القادمة"}
                  </div>
                  <h2 className="text-base font-semibold text-neutral-950">
                    {student.nextSession.groupName}
                  </h2>
                  <p className="text-xs text-neutral-500">
                    {student.nextSession.teacher} · {student.nextSession.timeLabel}
                  </p>
                </div>
                <a
                  href={student.nextSession.meetingUrl}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700"
                >
                  <IconVideo /> دخول الحلقة ({student.nextSession.provider})
                </a>
              </div>

              {/* Assigned Mini-Game Challenges + Hifz Progress */}
              <div className="grid gap-5 md:grid-cols-2">
                {/* Quran 3-Part Hifz Card */}
                <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-3">
                  <div className="flex items-center justify-between">
                    <h3 className="text-sm font-semibold text-neutral-900">
                      ورد الحفظ الحالي ({student.hifzSummary.currentSurah})
                    </h3>
                    <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                      {student.hifzSummary.lastRating}
                    </span>
                  </div>
                  <div className="space-y-1.5 text-xs text-neutral-600">
                    <p>
                      <strong className="text-neutral-900">الجديد:</strong>{" "}
                      {student.hifzSummary.sabaq}
                    </p>
                    <p>
                      <strong className="text-neutral-900">مراجعة قريبة:</strong>{" "}
                      {student.hifzSummary.sabaqi}
                    </p>
                    <p>
                      <strong className="text-neutral-900">مراجعة بعيدة:</strong>{" "}
                      {student.hifzSummary.manzil}
                    </p>
                  </div>
                  <p className="rounded-lg bg-[#FAFAFA] p-3 text-xs text-neutral-600">
                    ملاحظة المدرس: «{student.hifzSummary.teacherNote}»
                  </p>
                </div>

                {/* Challenges Card */}
                <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-3">
                  <div className="flex items-center justify-between">
                    <h3 className="text-sm font-semibold text-neutral-900">
                      تحديات الألعاب المطلوبة
                    </h3>
                    <button
                      type="button"
                      onClick={() => setTab("games")}
                      className="text-xs font-medium text-emerald-700 hover:underline cursor-pointer"
                    >
                      العب الآن ←
                    </button>
                  </div>
                  <div className="divide-y divide-neutral-100">
                    {student.assignedChallenges.slice(0, 3).map((ch) => (
                      <div
                        key={ch.id}
                        className="flex items-center justify-between py-2.5 text-xs"
                      >
                        <span
                          className={
                            ch.completed
                              ? "text-neutral-400 line-through"
                              : "font-medium text-neutral-800"
                          }
                        >
                          {ch.title}
                        </span>
                        {ch.completed ? (
                          <span className="inline-flex items-center gap-1 text-emerald-700">
                            <IconCheck /> تم
                          </span>
                        ) : (
                          <button
                            type="button"
                            onClick={() => setTab("games")}
                            className="rounded-md bg-neutral-100 px-2 py-1 text-[11px] font-medium text-neutral-700 hover:bg-neutral-200 cursor-pointer"
                          >
                            +{ch.xpReward} XP
                          </button>
                        )}
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              {/* Opt-in Privacy Leaderboard */}
              <div className="rounded-xl border border-neutral-200/80 bg-white p-5">
                <div className="flex flex-wrap items-center justify-between gap-2 pb-3">
                  <h3 className="text-sm font-semibold text-neutral-900">
                    لوحة الشرف في الحلقة (اختيارية لخصوصية الأطفال)
                  </h3>
                  <button
                    type="button"
                    onClick={() => protoStoreActions.toggleLeaderboardOptIn()}
                    className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
                  >
                    {store.leaderboardOptIn
                      ? "إظهار باسمي الحقيقي (اضغط للتبديل لاسم مستعار)"
                      : "مخفي / اسم مستعار (اضغط للإظهار)"}
                  </button>
                </div>
                <div className="grid gap-2 sm:grid-cols-3 text-xs">
                  {[
                    { rank: "١", name: "حمزة نبيل", xp: 1480 },
                    {
                      rank: "٢",
                      name: store.leaderboardOptIn ? student.name : "بطل القرآن #٢",
                      xp: student.xp,
                      me: true,
                    },
                    { rank: "٣", name: "زيد إبراهيم", xp: 1090 },
                  ].map((row) => (
                    <div
                      key={row.rank}
                      className={`flex items-center justify-between rounded-lg border px-3.5 py-2.5 ${
                        row.me
                          ? "border-emerald-300 bg-emerald-50/40 font-semibold"
                          : "border-neutral-100 bg-[#FAFAFA]"
                      }`}
                    >
                      <span>
                        {row.rank}. {row.name}
                      </span>
                      <span className="font-mono text-emerald-700">{row.xp} XP</span>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          )}

          {/* TAB 2: Playable Mini-Games */}
          {tab === "games" && (
            <div className="space-y-5">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">
                  الألعاب التعليمية (القرآن والعربية)
                </h1>
                <p className="mt-0.5 text-sm text-neutral-500">
                  ٣ قوالب تفاعلية خفيفة يمكنك لعبها الآن كواجب من المدرس أو تدريب حر لكسب XP
                </p>
              </div>
              {session.isAuthenticated ? (
                <LiveGamificationPanel
                  slug={session.slug}
                  studentId={
                    session.me?.user_type === "child_profile"
                      ? session.me.user.id
                      : undefined
                  }
                />
              ) : (
                <MiniGamesPlayable onWin={handleGameWin} />
              )}
            </div>
          )}

          {/* TAB 3: Progress */}
          {tab === "progress" && (
            <div className="space-y-5">
              <h1 className="text-xl font-semibold text-neutral-950">حفظي وتقدمي</h1>
              {session.isAuthenticated ? (
                <StudentProgressFeed
                  slug={session.slug}
                  studentId={
                    session.me?.user_type === "child_profile"
                      ? session.me.user.id
                      : undefined
                  }
                />
              ) : (
                <div className="grid gap-4 md:grid-cols-2">
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-2 text-xs">
                    <p className="text-sm font-semibold text-emerald-900">
                      مسار القرآن الكريم
                    </p>
                    <p>السورة الحالية: {student.hifzSummary.currentSurah}</p>
                    <p>الجديد: {student.hifzSummary.sabaq}</p>
                    <p>المراجعة القريبة: {student.hifzSummary.sabaqi}</p>
                    <p>المراجعة البعيدة: {student.hifzSummary.manzil}</p>
                  </div>
                  <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-2 text-xs">
                    <p className="text-sm font-semibold text-sky-900">
                      مسار اللغة العربية
                    </p>
                    <p>الوحدة الحالية: {student.arabicSummary.currentUnit}</p>
                    <p>
                      المفردات المتقنة: {student.arabicSummary.masteredWords} من{" "}
                      {student.arabicSummary.totalWords} كلمة
                    </p>
                  </div>
                </div>
              )}
            </div>
          )}

          {/* TAB 4: Child-Safe Chat */}
          {tab === "chat" && (
            <div className="space-y-4">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">
                  محادثة المدرس والحلقة
                </h1>
                <p className="text-sm text-neutral-500">
                  {student.isChild
                    ? `محادثاتك مرئية تلقائياً لولي أمرك (${student.guardianName}) لضمان الأمان — بدون شات خاص بين الطلبة`
                    : "تواصل مع مدرسك وأرسل تسجيلات التلاوة الصوتية"}
                </p>
              </div>
              <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-3 text-xs">
                <div className="rounded-xl bg-[#FAFAFA] p-3.5 text-neutral-700">
                  <strong>أ. سلمى عادل:</strong> ما شاء الله يا {student.name.split(" ")[0]}!
                  تلاوة رائعة اليوم، جرب لعبة ترتيب آيات سورة الملك قبل الحلقة القادمة.
                </div>
                <div className="flex items-center gap-2 pt-2">
                  <input
                    placeholder="أرسل سؤالاً للمدرس..."
                    className="flex-1 rounded-lg border border-neutral-200 px-3 py-2 text-xs"
                  />
                  <button
                    type="button"
                    className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-2 text-neutral-700 hover:bg-neutral-50 cursor-pointer"
                  >
                    <IconMic /> تسجيل تلاوة
                  </button>
                </div>
              </div>
            </div>
          )}

          {/* TAB 5: Student Library (auto-hides Teachers-Only articles) */}
          {tab === "library" && session.isAuthenticated && (
            <DualScopeLibraryPanel slug={session.slug} canPublish={false} />
          )}

          {tab === "library" && !session.isAuthenticated && (
            <div className="space-y-4">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">مكتبة الطالب</h1>
                <p className="text-sm text-neutral-500">
                  الكتب والمقالات المخصصة للطلبة فقط (تُخفى مقالات «للمدرسين فقط» تلقائياً)
                </p>
              </div>
              <div className="grid gap-3 sm:grid-cols-2">
                {studentLibrary.map((item) => (
                  <div
                    key={item.id}
                    className="rounded-xl border border-neutral-200/80 bg-white p-5 text-xs"
                  >
                    <span className="rounded bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-700">
                      {item.kind} · {item.scope}
                    </span>
                    <h3 className="mt-2.5 text-sm font-semibold text-neutral-900">
                      {item.title}
                    </h3>
                    <p className="mt-1 text-neutral-500">
                      {item.author} · {item.pagesOrTime}
                    </p>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </main>

      <PrototypePortalBar />
    </div>
  );
}
