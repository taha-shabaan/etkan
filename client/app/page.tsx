import { Suspense } from "react";
import { EntryPortal } from "@/components/auth/EntryPortal";

export default function HomePage() {
  return (
    <Suspense fallback={<div className="min-h-screen bg-[#FAFAFA]" />}>
      <EntryPortal />
    </Suspense>
  );
}
