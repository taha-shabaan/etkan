import { Suspense } from "react";
import { TeacherWorkspace } from "@/components/teachers/TeacherWorkspace";
import { LoadingSkeleton } from "@/components/ui/StateBlocks";

export default function TeachersPage() {
  return (
    <Suspense
      fallback={
        <div className="mx-auto max-w-5xl px-6 py-10">
          <LoadingSkeleton rows={4} />
        </div>
      }
    >
      <TeacherWorkspace />
    </Suspense>
  );
}
