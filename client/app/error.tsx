"use client";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <div
      dir="rtl"
      className="flex min-h-screen items-center justify-center bg-[#FAFAFA] px-6 py-16 text-neutral-900"
    >
      <div className="w-full max-w-md rounded-2xl border border-neutral-200/80 bg-white p-8 text-center space-y-4">
        <div className="mx-auto flex h-10 w-10 items-center justify-center rounded-xl bg-rose-50 text-sm font-bold text-rose-700">
          !
        </div>
        <h1 className="text-base font-semibold text-neutral-950">
          حدث خطأ غير متوقع في الصفحة
        </h1>
        <p className="text-xs leading-relaxed text-neutral-500">
          {error.message || "تعذّر عرض هذه الشاشة حالياً. يمكنك إعادة المحاولة دون فقدان بياناتك."}
        </p>
        <button
          type="button"
          onClick={reset}
          className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white transition hover:bg-emerald-700 cursor-pointer"
        >
          إعادة المحاولة
        </button>
      </div>
    </div>
  );
}
