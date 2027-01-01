"use client";

import { useState } from "react";
import type { ArProtoActions, EtkanArState, NavSection } from "./mock-data-ar";
import { IconVideo } from "./icons";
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

const TABS: { key: NavSection; label: string }[] = [
  { key: "home", label: "اليوم" },
  { key: "groups", label: "الحلقات" },
  { key: "students", label: "الطلبة" },
  { key: "teachers", label: "المدرسين" },
  { key: "chat", label: "المحادثات" },
  { key: "library", label: "المكتبة" },
  { key: "tuition", label: "المصاريف" },
];

// VARIANT B: Zero-sidebar Notion/Vercel-style topbar + airy centered canvas (simplest possible UX)
export function VariantB({ state, actions }: Props) {
  const [section, setSection] = useState<NavSection>("home");
  const unreadChat = state.chats.reduce((acc, c) => acc + c.unread, 0);

  return (
    <div className="min-h-screen bg-white text-neutral-900 pb-28">
      {/* Ultra-clean Top Header + Single Horizontal Tab Strip */}
      <header className="sticky top-0 z-10 border-b border-neutral-200/80 bg-white/95 backdrop-blur">
        <div className="mx-auto flex max-w-5xl items-center justify-between px-6 pt-3.5 pb-2">
          <div className="flex items-center gap-2.5">
            <span className="flex h-7 w-7 items-center justify-center rounded-md bg-neutral-950 text-xs font-bold text-white">
              إ
            </span>
            <span className="text-sm font-semibold text-neutral-950">
              {state.academyName}
            </span>
            <span className="text-neutral-300">/</span>
            <span className="font-mono text-xs text-neutral-400">
              {state.subdomain}
            </span>
          </div>

          <div className="flex items-center gap-3 text-xs text-neutral-500">
            <span className="hidden sm:inline text-emerald-700 font-medium">
              {state.todayAyah.text}
            </span>
            <span className="rounded-full border border-neutral-200 px-2.5 py-1 text-neutral-700">
              {state.ownerName}
            </span>
          </div>
        </div>

        <nav className="mx-auto flex max-w-5xl gap-1 overflow-x-auto px-6">
          {TABS.map((t) => {
            const active = section === t.key;
            return (
              <button
                key={t.key}
                type="button"
                onClick={() => setSection(t.key)}
                className={`relative whitespace-nowrap px-3 py-2.5 text-[13px] transition cursor-pointer ${
                  active
                    ? "font-semibold text-neutral-950"
                    : "text-neutral-500 hover:text-neutral-900"
                }`}
              >
                {t.label}
                {t.key === "chat" && unreadChat > 0 && (
                  <span className="ms-1.5 rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] text-white">
                    {unreadChat}
                  </span>
                )}
                {active && (
                  <span className="absolute inset-x-2 bottom-0 h-[2px] rounded-full bg-neutral-950" />
                )}
              </button>
            );
          })}
        </nav>
      </header>

      {/* Airy Centered Document Canvas */}
      <main className="mx-auto max-w-5xl px-6 py-10">
        {state.toastNote && (
          <div className="mb-6 rounded-lg border border-emerald-200 bg-emerald-50/60 px-4 py-2 text-xs text-emerald-900">
            {state.toastNote}
          </div>
        )}

        {section === "home" && (
          <div className="space-y-10">
            <div className="space-y-1">
              <h1 className="text-3xl font-semibold tracking-tight text-neutral-950">
                جدول اليوم
              </h1>
              <p className="text-sm text-neutral-500">
                كل ما تحتاجه لإدارة حلقاتك وطلابك في صفحة واحدة واضحة.
              </p>
            </div>

            {/* Clean Schedule Rows */}
            <div className="grid gap-3 md:grid-cols-2">
              {state.groups.map((g) => (
                <div
                  key={g.id}
                  className={`flex flex-col justify-between rounded-2xl border p-5 transition ${
                    g.isLive
                      ? "border-emerald-300 bg-emerald-50/30"
                      : "border-neutral-200/90 bg-white hover:border-neutral-300"
                  }`}
                >
                  <div>
                    <div className="flex items-center justify-between text-xs">
                      <span className="font-medium text-neutral-500">{g.timeLabel}</span>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                          g.subject === "quran"
                            ? "bg-emerald-100/70 text-emerald-800"
                            : "bg-sky-100/70 text-sky-800"
                        }`}
                      >
                        {g.subject === "quran" ? "القرآن" : "العربية"} · {g.type}
                      </span>
                    </div>
                    <h2 className="mt-3 text-base font-semibold text-neutral-950">
                      {g.name}
                    </h2>
                    <p className="mt-1 text-xs text-neutral-500">
                      {g.teacher} · {g.progressLabel}
                    </p>
                  </div>

                  <div className="mt-5 flex items-center justify-between border-t border-neutral-200/60 pt-3">
                    <span className="text-xs text-neutral-400">
                      {g.studentsCount}/{g.capacity} طلاب
                    </span>
                    <a
                      href={g.meetingUrl}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1.5 text-xs font-semibold text-emerald-700 hover:text-emerald-800"
                    >
                      <IconVideo />
                      دخول ({g.provider})
                    </a>
                  </div>
                </div>
              ))}
            </div>

            {/* Clean Quick Access Directory Row */}
            <div className="grid gap-3 border-t border-neutral-200/70 pt-8 sm:grid-cols-4">
              {[
                { key: "students" as NavSection, title: "الطلبة", meta: `${state.students.length} طلاب نشطين` },
                { key: "teachers" as NavSection, title: "المدرسين", meta: `${state.teachers.length} مدرسين` },
                { key: "chat" as NavSection, title: "المحادثات", meta: `${unreadChat} رسائل جديدة` },
                { key: "library" as NavSection, title: "المكتبة", meta: `${state.library.length} كتب ومقالات` },
              ].map((card) => (
                <button
                  key={card.key}
                  type="button"
                  onClick={() => setSection(card.key)}
                  className="rounded-xl border border-neutral-200/80 bg-[#FAFAFA] px-4 py-4 text-start transition hover:border-neutral-300 hover:bg-white cursor-pointer"
                >
                  <p className="text-sm font-semibold text-neutral-900">{card.title}</p>
                  <p className="mt-1 text-xs text-neutral-500">{card.meta}</p>
                </button>
              ))}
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
  );
}
