import { Suspense } from "react";
import { AcademyWorkspace } from "@/components/dashboard/AcademyWorkspace";
import { LoadingSkeleton } from "@/components/ui/StateBlocks";

export default function DashboardPage() {
  return (
    <Suspense
      fallback={
        <div className="mx-auto max-w-5xl px-6 py-10">
          <LoadingSkeleton rows={4} />
        </div>
      }
    >
      <AcademyWorkspace />
    </Suspense>
  );
}
