"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const PORTALS = [
  { href: "/dashboard", label: "الأكاديمية والأدوار", badge: "Owner" },
  { href: "/teachers", label: "بوابة المدرس", badge: "Teacher" },
  { href: "/student", label: "بوابة الطالب والألعاب", badge: "Student" },
];

export function PrototypePortalBar() {
  const pathname = usePathname();

  if (process.env.NODE_ENV === "production") {
    return null;
  }

  return (
    <div
      dir="rtl"
      role="navigation"
      aria-label="التبديل بين بوابات النموذج التجريبي"
      className="fixed bottom-4 left-1/2 z-50 flex -translate-x-1/2 items-center gap-1 rounded-full border border-neutral-800 bg-neutral-950/95 p-1.5 text-xs text-white shadow-2xl backdrop-blur"
    >
      <span className="hidden sm:inline rounded-full bg-emerald-500/20 px-2.5 py-1 text-[10px] font-semibold text-emerald-300">
        نموذج تفاعلي
      </span>
      {PORTALS.map((p) => {
        const active = pathname === p.href;
        return (
          <Link
            key={p.href}
            href={p.href}
            className={`flex items-center gap-1.5 whitespace-nowrap rounded-full px-3 py-1.5 font-medium transition ${
              active
                ? "bg-white text-neutral-950"
                : "text-neutral-300 hover:bg-neutral-800 hover:text-white"
            }`}
          >
            <span>{p.label}</span>
            <span
              className={`font-mono text-[10px] ${
                active ? "text-emerald-700" : "text-neutral-500"
              }`}
            >
              {p.badge}
            </span>
          </Link>
        );
      })}
    </div>
  );
}
