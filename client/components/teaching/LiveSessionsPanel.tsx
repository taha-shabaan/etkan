"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  type AttendanceStatus,
  type ClassGroupView,
  type SessionDetailView,
  type SessionStatus,
  type SessionView,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { IconPlus, IconVideo } from "@/app/dashboard/_prototype/icons";

const COMMON_TIMEZONES = [
  { value: "Africa/Cairo", label: "القاهرة (Africa/Cairo)" },
  { value: "Asia/Riyadh", label: "الرياض (Asia/Riyadh)" },
  { value: "Asia/Dubai", label: "دبي (Asia/Dubai)" },
  { value: "Europe/London", label: "لندن (Europe/London)" },
  { value: "America/New_York", label: "نيويورك (America/New_York)" },
  { value: "UTC", label: "UTC" },
] as const;

const SESSION_STATUS_META: Record<
  SessionStatus,
  { label: string; className: string; dot?: boolean }
> = {
  scheduled: {
    label: "مجدولة",
    className: "bg-neutral-100 text-neutral-700 border-neutral-200/70",
  },
  live: {
    label: "مباشر الآن",
    className: "bg-emerald-50 text-emerald-700 border-emerald-200/70",
    dot: true,
  },
  completed: {
    label: "مكتملة",
    className: "bg-sky-50 text-sky-700 border-sky-200/70",
  },
  cancelled: {
    label: "ملغاة",
    className: "bg-rose-50 text-rose-700 border-rose-200/70",
  },
};

const ATTENDANCE_OPTIONS: {
  value: "present" | "excused" | "absent";
  label: string;
  activeClass: string;
}[] = [
  { value: "present", label: "حاضر", activeClass: "bg-emerald-600 text-white" },
  { value: "excused", label: "بعذر", activeClass: "bg-amber-100 text-amber-900" },
  { value: "absent", label: "غائب", activeClass: "bg-rose-100 text-rose-800" },
];

const ATTENDANCE_LABEL: Record<AttendanceStatus, string> = {
  scheduled: "بانتظار التسجيل",
  present: "حاضر",
  excused: "بعذر",
  absent: "غائب",
  cancelled: "ملغى",
};

function formatShortInstant(iso: string): string {
  const m = iso.match(/^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/);
  return m ? `${m[1]} · ${m[2]}` : iso;
}

function isSafeMeetingUrl(url: string | undefined): url is string {
  if (!url) return false;
  return /^https?:\/\//i.test(url.trim());
}

function toUTCISOString(localDateTimeValue: string): string | null {
  if (!localDateTimeValue.trim()) return null;
  const parsed = new Date(localDateTimeValue);
  if (Number.isNaN(parsed.getTime())) return null;
  return parsed.toISOString().replace(/\.\d{3}Z$/, "Z");
}

function defaultSlotLocalInputs(): { start: string; end: string } {
  const base = new Date();
  base.setMinutes(0, 0, 0);
  base.setHours(base.getHours() + 1);
  const end = new Date(base.getTime() + 60 * 60 * 1000);
  const fmt = (d: Date) => {
    const pad = (n: number) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
  };
  return { start: fmt(base), end: fmt(end) };
}

function describeTeachingError(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.status === 502) {
      return "تعذّر إنشاء رابط الاجتماع تلقائياً من المزوّد — يمكنك إدخال رابط يدوي للمتابعة.";
    }
    if (err.status === 503) {
      return "مزوّد الاجتماعات غير مفعّل بعد على الخادم — أدخل رابط يدوي أو اختر يدوياً.";
    }
    if (err.status === 409) {
      if (err.message.includes("provider is not connected")) {
        return "حساب البث المطلوب غير مربوط بعد — اربطه من الشريط الجانبي أو أدخل رابط يدوي.";
      }
      if (err.message.includes("teacher")) {
        return "تعارض في جدول المدرس: توجد حصة أخرى في نفس الوقت (409 Conflict).";
      }
      if (err.message.includes("student")) {
        return "تعارض في جدول أحد الطلبة: الطالب مسجّل في حصة متداخلة أخرى (409 Conflict).";
      }
      if (err.message.includes("cancelled")) {
        return "لا يمكن تعديل الحضور لحصة ملغاة.";
      }
      if (err.message.includes("completed") || err.message.includes("closed")) {
        return "لا يمكن تعديل الحصة بعد إغلاقها.";
      }
      if (err.message.includes("transition")) {
        return "انتقال حالة الحصة غير مسموح به حالياً.";
      }
      return `تعارض في البيانات: ${err.message}`;
    }
    return err.message;
  }
  return "تعذّر إتمام العملية، حاول مرة أخرى.";
}

