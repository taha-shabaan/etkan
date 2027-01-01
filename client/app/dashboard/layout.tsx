import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "إتقان — لوحة إدارة الأكاديمية",
  description: "إدارة الحلقات، المعلمين، الطلبة، الأدوار والصلاحيات، والمكتبة.",
};

export default function DashboardLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
