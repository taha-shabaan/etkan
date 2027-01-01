import { Suspense } from "react";
import { StudentWorkspace } from "@/components/student/StudentWorkspace";
import { LoadingSkeleton } from "@/components/ui/StateBlocks";

export default function StudentPage() {
  return (
    <Suspense
      fallback={
        <div className="mx-auto max-w-5xl px-6 py-10">
          <LoadingSkeleton rows={4} />
        </div>
      }
    >
      <StudentWorkspace />
    </Suspense>
  );
}
