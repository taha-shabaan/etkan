import { Suspense } from "react";
import { StudentPortal } from "./_prototype/StudentPortal";

export default function StudentPage() {
  return (
    <Suspense
      fallback={
        <div className="flex min-h-screen items-center justify-center bg-[#FAFAFA] text-sm text-neutral-500">
          جارٍ التحميل...
        </div>
      }
    >
      <StudentPortal />
    </Suspense>
  );
}
