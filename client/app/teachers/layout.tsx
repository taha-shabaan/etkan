import type { ReactNode } from "react";
import { IBM_Plex_Sans_Arabic } from "next/font/google";

const ibmPlexArabic = IBM_Plex_Sans_Arabic({
  subsets: ["arabic", "latin"],
  weight: ["400", "500", "600", "700"],
  variable: "--font-ibm-arabic",
});

export const metadata = {
  title: "بوابة المدرس | إتقان",
};

export default function TeachersLayout({ children }: { children: ReactNode }) {
  return (
    <div
      dir="rtl"
      lang="ar"
      className={`${ibmPlexArabic.variable} fixed inset-0 z-40 overflow-y-auto bg-[#FAFAFA] text-neutral-900 antialiased`}
      style={{ fontFamily: "var(--font-ibm-arabic), system-ui, sans-serif" }}
    >
      {children}
    </div>
  );
}
