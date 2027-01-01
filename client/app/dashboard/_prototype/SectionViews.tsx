"use client";

import { useState } from "react";
import Link from "next/link";
import { useSession } from "@/components/auth/useSession";
import { LiveSessionsPanel } from "@/components/teaching/LiveSessionsPanel";
import { LiveTeachersPanel } from "./LiveTeachersPanel";
import type { ArProtoActions, EtkanArState, SubjectKey } from "./mock-data-ar";
import { IconCheck, IconMic, IconPlus, IconSearch, IconVideo } from "./icons";

const subjectBadge = (s: SubjectKey) =>
  s === "quran"
    ? "bg-emerald-50 text-emerald-700 border-emerald-200/70"
    : "bg-sky-50 text-sky-700 border-sky-200/70";

const subjectName = (s: SubjectKey) => (s === "quran" ? "القرآن" : "العربية");

export function GroupsSection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  const session = useSession();
  const [filter, setFilter] = useState<"all" | SubjectKey>("all");
  const list = state.groups.filter((g) => filter === "all" || g.subject === filter);

  if (session.isAuthenticated) {
    return (
      <LiveSessionsPanel
        slug={session.slug}
        canSchedule={
          session.hasPermission("groups.manage") ||
          session.hasPermission("sessions.conduct")
        }
        canMarkAttendance={
          session.hasPermission("groups.manage") ||
          session.hasPermission("sessions.attendance")
        }
        heading="الحلقات والحصص المباشرة"
        subtitle="متابعة الحصص المباشرة والقادمة، التحويل التلقائي للتوقيت (DST)، وتسجيل الحضور لكل طالب"
      />
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            الحلقات والجروبات
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            فردي (١ طالب) أو مجموعات صغيرة — مع روابط Zoom و Google Meet التلقائية
          </p>
        </div>
        <button
          type="button"
          onClick={() => actions.notify("فتح نموذج إنشاء حلقة جديدة (نموذج تجريبي)")}
          className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
        >
          <IconPlus /> حلقة جديدة
        </button>
      </div>

      <div className="flex items-center gap-1.5 border-b border-neutral-200/80 pb-3 text-xs">
        {(
          [
            ["all", "الكل"],
            ["quran", "القرآن"],
            ["arabic", "اللغة العربية"],
          ] as const
        ).map(([key, label]) => (
          <button
            key={key}
            type="button"
            onClick={() => setFilter(key)}
            className={`rounded-md px-2.5 py-1 font-medium transition cursor-pointer ${
              filter === key
                ? "bg-neutral-900 text-white"
                : "text-neutral-600 hover:bg-neutral-100"
            }`}
          >
            {label}
          </button>
        ))}
      </div>

      <div className="divide-y divide-neutral-200/70 rounded-xl border border-neutral-200/80 bg-white">
        {list.map((g) => (
          <div
            key={g.id}
            className="flex flex-wrap items-center justify-between gap-4 px-5 py-4 transition hover:bg-neutral-50/70"
          >
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-medium text-neutral-900">{g.name}</span>
                <span
                  className={`rounded-full border px-2 py-0.5 text-[11px] font-medium ${subjectBadge(g.subject)}`}
                >
                  {subjectName(g.subject)}
                </span>
                <span className="text-xs text-neutral-400">
                  {g.type} · {g.studentsCount}/{g.capacity} طلاب
                </span>
                {g.isLive && (
                  <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2 py-0.5 text-[11px] font-medium text-emerald-700">
                    <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                    مباشر الآن
                  </span>
                )}
              </div>
              <p className="text-xs text-neutral-500">
                {g.teacher} · {g.progressLabel}
              </p>
              {g.ayahSample && (
                <p className="text-xs text-emerald-800/80">{g.ayahSample}</p>
              )}
            </div>

            <div className="flex items-center gap-4">
              <div className="text-end text-xs">
                <div className="font-medium text-neutral-800">{g.timeLabel}</div>
                <div className="text-neutral-400">{g.studentTimeLabel}</div>
              </div>
              <a
                href={g.meetingUrl}
                target="_blank"
                rel="noreferrer"
                className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-white px-3 py-1.5 text-xs font-medium text-neutral-800 transition hover:border-emerald-300 hover:bg-emerald-50 hover:text-emerald-800"
              >
                <IconVideo />
                {g.provider}
              </a>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export function StudentsSection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  const [query, setQuery] = useState("");
  const list = state.students.filter(
    (s) => s.name.includes(query) || s.groupName.includes(query)
  );

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            الطلبة
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            {state.students.length} طلاب نشطين · يشمل ملفات الأطفال المرتبطة بأولياء الأمور
          </p>
        </div>
        <button
          type="button"
          onClick={() => actions.notify("تم نسخ رابط دعوة الطالب: alnoor.etkan.com/join")}
          className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
        >
          <IconPlus /> دعوة طالب
        </button>
      </div>

      <div className="relative max-w-xs">
        <span className="pointer-events-none absolute inset-y-0 start-3 flex items-center text-neutral-400">
          <IconSearch />
        </span>
        <input
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="ابحث باسم الطالب أو الحلقة..."
          className="w-full rounded-lg border border-neutral-200 bg-white py-2 ps-9 pe-3 text-xs text-neutral-800 outline-none placeholder:text-neutral-400 focus:border-neutral-400"
        />
      </div>

      <div className="overflow-x-auto rounded-xl border border-neutral-200/80 bg-white">
        <table className="w-full text-start text-sm">
          <thead className="border-b border-neutral-200/70 bg-neutral-50/70 text-xs text-neutral-500">
            <tr>
              <th className="px-4 py-3 text-start font-medium">الطالب</th>
              <th className="px-4 py-3 text-start font-medium">الحلقة والمدرس</th>
              <th className="px-4 py-3 text-start font-medium">آخر إنجاز</th>
              <th className="px-4 py-3 text-start font-medium">الالتزام</th>
              <th className="px-4 py-3 text-start font-medium">المصاريف</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-neutral-100 text-xs">
            {list.map((s) => (
              <tr key={s.id} className="transition hover:bg-neutral-50/70">
                <td className="px-4 py-3.5">
                  <div className="font-medium text-neutral-900">{s.name}</div>
                  <div className="mt-0.5 text-neutral-400">
                    {s.isChild ? `طفل · ولي الأمر: ${s.guardian}` : s.ageLabel}
                  </div>
                </td>
                <td className="px-4 py-3.5">
                  <div className="text-neutral-800">{s.groupName}</div>
                  <div className="mt-0.5 text-neutral-400">{s.teacher}</div>
                </td>
                <td className="px-4 py-3.5 text-neutral-700">{s.lastProgress}</td>
                <td className="px-4 py-3.5 text-neutral-600">{s.streakDays} يوم متواصل</td>
                <td className="px-4 py-3.5">
                  <span
                    className={`rounded-full px-2 py-0.5 font-medium ${
                      s.tuitionStatus === "مدفوع"
                        ? "bg-emerald-50 text-emerald-700"
                        : s.tuitionStatus === "مستحق"
                          ? "bg-amber-50 text-amber-700"
                          : "bg-rose-50 text-rose-700"
                    }`}
                  >
                    {s.tuitionStatus}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

export function TeachersSection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  const session = useSession();

  if (session.isAuthenticated) {
    return (
      <LiveTeachersPanel
        slug={session.slug}
        canManageTeachers={session.hasPermission("teachers.manage")}
        canManageGroups={session.hasPermission("groups.manage")}
        canInviteStudents={session.hasPermission("students.invite")}
      />
    );
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-neutral-200/80 bg-white px-4 py-2.5 text-xs text-neutral-600">
        <span>وضع المعاينة المحلية — سجّل الدخول لإدارة المدرسين والدعوات وإعادة تعيين الحلقات فعليًا.</span>
        <Link href="/login" className="font-medium text-emerald-700 hover:underline">
          تسجيل الدخول ←
        </Link>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            المدرسين وفريق الأكاديمية
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            لكل مدرس طلابه وحلقاته المعزولة، مع ربط حسابه الخاص بـ Zoom أو Google Meet
          </p>
        </div>
        <button
          type="button"
          onClick={() => actions.notify("فتح دعوة مدرس جديد مع تحديد الصلاحيات (Role)")}
          className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
        >
          <IconPlus /> إضافة مدرس
        </button>
      </div>

      <div className="grid gap-3 md:grid-cols-3">
        {state.teachers.map((t) => (
          <div
            key={t.id}
            className="flex flex-col justify-between rounded-xl border border-neutral-200/80 bg-white p-5 transition hover:border-neutral-300"
          >
            <div>
              <div className="flex items-start justify-between gap-2">
                <div className="flex h-9 w-9 items-center justify-center rounded-full bg-neutral-100 text-xs font-semibold text-neutral-700">
                  {t.name.replace("أ. ", "").slice(0, 1)}
                </div>
                <span
                  className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                    t.status === "في حلقة"
                      ? "bg-emerald-50 text-emerald-700"
                      : t.status === "متاح الآن"
                        ? "bg-sky-50 text-sky-700"
                        : "bg-neutral-100 text-neutral-500"
                  }`}
                >
                  {t.status}
                </span>
              </div>
              <h3 className="mt-3 font-semibold text-neutral-900">{t.name}</h3>
              <p className="text-xs text-neutral-500">{t.roleLabel}</p>
              <p className="mt-2 text-xs text-neutral-600">{t.credential}</p>
              <div className="mt-3 flex flex-wrap gap-1.5">
                {t.subjects.map((sub) => (
                  <span
                    key={sub}
                    className={`rounded-full border px-2 py-0.5 text-[11px] ${subjectBadge(sub)}`}
                  >
                    {subjectName(sub)}
                  </span>
                ))}
              </div>
            </div>

            <div className="mt-4 flex items-center justify-between border-t border-neutral-100 pt-3 text-xs text-neutral-500">
              <span>
                {t.studentsCount} طالب · {t.groupsCount} حلقات
              </span>
              <span className="font-mono text-[11px] text-neutral-400">
                {t.meetingConnected}
              </span>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export function ChatSection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  const [activeId, setActiveId] = useState(state.chats[0]?.id ?? "");
  const [draft, setDraft] = useState("");
  const active = state.chats.find((c) => c.id === activeId) ?? state.chats[0];

  const submit = () => {
    if (!draft.trim() || !active) return;
    actions.sendMessage(active.id, draft.trim());
    setDraft("");
  };

  return (
    <div className="space-y-4">
      <div>
        <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
          المحادثات
        </h2>
        <p className="mt-0.5 text-sm text-neutral-500">
          رسائل نصية وتسجيلات صوتية لتصحيح التلاوة — أولياء الأمور يتابعون محادثات أطفالهم تلقائياً
        </p>
      </div>

      <div className="grid overflow-hidden rounded-xl border border-neutral-200/80 bg-white md:grid-cols-12 min-h-[420px]">
        <div className="divide-y divide-neutral-100 border-b border-neutral-200/70 md:col-span-4 md:border-b-0 md:border-e">
          {state.chats.map((c) => (
            <button
              key={c.id}
              type="button"
              onClick={() => setActiveId(c.id)}
              className={`w-full px-4 py-3.5 text-start transition cursor-pointer ${
                c.id === active?.id ? "bg-neutral-100/80" : "hover:bg-neutral-50"
              }`}
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-sm font-medium text-neutral-900">{c.title}</span>
                <span className="text-[11px] text-neutral-400">{c.lastTime}</span>
              </div>
              <div className="mt-1 flex items-center justify-between gap-2">
                <span className="truncate text-xs text-neutral-500">{c.lastMessage}</span>
                {c.unread > 0 && (
                  <span className="flex h-4 min-w-4 items-center justify-center rounded-full bg-emerald-600 px-1 text-[10px] font-semibold text-white">
                    {c.unread}
                  </span>
                )}
              </div>
            </button>
          ))}
        </div>

        <div className="flex flex-col md:col-span-8">
          <div className="border-b border-neutral-200/70 px-5 py-3">
            <p className="text-sm font-semibold text-neutral-900">{active?.title}</p>
            <p className="text-xs text-neutral-400">{active?.subtitle}</p>
          </div>

          <div className="flex-1 space-y-3 p-5">
            {active?.messages.map((m) => (
              <div
                key={m.id}
                className={`flex flex-col ${m.fromMe ? "items-start" : "items-end"}`}
              >
                <span className="mb-1 text-[11px] text-neutral-400">
                  {m.sender} · {m.time}
                </span>
                <div
                  className={`max-w-[80%] rounded-2xl px-3.5 py-2.5 text-xs leading-relaxed ${
                    m.fromMe
                      ? "bg-neutral-900 text-white"
                      : "border border-neutral-200 bg-neutral-50 text-neutral-800"
                  }`}
                >
                  {m.isVoice ? (
                    <div className="flex items-center gap-2">
                      <IconMic />
                      <span>{m.text}</span>
                      <span className="font-mono text-[11px] opacity-70">{m.duration}</span>
                    </div>
                  ) : (
                    m.text
                  )}
                </div>
              </div>
            ))}
          </div>

          <div className="flex items-center gap-2 border-t border-neutral-200/70 p-3">
            <input
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && submit()}
              placeholder="اكتب رسالة أو ملاحظة تلاوة..."
              className="flex-1 rounded-lg border border-neutral-200 bg-neutral-50 px-3 py-2 text-xs outline-none focus:border-neutral-400 focus:bg-white"
            />
            <button
              type="button"
              onClick={() => actions.notify("تم تسجيل مقطع صوتي تجريبي (Voice Note)")}
              className="rounded-lg border border-neutral-200 p-2 text-neutral-600 hover:bg-neutral-100 cursor-pointer"
              title="تسجيل صوتي"
            >
              <IconMic />
            </button>
            <button
              type="button"
              onClick={submit}
              className="rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white hover:bg-neutral-800 cursor-pointer"
            >
              إرسال
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

export function LibrarySection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  const [scope, setScope] = useState<"الكل" | "مكتبة إتقان" | "مكتبة الأكاديمية">("الكل");
  const list = state.library.filter((l) => scope === "الكل" || l.scope === scope);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            مكتبة الكتب والمقالات
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            محتوى عام معتمد من إتقان + كتب ومقالات خاصة بأكاديميتك
          </p>
        </div>
        <button
          type="button"
          onClick={() => actions.notify("فتح رفع كتاب PDF أو كتابة مقال جديد للأكاديمية")}
          className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
        >
          <IconPlus /> إضافة كتاب أو مقال
        </button>
      </div>

      <div className="flex items-center gap-1.5 border-b border-neutral-200/80 pb-3 text-xs">
        {(["الكل", "مكتبة إتقان", "مكتبة الأكاديمية"] as const).map((s) => (
          <button
            key={s}
            type="button"
            onClick={() => setScope(s)}
            className={`rounded-md px-2.5 py-1 font-medium transition cursor-pointer ${
              scope === s
                ? "bg-neutral-900 text-white"
                : "text-neutral-600 hover:bg-neutral-100"
            }`}
          >
            {s}
          </button>
        ))}
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        {list.map((item) => (
          <article
            key={item.id}
            className="flex flex-col justify-between rounded-xl border border-neutral-200/80 bg-white p-5 transition hover:border-neutral-300"
          >
            <div>
              <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                <span className="rounded bg-neutral-100 px-2 py-0.5 font-medium text-neutral-700">
                  {item.kind}
                </span>
                <span
                  className={`rounded-full border px-2 py-0.5 font-medium ${subjectBadge(item.subject)}`}
                >
                  {subjectName(item.subject)}
                </span>
                <span className="text-neutral-400">{item.scope}</span>
                {item.audience === "للمدرسين فقط" && (
                  <span className="rounded bg-amber-50 px-2 py-0.5 text-amber-700">
                    للمدرسين فقط
                  </span>
                )}
              </div>
              <h3 className="mt-3 font-semibold text-neutral-900">{item.title}</h3>
              <p className="mt-1 text-xs text-neutral-500">{item.author}</p>
            </div>
            <div className="mt-4 flex items-center justify-between border-t border-neutral-100 pt-3 text-xs text-neutral-400">
              <span>{item.pagesOrTime}</span>
              <button
                type="button"
                onClick={() => actions.notify(`فتح معاينة: ${item.title}`)}
                className="font-medium text-neutral-800 hover:text-emerald-700 cursor-pointer"
              >
                فتح ←
              </button>
            </div>
          </article>
        ))}
      </div>
    </div>
  );
}

export function TuitionSection({
  state,
  actions,
}: {
  state: EtkanArState;
  actions: ArProtoActions;
}) {
  return (
    <div className="space-y-5">
      <div>
        <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
          سجل المصاريف (Tuition Ledger)
        </h2>
        <p className="mt-0.5 text-sm text-neutral-500">
          متابعة يدوية لاشتراكات الطلبة (شهري أو باقات حصص) مع زر تذكير سريع عبر واتساب
        </p>
      </div>

      <div className="divide-y divide-neutral-100 rounded-xl border border-neutral-200/80 bg-white">
        {state.tuition.map((item) => (
          <div
            key={item.id}
            className="flex flex-wrap items-center justify-between gap-4 px-5 py-4"
          >
            <div>
              <div className="flex items-center gap-2">
                <span className="text-sm font-medium text-neutral-900">{item.student}</span>
                <span className="text-xs text-neutral-400">· {item.payer}</span>
              </div>
              <p className="mt-0.5 text-xs text-neutral-500">
                {item.planType} · {item.detail}
              </p>
            </div>

            <div className="flex items-center gap-3 text-xs">
              <span className="font-semibold text-neutral-900">{item.amount}</span>
              {item.status === "مدفوع" ? (
                <span className="inline-flex items-center gap-1 rounded-full bg-emerald-50 px-2.5 py-1 font-medium text-emerald-700">
                  <IconCheck /> مدفوع
                </span>
              ) : (
                <>
                  <button
                    type="button"
                    onClick={() => actions.markPaid(item.id)}
                    className="rounded-lg bg-neutral-900 px-3 py-1.5 font-medium text-white hover:bg-neutral-800 cursor-pointer"
                  >
                    تسجيل كمدفوع
                  </button>
                  <button
                    type="button"
                    onClick={() => actions.notify(`تم تجهيز رسالة تذكير واتساب إلى ${item.payer}`)}
                    className="rounded-lg border border-neutral-200 px-2.5 py-1.5 text-neutral-700 hover:bg-neutral-50 cursor-pointer"
                  >
                    واتساب
                  </button>
                </>
              )}
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
