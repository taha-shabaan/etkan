import Link from "next/link";

export default function NotFound() {
  return (
    <div
      dir="rtl"
      className="flex min-h-screen items-center justify-center bg-[#FAFAFA] px-6 py-16 text-neutral-900"
    >
      <div className="w-full max-w-md rounded-2xl border border-neutral-200/80 bg-white p-8 text-center space-y-4">
        <p className="font-mono text-2xl font-semibold text-emerald-700">404</p>
        <h1 className="text-base font-semibold text-neutral-950">
          الصفحة المطلوبة غير موجودة
        </h1>
        <p className="text-xs leading-relaxed text-neutral-500">
          تحقق من الرابط أو عد إلى لوحة الأكاديمية أو صفحة تسجيل الدخول.
        </p>
        <div className="flex items-center justify-center gap-2 pt-1">
          <Link
            href="/dashboard"
            className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white transition hover:bg-emerald-700"
          >
            لوحة الأكاديمية
          </Link>
          <Link
            href="/login"
            className="rounded-lg border border-neutral-200 bg-white px-4 py-2 text-xs font-medium text-neutral-700 transition hover:bg-neutral-50"
          >
            تسجيل الدخول
          </Link>
        </div>
      </div>
    </div>
  );
}
