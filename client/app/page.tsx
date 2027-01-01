import Link from "next/link";

const PORTALS = [
  {
    href: "/dashboard",
    title: "لوحة الأكاديمية",
    desc: "إدارة المدرسين والحلقات والأدوار والصلاحيات (RBAC) ودعوة الأعضاء.",
  },
  {
    href: "/teachers",
    title: "بوابة المدرس",
    desc: "عرض حلقات وطلاب المدرس المعزولين، وتجربة صلاحيات الأدوار.",
  },
  {
    href: "/student",
    title: "بوابة الطالب وولي الأمر",
    desc: "متابعة الأبناء عبر مبدّل ملفات الأطفال (Child Profiles) والألعاب التعليمية.",
  },
  {
    href: "/login",
    title: "تسجيل الدخول",
    desc: "دخول المالك والمدير والمدرس وولي الأمر عبر جلسة HttpOnly آمنة.",
  },
  {
    href: "/child-login",
    title: "دخول الطالب الصغير (PIN)",
    desc: "دخول مبسّط للأطفال بدون بريد إلكتروني عبر اسم المستخدم ورمز PIN.",
  },
];

export default function Home() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-[#FAFAFA] px-6 py-16 text-neutral-900">
      <main className="w-full max-w-3xl space-y-8">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-600 text-base font-bold text-white">
            إ
          </span>
          <div>
            <h1 className="text-2xl font-semibold tracking-tight text-neutral-950">
              إتقان — مساحة الأكاديميات القرآنية
            </h1>
            <p className="mt-0.5 text-sm text-neutral-500">
              منصة خاصة لإدارة أكاديميات القرآن واللغة العربية بنطاق فرعي مستقل لكل أكاديمية.
            </p>
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          {PORTALS.map((portal) => (
            <Link
              key={portal.href}
              href={portal.href}
              className="group rounded-xl border border-neutral-200/80 bg-white p-5 transition hover:border-emerald-300"
            >
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-semibold text-neutral-950 group-hover:text-emerald-800">
                  {portal.title}
                </h2>
                <span className="text-xs text-neutral-400 transition group-hover:text-emerald-700">
                  ←
                </span>
              </div>
              <p className="mt-1.5 text-xs leading-relaxed text-neutral-500">
                {portal.desc}
              </p>
            </Link>
          ))}
        </div>
      </main>
    </div>
  );
}
