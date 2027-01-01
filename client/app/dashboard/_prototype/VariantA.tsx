"use client";

import { useState } from "react";
import type { WorkspaceLocale } from "./DashboardPrototypeShell";
import type { ArProtoActions, EtkanArState, NavSection } from "./mock-data-ar";
import {
  IconBookOpen,
  IconChat,
  IconGroups,
  IconHome,
  IconLibrary,
  IconShield,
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
import { RolesSection } from "./RolesSection";

interface Props {
  state: EtkanArState;
  actions: ArProtoActions;
  initialSection?: NavSection;
  locale?: WorkspaceLocale;
  onToggleLocale?: () => void;
  onRegisterAcademy?: (input: {
    name: string;
    slug: string;
    defaultLocale: WorkspaceLocale;
  }) => Promise<{ ok: boolean; error?: string }>;
}

const LABELS = {
  ar: {
    home: "الرئيسية",
    groups: "الحلقات",
    students: "الطلبة",
    teachers: "المدرسين",
    chat: "المحادثات",
    library: "المكتبة",
    roles: "الأدوار والصلاحيات",
    tuition: "المصاريف",
    newAcademy: "+ تسجيل أكاديمية",
    switchLang: "English (LTR)",
    greeting: (name: string) => `أهلاً، ${name}`,
    scheduledToday: (count: number, academy: string) =>
      `لديك ${count} حلقات مجدولة اليوم في ${academy}`,
    statStudents: "الطلبة النشطون",
    statTeachers: "المدرسون",
    statUnread: "رسائل غير مقروءة",
    statRoles: "الأدوار والصلاحيات",
    liveBadge: "الحلقة القادمة / مباشر الآن",
    joinVia: (provider: string) => `دخول عبر ${provider}`,
    todayGroups: "حلقات اليوم",
    viewAll: "عرض الكل ←",
    libraryTitle: "مكتبة الكتب والمقالات",
    libraryDesc: (n: number) => `${n} كتب ومقالات جاهزة للمدرسين والطلبة`,
    browseLibrary: "تصفح المكتبة ←",
    modalTitle: "تسجيل أكاديمية جديدة",
    modalName: "اسم الأكاديمية",
    modalSlug: "النطاق الفرعي (Subdomain)",
    modalLocale: "اللغة الافتراضية",
    modalSubmit: "إنشاء الأكاديمية",
    modalCancel: "إلغاء",
  },
  en: {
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
    greeting: (name: string) => `Welcome, ${name}`,
    scheduledToday: (count: number, academy: string) =>
      `You have ${count} ClassGroups scheduled today at ${academy}`,
    statStudents: "Active Students",
    statTeachers: "Teachers",
    statUnread: "Unread Messages",
    statRoles: "Roles & Permissions",
    liveBadge: "Upcoming / Live Session",
    joinVia: (provider: string) => `Join via ${provider}`,
    todayGroups: "Today's ClassGroups",
    viewAll: "View all →",
    libraryTitle: "Books & Articles Library",
    libraryDesc: (n: number) => `${n} books and articles ready for Teachers & Students`,
    browseLibrary: "Browse Library →",
    modalTitle: "Register New Academy",
    modalName: "Academy Name",
    modalSlug: "Subdomain Slug",
    modalLocale: "Default Locale",
    modalSubmit: "Create Academy",
    modalCancel: "Cancel",
  },
} as const;

// WINNING LAYOUT (Variant A): Calm Linear-style RTL/LTR sidebar + spacious centered workspace
export function VariantA({
  state,
  actions,
  initialSection = "home",
  locale = "ar",
  onToggleLocale,
  onRegisterAcademy,
}: Props) {
  const [section, setSection] = useState<NavSection>(initialSection);
  const [showRegister, setShowRegister] = useState(false);
  const [regName, setRegName] = useState("");
  const [regSlug, setRegSlug] = useState("");
  const [regLocale, setRegLocale] = useState<WorkspaceLocale>(locale);
  const [regError, setRegError] = useState<string | null>(null);

  const t = LABELS[locale];
  const unreadChat = state.chats.reduce((acc, c) => acc + c.unread, 0);
  const dueCount = state.tuition.filter((item) => item.status !== "مدفوع").length;
  const liveGroup = state.groups.find((g) => g.isLive) ?? state.groups[0];

  const navItems: { key: NavSection; label: string; icon: React.ReactNode }[] = [
    { key: "home", label: t.home, icon: <IconHome /> },
    { key: "groups", label: t.groups, icon: <IconGroups /> },
    { key: "students", label: t.students, icon: <IconStudents /> },
    { key: "teachers", label: t.teachers, icon: <IconTeachers /> },
    { key: "chat", label: t.chat, icon: <IconChat /> },
    { key: "library", label: t.library, icon: <IconLibrary /> },
  ];

  const handleSubmitRegister = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!onRegisterAcademy) return;
    setRegError(null);
    const res = await onRegisterAcademy({
      name: regName,
      slug: regSlug,
      defaultLocale: regLocale,
    });
    if (!res.ok) {
      setRegError(res.error ?? "Error");
      return;
    }
    setShowRegister(false);
    setRegName("");
    setRegSlug("");
  };

  return (
    <div className="flex min-h-screen bg-[#FAFAFA] text-neutral-900">
      {/* Calm Logical-Border Sidebar (RTL right / LTR left via border-e) */}
      <aside className="sticky top-0 flex h-screen w-56 shrink-0 flex-col justify-between border-e border-neutral-200/80 bg-white px-3 py-4">
        <div>
          {/* Academy Brand */}
          <div className="px-2 pb-3">
            <div className="flex items-center gap-2.5">
              <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-600 text-xs font-bold text-white">
                {locale === "en" ? "E" : "إ"}
              </div>
              <div className="min-w-0">
                <p
                  data-testid="academy-name"
                  className="truncate text-sm font-semibold text-neutral-900"
                >
                  {state.academyName}
                </p>
                <p
                  data-testid="academy-subdomain"
                  className="truncate font-mono text-[10px] text-neutral-400"
                >
                  {state.subdomain}
                </p>
              </div>
            </div>
            {onRegisterAcademy && (
              <button
                type="button"
                data-testid="open-register-academy"
                onClick={() => {
                  setRegLocale(locale);
                  setRegError(null);
                  setShowRegister(true);
                }}
                className="mt-2.5 w-full rounded-md border border-neutral-200/80 bg-neutral-50 px-2 py-1 text-[11px] font-medium text-neutral-600 transition hover:border-neutral-300 hover:text-neutral-900 cursor-pointer"
              >
                {t.newAcademy}
              </button>
            )}
          </div>

          {/* Primary Nav */}
          <nav className="mt-1 space-y-0.5">
            {navItems.map((item) => {
              const active = section === item.key;
              return (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => setSection(item.key)}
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
                  {item.key === "chat" && unreadChat > 0 && (
                    <span className="rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] font-medium text-white">
                      {unreadChat}
                    </span>
                  )}
                </button>
              );
            })}
          </nav>

          <div className="my-3 border-t border-neutral-100" />

          <div className="space-y-0.5">
            <button
              type="button"
              onClick={() => setSection("roles")}
              className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-[13px] transition cursor-pointer ${
                section === "roles"
                  ? "bg-neutral-100 font-medium text-neutral-950"
                  : "text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900"
              }`}
            >
              <span className="flex items-center gap-2.5">
                <span className={section === "roles" ? "text-emerald-700" : "text-neutral-400"}>
                  <IconShield />
                </span>
                {t.roles}
              </span>
            </button>

            <button
              type="button"
              onClick={() => setSection("tuition")}
              className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-[13px] transition cursor-pointer ${
                section === "tuition"
                  ? "bg-neutral-100 font-medium text-neutral-950"
                  : "text-neutral-600 hover:bg-neutral-50 hover:text-neutral-900"
              }`}
            >
              <span className="flex items-center gap-2.5">
                <span className={section === "tuition" ? "text-emerald-700" : "text-neutral-400"}>
                  <IconWallet />
                </span>
                {t.tuition}
              </span>
              {dueCount > 0 && (
                <span className="rounded-full bg-amber-100 px-1.5 py-0.5 text-[10px] font-medium text-amber-800">
                  {dueCount}
                </span>
              )}
            </button>
          </div>
        </div>

        {/* Profile Footer + RTL/LTR Toggle */}
        <div className="space-y-2.5 border-t border-neutral-100 px-2 pt-3">
          {onToggleLocale && (
            <button
              type="button"
              data-testid="locale-toggle"
              onClick={onToggleLocale}
              className="w-full rounded-md border border-neutral-200 px-2.5 py-1 text-[11px] font-medium text-neutral-700 transition hover:bg-neutral-50 cursor-pointer"
            >
              {t.switchLang}
            </button>
          )}
          <div>
            <p className="text-xs font-medium text-neutral-900">{state.ownerName}</p>
            <p className="text-[11px] text-neutral-400">{state.ownerRole}</p>
          </div>
        </div>
      </aside>

      {/* Main Content Canvas */}
      <main className="flex-1 px-8 py-8 pb-28">
        <div className="mx-auto max-w-4xl">
          {state.toastNote && (
            <div className="mb-5 rounded-lg border border-emerald-200 bg-emerald-50/70 px-4 py-2 text-xs text-emerald-900">
              {state.toastNote}
            </div>
          )}

          {section === "home" && (
            <div className="space-y-8">
              {/* Calm Greeting + Daily Ayah */}
              <div className="flex flex-wrap items-end justify-between gap-4 border-b border-neutral-200/70 pb-6">
                <div>
                  <h1 className="text-2xl font-semibold tracking-tight text-neutral-950">
                    {t.greeting(state.ownerName.split(" ")[0])}
                  </h1>
                  <p className="mt-1 text-sm text-neutral-500">
                    {t.scheduledToday(state.groups.length, state.academyName)}
                  </p>
                </div>
                <div className="text-end">
                  <p className="text-sm font-medium text-emerald-800">
                    {state.todayAyah.text}
                  </p>
                  <p className="text-[11px] text-neutral-400">{state.todayAyah.ref}</p>
                </div>
              </div>

              {/* Minimal Stat Row */}
              <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
                {[
                  { label: t.statStudents, value: state.students.length, target: "students" as NavSection },
                  { label: t.statTeachers, value: state.teachers.length, target: "teachers" as NavSection },
                  { label: t.statUnread, value: unreadChat, target: "chat" as NavSection },
                  { label: t.statRoles, value: "RBAC", target: "roles" as NavSection },
                ].map((stat) => (
                  <button
                    key={stat.label}
                    type="button"
                    onClick={() => setSection(stat.target)}
                    className="rounded-xl border border-neutral-200/80 bg-white px-5 py-4 text-start transition hover:border-neutral-300 cursor-pointer"
                  >
                    <p className="text-xs text-neutral-500">{stat.label}</p>
                    <p className="mt-1.5 text-2xl font-semibold text-neutral-900">
                      {stat.value}
                    </p>
                  </button>
                ))}
              </div>

              {/* Primary Focus: Live Now */}
              {liveGroup && (
                <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-emerald-200/80 bg-white px-6 py-5">
                  <div className="space-y-1">
                    <div className="flex items-center gap-2 text-xs font-medium text-emerald-700">
                      <span className="h-2 w-2 rounded-full bg-emerald-500" />
                      {t.liveBadge}
                    </div>
                    <h2 className="text-base font-semibold text-neutral-900">
                      {liveGroup.name}
                    </h2>
                    <p className="text-xs text-neutral-500">
                      {liveGroup.progressLabel} · {liveGroup.timeLabel} · {liveGroup.studentsCount}
                    </p>
                  </div>
                  <a
                    href={liveGroup.meetingUrl}
                    target="_blank"
                    rel="noreferrer"
                    className="inline-flex items-center gap-2 rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white transition hover:bg-emerald-700"
                  >
                    <IconVideo /> {t.joinVia(liveGroup.provider)}
                  </a>
                </div>
              )}

              {/* Simple Today's List */}
              <div className="space-y-3">
                <div className="flex items-center justify-between">
                  <h3 className="text-sm font-semibold text-neutral-800">{t.todayGroups}</h3>
                  <button
                    type="button"
                    onClick={() => setSection("groups")}
                    className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
                  >
                    {t.viewAll}
                  </button>
                </div>
                <div className="divide-y divide-neutral-100 rounded-xl border border-neutral-200/80 bg-white">
                  {state.groups.map((g) => (
                    <div
                      key={g.id}
                      className="flex items-center justify-between px-5 py-3.5 text-sm"
                    >
                      <div>
                        <p className="font-medium text-neutral-900">{g.name}</p>
                        <p className="text-xs text-neutral-400">
                          {g.teacher} · {g.progressLabel}
                        </p>
                      </div>
                      <span className="text-xs text-neutral-500">{g.timeLabel}</span>
                    </div>
                  ))}
                </div>
              </div>

              {/* Quiet Library Shortcut */}
              <div className="flex items-center justify-between rounded-xl border border-neutral-200/80 bg-white px-5 py-4">
                <div className="flex items-center gap-3">
                  <span className="text-neutral-400">
                    <IconBookOpen />
                  </span>
                  <div>
                    <p className="text-sm font-medium text-neutral-900">
                      {t.libraryTitle}
                    </p>
                    <p className="text-xs text-neutral-400">
                      {t.libraryDesc(state.library.length)}
                    </p>
                  </div>
                </div>
                <button
                  type="button"
                  onClick={() => setSection("library")}
                  className="text-xs font-medium text-emerald-700 hover:underline cursor-pointer"
                >
                  {t.browseLibrary}
                </button>
              </div>
            </div>
          )}

          {section === "groups" && <GroupsSection state={state} actions={actions} />}
          {section === "students" && <StudentsSection state={state} actions={actions} />}
          {section === "teachers" && <TeachersSection state={state} actions={actions} />}
          {section === "chat" && <ChatSection state={state} actions={actions} />}
          {section === "library" && <LibrarySection state={state} actions={actions} />}
          {section === "roles" && <RolesSection />}
          {section === "tuition" && <TuitionSection state={state} actions={actions} />}
        </div>
      </main>

      {/* Register Academy Modal */}
      {showRegister && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-4">
          <form
            onSubmit={handleSubmitRegister}
            className="w-full max-w-md space-y-4 rounded-xl border border-neutral-200 bg-white p-6 shadow-lg"
          >
            <h2 className="text-base font-semibold text-neutral-900">
              {t.modalTitle}
            </h2>
            {regError && (
              <p className="rounded-md bg-red-50 px-3 py-2 text-xs text-red-700">
                {regError}
              </p>
            )}
            <div className="space-y-1">
              <label className="block text-xs font-medium text-neutral-700">
                {t.modalName}
              </label>
              <input
                type="text"
                data-testid="register-academy-name"
                value={regName}
                onChange={(e) => setRegName(e.target.value)}
                placeholder={locale === "en" ? "Iqra Academy" : "أكاديمية اقرأ"}
                className="w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
              />
            </div>
            <div className="space-y-1">
              <label className="block text-xs font-medium text-neutral-700">
                {t.modalSlug}
              </label>
              <div className="flex items-center gap-1.5" dir="ltr">
                <input
                  type="text"
                  data-testid="register-academy-slug"
                  value={regSlug}
                  onChange={(e) => setRegSlug(e.target.value)}
                  placeholder="iqra-academy"
                  className="w-full rounded-lg border border-neutral-200 px-3 py-2 font-mono text-sm outline-none focus:border-emerald-600"
                />
                <span className="text-xs font-mono text-neutral-400">
                  .etkan.com
                </span>
              </div>
            </div>
            <div className="space-y-1">
              <label className="block text-xs font-medium text-neutral-700">
                {t.modalLocale}
              </label>
              <select
                data-testid="register-academy-locale"
                value={regLocale}
                onChange={(e) =>
                  setRegLocale(e.target.value === "en" ? "en" : "ar")
                }
                className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
              >
                <option value="ar">العربية (RTL)</option>
                <option value="en">English (LTR)</option>
              </select>
            </div>
            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => setShowRegister(false)}
                className="rounded-lg border border-neutral-200 px-3.5 py-1.5 text-xs font-medium text-neutral-600 hover:bg-neutral-50 cursor-pointer"
              >
                {t.modalCancel}
              </button>
              <button
                type="submit"
                data-testid="register-academy-submit"
                className="rounded-lg bg-emerald-600 px-4 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 cursor-pointer"
              >
                {t.modalSubmit}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
