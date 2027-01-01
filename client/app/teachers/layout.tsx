import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "إتقان — بوابة المعلم",
  description: "إدارة حصصك اليومية، تسجيل التسميع، إسناد الألعاب، ومحادثة الطلبة وأولياء الأمور.",
};

export default function TeachersLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