export function LiveSessionsPanel({
  slug,
  canSchedule,
  canMarkAttendance,
  heading = "الحصص المباشرة والقادمة",
  subtitle = "جدولة بتوقيت UTC مع عرض ذكي للمنطقة الزمنية (DST) وحضور مستقل لكل طالب",
}: {
  slug: string | null;
  canSchedule: boolean;
  canMarkAttendance: boolean;
  heading?: string;
  subtitle?: string;
}) {
  const queryClient = useQueryClient();

  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [selectedSessionId, setSelectedSessionId] = useState<string>("");
  const [selectedTimezone, setSelectedTimezone] = useState<string | null>(null);

  const [showScheduleForm, setShowScheduleForm] = useState(false);
  const [groupId, setGroupId] = useState("");
  const [defaults] = useState(() => defaultSlotLocalInputs());
  const [startsAtInput, setStartsAtInput] = useState(defaults.start);
  const [endsAtInput, setEndsAtInput] = useState(defaults.end);
  const [meetingUrl, setMeetingUrl] = useState("");
  const [meetingProvider, setMeetingProvider] = useState<"auto" | "zoom" | "google_meet" | "manual">("auto");

  const sessionsQuery = useQuery({
    queryKey: queryKeys.sessions(slug),
    queryFn: () => api.listSessions(slug),
  });

  const groupsQuery = useQuery({
    queryKey: queryKeys.classGroups(slug),
    queryFn: () => api.listClassGroups(slug),
  });

  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
    retry: false,
  });

  const sessions: SessionView[] = sessionsQuery.data?.sessions ?? [];
  const groups: ClassGroupView[] = groupsQuery.data?.class_groups ?? [];
  const groupById = new Map(groups.map((g) => [g.id, g]));
  const studentNameById = new Map(
    (studentsQuery.data?.students ?? []).map((s) => [
      s.user_id,
      `${s.first_name} ${s.last_name}`.trim() || s.email || s.username || s.user_id,
    ])
  );

  const activeSessionId =
    selectedSessionId && sessions.some((s) => s.id === selectedSessionId)
      ? selectedSessionId
      : (sessions[0]?.id ?? "");

  const effectiveTimezone = selectedTimezone ?? sessions[0]?.timezone ?? "Africa/Cairo";
  const effectiveGroupId = groupId || groups[0]?.id || "";

  const detailQuery = useQuery<SessionDetailView>({
    queryKey: queryKeys.sessionDetail(slug, activeSessionId),
    queryFn: () => api.getSession(activeSessionId, slug),
    enabled: Boolean(activeSessionId),
  });

  const activeDetail = detailQuery.data ?? null;

  const invalidateTeaching = (sessionId?: string) => {
    queryClient.invalidateQueries({ queryKey: queryKeys.sessions(slug) });
    if (sessionId) {
      queryClient.invalidateQueries({ queryKey: queryKeys.sessionDetail(slug, sessionId) });
    } else if (activeSessionId) {
      queryClient.invalidateQueries({ queryKey: queryKeys.sessionDetail(slug, activeSessionId) });
    }
  };

  const timezoneMutation = useMutation({
    mutationFn: (tz: string) => api.updateTimezone(tz, slug),
    onSuccess: (res) => {
      setSelectedTimezone(res.timezone);
      setNotice({ kind: "ok", text: `تم تحديث المنطقة الزمنية إلى ${res.timezone}.` });
      queryClient.invalidateQueries({ queryKey: queryKeys.sessions(slug) });
      queryClient.invalidateQueries({ queryKey: ["teaching", "session"] });
    },
    onError: (err) => setNotice({ kind: "err", text: describeTeachingError(err) }),
  });

  const scheduleMutation = useMutation({
    mutationFn: () => {
      const sISO = toUTCISOString(startsAtInput);
      const eISO = toUTCISOString(endsAtInput);
      if (!effectiveGroupId || !sISO || !eISO) {
        throw new ApiError(400, "يرجى اختيار الحلقة وتحديد وقت بداية ونهاية صالحين.");
      }
      return api.scheduleSession(
        {
          class_group_id: effectiveGroupId,
          starts_at: sISO,
          ends_at: eISO,
          meeting_url: meetingUrl.trim() || undefined,
          meeting_provider: meetingUrl.trim() ? "manual" : meetingProvider,
        },
        slug
      );
    },
    onSuccess: (created) => {
      setSelectedSessionId(created.id);
      setShowScheduleForm(false);
      setMeetingUrl("");
      setMeetingProvider("auto");
      setNotice({ kind: "ok", text: "تمت جدولة الحصة بنجاح وتجهيز كشف الحضور." });
      invalidateTeaching(created.id);
    },
    onError: (err) => setNotice({ kind: "err", text: describeTeachingError(err) }),
  });

  const lifecycleMutation = useMutation({
    mutationFn: ({ id, action }: { id: string; action: "start" | "complete" | "cancel" }) => {
      if (action === "start") return api.startSession(id, slug);
      if (action === "complete") return api.completeSession(id, slug);
      return api.cancelSession(id, slug);
    },
    onSuccess: (updated, vars) => {
      const msg =
        vars.action === "start"
          ? "تم بدء الحصة المباشرة."
          : vars.action === "complete"
            ? "تم إنهاء الحصة بنجاح."
            : "تم إلغاء الحصة وإتاحة الأوقات للتسجيل مجدداً.";
      setNotice({ kind: "ok", text: msg });
      invalidateTeaching(updated.id);
    },
    onError: (err) => setNotice({ kind: "err", text: describeTeachingError(err) }),
  });

  const attendanceMutation = useMutation({
    mutationFn: ({
      sessionId,
      studentId,
      status,
    }: {
      sessionId: string;
      studentId: string;
      status: "present" | "excused" | "absent";
    }) => api.markAttendance(sessionId, studentId, { status }, slug),
    onSuccess: (updated) => {
      queryClient.setQueryData(queryKeys.sessionDetail(slug, updated.id), updated);
      setNotice({
        kind: "ok",
        text: "تم تحديث حضور الطالب (يبقى وضع الحصة مستقلاً لباقي الطلبة).",
      });
      queryClient.invalidateQueries({ queryKey: queryKeys.sessions(slug) });
    },
    onError: (err) => setNotice({ kind: "err", text: describeTeachingError(err) }),
  });

  const activeGroup = activeDetail ? groupById.get(activeDetail.class_group_id) : undefined;
  const activeMeta = activeDetail ? SESSION_STATUS_META[activeDetail.status] : null;
  const canEditAttendanceNow =
    canMarkAttendance &&
    Boolean(activeDetail) &&
    (activeDetail?.status === "scheduled" || activeDetail?.status === "live");

  return (
    <div className="space-y-5" data-testid="live-sessions-panel">
      {/* Header & Controls */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            {heading}
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">{subtitle}</p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <label className="flex items-center gap-1.5 text-xs text-neutral-600">
            <span>المنطقة الزمنية:</span>
            <select
              data-testid="teaching-timezone-select"
              value={effectiveTimezone}
              onChange={(e) => timezoneMutation.mutate(e.target.value)}
              disabled={timezoneMutation.isPending}
              className="rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-xs text-neutral-800 outline-none focus:border-emerald-400"
            >
              {COMMON_TIMEZONES.map((tz) => (
                <option key={tz.value} value={tz.value}>
                  {tz.label}
                </option>
              ))}
            </select>
          </label>

          {canSchedule && (
            <button
              type="button"
              data-testid="teaching-schedule-toggle"
              onClick={() => setShowScheduleForm((v) => !v)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
            >
              <IconPlus /> جدولة حصة
            </button>
          )}
        </div>
      </div>

      {/* Inline Feedback Notice */}
      {notice && (
        <div
          data-testid={notice.kind === "err" ? "teaching-error" : "teaching-notice"}
          className={`rounded-lg border px-4 py-2.5 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/70 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      {/* Schedule Session Form */}
      {canSchedule && showScheduleForm && (
        <form
          data-testid="teaching-schedule-form"
          onSubmit={(e) => {
            e.preventDefault();
            setNotice(null);
            scheduleMutation.mutate();
          }}
          className="space-y-3 rounded-xl border border-neutral-200/80 bg-white p-4"
        >
          <p className="text-xs font-semibold text-neutral-900">جدولة حصة جديدة</p>
          <div className="grid gap-3 sm:grid-cols-2">
            <label className="space-y-1 text-xs">
              <span className="text-neutral-600">الحلقة / الجروب</span>
              <select
                data-testid="teaching-group-select"
                value={effectiveGroupId}
                onChange={(e) => setGroupId(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
                required
              >
                {groups.length === 0 && <option value="">لا توجد حلقات متاحة</option>}
                {groups.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name} ({g.max_students === 1 ? "فردي" : `حتى ${g.max_students} طلاب`})
                  </option>
                ))}
              </select>
            </label>

            <label className="space-y-1 text-xs">
              <span className="text-neutral-600">مزوّد رابط الاجتماع</span>
              <select
                data-testid="teaching-meeting-provider"
                value={meetingProvider}
                onChange={(e) =>
                  setMeetingProvider(
                    e.target.value as "auto" | "zoom" | "google_meet" | "manual"
                  )
                }
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
              >
                <option value="auto">تلقائي (الحساب المربوط أو بدون رابط)</option>
                <option value="zoom">Zoom</option>
                <option value="google_meet">Google Meet</option>
                <option value="manual">رابط يدوي</option>
              </select>
            </label>

            <label className="space-y-1 text-xs sm:col-span-2">
              <span className="text-neutral-600">رابط الاجتماع اليدوي (بديل اختياري)</span>
              <input
                type="url"
                data-testid="teaching-meeting-url"
                value={meetingUrl}
                onChange={(e) => setMeetingUrl(e.target.value)}
                placeholder="https://zoom.us/j/... أو https://meet.google.com/..."
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
              />
            </label>

            <label className="space-y-1 text-xs">
              <span className="text-neutral-600">وقت البداية</span>
              <input
                type="datetime-local"
                data-testid="teaching-starts-at"
                value={startsAtInput}
                onChange={(e) => setStartsAtInput(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
                required
              />
            </label>

            <label className="space-y-1 text-xs">
              <span className="text-neutral-600">وقت النهاية</span>
              <input
                type="datetime-local"
                data-testid="teaching-ends-at"
                value={endsAtInput}
                onChange={(e) => setEndsAtInput(e.target.value)}
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs text-neutral-900 outline-none focus:border-emerald-400"
                required
              />
            </label>
          </div>

          <div className="flex items-center justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setShowScheduleForm(false)}
              className="rounded-lg border border-neutral-200 px-3 py-1.5 text-xs text-neutral-600 hover:bg-neutral-50 cursor-pointer"
            >
              إلغاء
            </button>
            <button
              type="submit"
              data-testid="teaching-schedule-submit"
              disabled={scheduleMutation.isPending || groups.length === 0}
              className="rounded-lg bg-emerald-600 px-4 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
            >
              {scheduleMutation.isPending ? "جارٍ الحفظ..." : "تأكيد الجدولة"}
            </button>
          </div>
        </form>
      )}

      {/* Sessions Loading / Empty / Selector Strip */}
      {sessionsQuery.isLoading ? (
        <div className="rounded-xl border border-neutral-200/80 bg-white p-6 text-center text-xs text-neutral-500">
          جارٍ تحميل الحصص...
        </div>
      ) : sessionsQuery.isError ? (
        <div className="rounded-xl border border-rose-200 bg-rose-50 p-4 text-xs text-rose-800">
          {describeTeachingError(sessionsQuery.error)}
        </div>
      ) : sessions.length === 0 ? (
        <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-8 text-center text-xs text-neutral-500">
          لا توجد حصص مجدولة حالياً.
        </div>
      ) : (
        <div className="grid gap-3 sm:grid-cols-2">
          {sessions.map((sess) => {
            const meta = SESSION_STATUS_META[sess.status];
            const group = groupById.get(sess.class_group_id);
            const selected = sess.id === activeSessionId;
            return (
              <button
                key={sess.id}
                type="button"
                data-testid={`session-card-${sess.id}`}
                onClick={() => setSelectedSessionId(sess.id)}
                className={`rounded-xl border p-4 text-start transition cursor-pointer ${
                  selected
                    ? "border-neutral-900 bg-white shadow-xs"
                    : "border-neutral-200/80 bg-white/70 hover:border-neutral-300"
                }`}
              >
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="font-medium text-neutral-600" dir="ltr">
                    {formatShortInstant(sess.starts_at_local)}
                  </span>
                  <span
                    className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium ${meta.className}`}
                  >
                    {meta.dot && <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />}
                    {meta.label}
                  </span>
                </div>
                <p className="mt-2 font-semibold text-neutral-950">
                  {group?.name ?? `حلقة ${sess.class_group_id.slice(0, 8)}`}
                </p>
                <p className="mt-0.5 text-[11px] text-neutral-400">
                  {sess.timezone} · UTC: <span dir="ltr">{formatShortInstant(sess.starts_at)}</span>
                </p>
              </button>
            );
          })}
        </div>
      )}

      {/* Active Session Detail + Attendance */}
      {activeDetail && activeMeta && (
        <div
          data-testid="active-session-detail"
          className="space-y-5 rounded-2xl border border-neutral-200/80 bg-white p-5"
        >
          <div className="flex flex-wrap items-start justify-between gap-4 border-b border-neutral-100 pb-4">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-base font-semibold text-neutral-950">
                  {activeGroup?.name ?? `حلقة ${activeDetail.class_group_id.slice(0, 8)}`}
                </h3>
                <span
                  data-testid="active-session-status"
                  className={`inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-[11px] font-medium ${activeMeta.className}`}
                >
                  {activeMeta.dot && (
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                  )}
                  {activeMeta.label}
                </span>
              </div>
              <p className="text-xs text-neutral-500">
                التوقيت المحلي ({activeDetail.timezone}):{" "}
                <span dir="ltr" data-testid="active-session-local-time">
                  {activeDetail.starts_at_local}
                </span>
                {" · "}
                UTC: <span dir="ltr">{formatShortInstant(activeDetail.starts_at)}</span>
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {isSafeMeetingUrl(activeDetail.meeting_url) && (
                <a
                  href={activeDetail.meeting_url}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-1.5 text-xs font-medium text-emerald-800 hover:bg-emerald-100"
                >
                  <IconVideo /> دخول الحصة
                </a>
              )}

              {canSchedule && activeDetail.status === "scheduled" && (
                <button
                  type="button"
                  data-testid="session-start-btn"
                  disabled={lifecycleMutation.isPending}
                  onClick={() =>
                    lifecycleMutation.mutate({ id: activeDetail.id, action: "start" })
                  }
                  className="rounded-lg bg-emerald-600 px-3 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-50 cursor-pointer"
                >
                  بدء الحصة
                </button>
              )}

              {canSchedule && activeDetail.status === "live" && (
                <button
                  type="button"
                  data-testid="session-complete-btn"
                  disabled={lifecycleMutation.isPending}
                  onClick={() =>
                    lifecycleMutation.mutate({ id: activeDetail.id, action: "complete" })
                  }
                  className="rounded-lg bg-neutral-900 px-3 py-1.5 text-xs font-medium text-white hover:bg-neutral-800 disabled:opacity-50 cursor-pointer"
                >
                  إنهاء الحصة
                </button>
              )}

              {canSchedule &&
                (activeDetail.status === "scheduled" || activeDetail.status === "live") && (
                  <button
                    type="button"
                    data-testid="session-cancel-btn"
                    disabled={lifecycleMutation.isPending}
                    onClick={() =>
                      lifecycleMutation.mutate({ id: activeDetail.id, action: "cancel" })
                    }
                    className="rounded-lg border border-rose-200 bg-white px-3 py-1.5 text-xs font-medium text-rose-700 hover:bg-rose-50 disabled:opacity-50 cursor-pointer"
                  >
                    إلغاء الحصة
                  </button>
                )}
            </div>
          </div>

          <div className="space-y-2.5">
            <h4 className="text-xs font-semibold text-neutral-500">
              حضور الطلبة (غياب طالب لا يلغي الحلقة للباقين)
            </h4>
            {activeDetail.attendance.length === 0 ? (
              <p className="text-xs text-neutral-400">
                لا يوجد طلبة مسجّلون في هذه الحصة.
              </p>
            ) : (
              <div className="divide-y divide-neutral-100 rounded-xl border border-neutral-200/70">
                {activeDetail.attendance.map((att) => (
                  <div
                    key={att.student_id}
                    data-testid={`attendance-row-${att.student_id}`}
                    className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-xs"
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-neutral-900">
                        {studentNameById.get(att.student_id) ??
                          `طالب ${att.student_id.slice(0, 8)}`}
                      </span>
                      <span className="rounded bg-neutral-100 px-1.5 py-0.5 text-[10px] text-neutral-600">
                        {ATTENDANCE_LABEL[att.status]}
                      </span>
                    </div>

                    <div className="flex gap-1">
                      {ATTENDANCE_OPTIONS.map((opt) => (
                        <button
                          key={opt.value}
                          type="button"
                          data-testid={`attendance-${att.student_id}-${opt.value}`}
                          disabled={!canEditAttendanceNow || attendanceMutation.isPending}
                          onClick={() =>
                            attendanceMutation.mutate({
                              sessionId: activeDetail.id,
                              studentId: att.student_id,
                              status: opt.value,
                            })
                          }
                          className={`rounded-md px-2.5 py-1 text-[11px] font-medium transition disabled:cursor-not-allowed disabled:opacity-50 cursor-pointer ${
                            att.status === opt.value
                              ? opt.activeClass
                              : "bg-neutral-100 text-neutral-600 hover:bg-neutral-200"
                          }`}
                        >
                          {opt.label}
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
