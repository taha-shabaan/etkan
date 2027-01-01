"use client";

import { useState, useSyncExternalStore } from "react";
import Link from "next/link";
import { useSession } from "@/components/auth/useSession";
import { ProgressLogComposer } from "@/components/curriculum/ProgressLogComposer";
import { ChallengeAssignerCard } from "@/components/gamification/ChallengeAssignerCard";
import { DualScopeLibraryPanel } from "@/components/library/DualScopeLibraryPanel";
import { LiveSessionsPanel } from "@/components/teaching/LiveSessionsPanel";
import { MeetingConnectionsCard } from "@/components/teaching/MeetingConnectionsCard";
import {
  getMemberEffectivePermissions,
  protoStoreActions,
  useEtkanProtoStore,
} from "@/components/prototype/etkanProtoStore";
import { PrototypePortalBar } from "@/components/prototype/PrototypePortalBar";
import {
  IconChat,
  IconCheck,
  IconGamepad,
  IconGroups,
  IconLibrary,
  IconLock,
  IconMic,
  IconPlus,
  IconStudents,
  IconVideo,
} from "@/app/dashboard/_prototype/icons";
import { INITIAL_AR_STATE } from "@/app/dashboard/_prototype/mock-data-ar";

type TeacherSection = "sessions" | "students" | "games" | "chat" | "library";

