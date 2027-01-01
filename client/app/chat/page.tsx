"use client";

import Link from "next/link";
import { useSession } from "@/components/auth/useSession";
import { LiveChatPanel } from "@/components/communication/LiveChatPanel";

export default function ChatPage() {
  const session = useSession();

  const dir = session.me?.academy.direction ?? "rtl";

  return (
    <div dir={dir} className="min-h-screen bg-[#FAFAFA] px-6 py-8 text-neutral-900">
      <div className="mx-auto max-w-5xl space-y-6">
        <div className="flex items-center justify-between border-b border-neutral-200/80 pb-4">
          <div className="flex items-center gap-2.5">
            <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-600 text-xs font-bold text-white">
              إ
            </div>
            <span className="text-sm font-semibold text-neutral-900">
              {session.me?.academy.name ?? "إتقان"} — المحادثات
            </span>
          </div>
          <Link href="/dashboard" className="text-xs font-medium text-emerald-700 hover:underline">
            العودة إلى لوحة التحكم
          </Link>
        </div>

        {session.isLoading ? (
          <div className="rounded-xl border border-neutral-200/80 bg-white p-6 text-center text-xs text-neutral-500">
            جارٍ التحقق من الجلسة...
          </div>
        ) : !session.isAuthenticated || !session.me ? (
          <div className="rounded-xl border border-neutral-200/80 bg-white p-8 text-center space-y-3">
            <p className="text-sm font-medium text-neutral-900">
              يرجى تسجيل الدخول للوصول إلى محادثات الأكاديمية الآمنة
            </p>
            <Link
              href="/login"
              className="inline-flex rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700"
            >
              تسجيل الدخول
            </Link>
          </div>
        ) : (
          <LiveChatPanel
            slug={session.slug}
            currentUserId={session.me.user.id}
            canModerateAll={session.hasPermission("chat.moderate_all")}
            canPostAnnouncements={
              session.hasPermission("chat.moderate_all") ||
              session.hasPermission("groups.manage") ||
              session.hasPermission("sessions.conduct")
            }
          />
        )}
      </div>
    </div>
  );
}
