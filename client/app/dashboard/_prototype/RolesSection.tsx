"use client";

import { useState } from "react";
import Link from "next/link";
import { useSession } from "@/components/auth/useSession";
import {
  PERMISSION_CATALOG,
  getMemberEffectivePermissions,
  protoStoreActions,
  useEtkanProtoStore,
  type PermissionKey,
} from "@/components/prototype/etkanProtoStore";
import { IconCheck, IconPlus } from "./icons";
import { LiveRolesPanel } from "./LiveRolesPanel";

const GROUPS = [
  "الحلقات والجلسات",
  "الطلبة وأولياء الأمور",
  "الفريق والأدوار",
  "المحادثات والمكتبة",
  "الألعاب والمصاريف",
] as const;

export function RolesSection() {
  const session = useSession();
  const store = useEtkanProtoStore();
  const [selectedRoleId, setSelectedRoleId] = useState(
    store.roles.find((r) => r.id === "role_teacher")?.id ?? store.roles[0].id
  );
  const [subTab, setSubTab] = useState<"roles" | "members">("roles");
  const [showNewForm, setShowNewForm] = useState(false);
  const [newName, setNewName] = useState("");
  const [newDesc, setNewDesc] = useState("");
  const [newPerms, setNewPerms] = useState<PermissionKey[]>([
    "groups.view_own",
    "library.read",
  ]);

  if (session.isAuthenticated && session.hasPermission("roles.manage")) {
    return <LiveRolesPanel slug={session.slug} />;
  }

  const activeRole =
    store.roles.find((r) => r.id === selectedRoleId) ?? store.roles[0];

  const handleCreate = () => {
    if (!newName.trim()) return;
    const createdId = protoStoreActions.createCustomRole(newName, newDesc, newPerms);
    setSelectedRoleId(createdId);
    setNewName("");
    setNewDesc("");
    setNewPerms(["groups.view_own", "library.read"]);
    setShowNewForm(false);
  };

  return (
    <div className="space-y-6">
      {!session.isAuthenticated && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-neutral-200/80 bg-white px-4 py-2.5 text-xs text-neutral-600">
          <span>وضع المعاينة المحلية — سجّل الدخول للربط المباشر بقاعدة البيانات.</span>
          <Link href="/login" className="font-medium text-emerald-700 hover:underline">
            تسجيل الدخول ←
          </Link>
        </div>
      )}
      {session.isAuthenticated && !session.hasPermission("roles.manage") && (
        <div className="rounded-xl border border-amber-200 bg-amber-50/70 px-4 py-2.5 text-xs text-amber-900">
          صلاحية إدارة الأدوار (roles.manage) غير مفعّلة لحسابك الحالي.
        </div>
      )}
      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold tracking-tight text-neutral-900">
            الأدوار والصلاحيات (RBAC)
          </h2>
          <p className="mt-0.5 text-sm text-neutral-500">
            ٥ أدوار أساسية محمية + إمكانية إنشاء أدوار مخصصة (Custom Roles) وتعيين أكثر من دور للعضو الواحد
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Link
            href="/teachers"
            className="rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2 text-xs font-medium text-emerald-800 transition hover:bg-emerald-100/70"
          >
            جرّب الأثر في بوابة المدرس ←
          </Link>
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
      </div>

      {store.lastEvent && (
        <div className="rounded-lg border border-emerald-200 bg-emerald-50/70 px-4 py-2 text-xs text-emerald-900">
          {store.lastEvent}
        </div>
      )}

      {/* Sub-navigation: Edit Roles vs Assign to Members */}
      <div className="flex items-center gap-1 border-b border-neutral-200/80 text-xs">
        <button
          type="button"
          onClick={() => setSubTab("roles")}
          className={`relative px-3.5 py-2.5 font-medium transition cursor-pointer ${
            subTab === "roles"
              ? "text-neutral-950"
              : "text-neutral-500 hover:text-neutral-900"
          }`}
        >
          الأدوار ومصفوفة الصلاحيات ({store.roles.length})
          {subTab === "roles" && (
            <span className="absolute inset-x-2 bottom-0 h-[2px] rounded-full bg-neutral-900" />
          )}
        </button>
        <button
          type="button"
          data-testid="rbac-tab-members"
          onClick={() => setSubTab("members")}
          className={`relative px-3.5 py-2.5 font-medium transition cursor-pointer ${
            subTab === "members"
              ? "text-neutral-950"
              : "text-neutral-500 hover:text-neutral-900"
          }`}
        >
          توزيع الأدوار على الأعضاء ({store.members.length})
          {subTab === "members" && (
            <span className="absolute inset-x-2 bottom-0 h-[2px] rounded-full bg-neutral-900" />
          )}
        </button>
      </div>

      {/* Create Custom Role Inline Panel */}
      {showNewForm && (
        <div className="rounded-xl border border-neutral-300 bg-white p-5 space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-semibold text-neutral-900">
              إنشاء دور مخصص جديد (Custom Role)
            </h3>
            <button
              type="button"
              onClick={() => setShowNewForm(false)}
              className="text-xs text-neutral-400 hover:text-neutral-700 cursor-pointer"
            >
              إلغاء
            </button>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="text-xs font-medium text-neutral-700">اسم الدور</label>
              <input
                data-testid="rbac-new-role-name"
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="مثال: مشرف حفظ، منسق مواعيد، مساعد إداري..."
                className="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-neutral-400"
              />
            </div>
            <div>
              <label className="text-xs font-medium text-neutral-700">وصف مختصر</label>
              <input
                value={newDesc}
                onChange={(e) => setNewDesc(e.target.value)}
                placeholder="ماذا يفعل صاحب هذا الدور؟"
                className="mt-1 w-full rounded-lg border border-neutral-200 px-3 py-2 text-xs outline-none focus:border-neutral-400"
              />
            </div>
          </div>

          <div>
            <p className="text-xs font-medium text-neutral-700 mb-2">
              اختر صلاحيات الدور ({newPerms.length} محددة):
            </p>
            <div className="flex flex-wrap gap-1.5">
              {PERMISSION_CATALOG.filter((p) => p.key !== "saas.billing").map((p) => {
                const picked = newPerms.includes(p.key);
                return (
                  <button
                    key={p.key}
                    type="button"
                    onClick={() =>
                      setNewPerms((curr) =>
                        picked ? curr.filter((k) => k !== p.key) : [...curr, p.key]
                      )
                    }
                    className={`rounded-full border px-2.5 py-1 text-[11px] transition cursor-pointer ${
                      picked
                        ? "border-emerald-600 bg-emerald-50 font-medium text-emerald-800"
                        : "border-neutral-200 bg-neutral-50 text-neutral-600 hover:border-neutral-300"
                    }`}
                  >
                    {picked ? "✓ " : "+ "}
                    {p.label}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="flex justify-end">
            <button
              type="button"
              data-testid="rbac-save-custom-role"
              onClick={handleCreate}
              disabled={!newName.trim()}
              className="rounded-lg bg-emerald-600 px-4 py-2 text-xs font-medium text-white hover:bg-emerald-700 disabled:opacity-40 cursor-pointer"
            >
              حفظ الدور المخصص
            </button>
          </div>
        </div>
      )}

      {/* TAB 1: Roles list + Permission Matrix */}
      {subTab === "roles" && (
        <div className="grid gap-5 lg:grid-cols-12">
          {/* Roles Column */}
          <div className="space-y-1.5 lg:col-span-4">
            <p className="px-1 text-[11px] font-medium text-neutral-400">
              اختر دوراً لتعديل صلاحياته
            </p>
            {store.roles.map((r) => {
              const selected = r.id === activeRole.id;
              const assignedCount = store.members.filter((m) =>
                m.roleIds.includes(r.id)
              ).length;
              return (
                <button
                  key={r.id}
                  type="button"
                  onClick={() => setSelectedRoleId(r.id)}
                  className={`w-full rounded-xl border px-3.5 py-3 text-start transition cursor-pointer ${
                    selected
                      ? "border-neutral-900 bg-white shadow-xs"
                      : "border-neutral-200/80 bg-white/70 hover:border-neutral-300 hover:bg-white"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-medium text-neutral-900">
                      {r.name}
                    </span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-medium ${
                        r.isBuiltIn
                          ? "bg-neutral-100 text-neutral-600"
                          : "bg-emerald-50 text-emerald-700"
                      }`}
                    >
                      {r.isBuiltIn ? "أساسي" : "مخصص"}
                    </span>
                  </div>
                  <div className="mt-1 flex items-center justify-between text-[11px] text-neutral-400">
                    <span>{r.permissions.length} صلاحية</span>
                    <span>{assignedCount} أعضاء</span>
                  </div>
                </button>
              );
            })}
          </div>

          {/* Permission Matrix Column */}
          <div className="rounded-xl border border-neutral-200/80 bg-white p-5 lg:col-span-8">
            <div className="flex flex-wrap items-start justify-between gap-3 border-b border-neutral-100 pb-4">
              <div>
                <div className="flex items-center gap-2">
                  <h3 className="text-base font-semibold text-neutral-950">
                    {activeRole.name}
                  </h3>
                  <span className="font-mono text-[11px] text-neutral-400">
                    {activeRole.code}
                  </span>
                </div>
                <p className="mt-1 text-xs text-neutral-500">
                  {activeRole.description}
                </p>
              </div>
              {!activeRole.isBuiltIn && (
                <button
                  type="button"
                  onClick={() => {
                    protoStoreActions.deleteCustomRole(activeRole.id);
                    setSelectedRoleId("role_teacher");
                  }}
                  className="rounded-lg border border-rose-200 px-2.5 py-1 text-xs text-rose-700 hover:bg-rose-50 cursor-pointer"
                >
                  حذف الدور
                </button>
              )}
              {activeRole.isLocked && (
                <span className="rounded-full bg-neutral-100 px-2.5 py-1 text-[11px] text-neutral-500">
                  محمي ضد التعديل
                </span>
              )}
            </div>

            <div className="mt-5 space-y-6">
              {GROUPS.map((grp) => {
                const items = PERMISSION_CATALOG.filter((p) => p.group === grp);
                return (
                  <div key={grp}>
                    <h4 className="mb-2.5 text-xs font-semibold text-neutral-500">
                      {grp}
                    </h4>
                    <div className="divide-y divide-neutral-100 rounded-lg border border-neutral-200/70">
                      {items.map((perm) => {
                        const enabled = activeRole.permissions.includes(perm.key);
                        return (
                          <label
                            key={perm.key}
                            className={`flex items-center justify-between gap-4 px-3.5 py-2.5 text-xs ${
                              activeRole.isLocked
                                ? "cursor-not-allowed opacity-75"
                                : "cursor-pointer hover:bg-neutral-50/70"
                            }`}
                          >
                            <div>
                              <p className="font-medium text-neutral-900">
                                {perm.label}
                              </p>
                              <p className="text-[11px] text-neutral-400">
                                {perm.desc}
                              </p>
                            </div>
                            <button
                              type="button"
                              role="switch"
                              aria-checked={enabled}
                              disabled={activeRole.isLocked}
                              onClick={() =>
                                protoStoreActions.toggleRolePermission(
                                  activeRole.id,
                                  perm.key
                                )
                              }
                              className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition cursor-pointer disabled:cursor-not-allowed ${
                                enabled ? "justify-end bg-emerald-600" : "justify-start bg-neutral-200"
                              }`}
                            >
                              <span className="inline-block h-3.5 w-3.5 rounded-full bg-white transition-all" />
                            </button>
                          </label>
                        );
                      })}
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      )}

      {/* TAB 2: Multi-Role Assignment per Academy Member */}
      {subTab === "members" && (
        <div className="space-y-3">
          {store.members.map((member) => {
            const effective = getMemberEffectivePermissions(store, member.id);
            return (
              <div
                key={member.id}
                className="rounded-xl border border-neutral-200/80 bg-white p-5"
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <h3 className="text-sm font-semibold text-neutral-950">
                      {member.name}
                    </h3>
                    <p className="text-xs text-neutral-400">
                      {member.specialty} · <span className="font-mono">{member.email}</span>
                    </p>
                  </div>
                  <span className="rounded-full bg-neutral-100 px-2.5 py-1 text-[11px] font-medium text-neutral-600">
                    إجمالي الصلاحيات الفعلية: {effective.size}
                  </span>
                </div>

                <div className="mt-4 flex flex-wrap gap-2">
                  {store.roles
                    .filter((r) => r.id !== "role_student" && r.id !== "role_guardian")
                    .map((role) => {
                      const assigned = member.roleIds.includes(role.id);
                      return (
                        <button
                          key={role.id}
                          type="button"
                          onClick={() =>
                            protoStoreActions.toggleMemberRole(member.id, role.id)
                          }
                          className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition cursor-pointer ${
                            assigned
                              ? "border-emerald-600 bg-emerald-50 text-emerald-800"
                              : "border-neutral-200 bg-neutral-50 text-neutral-500 hover:border-neutral-300 hover:text-neutral-800"
                          }`}
                        >
                          {assigned && <IconCheck />}
                          {role.name}
                        </button>
                      );
                    })}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