export function TeacherPortal() {
  const session = useSession();
  const store = useEtkanProtoStore();
  const [section, setSection] = useState<TeacherSection>("sessions");
  const [selectedSessionId, setSelectedSessionId] = useState(
    store.teacherSessions[0]?.id ?? ""
  );
  const [zoomConnected, setZoomConnected] = useState(true);
  const [meetConnected, setMeetConnected] = useState(false);

  const member =
    store.members.find((m) => m.id === store.activeTeacherMemberId) ??
    store.members[1];
  const memberRoles = store.roles.filter((r) => member.roleIds.includes(r.id));
  const perms = getMemberEffectivePermissions(store, member.id);

  const isLive = session.isAuthenticated && Boolean(session.me);
  const canManageGroups = isLive
    ? session.hasPermission("groups.manage")
    : perms.has("groups.manage");
  const canPublishLibrary = isLive
    ? session.hasPermission("library.publish")
    : perms.has("library.publish");
  const canAssignGames = isLive
    ? session.hasPermission("games.assign")
    : perms.has("games.assign");
  const canViewAllGroups = isLive
    ? session.hasPermission("groups.view_all")
    : perms.has("groups.view_all");
  const canScheduleLive =
    session.hasPermission("groups.manage") ||
    session.hasPermission("sessions.conduct");
  const canMarkAttendanceLive =
    session.hasPermission("groups.manage") ||
    session.hasPermission("sessions.attendance");
  const activePermsCount = isLive ? (session.me?.permissions.length ?? 0) : perms.size;

  const activeSession =
    store.teacherSessions.find((s) => s.id === selectedSessionId) ??
    store.teacherSessions[0];

  const [quranDraft, setQuranDraft] = useState(activeSession?.quranLog);
  const [arabicDraft, setArabicDraft] = useState(activeSession?.arabicLog);
  const [customGameTitle, setCustomGameTitle] = useState(
    "ترتيب آيات سورة الملك ١–٥"
  );
  const [customGameTpl, setCustomGameTpl] = useState<"sequence" | "match" | "quiz">(
    "sequence"
  );
  const [customGameSubj, setCustomGameSubj] = useState<"quran" | "arabic">("quran");
  const [localToast, setLocalToast] = useState<string | null>(null);
  const searchQuery = useSyncExternalStore(
    () => () => {},
    () => window.location.search,
    () => ""
  );
  const oauthBanner = (() => {
    if (!isLive || !searchQuery) return null;
    const params = new URLSearchParams(searchQuery);
    const connected = params.get("meeting_connected");
    if (connected) {
      return {
        kind: "ok" as const,
        text: `تم ربط حساب ${connected === "google_meet" ? "Google Meet" : "Zoom"} بنجاح.`,
      };
    }
    const oauthErr = params.get("meeting_error");
    if (oauthErr) {
      const errorLabels: Record<string, string> = {
        access_denied: "تم إلغاء صلاحية الربط",
        missing_code: "لم يصل رمز التحقق",
        exchange_failed: "تعذّر إكمال تبادل التوكن",
        invalid_scope: "صلاحيات الحساب غير مكتملة",
        temporarily_unavailable: "الخدمة غير متاحة مؤقتاً",
      };
      const label = errorLabels[oauthErr] ?? "خطأ غير متوقع";
      return {
        kind: "err" as const,
        text: `لم يكتمل ربط حساب البث (${label}) — يمكنك المحاولة مجدداً أو إدخال رابط يدوي.`,
      };
    }
    return null;
  })();

  const selectSession = (id: string) => {
    setSelectedSessionId(id);
    const next = store.teacherSessions.find((s) => s.id === id);
    if (next?.quranLog) setQuranDraft(next.quranLog);
    if (next?.arabicLog) setArabicDraft(next.arabicLog);
  };

  const teacherNav: { key: TeacherSection; label: string; icon: React.ReactNode }[] = [
    { key: "sessions", label: "حصصي اليوم", icon: <IconGroups /> },
    { key: "students", label: "طلبتي", icon: <IconStudents /> },
    { key: "games", label: "تحديات الألعاب", icon: <IconGamepad /> },
    { key: "chat", label: "المحادثات", icon: <IconChat /> },
    { key: "library", label: "المكتبة", icon: <IconLibrary /> },
  ];

  const myStudents = store.teacherSessions.flatMap((s) =>
    s.attendees.map((a) => ({
      ...a,
      groupName: s.groupName,
      subject: s.subject,
    }))
  );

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
              <span className="truncate text-sm font-semibold text-neutral-900">
                {isLive ? session.me!.academy.name : "أكاديمية النور"}
              </span>
              <p className="truncate text-[11px] text-emerald-700 font-medium">
                بوابة المدرس
              </p>
            </div>
          </div>

          <nav className="mt-1 space-y-0.5">
            {teacherNav.map((item) => {
              const active = section === item.key;
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => setSection(item.key)}
                  className={`flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] transition cursor-pointer ${
                    active
                      ? "bg-neutral-100 font-medium text-neutral-950"
                      : "text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900"
                  }`}
                >
                  <span className={active ? "text-emerald-700" : "text-neutral-400"}>
                    {item.icon}
                  </span>
                  {item.label}
                </button>
              );
            })}
          </nav>

          {/* OAuth Integration Mini-Card (live per-teacher API when authenticated, demo toggle otherwise) */}
          {isLive ? (
            <MeetingConnectionsCard slug={session.slug} />
          ) : (
            <div className="mt-5 rounded-xl border border-neutral-200/80 bg-[#FAFAFA] p-3 text-[11px]">
              <p className="font-semibold text-neutral-700">ربط حسابات البث (OAuth)</p>
              <div className="mt-2 space-y-1.5">
                <button
                  type="button"
                  onClick={() => setZoomConnected((v) => !v)}
                  className="flex w-full items-center justify-between rounded-md bg-white px-2 py-1.5 border border-neutral-200/70 cursor-pointer"
                >
                  <span>Zoom</span>
                  <span className={zoomConnected ? "text-emerald-700 font-medium" : "text-neutral-400"}>
                    {zoomConnected ? "متصل ✓" : "ربط"}
                  </span>
                </button>
                <button
                  type="button"
                  onClick={() => setMeetConnected((v) => !v)}
                  className="flex w-full items-center justify-between rounded-md bg-white px-2 py-1.5 border border-neutral-200/70 cursor-pointer"
                >
                  <span>Google Meet</span>
                  <span className={meetConnected ? "text-emerald-700 font-medium" : "text-neutral-400"}>
                    {meetConnected ? "متصل ✓" : "ربط"}
                  </span>
                </button>
              </div>
            </div>
          )}
        </div>

        {/* Active Teacher Profile (real session when authenticated, RBAC preview switcher otherwise) */}
        <div className="border-t border-neutral-100 px-2 pt-3 space-y-2">
          <div>
            <p className="text-xs font-medium text-neutral-900">
              {isLive
                ? `${session.me!.user.first_name} ${session.me!.user.last_name}`.trim() ||
                  session.me!.user.email ||
                  "مدرس الأكاديمية"
                : member.name}
            </p>
            <div className="mt-1 flex flex-wrap gap-1">
              {isLive
                ? session.me!.roles.map((r) => (
                    <span
                      key={r}
                      className="rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700"
                    >
                      {r}
                    </span>
                  ))
                : memberRoles.map((r) => (
                    <span
                      key={r.id}
                      className="rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700"
                    >
                      {r.name}
                    </span>
                  ))}
            </div>
          </div>
          {!isLive && (
            <select
              value={member.id}
              onChange={(e) => protoStoreActions.setActiveTeacherPreview(e.target.value)}
              className="w-full rounded-md border border-neutral-200 bg-neutral-50 px-2 py-1 text-[11px] text-neutral-600"
              title="بدّل العضو لتجربة صلاحيات الأدوار"
            >
              {store.members.map((m) => (
                <option key={m.id} value={m.id}>
                  معاينة كـ: {m.name}
                </option>
              ))}
            </select>
          )}
        </div>
      </aside>

      {/* Main Teacher Canvas */}
      <main className="flex-1 px-8 py-8 pb-28">
        <div className="mx-auto max-w-4xl space-y-6">
          {/* Live RBAC Awareness Bar */}
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-neutral-200/80 bg-white px-4 py-2.5 text-xs">
            <div className="flex flex-wrap items-center gap-2 text-neutral-600">
              <span className="font-medium text-neutral-900">نطاق الرؤية:</span>
              <span>
                {canViewAllGroups
                  ? "كل حلقات الأكاديمية (بفضل دور إضافي)"
                  : "حلقاتك وطلبتك فقط (عزل كامل بين المدرسين)"}
              </span>
              <span className="text-neutral-300">|</span>
              <span>الصلاحيات المفعّلة: {activePermsCount}</span>
            </div>
            <Link
              href="/dashboard?section=roles"
              className="font-medium text-emerald-700 hover:underline"
            >
              عدّل صلاحيات هذا الدور ←
            </Link>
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

          {(store.lastEvent || localToast) && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50/70 px-4 py-2 text-xs text-emerald-900">
              {localToast ?? store.lastEvent}
            </div>
          )}

          {/* SECTION 1: Live Sessions + Attendance (real API when authenticated, demo prototype otherwise) */}
          {section === "sessions" && isLive && (
            <div className="space-y-6">
              <LiveSessionsPanel
                slug={session.slug}
                canSchedule={canScheduleLive}
                canMarkAttendance={canMarkAttendanceLive}
                heading="حصصي اليوم"
                subtitle="افتح رابط الحصة، بدّل المنطقة الزمنية (DST)، وسجّل الحضور لكل طالب بشكل مستقل"
              />
              <ProgressLogComposer
                slug={session.slug}
                canLog={
                  session.hasPermission("logs.recitation") ||
                  session.hasPermission("sessions.conduct") ||
                  session.hasPermission("groups.manage")
                }
              />
            </div>
          )}

          {section === "sessions" && !isLive && (
            <div className="space-y-6">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h1 className="text-xl font-semibold tracking-tight text-neutral-950">
                    حصصي اليوم
                  </h1>
                  <p className="mt-0.5 text-sm text-neutral-500">
                    افتح رابط الحلقة، سجّل الحضور لكل طالب، ووثّق التسميع أو تقدم اللغة العربية
                  </p>
                </div>

                {canManageGroups ? (
                  <button
                    type="button"
                    onClick={() =>
                      setLocalToast("متاح لك إنشاء حلقة جديدة بفضل صلاحية groups.manage")
                    }
                    className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-neutral-800 cursor-pointer"
                  >
                    <IconPlus /> حلقة جديدة
                  </button>
                ) : (
                  <span
                    title="يتطلب صلاحية groups.manage من صفحة الأدوار"
                    className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-neutral-100 px-3 py-2 text-xs text-neutral-400"
                  >
                    <IconLock /> إنشاء الحلقات (مغلق بالدور)
                  </span>
                )}
              </div>

              {/* Session Selector Strip */}
              <div className="grid gap-3 sm:grid-cols-2">
                {store.teacherSessions.map((sess) => {
                  const selected = sess.id === activeSession.id;
                  return (
                    <button
                      key={sess.id}
                      type="button"
                      onClick={() => selectSession(sess.id)}
                      className={`rounded-xl border p-4 text-start transition cursor-pointer ${
                        selected
                          ? "border-neutral-900 bg-white shadow-xs"
                          : "border-neutral-200/80 bg-white/70 hover:border-neutral-300"
                      }`}
                    >
                      <div className="flex items-center justify-between text-xs">
                        <span className="font-medium text-neutral-500">
                          {sess.timeLabel}
                        </span>
                        <span
                          className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                            sess.subject === "quran"
                              ? "bg-emerald-50 text-emerald-700"
                              : "bg-sky-50 text-sky-700"
                          }`}
                        >
                          {sess.subject === "quran" ? "القرآن" : "العربية"}
                        </span>
                      </div>
                      <p className="mt-2 font-semibold text-neutral-950">
                        {sess.groupName}
                      </p>
                      <p className="mt-0.5 text-xs text-neutral-400">
                        {sess.attendees.length}/{sess.capacity} طلاب · {sess.studentTimeLabel}
                      </p>
                    </button>
                  );
                })}
              </div>

              {/* Active Session Card */}
              {activeSession && (
                <div className="space-y-6 rounded-2xl border border-neutral-200/80 bg-white p-6">
                  <div className="flex flex-wrap items-center justify-between gap-4 border-b border-neutral-100 pb-4">
                    <div>
                      <div className="flex items-center gap-2">
                        <h2 className="text-base font-semibold text-neutral-950">
                          {activeSession.groupName}
                        </h2>
                        {activeSession.isLive && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                            <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                            مباشر الآن
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 text-xs text-neutral-400">
                        {activeSession.timeLabel} · {activeSession.studentTimeLabel}
                      </p>
                    </div>
                    <a
                      href={activeSession.meetingUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700"
                    >
                      <IconVideo /> دخول عبر {activeSession.provider}
                    </a>
                  </div>

                  {/* Per-Student Attendance */}
                  <div>
                    <h3 className="text-xs font-semibold text-neutral-500">
                      حضور الطلبة (غياب طالب لا يلغي الحلقة للباقين)
                    </h3>
                    <div className="mt-2.5 divide-y divide-neutral-100 rounded-xl border border-neutral-200/70">
                      {activeSession.attendees.map((att) => (
                        <div
                          key={att.studentId}
                          className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-xs"
                        >
                          <div>
                            <span className="font-medium text-neutral-900">
                              {att.name}
                            </span>
                            {att.isChild && (
                              <span className="ms-2 text-neutral-400">
                                ولي الأمر: {att.guardian}
                              </span>
                            )}
                            {typeof att.packLeft === "number" && (
                              <span className="ms-2 rounded bg-amber-50 px-1.5 py-0.5 text-[10px] text-amber-800">
                                متبقي {att.packLeft} حصص بالباقة
                              </span>
                            )}
                          </div>
                          <div className="flex gap-1">
                            {(["حاضر", "بعذر", "غائب"] as const).map((st) => (
                              <button
                                key={st}
                                type="button"
                                onClick={() => {
                                  setLocalToast(null);
                                  protoStoreActions.updateAttendance(
                                    activeSession.id,
                                    att.studentId,
                                    st
                                  );
                                }}
                                className={`rounded-md px-2.5 py-1 text-[11px] font-medium transition cursor-pointer ${
                                  att.status === st
                                    ? st === "حاضر"
                                      ? "bg-emerald-600 text-white"
                                      : st === "بعذر"
                                        ? "bg-amber-100 text-amber-900"
                                        : "bg-rose-100 text-rose-800"
                                    : "bg-neutral-100 text-neutral-600 hover:bg-neutral-200"
                                }`}
                              >
                                {st}
                              </button>
                            ))}
                          </div>
                        </div>
                      ))}
                    </div>
                  </div>

                  {/* Subject Extension Panel: Quran 3-Part Log */}
                  {activeSession.subject === "quran" && quranDraft && (
                    <div className="rounded-xl border border-emerald-200/70 bg-emerald-50/30 p-5 space-y-4">
                      <div className="flex items-center justify-between">
                        <h3 className="text-sm font-semibold text-emerald-950">
                          سجل الحفظ والتلاوة الثلاثي (إضافة القرآن)
                        </h3>
                        {activeSession.quranLog?.savedAt && (
                          <span className="inline-flex items-center gap-1 text-xs text-emerald-700">
                            <IconCheck /> محفوظ {activeSession.quranLog.savedAt}
                          </span>
                        )}
                      </div>
                      <div className="grid gap-3 sm:grid-cols-3">
                        <label className="text-xs text-neutral-600">
                          الجديد (Sabaq)
                          <input
                            value={quranDraft.sabaq}
                            onChange={(e) =>
                              setQuranDraft({ ...quranDraft, sabaq: e.target.value })
                            }
                            className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                          />
                        </label>
                        <label className="text-xs text-neutral-600">
                          مراجعة قريبة (Sabaqi)
                          <input
                            value={quranDraft.sabaqi}
                            onChange={(e) =>
                              setQuranDraft({ ...quranDraft, sabaqi: e.target.value })
                            }
                            className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                          />
                        </label>
                        <label className="text-xs text-neutral-600">
                          مراجعة بعيدة (Manzil)
                          <input
                            value={quranDraft.manzil}
                            onChange={(e) =>
                              setQuranDraft({ ...quranDraft, manzil: e.target.value })
                            }
                            className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                          />
                        </label>
                      </div>
                      <div className="grid gap-3 sm:grid-cols-3">
                        <label className="text-xs text-neutral-600">
                          التقييم
                          <select
                            value={quranDraft.rating}
                            onChange={(e) =>
                              setQuranDraft({
                                ...quranDraft,
                                rating: e.target.value as
                                  | "ممتاز"
                                  | "جيد جداً"
                                  | "يحتاج مراجعة",
                              })
                            }
                            className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                          >
                            <option value="ممتاز">ممتاز</option>
                            <option value="جيد جداً">جيد جداً</option>
                            <option value="يحتاج مراجعة">يحتاج مراجعة</option>
                          </select>
                        </label>
                        <label className="text-xs text-neutral-600 sm:col-span-2">
                          ملاحظات التجويد والتلاوة (تظهر فوراً للطالب وولي الأمر)
                          <input
                            value={quranDraft.tajweedNote}
                            onChange={(e) =>
                              setQuranDraft({
                                ...quranDraft,
                                tajweedNote: e.target.value,
                              })
                            }
                            className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                          />
                        </label>
                      </div>
                      <div className="flex justify-end">
                        <button
                          type="button"
                          onClick={() => {
                            setLocalToast(null);
                            protoStoreActions.saveQuranLog(activeSession.id, quranDraft);
                          }}
                          className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 cursor-pointer"
                        >
                          حفظ وإرسال لصفحة الطالب
                        </button>
                      </div>
                    </div>
                  )}

                  {/* Subject Extension Panel: Arabic 4-Skill Progress */}
                  {activeSession.subject === "arabic" && arabicDraft && (
                    <div className="rounded-xl border border-sky-200/70 bg-sky-50/30 p-5 space-y-4">
                      <div className="flex items-center justify-between">
                        <div>
                          <h3 className="text-sm font-semibold text-sky-950">
                            تقييم المهارات الأربع (إضافة اللغة العربية)
                          </h3>
                          <p className="text-xs text-neutral-500">
                            {arabicDraft.unit} · مجموعة المفردات: {arabicDraft.deck}
                          </p>
                        </div>
                        {activeSession.arabicLog?.savedAt && (
                          <span className="text-xs text-sky-700">
                            محفوظ {activeSession.arabicLog.savedAt}
                          </span>
                        )}
                      </div>
                      <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                        {(
                          [
                            ["reading", "القراءة"],
                            ["listening", "الاستماع"],
                            ["speaking", "التحدث"],
                            ["writing", "الكتابة"],
                          ] as const
                        ).map(([field, label]) => (
                          <label key={field} className="text-xs text-neutral-600">
                            {label} (%)
                            <input
                              type="number"
                              min={0}
                              max={100}
                              value={arabicDraft[field]}
                              onChange={(e) =>
                                setArabicDraft({
                                  ...arabicDraft,
                                  [field]: Number(e.target.value),
                                })
                              }
                              className="mt-1 w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900"
                            />
                          </label>
                        ))}
                      </div>
                      <div className="flex justify-end">
                        <button
                          type="button"
                          onClick={() => {
                            setLocalToast(null);
                            protoStoreActions.saveArabicLog(activeSession.id, arabicDraft);
                          }}
                          className="rounded-lg bg-sky-700 px-4 py-2 text-xs font-medium text-white hover:bg-sky-800 cursor-pointer"
                        >
                          حفظ تقييم اللغة العربية
                        </button>
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>
          )}

          {/* SECTION 2: Isolated Teacher Students */}
          {section === "students" && (
            <div className="space-y-4">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">طلبتي فقط</h1>
                <p className="text-sm text-neutral-500">
                  المدرس يرى فقط الطلبة المسجلين في حلقاته (عزل كامل عن باقي مدرسي الأكاديمية)
                </p>
              </div>
              <div className="divide-y divide-neutral-100 rounded-xl border border-neutral-200/80 bg-white">
                {myStudents.map((st) => (
                  <div
                    key={st.studentId}
                    className="flex items-center justify-between px-5 py-3.5 text-xs"
                  >
                    <div>
                      <p className="text-sm font-medium text-neutral-900">{st.name}</p>
                      <p className="text-neutral-400">
                        {st.groupName}
                        {st.isChild ? ` · ولي الأمر: ${st.guardian}` : " · طالب بالغ"}
                      </p>
                    </div>
                    <span
                      className={`rounded-full px-2.5 py-0.5 font-medium ${
                        st.subject === "quran"
                          ? "bg-emerald-50 text-emerald-700"
                          : "bg-sky-50 text-sky-700"
                      }`}
                    >
                      {st.subject === "quran" ? "القرآن" : "العربية"}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* SECTION 3: Assign Mini-Game Challenge */}
          {section === "games" && isLive && (
            <ChallengeAssignerCard slug={session.slug} canAssign={canAssignGames} />
          )}

          {section === "games" && !isLive && (
            <div className="space-y-5">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">
                  إرسال تحديات ألعاب كواجب
                </h1>
                <p className="text-sm text-neutral-500">
                  اختر قالباً من القوالب الثلاثة القابلة لإعادة الاستخدام — وسيظهر فوراً في بوابة الطالب
                </p>
              </div>

              <div className="rounded-xl border border-neutral-200/80 bg-white p-5 space-y-4">
                <div className="grid gap-3 sm:grid-cols-3">
                  <label className="text-xs text-neutral-600 sm:col-span-2">
                    عنوان التحدي
                    <input
                      value={customGameTitle}
                      onChange={(e) => setCustomGameTitle(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs"
                    />
                  </label>
                  <label className="text-xs text-neutral-600">
                    المادة
                    <select
                      value={customGameSubj}
                      onChange={(e) =>
                        setCustomGameSubj(e.target.value as "quran" | "arabic")
                      }
                      className="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs"
                    >
                      <option value="quran">القرآن</option>
                      <option value="arabic">اللغة العربية</option>
                    </select>
                  </label>
                </div>

                <div className="grid gap-2 sm:grid-cols-3 text-xs">
                  {(
                    [
                      ["sequence", "ترتيب (Sequence Builder)", "ترتيب آيات أو جملة عربية"],
                      ["match", "توصيل (Match & Pair)", "حكم تجويد ↔ مثال أو كلمة ↔ معنى"],
                      ["quiz", "اختبار سريع (Quiz)", "أكمل الآية أو اختر التشكيل"],
                    ] as const
                  ).map(([key, title, sub]) => (
                    <button
                      key={key}
                      type="button"
                      onClick={() => setCustomGameTpl(key)}
                      className={`rounded-xl border p-3 text-start transition cursor-pointer ${
                        customGameTpl === key
                          ? "border-emerald-600 bg-emerald-50/50"
                          : "border-neutral-200 hover:border-neutral-300"
                      }`}
                    >
                      <p className="font-semibold text-neutral-900">{title}</p>
                      <p className="mt-0.5 text-[11px] text-neutral-500">{sub}</p>
                    </button>
                  ))}
                </div>

                <div className="flex items-center justify-between pt-2">
                  <Link
                    href="/student"
                    className="text-xs font-medium text-emerald-700 hover:underline"
                  >
                    جرّب التحديات في بوابة الطالب ←
                  </Link>
                  <button
                    type="button"
                    disabled={!canAssignGames}
                    onClick={() => {
                      setLocalToast(null);
                      protoStoreActions.assignGameChallenge(
                        customGameTitle,
                        customGameTpl,
                        customGameSubj
                      );
                    }}
                    className="rounded-lg bg-neutral-900 px-4 py-2 text-xs font-medium text-white hover:bg-neutral-800 disabled:opacity-40 cursor-pointer"
                  >
                    إرسال للطلبة الآن
                  </button>
                </div>
              </div>
            </div>
          )}

          {/* SECTION 4: Teacher Chat */}
          {section === "chat" && (
            <div className="space-y-4">
              <div>
                <h1 className="text-xl font-semibold text-neutral-950">محادثاتي</h1>
                <p className="text-sm text-neutral-500">
                  رسائل نصية وفويس نوت مع طلبتك وأولياء أمورهم فقط
                </p>
              </div>
              <div className="divide-y divide-neutral-100 rounded-xl border border-neutral-200/80 bg-white">
                {INITIAL_AR_STATE.chats.map((c) => (
                  <div
                    key={c.id}
                    className="flex items-center justify-between px-5 py-4 text-xs"
                  >
                    <div>
                      <p className="text-sm font-medium text-neutral-900">{c.title}</p>
                      <p className="mt-0.5 text-neutral-500">{c.lastMessage}</p>
                    </div>
                    <button
                      type="button"
                      onClick={() =>
                        setLocalToast(`تم إرسال ملاحظة صوتية سريعة إلى «${c.title}»`)
                      }
                      className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 px-3 py-1.5 text-neutral-700 hover:bg-neutral-50 cursor-pointer"
                    >
                      <IconMic /> رد صوتي
                    </button>
                  </div>
                ))}
              </div>
            </div>
          )}

          {/* SECTION 5: Library (Publish gated by library.publish permission!) */}
          {section === "library" && isLive && (
            <DualScopeLibraryPanel slug={session.slug} canPublish={canPublishLibrary} />
          )}

          {section === "library" && !isLive && (
            <div className="space-y-4">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <h1 className="text-xl font-semibold text-neutral-950">
                    مكتبة الكتب والمقالات
                  </h1>
                  <p className="text-sm text-neutral-500">
                    تشمل المقالات التربوية المخصصة «للمدرسين فقط»
                  </p>
                </div>
                {canPublishLibrary ? (
                  <button
                    type="button"
                    onClick={() =>
                      setLocalToast(
                        "متاح لك رفع كتاب PDF أو مقال جديد بفضل صلاحية library.publish!"
                      )
                    }
                    className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white cursor-pointer"
                  >
                    <IconPlus /> رفع كتاب أو مقال
                  </button>
                ) : (
                  <span className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-neutral-100 px-3 py-2 text-xs text-neutral-400">
                    <IconLock /> النشر في المكتبة (يتطلب صلاحية library.publish)
                  </span>
                )}
              </div>

              <div className="grid gap-3 sm:grid-cols-2">
                {INITIAL_AR_STATE.library.map((item) => (
                  <div
                    key={item.id}
                    className="rounded-xl border border-neutral-200/80 bg-white p-4 text-xs"
                  >
                    <div className="flex items-center gap-2 text-[11px] text-neutral-400">
                      <span className="rounded bg-neutral-100 px-2 py-0.5 text-neutral-700">
                        {item.kind}
                      </span>
                      <span>{item.scope}</span>
                      {item.audience === "للمدرسين فقط" && (
                        <span className="rounded bg-amber-50 px-2 py-0.5 text-amber-700">
                          للمدرسين فقط
                        </span>
                      )}
                    </div>
                    <p className="mt-2 text-sm font-semibold text-neutral-900">
                      {item.title}
                    </p>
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
