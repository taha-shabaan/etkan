"use client";

import { useState } from "react";
import type { ArProtoActions, EtkanArState, NavSection } from "./mock-data-ar";
import {
  IconChat,
  IconGroups,
  IconHome,
  IconLibrary,
  IconStudents,
  IconTeachers,
  IconVideo,
  IconWallet,
} from "./icons";
import {
  ChatSection,
  GroupsSection,
  LibrarySection,
  StudentsSection,
  TeachersSection,
  TuitionSection,
} from "./SectionViews";

interface Props {
  state: EtkanArState;
  actions: ArProtoActions;
}

const RAIL: { key: NavSection; title: string; icon: React.ReactNode }[] = [
  { key: "home", title: "الرئيسية", icon: <IconHome /> },
  { key: "groups", title: "الحلقات", icon: <IconGroups /> },
  { key: "students", title: "الطلبة", icon: <IconStudents /> },
  { key: "teachers", title: "المدرسين", icon: <IconTeachers /> },
  { key: "chat", title: "المحادثات", icon: <IconChat /> },
  { key: "library", title: "المكتبة", icon: <IconLibrary /> },
  { key: "tuition", title: "المصاريف", icon: <IconWallet /> },
];

// VARIANT C: Ultra-slim icon rail + calm split focus Home (Hero Next Session + Live Chat/Team Pulse)
export function VariantC({ state, actions }: Props) {
  const [section, setSection] = useState<NavSection>("home");
  const live = state.groups[0];
  const activeLabel = RAIL.find((r) => r.key === section)?.title ?? "الرئيسية";

  return (
    <div className="flex min-h-screen bg-[#F7F8F7] text-neutral-900">
      {/* Slim Icon Rail */}
      <aside className="sticky top-0 flex h-screen w-16 shrink-0 flex-col items-center gap-3 border-e border-neutral-200/80 bg-white py-4">
        <div className="flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-600 text-xs font-bold text-white">
          إ
        </div>
        <div className="mt-2 flex flex-col gap-1.5">
          {RAIL.map((item) => {
            const active = section === item.key;
            return (
              <button
                key={item.key}
                type="button"
                title={item.title}
                onClick={() => setSection(item.key)}
                className={`flex h-9 w-9 items-center justify-center rounded-lg transition cursor-pointer ${
                  active
                    ? "bg-emerald-50 text-emerald-700"
                    : "text-neutral-400 hover:bg-neutral-100 hover:text-neutral-800"
                }`}
              >
                {item.icon}
              </button>
            );
          })}
        </div>
      </aside>

      {/* Main Workspace */}
      <div className="flex-1 pb-28">
        {/* Minimal Breadcrumb Bar */}
        <header className="flex items-center justify-between border-b border-neutral-200/80 bg-white px-7 py-3 text-xs">
          <div className="flex items-center gap-2">
            <span className="font-semibold text-neutral-900">{state.academyName}</span>
            <span className="text-neutral-300">/</span>
            <span className="text-neutral-500">{activeLabel}</span>
          </div>
          <span className="font-mono text-neutral-400">{state.subdomain}</span>
        </header>

        <main className="mx-auto max-w-6xl px-7 py-7">
          {state.toastNote && (
            <div className="mb-5 rounded-lg border border-emerald-200 bg-emerald-50/70 px-4 py-2 text-xs text-emerald-900">
              {state.toastNote}
            </div>
          )}

          {section === "home" && (
            <div className="grid gap-6 lg:grid-cols-12">
              {/* Right Primary Focus (7 cols) */}
              <div className="space-y-5 lg:col-span-7">
                {/* Quiet Quranic Session Hero */}
                <div className="rounded-2xl border border-neutral-200/80 bg-white p-6">
                  <div className="flex items-center justify-between text-xs">
                    <span className="inline-flex items-center gap-1.5 font-medium text-emerald-700">
                      <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
                      مباشر الآن · {live.timeLabel}
                    </span>
                    <span className="text-neutral-400">{live.studentTimeLabel}</span>
                  </div>
                  <h1 className="mt-3 text-xl font-semibold text-neutral-950">
                    {live.name}
                  </h1>
                  <p className="mt-1 text-xs text-neutral-500">
                    {live.teacher} · {live.studentsCount} طلاب · {live.progressLabel}
                  </p>

                  {live.ayahSample && (
                    <div className="mt-5 rounded-xl border border-emerald-100 bg-emerald-50/40 px-5 py-4 text-center">
                      <p className="text-base font-medium leading-loose text-emerald-950">
                        {live.ayahSample}
                      </p>
                    </div>
                  )}

                  <div className="mt-5 flex flex-wrap gap-2">
                    <a
                      href={live.meetingUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-2 rounded-lg bg-neutral-900 px-4 py-2 text-xs font-medium text-white hover:bg-neutral-800"
                    >
                      <IconVideo /> ابدأ الحلقة ({live.provider})
                    </a>
                    <button
                      type="button"
                      onClick={() => setSection("chat")}
                      className="rounded-lg border border-neutral-200 px-4 py-2 text-xs font-medium text-neutral-700 hover:bg-neutral-50 cursor-pointer"
                    >
                      افتح شات الحلقة
                    </button>
                  </div>
                </div>

                {/* Next Up Compact List */}
                <div className="rounded-2xl border border-neutral-200/80 bg-white p-5">
                  <div className="flex items-center justify-between pb-3">
                    <h2 className="text-sm font-semibold text-neutral-900">
                      الحلقات القادمة
                    </h2>
                    <button
                      type="button"
                      onClick={() => setSection("groups")}
                      className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
                    >
                      إدارة الحلقات ←
                    </button>
                  </div>
                  <div className="divide-y divide-neutral-100">
                    {state.groups.slice(1).map((g) => (
                      <div
                        key={g.id}
                        className="flex items-center justify-between py-3 text-xs"
                      >
                        <div>
                          <p className="font-medium text-neutral-900">{g.name}</p>
                          <p className="text-neutral-400">{g.progressLabel}</p>
                        </div>
                        <span className="text-neutral-500">{g.timeLabel}</span>
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              {/* Left Secondary Column (5 cols): Messages + Library + Team */}
              <div className="space-y-5 lg:col-span-5">
                {/* Chat Preview */}
                <div className="rounded-2xl border border-neutral-200/80 bg-white p-5">
                  <div className="flex items-center justify-between pb-3">
                    <h2 className="text-sm font-semibold text-neutral-900">آخر المحادثات</h2>
                    <button
                      type="button"
                      onClick={() => setSection("chat")}
                      className="text-xs text-emerald-700 cursor-pointer"
                    >
                      فتح الشات ←
                    </button>
                  </div>
                  <div className="divide-y divide-neutral-100">
                    {state.chats.map((c) => (
                      <button
                        key={c.id}
                        type="button"
                        onClick={() => setSection("chat")}
                        className="flex w-full items-center justify-between py-2.5 text-start cursor-pointer hover:opacity-80"
                      >
                        <div className="min-w-0">
                          <p className="truncate text-xs font-medium text-neutral-900">
                            {c.title}
                          </p>
                          <p className="truncate text-[11px] text-neutral-400">
                            {c.lastMessage}
                          </p>
                        </div>
                        {c.unread > 0 && (
                          <span className="ms-2 rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] text-white">
                            {c.unread}
                          </span>
                        )}
                      </button>
                    ))}
                  </div>
                </div>

                {/* Quick Links */}
                <div className="grid grid-cols-2 gap-3">
                  {[
                    { key: "students" as NavSection, label: "الطلبة", count: state.students.length },
                    { key: "teachers" as NavSection, label: "المدرسين", count: state.teachers.length },
                    { key: "library" as NavSection, label: "المكتبة", count: state.library.length },
                    {
                      key: "tuition" as NavSection,
                      label: "مصاريف مستحقة",
                      count: state.tuition.filter((t) => t.status !== "مدفوع").length,
                    },
                  ].map((q) => (
                    <button
                      key={q.key}
                      type="button"
                      onClick={() => setSection(q.key)}
                      className="rounded-2xl border border-neutral-200/80 bg-white p-4 text-start transition hover:border-neutral-300 cursor-pointer"
                    >
                      <p className="text-xs text-neutral-500">{q.label}</p>
                      <p className="mt-1 text-xl font-semibold text-neutral-900">
                        {q.count}
                      </p>
                    </button>
                  ))}
                </div>
              </div>
            </div>
          )}

          {section === "groups" && <GroupsSection state={state} actions={actions} />}
          {section === "students" && <StudentsSection state={state} actions={actions} />}
          {section === "teachers" && <TeachersSection state={state} actions={actions} />}
          {section === "chat" && <ChatSection state={state} actions={actions} />}
          {section === "library" && <LibrarySection state={state} actions={actions} />}
          {section === "tuition" && <TuitionSection state={state} actions={actions} />}
        </main>
      </div>
    </div>
  );
}
