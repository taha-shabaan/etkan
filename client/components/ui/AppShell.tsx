"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { IconClose, IconGlobe, IconLogOut, IconMenu } from "./icons";

export interface NavItem<T extends string = string> {
  key: T;
  label: string;
  icon: React.ReactNode;
  badge?: string | number;
}

export interface AppShellProps<T extends string = string> {
  dir: "rtl" | "ltr";
  lang: "ar" | "en";
  testId?: string;
  academyName: string;
  subdomain: string;
  portalLabel: string;
  navItems: NavItem<T>[];
  activeKey: T;
  onSelect: (key: T) => void;
  userName?: string | null;
  userSubtitle?: string | null;
  onToggleLocale?: () => void;
  localeLabel?: string;
  onLogout?: () => void;
  sidebarExtra?: React.ReactNode;
  headerActions?: React.ReactNode;
  portalLinks?: Array<{ href: string; label: string }>;
  children: React.ReactNode;
}

export function AppShell<T extends string = string>({
  dir,
  lang,
  testId,
  academyName,
  subdomain,
  portalLabel,
  navItems,
  activeKey,
  onSelect,
  userName,
  userSubtitle,
  onToggleLocale,
  localeLabel,
  onLogout,
  sidebarExtra,
  headerActions,
  portalLinks,
  children,
}: AppShellProps<T>) {
  const [mobileOpen, setMobileOpen] = useState(false);

  useEffect(() => {
    if (!mobileOpen) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setMobileOpen(false);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [mobileOpen]);

  const renderNavContent = (isMobile: boolean) => (
    <div className="flex h-full flex-col justify-between">
      <div className="space-y-5">
        {/* Academy Brand Header */}
        <div className="flex items-center justify-between gap-2 px-2">
          <div className="flex min-w-0 items-center gap-2.5">
            <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-emerald-600 text-xs font-bold text-white">
              إ
            </div>
            <div className="min-w-0">
              <p
                data-testid="academy-name"
                className="truncate text-sm font-semibold tracking-tight text-neutral-950"
              >
                {academyName}
              </p>
              <p
                data-testid="academy-subdomain"
                dir="ltr"
                className="truncate font-mono text-[11px] text-neutral-500"
              >
                {subdomain}
              </p>
            </div>
          </div>
          {isMobile && (
            <button
              type="button"
              data-testid="mobile-menu-close"
              aria-label={lang === "en" ? "Close menu" : "إغلاق القائمة"}
              onClick={() => setMobileOpen(false)}
              className="rounded-lg p-1.5 text-neutral-500 hover:bg-neutral-100 cursor-pointer"
            >
              <IconClose />
            </button>
          )}
        </div>

        <div className="px-2">
          <span className="inline-flex items-center rounded-md bg-neutral-100 px-2 py-0.5 text-[11px] font-medium text-neutral-600">
            {portalLabel}
          </span>
        </div>

        {sidebarExtra && <div className="px-1">{sidebarExtra}</div>}

        {/* Navigation */}
        <nav aria-label={portalLabel} className="space-y-0.5">
          {navItems.map((item) => {
            const active = item.key === activeKey;
            return (
              <button
                key={item.key}
                type="button"
                aria-current={active ? "page" : undefined}
                onClick={() => {
                  onSelect(item.key);
                  setMobileOpen(false);
                }}
                className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-[13px] transition duration-150 cursor-pointer ${
                  active
                    ? "bg-emerald-50/80 font-medium text-emerald-950"
                    : "text-neutral-600 hover:bg-neutral-100/70 hover:text-neutral-950"
                }`}
              >
                <span className="flex min-w-0 items-center gap-2.5">
                  <span className={active ? "text-emerald-700" : "text-neutral-400"}>
                    {item.icon}
                  </span>
                  <span className="truncate">{item.label}</span>
                </span>
                {item.badge !== undefined && (
                  <span className="tabular-nums rounded-full bg-neutral-100 px-1.5 py-0.5 text-[10px] font-medium text-neutral-600">
                    {item.badge}
                  </span>
                )}
              </button>
            );
          })}
        </nav>

        {portalLinks && portalLinks.length > 0 && (
          <div className="border-t border-neutral-100 pt-3 space-y-1">
            {portalLinks.map((lnk) => (
              <Link
                key={lnk.href}
                href={lnk.href}
                className="block rounded-lg px-2.5 py-1.5 text-xs text-neutral-500 transition hover:bg-neutral-100/70 hover:text-neutral-900"
              >
                {lnk.label}
              </Link>
            ))}
          </div>
        )}
      </div>

      {/* Footer Utilities */}
      <div className="space-y-2.5 border-t border-neutral-100 pt-4">
        {userName && (
          <div className="px-2">
            <p className="truncate text-xs font-medium text-neutral-900">{userName}</p>
            {userSubtitle && (
              <p className="truncate text-[11px] text-neutral-500">{userSubtitle}</p>
            )}
          </div>
        )}
        <div className="flex flex-wrap items-center gap-1.5 px-1">
          {onToggleLocale && (
            <button
              type="button"
              data-testid="locale-toggle"
              onClick={onToggleLocale}
              className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-[11px] font-medium text-neutral-700 transition hover:bg-neutral-50 cursor-pointer"
            >
              <IconGlobe />
              <span>{localeLabel ?? (lang === "ar" ? "English (LTR)" : "العربية (RTL)")}</span>
            </button>
          )}
          {onLogout && (
            <button
              type="button"
              data-testid="logout-btn"
              onClick={onLogout}
              title={lang === "ar" ? "تسجيل الخروج" : "Sign out"}
              className="inline-flex items-center justify-center gap-1 rounded-lg border border-neutral-200 bg-white px-2.5 py-1.5 text-[11px] font-medium text-neutral-600 transition hover:border-rose-200 hover:bg-rose-50 hover:text-rose-700 cursor-pointer"
            >
              <IconLogOut />
              <span>{lang === "ar" ? "خروج" : "Exit"}</span>
            </button>
          )}
        </div>
      </div>
    </div>
  );

  return (
    <div
      data-testid={testId}
      dir={dir}
      lang={lang}
      className="flex min-h-screen bg-[#FAFAFA] text-neutral-900"
    >
      {/* Desktop Sidebar */}
      <aside className="hidden w-64 shrink-0 border-e border-neutral-200/80 bg-white px-3 py-5 lg:block">
        <div className="sticky top-5 h-[calc(100vh-2.5rem)]">{renderNavContent(false)}</div>
      </aside>

      {/* Mobile Drawer */}
      {mobileOpen && (
        <div data-testid="mobile-drawer" className="fixed inset-0 z-50 flex lg:hidden">
          <div
            className="fixed inset-0 bg-neutral-950/30"
            onClick={() => setMobileOpen(false)}
          />
          <div className="relative z-10 flex w-72 max-w-[85vw] flex-col border-e border-neutral-200 bg-white px-3 py-5">
            {renderNavContent(true)}
          </div>
        </div>
      )}

      {/* Main Canvas */}
      <div className="flex min-w-0 flex-1 flex-col">
        {/* Top Mobile Bar + Optional Header Actions */}
        <header className="sticky top-0 z-30 flex items-center justify-between gap-3 border-b border-neutral-200/80 bg-white/95 px-4 py-3 backdrop-blur-xs lg:px-8">
          <div className="flex items-center gap-2.5">
            <button
              type="button"
              data-testid="mobile-menu-open"
              aria-label={lang === "en" ? "Open menu" : "فتح القائمة"}
              onClick={() => setMobileOpen(true)}
              className="rounded-lg border border-neutral-200 p-1.5 text-neutral-700 hover:bg-neutral-50 lg:hidden cursor-pointer"
            >
              <IconMenu />
            </button>
            <span className="text-xs font-medium text-neutral-600 lg:hidden">
              {academyName}
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2">{headerActions}</div>
        </header>

        <main className="mx-auto w-full max-w-5xl flex-1 px-4 py-6 lg:px-8 lg:py-8">
          {children}
        </main>
      </div>
    </div>
  );
}
