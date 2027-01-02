"use client";

import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { IconPlus } from "@/components/ui/icons";
import { EmptyState, ErrorAlert, LoadingSkeleton } from "@/components/ui/StateBlocks";

export function StudentsPanel({
  slug,
  heading = "الطلبة",
  subtitle = "قائمة الطلبة النشطين وملفات الأطفال المرتبطة بأولياء الأمور ضمن نطاق صلاحياتك",
  canInviteStudents = false,
  canManageGroups = false,
  allowSelfRegistration = true,
}: {
  slug: string | null;
  heading?: string;
  subtitle?: string;
  canInviteStudents?: boolean;
  canManageGroups?: boolean;
  allowSelfRegistration?: boolean;
}) {
  const queryClient = useQueryClient();

  const [selfRegState, setSelfRegState] = useState<boolean | null>(null);
  const effectiveSelfReg = selfRegState ?? allowSelfRegistration;

  const [showInviteForm, setShowInviteForm] = useState(false);
  const [inviteRole, setInviteRole] = useState<"guardian" | "student">("guardian");
  const [inviteMaxUses, setInviteMaxUses] = useState<number>(20);
  const [inviteEmail, setInviteEmail] = useState("");
  const [lastInviteUrl, setLastInviteUrl] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [enrollSelections, setEnrollSelections] = useState<Record<string, string>>({});

  const studentsQuery = useQuery({
    queryKey: queryKeys.students(slug),
    queryFn: () => api.listStudents(slug),
  });

  const invitationsQuery = useQuery({
    queryKey: queryKeys.invitations(slug),
    queryFn: () => api.listInvitations(slug),
    enabled: canInviteStudents,
  });

  const groupsQuery = useQuery({
    queryKey: queryKeys.classGroups(slug),
    queryFn: () => api.listClassGroups(slug),
    enabled: canManageGroups,
  });

  const toggleSelfRegMutation = useMutation({
    mutationFn: (nextAllowed: boolean) => api.updateRegistrationSettings(nextAllowed, slug),
    onSuccess: (updated) => {
      setSelfRegState(updated.allow_self_registration ?? false);
      queryClient.invalidateQueries({ queryKey: queryKeys.me(slug) });
      queryClient.invalidateQueries({ queryKey: queryKeys.academyCurrent(slug) });
      setNotice({
        kind: "ok",
        text: updated.allow_self_registration
          ? "تم فتح التسجيل الذاتي للطلبة البالغين وأولياء الأمور على نطاق الأكاديمية."
          : "تم إغلاق التسجيل الذاتي — الانضمام الآن عبر روابط الدعوة الخاصة فقط.",
      });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر تحديث إعداد التسجيل الذاتي.",
      });
    },
  });

  const createInviteMutation = useMutation({
    mutationFn: () =>
      api.createInvitation(
        {
          role_code: inviteRole,
          invited_email: inviteEmail.trim() || undefined,
          max_uses: inviteEmail.trim() ? 1 : inviteMaxUses,
        },
        slug
      ),
    onSuccess: (res) => {
      const origin = typeof window !== "undefined" ? window.location.origin : "";
      const url = `${origin}/join/${res.code}${slug ? `?academy=${encodeURIComponent(slug)}` : ""}`;
      setLastInviteUrl(url);
      setInviteEmail("");
      setNotice({ kind: "ok", text: "تم إنشاء رابط الدعوة بنجاح." });
      queryClient.invalidateQueries({ queryKey: queryKeys.invitations(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء رابط الدعوة.",
      });
    },
  });

  const revokeInviteMutation = useMutation({
    mutationFn: (invitationId: string) => api.revokeInvitation(invitationId, slug),
    onSuccess: () => {
      setNotice({ kind: "ok", text: "تم إبطال رابط الدعوة فوراً." });
      queryClient.invalidateQueries({ queryKey: queryKeys.invitations(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إبطال رابط الدعوة.",
      });
    },
  });

  const enrollMutation = useMutation({
    mutationFn: ({ groupId, studentId }: { groupId: string; studentId: string }) =>
      api.enrollStudentInClassGroup(groupId, studentId, slug),
    onSuccess: () => {
      setNotice({ kind: "ok", text: "تم إلحاق الطالب بالحلقة بنجاح." });
      queryClient.invalidateQueries({ queryKey: queryKeys.classGroups(slug) });
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إلحاق الطالب بالحلقة.",
      });
    },
  });

  const students = studentsQuery.data?.students ?? [];
  const invitations = (invitationsQuery.data?.invitations ?? []).filter(
    (inv) => inv.role_code === "student" || inv.role_code === "guardian"
  );
  const classGroups = groupsQuery.data?.class_groups ?? [];

  const handleInviteSubmit = (e: FormEvent) => {
    e.preventDefault();
    setNotice(null);
    createInviteMutation.mutate();
  };

  return (
    <div className="space-y-5" data-testid="students-panel">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-950">{heading}</h2>
          <p className="mt-0.5 text-xs text-neutral-500">{subtitle}</p>
        </div>
        {canInviteStudents && (
          <button
            type="button"
            data-testid="students-invite-toggle"
            onClick={() => setShowInviteForm((v) => !v)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-emerald-600 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-emerald-700 cursor-pointer"
          >
            <IconPlus /> دعوة طالب بالغ أو ولي أمر
          </button>
        )}
      </div>

      {notice && (
        <div
          role="status"
          data-testid="students-notice"
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "err"
              ? "border-rose-200 bg-rose-50 text-rose-800"
              : "border-emerald-200 bg-emerald-50/80 text-emerald-900"
          }`}
        >
          {notice.text}
        </div>
      )}

      {/* Unified Student & Guardian Onboarding Controls */}
      {canInviteStudents && (
        <div
          data-testid="students-onboarding-card"
          className="space-y-4 rounded-xl border border-neutral-200/80 bg-white p-5"
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-0.5">
              <h3 className="text-sm font-semibold text-neutral-900">
                التسجيل الذاتي على نطاق الأكاديمية
              </h3>
              <p className="text-xs text-neutral-500">
                يتيح للطلبة البالغين وأولياء الأمور التسجيل مباشرة من صفحة الأكاديمية (المعلمون عبر الدعوة فقط).
              </p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={effectiveSelfReg}
              data-testid="toggle-self-registration"
              disabled={toggleSelfRegMutation.isPending}
              onClick={() => toggleSelfRegMutation.mutate(!effectiveSelfReg)}
              className={`rounded-lg border px-3.5 py-1.5 text-xs font-medium transition cursor-pointer disabled:opacity-60 ${
                effectiveSelfReg
                  ? "border-emerald-200 bg-emerald-50 text-emerald-800 hover:bg-emerald-100/70"
                  : "border-neutral-200 bg-neutral-100 text-neutral-600 hover:bg-neutral-200/70"
              }`}
            >
              {effectiveSelfReg ? "مفتوح (مفعّل)" : "مغلق (دعوات فقط)"}
            </button>
          </div>

          {showInviteForm && (
            <form
              onSubmit={handleInviteSubmit}
              className="space-y-3 border-t border-neutral-100 pt-4"
            >
              <div className="grid gap-3 sm:grid-cols-3">
                <label className="space-y-1 text-xs">
                  <span className="font-medium text-neutral-700">نوع العضو</span>
                  <select
                    data-testid="students-invite-role"
                    value={inviteRole}
                    onChange={(e) => setInviteRole(e.target.value as "guardian" | "student")}
                    className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600"
                  >
                    <option value="guardian">ولي أمر (Guardian)</option>
                    <option value="student">طالب بالغ (Student)</option>
                  </select>
                </label>

                <label className="space-y-1 text-xs">
                  <span className="font-medium text-neutral-700">عدد الاستخدامات</span>
                  <select
                    data-testid="students-invite-max-uses"
                    value={inviteMaxUses}
                    onChange={(e) => setInviteMaxUses(Number(e.target.value))}
                    disabled={Boolean(inviteEmail.trim())}
                    className="w-full rounded-lg border border-neutral-200 bg-white px-3 py-2 text-sm outline-none focus:border-emerald-600 disabled:opacity-60"
                  >
                    <option value={1}>فردي (استخدام واحد)</option>
                    <option value={20}>مجموعة واتساب (20 استخدام)</option>
                    <option value={50}>مجموعة كبيرة (50 استخدام)</option>
                  </select>
                </label>

                <label className="space-y-1 text-xs">
                  <span className="font-medium text-neutral-700">بريد محدد (اختياري)</span>
                  <input
                    type="email"
                    dir="ltr"
                    placeholder="parent@example.com"
                    value={inviteEmail}
                    onChange={(e) => setInviteEmail(e.target.value)}
                    className="w-full rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
                  />
                </label>
              </div>

              <button
                type="submit"
                data-testid="students-invite-submit"
                disabled={createInviteMutation.isPending}
                className="rounded-lg bg-neutral-900 px-4 py-2 text-xs font-medium text-white hover:bg-neutral-800 disabled:opacity-60 cursor-pointer"
              >
                {createInviteMutation.isPending ? "جارٍ التوليد..." : "توليد رابط الدعوة"}
              </button>

              {lastInviteUrl && (
                <div className="rounded-lg border border-emerald-200 bg-emerald-50/70 p-3 text-xs">
                  <p className="font-medium text-emerald-900">رابط الدعوة الجاهز للمشاركة:</p>
                  <code
                    dir="ltr"
                    data-testid="students-last-invite-url"
                    className="mt-1 block break-all font-mono text-[11px] text-emerald-800"
                  >
                    {lastInviteUrl}
                  </code>
                </div>
              )}
            </form>
          )}

          {/* Active & Recent Student/Guardian Invitations */}
          {invitationsQuery.isError ? (
            <ErrorAlert
              message="تعذّر تحميل روابط الدعوة."
              onRetry={() => invitationsQuery.refetch()}
            />
          ) : invitations.length > 0 ? (
            <div className="border-t border-neutral-100 pt-3 space-y-2">
              <p className="text-xs font-medium text-neutral-700">
                روابط الدعوة الأخيرة ({invitations.length})
              </p>
              <div className="divide-y divide-neutral-100 rounded-lg border border-neutral-200/70">
                {invitations.slice(0, 6).map((inv) => {
                  const isRevoked = Boolean(inv.revoked_at);
                  const isFull = inv.used_count >= inv.max_uses;
                  return (
                    <div
                      key={inv.id}
                      data-testid={`invite-row-${inv.id}`}
                      className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs"
                    >
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] font-medium text-neutral-700">
                          {inv.role_code === "guardian" ? "ولي أمر" : "طالب بالغ"}
                        </span>
                        <span className="tabular-nums text-neutral-600">
                          الاستخدام: {inv.used_count} / {inv.max_uses}
                        </span>
                        {inv.invited_email && (
                          <span dir="ltr" className="font-mono text-[11px] text-neutral-500">
                            {inv.invited_email}
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-2">
                        {isRevoked ? (
                          <span className="text-[11px] text-rose-700">مبطَل</span>
                        ) : isFull ? (
                          <span className="text-[11px] text-neutral-500">مكتمل</span>
                        ) : (
                          <button
                            type="button"
                            data-testid={`revoke-invite-${inv.id}`}
                            disabled={revokeInviteMutation.isPending}
                            onClick={() => revokeInviteMutation.mutate(inv.id)}
                            className="rounded-md border border-rose-200 px-2.5 py-1 text-[11px] font-medium text-rose-700 hover:bg-rose-50 cursor-pointer disabled:opacity-60"
                          >
                            إبطال الرابط
                          </button>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            </div>
          ) : null}
        </div>
      )}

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
          description="استخدم زر دعوة طالب بالغ أو ولي أمر بالأعلى، أو شارك رابط التسجيل الذاتي لأكاديميتك."
        />
      ) : (
        <div className="overflow-x-auto rounded-xl border border-neutral-200/80 bg-white">
          <table className="w-full text-start text-xs">
            <thead className="border-b border-neutral-100 bg-neutral-50/70 text-neutral-500">
              <tr>
                <th className="px-4 py-2.5 text-start font-medium">الطالب</th>
                <th className="px-4 py-2.5 text-start font-medium">نوع الحساب</th>
                <th className="px-4 py-2.5 text-start font-medium">المعرّف</th>
                <th className="px-4 py-2.5 text-start font-medium">الحالة</th>
                {canManageGroups && classGroups.length > 0 && (
                  <th className="px-4 py-2.5 text-end font-medium">إلحاق بحلقة</th>
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-neutral-100">
              {students.map((st) => {
                const chosenGroup = enrollSelections[st.user_id] ?? classGroups[0]?.id ?? "";
                return (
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
                    <td className="px-4 py-3 text-neutral-600">{st.status}</td>
                    {canManageGroups && classGroups.length > 0 && (
                      <td className="px-4 py-3 text-end">
                        <div className="inline-flex items-center gap-1.5">
                          <select
                            aria-label={`اختيار حلقة للطالب ${st.first_name}`}
                            value={chosenGroup}
                            onChange={(e) =>
                              setEnrollSelections((prev) => ({
                                ...prev,
                                [st.user_id]: e.target.value,
                              }))
                            }
                            className="rounded-lg border border-neutral-200 bg-white px-2 py-1 text-xs outline-none focus:border-emerald-600"
                          >
                            {classGroups.map((cg) => (
                              <option key={cg.id} value={cg.id}>
                                {cg.name}
                              </option>
                            ))}
                          </select>
                          <button
                            type="button"
                            data-testid={`enroll-student-${st.user_id}`}
                            disabled={enrollMutation.isPending || !chosenGroup}
                            onClick={() =>
                              enrollMutation.mutate({
                                groupId: chosenGroup,
                                studentId: st.user_id,
                              })
                            }
                            className="rounded-lg bg-emerald-600 px-2.5 py-1 text-[11px] font-medium text-white hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
                          >
                            إلحاق
                          </button>
                        </div>
                      </td>
                    )}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
