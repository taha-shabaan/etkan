import type { Metadata } from "next";
import { IBM_Plex_Sans_Arabic } from "next/font/google";
import { QueryProvider } from "@/components/providers/QueryProvider";
import "./globals.css";

const ibmPlexArabic = IBM_Plex_Sans_Arabic({
  subsets: ["arabic", "latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-ibm-arabic",
});

export const metadata: Metadata = {
  title: "إتقان — مساحة الأكاديميات القرآنية",
  description: "منصة خاصة لإدارة أكاديميات القرآن واللغة العربية، الحلقات، الأدوار، والأسر.",
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="ar"
      dir="rtl"
      className={`${ibmPlexArabic.variable} h-full antialiased`}
    >
      <body
        className="min-h-full bg-[#FAFAFA] text-neutral-900"
        style={{ fontFamily: "var(--font-ibm-arabic), system-ui, sans-serif" }}
      >
        <QueryProvider>{children}</QueryProvider>
      </body>
    </html>
  );
}
