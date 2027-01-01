import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "إتقان — بوابة الطالب وولي الأمر",
  description: "متابعة الحفظ والتقدم، الألعاب التعليمية، ملفات الأطفال، والمحادثات الآمنة.",
};

export default function StudentLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
