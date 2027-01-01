"use client";

import { useQuery } from "@tanstack/react-query";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { EmptyState, ErrorAlert, LoadingSkeleton } from "@/components/ui/StateBlocks";

export function StudentsPanel({
  slug,
  heading = "الطلبة",
  subtitle = "قائمة الطلبة النشطين وملفات الأطفال المرتبطة بأولياء الأمور ضمن نطاق صلاحياتك",
}: {
  slug: string | null;
  heading?: string;
  subtitle?: string;
}) {
  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
  });

  const students = studentsQuery.data?.students ?? [];

  return (
    <div className="space-y-4" data-testid="students-panel">
      <div>
        <h2 className="text-lg font-semibold tracking-tight text-neutral-950">{heading}</h2>
        <p className="mt-0.5 text-xs text-neutral-500">{subtitle}</p>
      </div>

      {studentsQuery.isLoading ? (
        <LoadingSkeleton rows={3} />
      ) : studentsQuery.isError ? (
        <ErrorAlert
          message={
            studentsQuery.error instanceof ApiError
              ? studentsQuery.error.message
              : "تعذّر تحميل قائمة الطلبة."
          }
          onRetry={() => studentsQuery.refetch()}
        />
      ) : students.length === 0 ? (
        <EmptyState
          title="لا يوجد طلبة مسجلون بعد"
          description="يمكنك دعوة الطلبة أو أولياء الأمور من قسم المعلمين وفريق الأكاديمية عبر رابط دعوة مخصص."
        />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-neutral-200/80 bg-white">
          <table className="w-full text-start text-xs">
            <thead className="border-b border-neutral-100 bg-neutral-50/70 text-neutral-500">
              <tr>
                <th className="px-4 py-2.5 text-start font-medium">الطالب</th>
                <th className="px-4 py-2.5 text-start font-medium">نوع الحساب</th>
                <th className="px-4 py-2.5 text-start font-medium">المعرّف</th>
                <th className="px-4 py-2.5 text-end font-medium">الحالة</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-neutral-100">
              {students.map((st) => (
                <tr key={st.user_id} className="hover:bg-neutral-50/50">
                  <td className="px-4 py-3 font-medium text-neutral-900">
                    {st.first_name} {st.last_name}
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                        st.is_child
                          ? "bg-amber-50 text-amber-800"
                          : "bg-emerald-50 text-emerald-700"
                      }`}
                    >
                      {st.is_child ? "ملف طفل (PIN)" : "طالب بالغ"}
                    </span>
                  </td>
                  <td dir="ltr" className="px-4 py-3 font-mono text-[11px] text-neutral-500">
                    {st.is_child ? `@${st.username ?? ""}` : st.email ?? "—"}
                  </td>
                  <td className="px-4 py-3 text-end text-neutral-600">{st.status}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
