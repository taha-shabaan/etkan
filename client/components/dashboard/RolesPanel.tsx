"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, api, type RoleView } from "@/lib/api";
import { queryKeys } from "@/lib/queryKeys";
import { IconCheck, IconPlus } from "@/components/ui/icons";
import { EmptyState, ErrorAlert, LoadingSkeleton } from "@/components/ui/StateBlocks";

export function RolesPanel({ slug }: { slug: string | null }) {
  const queryClient = useQueryClient();
  const [subTab, setSubTab] = useState<"roles" | "members">("roles");
  const [selectedRoleId, setSelectedRoleId] = useState<string | null>(null);
  const [showNewForm, setShowNewForm] = useState(false);
  const [newName, setNewName] = useState("");
  const [newDesc, setNewDesc] = useState("");
  const [newPerms, setNewPerms] = useState<string[]>(["groups.view_own", "library.read"]);
  const [notice, setNotice] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const rolesQuery = useQuery({
    queryKey: queryKeys.rbacRoles(slug),
    queryFn: () => api.listRoles(slug),
  });

  const membersQuery = useQuery({
    queryKey: queryKeys.rbacMembers(slug),
    queryFn: () => api.listMembers(slug),
    enabled: subTab === "members",
  });

  const invalidateRBAC = () => {
    queryClient.invalidateQueries({ queryKey: queryKeys.rbacRoles(slug) });
    queryClient.invalidateQueries({ queryKey: queryKeys.rbacMembers(slug) });
    queryClient.invalidateQueries({ queryKey: queryKeys.me(slug) });
  };

  const createMutation = useMutation({
    mutationFn: () =>
      api.createCustomRole(
        { name: newName.trim(), description: newDesc.trim(), permissions: newPerms },
        slug
      ),
    onSuccess: (created) => {
      setSelectedRoleId(created.id);
      setNewName("");
      setNewDesc("");
      setNewPerms(["groups.view_own", "library.read"]);
      setShowNewForm(false);
      setNotice({ kind: "ok", text: `تم إنشاء الدور المخصص "${created.name}" بنجاح.` });
      invalidateRBAC();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر إنشاء الدور المخصص.",
      });
    },
  });

  const updateMutation = useMutation({
    mutationFn: (input: { role: RoleView; permissions: string[] }) =>
      api.updateRole(
        input.role.id,
        {
          name: input.role.name,
          description: input.role.description,
          permissions: input.permissions,
        },
        slug
      ),
    onSuccess: () => {
      setNotice({ kind: "ok", text: "تم حفظ تعديلات صلاحيات الدور." });
      invalidateRBAC();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر تحديث صلاحيات الدور.",
      });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: (roleId: string) => api.deleteCustomRole(roleId, slug),
    onSuccess: () => {
      setSelectedRoleId(null);
      setNotice({ kind: "ok", text: "تم حذف الدور المخصص." });
      invalidateRBAC();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر حذف الدور.",
      });
    },
  });

  const assignMutation = useMutation({
    mutationFn: (input: { userId: string; roleIds: string[] }) =>
      api.setMemberRoles(input.userId, input.roleIds, slug),
    onSuccess: () => {
      setNotice({ kind: "ok", text: "تم تحديث أدوار العضو وصلاحياته الفعلية." });
      invalidateRBAC();
    },
    onError: (err) => {
      setNotice({
        kind: "err",
        text: err instanceof ApiError ? err.message : "تعذّر تعديل أدوار العضو.",
      });
    },
  });

  if (rolesQuery.isLoading) {
    return <LoadingSkeleton rows={4} />;
  }

  if (rolesQuery.isError) {
    return (
      <ErrorAlert
        message={
          rolesQuery.error instanceof ApiError
            ? rolesQuery.error.message
            : "تعذّر تحميل الأدوار والصلاحيات."
        }
        onRetry={() => rolesQuery.refetch()}
      />
    );
  }

  const roles = rolesQuery.data?.roles ?? [];
  const catalog = rolesQuery.data?.catalog ?? [];
  const activeRole =
    roles.find((r) => r.id === selectedRoleId) ??
    roles.find((r) => r.code === "teacher") ??
    roles[0];

  const groupedCatalog = catalog.reduce<Record<string, typeof catalog>>((acc, item) => {
    (acc[item.group] ??= []).push(item);
    return acc;
  }, {});

  const toggleRolePerm = (code: string) => {
    if (!activeRole || activeRole.is_locked) return;
    const has = activeRole.permissions.includes(code);
    const next = has
      ? activeRole.permissions.filter((p) => p !== code)
      : [...activeRole.permissions, code];
    updateMutation.mutate({ role: activeRole, permissions: next });
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-950">
            الأدوار والصلاحيات (RBAC)
          </h2>
          <p className="mt-0.5 text-xs text-neutral-500">
            5 أدوار أساسية محمية + أدوار مخصصة متعددة من قائمة الصلاحيات المعتمدة
          </p>
        </div>
        <button
          type="button"
          data-testid="rbac-new-role-btn"
          onClick={() => {
            setSubTab("roles");
            setShowNewForm((v) => !v);
          }}
          className="inline-flex items-center gap-1.5 rounded-lg bg-neutral-900 px-3.5 py-2 text-xs font-medium text-white transition hover:bg-neutral-800 cursor-pointer"
        >
          <IconPlus /> دور مخصص جديد
        </button>
      </div>

      {notice && (
        <div
          className={`rounded-lg border px-4 py-2 text-xs ${
            notice.kind === "ok"
              ? "border-emerald-200 bg-emerald-50/80 text-emerald-900"
              : "border-rose-200 bg-rose-50 text-rose-800"
          }`}
        >
          {notice.text}
        </div>
      )}

      {showNewForm && (
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (newName.trim()) createMutation.mutate();
          }}
          className="space-y-3 rounded-xl border border-neutral-200 bg-white p-5"
        >
          <h3 className="text-sm font-semibold text-neutral-900">إنشاء دور مخصص</h3>
          <div className="grid gap-3 sm:grid-cols-2">
            <input
              type="text"
              required
              data-testid="rbac-new-role-name"
              placeholder="اسم الدور (مثال: مشرف تجويد)"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              className="rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
            <input
              type="text"
              placeholder="وصف مختصر"
              value={newDesc}
              onChange={(e) => setNewDesc(e.target.value)}
              className="rounded-lg border border-neutral-200 px-3 py-2 text-sm outline-none focus:border-emerald-600"
            />
          </div>
          <div className="flex flex-wrap gap-1.5">
            {catalog.map((perm) => {
              const checked = newPerms.includes(perm.code);
              return (
                <button
                  key={perm.code}
                  type="button"
                  onClick={() =>
                    setNewPerms((prev) =>
                      checked ? prev.filter((p) => p !== perm.code) : [...prev, perm.code]
                    )
                  }
                  className={`rounded-full border px-2.5 py-1 text-[11px] transition cursor-pointer ${
                    checked
                      ? "border-emerald-600 bg-emerald-50 font-medium text-emerald-800"
                      : "border-neutral-200 bg-neutral-50 text-neutral-600 hover:border-neutral-300"
                  }`}
                >
                  {perm.label_ar}
                </button>
              );
            })}
          </div>
          <div className="flex items-center justify-end gap-2">
            <button
              type="button"
              onClick={() => setShowNewForm(false)}
              className="rounded-lg border border-neutral-200 px-3 py-1.5 text-xs text-neutral-600 hover:bg-neutral-50 cursor-pointer"
            >
              إلغاء
            </button>
            <button
              type="submit"
              data-testid="rbac-save-custom-role"
              disabled={createMutation.isPending}
              className="rounded-lg bg-emerald-600 px-3.5 py-1.5 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-60 cursor-pointer"
            >
              {createMutation.isPending ? "جارٍ الحفظ..." : "حفظ الدور"}
            </button>
          </div>
        </form>
      )}

      <div className="flex items-center gap-1 border-b border-neutral-200/80 text-xs">
        <button
          type="button"
          onClick={() => setSubTab("roles")}
          className={`relative px-3.5 py-2.5 font-medium cursor-pointer ${
            subTab === "roles" ? "text-neutral-950" : "text-neutral-500 hover:text-neutral-900"
          }`}
        >
          الأدوار ومصفوفة الصلاحيات ({roles.length})
          {subTab === "roles" && (
            <span className="absolute inset-x-0 bottom-0 h-0.5 bg-emerald-600" />
          )}
        </button>
        <button
          type="button"
          data-testid="rbac-tab-members"
          onClick={() => setSubTab("members")}
          className={`relative px-3.5 py-2.5 font-medium cursor-pointer ${
            subTab === "members" ? "text-neutral-950" : "text-neutral-500 hover:text-neutral-900"
          }`}
        >
          تعيين الأدوار للأعضاء
          {subTab === "members" && (
            <span className="absolute inset-x-0 bottom-0 h-0.5 bg-emerald-600" />
          )}
        </button>
      </div>

      {subTab === "roles" && activeRole && (
        <div className="grid gap-4 lg:grid-cols-[260px_1fr]">
          <div className="space-y-1.5">
            {roles.map((r) => {
              const selected = r.id === activeRole.id;
              return (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => setSelectedRoleId(r.id)}
                  className={`flex w-full items-center justify-between rounded-xl border px-3.5 py-3 text-start transition cursor-pointer ${
                    selected
                      ? "border-emerald-600 bg-emerald-50/50"
                      : "border-neutral-200/80 bg-white hover:border-neutral-300"
                  }`}
                >
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium text-neutral-900">{r.name}</p>
                    <p className="truncate font-mono text-[11px] text-neutral-500">{r.code}</p>
                  </div>
                  <span className="tabular-nums rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">
                    {r.permissions.length}
                  </span>
                </button>
              );
            })}
          </div>

          <div className="space-y-4 rounded-xl border border-neutral-200/80 bg-white p-5">
            <div className="flex flex-wrap items-start justify-between gap-2 border-b border-neutral-100 pb-3">
              <div>
                <h3 className="text-base font-semibold text-neutral-950">{activeRole.name}</h3>
                <p className="mt-0.5 text-xs text-neutral-500">{activeRole.description}</p>
              </div>
              {!activeRole.is_built_in && (
                <button
                  type="button"
                  disabled={deleteMutation.isPending}
                  onClick={() => deleteMutation.mutate(activeRole.id)}
                  className="rounded-lg border border-rose-200 px-2.5 py-1 text-xs text-rose-700 hover:bg-rose-50 cursor-pointer"
                >
                  حذف الدور
                </button>
              )}
              {activeRole.is_locked && (
                <span className="rounded-full bg-neutral-100 px-2.5 py-1 text-[11px] text-neutral-600">
                  محمي — كامل الصلاحيات
                </span>
              )}
            </div>

            <div className="space-y-4">
              {Object.entries(groupedCatalog).map(([group, perms]) => (
                <div key={group} className="space-y-2">
                  <h4 className="font-mono text-[11px] font-medium text-neutral-500">{group}</h4>
                  <div className="grid gap-2 sm:grid-cols-2">
                    {perms.map((perm) => {
                      const enabled = activeRole.permissions.includes(perm.code);
                      return (
                        <button
                          key={perm.code}
                          type="button"
                          disabled={activeRole.is_locked || updateMutation.isPending}
                          onClick={() => toggleRolePerm(perm.code)}
                          className={`flex items-center justify-between gap-2 rounded-lg border px-3 py-2 text-start text-xs transition ${
                            enabled
                              ? "border-emerald-200 bg-emerald-50/60 text-emerald-950"
                              : "border-neutral-200 bg-neutral-50/50 text-neutral-600"
                          } ${activeRole.is_locked ? "opacity-80" : "cursor-pointer hover:border-emerald-300"}`}
                        >
                          <span>{perm.label_ar}</span>
                          <span
                            className={`flex h-4 w-4 shrink-0 items-center justify-center rounded border ${
                              enabled
                                ? "border-emerald-600 bg-emerald-600 text-white"
                                : "border-neutral-300 bg-white"
                            }`}
                          >
                            {enabled && <IconCheck />}
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {subTab === "members" && (
        <div className="space-y-3">
          {membersQuery.isLoading && <LoadingSkeleton rows={3} />}
          {membersQuery.isError && (
            <ErrorAlert
              message={
                membersQuery.error instanceof ApiError
                  ? membersQuery.error.message
                  : "تعذّر تحميل قائمة الأعضاء."
              }
              onRetry={() => membersQuery.refetch()}
            />
          )}
          {!membersQuery.isLoading &&
            !membersQuery.isError &&
            (membersQuery.data?.members ?? []).length === 0 && (
              <EmptyState
                title="لا يوجد أعضاء مسجّلون بعد"
                description="أرسل روابط الدعوة من تبويب المعلمين لتعيين أدوار متعددة للأعضاء."
              />
            )}
          {(membersQuery.data?.members ?? []).map((member) => (
            <div
              key={member.user_id}
              data-testid={`rbac-member-${member.user_id}`}
              className="rounded-xl border border-neutral-200/80 bg-white p-4"
            >
              <div className="min-w-0">
                <p dir="ltr" className="truncate font-mono text-xs font-medium text-neutral-900">
                  {member.user_id}
                </p>
                <p className="mt-0.5 text-[11px] text-neutral-500">
                  الحالة: {member.status} · إجمالي الصلاحيات الفعلية:{" "}
                  <span className="tabular-nums font-medium text-neutral-800">
                    {member.effective_permissions.length}
                  </span>
                </p>
              </div>
              <div className="mt-3 flex flex-wrap gap-1.5">
                {roles.map((r) => {
                  const hasRole = member.role_ids.includes(r.id);
                  return (
                    <button
                      key={r.id}
                      type="button"
                      disabled={assignMutation.isPending}
                      onClick={() => {
                        const next = hasRole
                          ? member.role_ids.filter((id) => id !== r.id)
                          : [...member.role_ids, r.id];
                        if (next.length === 0) return;
                        assignMutation.mutate({ userId: member.user_id, roleIds: next });
                      }}
                      className={`rounded-full border px-2.5 py-1 text-xs transition cursor-pointer ${
                        hasRole
                          ? "border-emerald-600 bg-emerald-50 font-medium text-emerald-800"
                          : "border-neutral-200 bg-white text-neutral-600 hover:border-neutral-300"
                      }`}
                    >
                      {r.name}
                    </button>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
