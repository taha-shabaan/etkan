import Link from "next/link";

const WORKSPACES = [
  {
    href: "/dashboard",
    title: "لوحة الأكاديمية",
    desc: "إدارة المعلمين والحلقات والأدوار والصلاحيات (RBAC) والمكتبة ودعوة الأعضاء.",
  },
  {
    href: "/teachers",
    title: "بوابة المعلم",
    desc: "الحصص المباشرة، تسجيل التسميع وتقدم العربية، إسناد الألعاب، وطلبتك المعزولون.",
  },
  {
    href: "/student",
    title: "بوابة الطالب وولي الأمر",
    desc: "متابعة الحفظ والتقدم، مبدّل ملفات الأطفال (Child Profiles)، الألعاب التعليمية، والمحادثات الآمنة.",
  },
  {
    href: "/chat",
    title: "المحادثات الآمنة",
    desc: "تواصل فوري بين المعلم والطالب مع رؤية تلقائية لولي الأمر وملاحظات صوتية للتجويد.",
  },
];

export default function Home() {
  return (
    <div dir="rtl" className="flex min-h-screen flex-col justify-between bg-[#FAFAFA] px-6 py-14 text-neutral-900">
      <main className="mx-auto w-full max-w-4xl space-y-10">
        <div className="flex flex-wrap items-center justify-between gap-4 border-b border-neutral-200/80 pb-6">
          <div className="flex items-center gap-3">
            <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-emerald-600 text-base font-bold text-white">
              إ
            </span>
            <div>
              <h1 className="text-xl font-semibold tracking-tight text-neutral-950">
                إتقان — مساحة الأكاديميات القرآنية والعربية
              </h1>
              <p className="text-xs text-neutral-500">
                بيئة خاصة لكل أكاديمية ومعلم بعزل كامل للبيانات ودعم عربي RTL وإنجليزي LTR
              </p>
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Link
              href="/login"
              className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white transition hover:bg-emerald-700"
            >
              تسجيل الدخول
            </Link>
            <Link
              href="/child-login"
              className="rounded-lg border border-neutral-200 bg-white px-4 py-2 text-xs font-medium text-neutral-700 transition hover:bg-neutral-50"
            >
              دخول الطفل (PIN)
            </Link>
          </div>
        </div>

        <div className="grid gap-4 sm:grid-cols-2">
          {WORKSPACES.map((item) => (
            <Link
              key={item.href}
              href={item.href}
              className="group rounded-xl border border-neutral-200/80 bg-white p-5 transition hover:border-emerald-300"
            >
              <div className="flex items-center justify-between gap-2">
                <h2 className="text-sm font-semibold text-neutral-950 group-hover:text-emerald-800">
                  {item.title}
                </h2>
                <span className="text-xs text-emerald-700">←</span>
              </div>
              <p className="mt-1.5 text-xs leading-relaxed text-neutral-500">
                {item.desc}
              </p>
            </Link>
          ))}
        </div>
      </main>

      <footer className="mx-auto mt-12 w-full max-w-4xl border-t border-neutral-200/70 pt-5 text-xs text-neutral-500">
        إتقان · منصة خاصة لإدارة أكاديميات القرآن واللغة العربية
      </footer>
    </div>
  );
}
