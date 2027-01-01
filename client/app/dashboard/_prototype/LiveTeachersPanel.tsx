"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ApiError,
  api,
  type ClassGroupView,
  type DeactivateTeacherResult,
} from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { IconPlus } from "./icons";

export function LiveTeachersPanel({
  slug,
  canManageTeachers,
  canManageGroups,
  canInviteStudents,
}: {
  slug: string | null;
  canManageTeachers: boolean;
  canManageGroups: boolean;
  canInviteStudents: boolean;
}) {
  const queryClient = useQueryClient();

  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [showInvite, setShowInvite] = useState(false);
  const [inviteRole, setInviteRole] = useState<"teacher" | "student" | "guardian">("teacher");
  const [inviteEmail, setInviteEmail] = useState("");
  const [lastInviteUrl, setLastInviteUrl] = useState<string | null>(null);

  const [showNewGroup, setShowNewGroup] = useState(false);
  const [groupName, setGroupName] = useState("");
  const [groupSubject, setGroupSubject] = useState("quran");
  const [groupTeacherId, setGroupTeacherId] = useState("");
  const [groupMax, setGroupMax] = useState(5);

  const [deactivatedInfo, setDeactivatedInfo] = useState<DeactivateTeacherResult | null>(null);
  const [reassignTarget, setReassignTarget] = useState<ClassGroupView | null>(null);
  const [newTeacherId, setNewTeacherId] = useState("");
  const [reassignReason, setReassignReason] = useState("");

  const teachersQuery = useQuery({
    queryKey: queryKeys.teachers(slug),
    queryFn: () => api.listTeachers(slug),
    enabled: canManageTeachers,
  });

  const groupsQuery = useQuery({
    queryKey: queryKeys.classGroups(slug),
    queryFn: () => api.listClassGroups(slug),
  });

  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
  });

  const reassignmentsQuery = useQuery({
    queryKey: queryKeys.reassignments(slug, reassignTarget?.id ?? ""),
    queryFn: () => api.listClassGroupReassignments(reassignTarget!.id, slug),
    enabled: Boolean(reassignTarget),
  });

  const invalidateRoster = () => {
    queryClient.invalidateQueries({ queryKey: queryKeys.teachers(slug) });
    queryClient.invalidateQueries({ queryKey: queryKeys.classGroups(slug) });
    queryClient.invalidateQueries({ queryKey: queryKeys.students(slug) });
  };

  const inviteMutation = useMutation({
    mutationFn: () =>
      api.createInvitation(
        {
          role_code: inviteRole,
          invited_email: inviteEmail.trim() || undefined,
          max_uses: 1,
        },
        slug
      ),
    onSuccess: (res) => {
      const origin = typeof window !== "undefined" ? window.location.origin : "";
      const localJoin = `${origin}/join/${res.code}${slug ? `?academy=${encodeURIComponent(slug)}` : ""}`;
      setLastInviteUrl(localJoin);
      setInviteEmail("");
      setNotice({ kind: "ok", text: "تم إنشاء رابط الدعوة بنجاح." });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء الدعوة.",
      });
    },
  });

  const createGroupMutation = useMutation({
    mutationFn: () =>
      api.createClassGroup(
        {
          name: groupName.trim(),
          subject_code: groupSubject,
          teacher_id: groupTeacherId,
          max_students: Number(groupMax),
        },
        slug
      ),
    onSuccess: () => {
      setGroupName("");
      setShowNewGroup(false);
      setNotice({ kind: "ok", text: "تم إنشاء الحلقة بنجاح." });
      invalidateRoster();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء الحلقة.",
      });
    },
  });

  const deactivateMutation = useMutation({
    mutationFn: (teacherId: string) => api.deactivateTeacher(teacherId, slug),
    onSuccess: (res) => {
      setDeactivatedInfo(res);
      setNotice({
        kind: "ok",
        text:
          res.active_class_groups.length > 0
            ? `تم إيقاف المدرس مع حفظ سجله التاريخي. توجد ${res.active_class_groups.length} حلقة تحتاج إعادة تعيين.`
            : "تم إيقاف المدرس مع حفظ سجله التاريخي.",
      });
      invalidateRoster();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إيقاف المدرس.",
      });
    },
  });

  const reassignMutation = useMutation({
    mutationFn: () =>
      api.reassignClassGroup(
        reassignTarget!.id,
        { new_teacher_id: newTeacherId, reason: reassignReason.trim() },
        slug
      ),
    onSuccess: () => {
      setNotice({ kind: "ok", text: "تمت إعادة تعيين الحلقة وتوثيق السجل التاريخي." });
      setReassignReason("");
      setNewTeacherId("");
      setDeactivatedInfo((prev) =>
        prev
          ? {
              ...prev,
              active_class_groups: prev.active_class_groups.filter(
                (g) => g.id !== reassignTarget?.id
              ),
            }
          : null
      );
      if (reassignTarget) {
        queryClient.invalidateQueries({
          queryKey: queryKeys.reassignments(slug, reassignTarget.id),
        });
      }
      invalidateRoster();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إعادة تعيين الحلقة.",
      });
    },
  });

  const teachers = teachersQuery.data?.teachers ?? [];
  const activeTeachers = teachers.filter((t) => t.status === "active");
  const groups = groupsQuery.data?.class_groups ?? [];
  const students = studentsQuery.data?.students ?? [];

  const teacherNameById = (id: string) => {
    const found = teachers.find((t) => t.user_id === id);
    return found ? `${found.first_name} ${found.last_name}` : id.slice(0, 8);
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            المدرسين وفريق الأكاديمية
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            بيانات حيّة من الخادم — عزل كامل بين المدرسين، دعوات مخصّصة، وإعادة تعيين تحفظ السجل التاريخي
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {canManageGroups && (
            <button
              type="button"
              onClick={() => {
                setShowNewGroup((v) => !v);
                if (!groupTeacherId && activeTeachers[0]) {
                  setGroupTeacherId(activeTeachers[0].user_id);
                }
              }}
              className="inline-flex items-center gap-1.5 rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs font-medium text-neutral-800 transition hover:bg-neutral-50 cursor-pointer"
            >
              <IconPlus /> حلقة جديدة
            </button>
          )}
          {(canManageTeachers || canInviteStudents) && (
            <button
              type="button"
              onClick={() => setShowInvite((v) => !v)}
              className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
            >
              <IconPlus /> إنشاء رابط دعوة
            </button>
          )}
        </div>
      </div>

      {notice && (
        <div
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "ok"
              ? "border-emerald-200 bg-emerald-50/80 text-emerald-900"
              : "border-red-200 bg-red-50 text-red-800"
          }`}
        >
          {notice.text}
        </div>
      )}

      {showInvite && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            inviteMutation.mutate();
          }}
          className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5"
        >
          <h3 className="text-sm font-semibold text-neutral-900">
            إنشاء رابط دعوة للأكاديمية
          </h3>
          <div className="grid gap-3 sm:grid-cols-2">
            <select
              value={inviteRole}
              onChange={(e) =>
                setInviteRole(e.target.value as "teacher" | "student" | "guardian")
              }
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
            >
              {canManageTeachers && <option value="teacher">مدرس (Teacher)</option>}
              {canInviteStudents && <option value="guardian">ولي أمر (Guardian)</option>}
              {canInviteStudents && <option value="student">طالب بالغ (Student)</option>}
            </select>
            <input
              type="email"
              dir="ltr"
              placeholder="اختياري: تقييد الدعوة ببريد معيّن"
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
              className="rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
          </div>
          <button
            type="submit"
            disabled={inviteMutation.isPending}
            className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
          >
            {inviteMutation.isPending ? "جارٍ الإنشاء..." : "توليد الرابط"}
          </button>
          {lastInviteUrl && (
            <div className="rounded-lg border border-emerald-200 bg-emerald-50/70 p-3 text-xs">
              <p className="font-medium text-emerald-900">رابط الدعوة الجاهز:</p>
              <code dir="ltr" className="mt-1 block break-all font-mono text-[11px] text-emerald-800">
                {lastInviteUrl}
              </code>
            </div>
          )}
        </form>
      )}

      {showNewGroup && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (groupName.trim() && groupTeacherId) createGroupMutation.mutate();
          }}
          className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5"
        >
          <h3 className="text-sm font-semibold text-neutral-900">إنشاء حلقة (ClassGroup)</h3>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <input
              type="text"
              required
              placeholder="اسم الحلقة"
              value={groupName}
              onChange={(e) => setGroupName(e.target.value)}
              className="rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
            <select
              value={groupSubject}
              onChange={(e) => setGroupSubject(e.target.value)}
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
            >
              <option value="quran">قرآن كريم</option>
              <option value="arabic">لغة عربية</option>
            </select>
            <select
              value={groupTeacherId}
              required
              onChange={(e) => setGroupTeacherId(e.target.value)}
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
            >
              <option value="">اختر المدرس</option>
              {activeTeachers.map((t) => (
                <option key={t.user_id} value={t.user_id}>
                  {t.first_name} {t.last_name}
                </option>
              ))}
            </select>
            <input
              type="number"
              min={1}
              max={50}
              value={groupMax}
              onChange={(e) => setGroupMax(Number(e.target.value))}
              className="tabular-nums rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
          </div>
          <button
            type="submit"
            disabled={createGroupMutation.isPending}
            className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
          >
            {createGroupMutation.isPending ? "جارٍ الحفظ..." : "حفظ الحلقة"}
          </button>
        </form>
      )}

      {/* Teachers Roster */}
      {canManageTeachers && (
        <div className="space-y-3">
          {teachersQuery.isLoading && (
            <div className="grid gap-3 md:grid-cols-3">
              {[0, 1, 2].map((i) => (
                <div key={i} className="h-32 animate-pulse rounded-xl bg-neutral-200/70" />
              ))}
            </div>
          )}
          {!teachersQuery.isLoading && teachers.length === 0 && (
            <div className="rounded-xl border border-dashed border-neutral-300 bg-white p-6 text-center text-xs text-neutral-500">
              لا يوجد مدرسون بعد. أنشئ رابط دعوة لإضافة أول مدرس في الأكاديمية.
            </div>
          )}
          <div className="grid gap-3 md:grid-cols-3">
            {teachers.map((t) => (
              <div
                key={t.user_id}
                className="flex flex-col justify-between rounded-xl border border-neutral-200/80 bg-white p-4"
              >
                <div>
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <h3 className="text-sm font-semibold text-neutral-900">
                        {t.first_name} {t.last_name}
                      </h3>
                      <p dir="ltr" className="truncate font-mono text-[11px] text-neutral-500">
                        {t.email}
                      </p>
                    </div>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[11px] font-medium ${
                        t.status === "active"
                          ? "bg-emerald-50 text-emerald-700"
                          : "bg-neutral-100 text-neutral-600"
                      }`}
                    >
                      {t.status}
                    </span>
                  </div>
                  <p className="mt-3 text-xs text-neutral-600 tabular-nums">
                    الحلقات النشطة: {t.active_class_group_count}
                  </p>
                </div>
                {t.status !== "disabled" && (
                  <button
                    type="button"
                    disabled={deactivateMutation.isPending}
                    onClick={() => deactivateMutation.mutate(t.user_id)}
                    className="mt-4 w-full rounded-lg border border-red-200 px-3 py-1.5 text-xs font-medium text-red-700 transition hover:bg-red-50 cursor-pointer"
                  >
                    إيقاف المدرس (مع حفظ السجل)
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {deactivatedInfo && deactivatedInfo.active_class_groups.length > 0 && (
        <div className="rounded-xl border border-amber-200 bg-amber-50/70 p-4 text-xs text-amber-950">
          <p className="font-semibold">
            حلقات نشطة تنتظر إعادة التعيين بعد إيقاف المدرس:
          </p>
          <div className="mt-2 flex flex-wrap gap-2">
            {deactivatedInfo.active_class_groups.map((cg) => (
              <button
                key={cg.id}
                type="button"
                onClick={() => setReassignTarget(cg)}
                className="rounded-lg border border-amber-300 bg-white px-3 py-1.5 font-medium text-amber-900 hover:bg-amber-50 cursor-pointer"
              >
                إعادة تعيين: {cg.name}
              </button>
            ))}
          </div>
        </div>
      )}

      {/* ClassGroups Table */}
      <div className="space-y-2.5">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold text-neutral-900">
            الحلقات ({groups.length}) · الطلبة المرئيون ({students.length})
          </h3>
        </div>
        <div className="overflow-x-auto rounded-xl border border-neutral-200/80 bg-white">
          <table className="w-full text-start text-xs">
            <thead className="border-b border-neutral-100 bg-neutral-50/70 text-neutral-500">
              <tr>
                <th className="px-4 py-2.5 text-start font-medium">الحلقة</th>
                <th className="px-4 py-2.5 text-start font-medium">المادة</th>
                <th className="px-4 py-2.5 text-start font-medium">المدرس</th>
                <th className="px-4 py-2.5 text-start font-medium">السعة</th>
                <th className="px-4 py-2.5 text-end font-medium">إجراء</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-neutral-100">
              {groups.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-4 py-6 text-center text-neutral-500">
                    لا توجد حلقات مرئية ضمن نطاق صلاحياتك الحالية.
                  </td>
                </tr>
              ) : (
                groups.map((cg) => (
                  <tr key={cg.id} className="hover:bg-neutral-50/50">
                    <td className="px-4 py-2.5 font-medium text-neutral-900">{cg.name}</td>
                    <td className="px-4 py-2.5 font-mono text-neutral-600">{cg.subject_code}</td>
                    <td className="px-4 py-2.5 text-neutral-700">
                      {canManageTeachers ? teacherNameById(cg.teacher_id) : "أنت"}
                    </td>
                    <td className="tabular-nums px-4 py-2.5 text-neutral-600">
                      {cg.max_students}
                    </td>
                    <td className="px-4 py-2.5 text-end">
                      {(canManageTeachers || canManageGroups) && (
                        <button
                          type="button"
                          onClick={() => setReassignTarget(cg)}
                          className="text-emerald-700 hover:underline cursor-pointer"
                        >
                          نقل لمدرس آخر
                        </button>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Inline Reassignment Panel */}
      {reassignTarget && (
        <div className="space-y-4 rounded-xl border border-neutral-200 bg-white p-5">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-neutral-900">
              إعادة تعيين الحلقة: {reassignTarget.name}
            </h3>
            <button
              type="button"
              onClick={() => setReassignTarget(null)}
              className="text-xs text-neutral-500 hover:text-neutral-900 cursor-pointer"
            >
              إغلاق
            </button>
          </div>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              if (newTeacherId) reassignMutation.mutate();
            }}
            className="grid gap-3 sm:grid-cols-3"
          >
            <select
              required
              value={newTeacherId}
              onChange={(e) => setNewTeacherId(e.target.value)}
              className="rounded-lg border border-neutral-200 bg-white px-3 py-2 text-xs outline-none focus:border-emerald-600"
            >
              <option value="">اختر المدرس البديل</option>
              {activeTeachers
                .filter((t) => t.user_id !== reassignTarget.teacher_id)
                .map((t) => (
                  <option key={t.user_id} value={t.user_id}>
                    {t.first_name} {t.last_name}
                  </option>
                ))}
            </select>
            <input
              type="text"
              placeholder="السبب (مثال: مغادرة المدرس)"
              value={reassignReason}
              onChange={(e) => setReassignReason(e.target.value)}
              className="rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-emerald-600"
            />
            <button
              type="submit"
              disabled={reassignMutation.isPending}
              className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
            >
              {reassignMutation.isPending ? "جارٍ النقل..." : "تأكيد النقل"}
            </button>
          </form>

          {(reassignmentsQuery.data?.reassignments ?? []).length > 0 && (
            <div className="border-t border-neutral-100 pt-3">
              <p className="mb-2 text-xs font-medium text-neutral-700">
                سجل عمليات النقل السابقة:
              </p>
              <ul className="space-y-1.5 text-[11px] text-neutral-600">
                {reassignmentsQuery.data!.reassignments.map((rec) => (
                  <li key={rec.id} className="flex flex-wrap justify-between gap-2">
                    <span>
                      {teacherNameById(rec.previous_teacher_id)} ←{" "}
                      {teacherNameById(rec.new_teacher_id)}
                      {rec.reason ? ` (${rec.reason})` : ""}
                    </span>
                    <span dir="ltr" className="font-mono text-neutral-400">
                      {new Date(rec.reassigned_at).toLocaleString("ar-EG")}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
