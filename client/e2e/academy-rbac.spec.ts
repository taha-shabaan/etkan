import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";
const OWNER_ID = "01950000-0000-7000-8000-000000000010";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";

test.describe("Academy RBAC Matrix & Multi-Role Assignment (Ticket 02)", () => {
  test("creates a Custom Role, updates permission matrix, and assigns multiple Roles to a member", async ({
    page,
  }) => {
    const roles: Array<Record<string, unknown>> = [
      {
        id: "role-owner",
        code: "owner",
        name: "مالك الأكاديمية",
        description: "كامل الصلاحيات",
        is_built_in: true,
        is_locked: true,
        permissions: ["roles.manage", "groups.manage", "groups.view_all", "teachers.manage"],
      },
      {
        id: "role-teacher",
        code: "teacher",
        name: "معلم",
        description: "إدارة حلقاته",
        is_built_in: true,
        is_locked: false,
        permissions: ["groups.view_own", "logs.recitation"],
      },
    ];
    const members: Array<{ user_id: string; status: string; role_ids: string[]; effective_permissions: string[] }> = [
      {
        user_id: TEACHER_ID,
        status: "active",
        role_ids: ["role-teacher"],
        effective_permissions: ["groups.view_own", "logs.recitation"],
      },
    ];

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: OWNER_ID, email: "owner@alnoor.etkan.com", first_name: "أحمد", last_name: "المالك", is_child: false, status: "active" },
          user_type: "tenant_user",
          roles: ["owner"],
          permissions: ["roles.manage", "groups.manage", "teachers.manage"],
          academy: { id: ACADEMY_ID, name: "أكاديمية النور", slug: "alnoor", subdomain: "alnoor.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl" },
        }),
      });
    });

    await page.route("**/api/v1/academy/rbac/roles**", async (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON() as { name: string; description: string; permissions: string[] };
        const created = {
          id: "role-custom-1",
          code: "hifz_supervisor",
          name: body.name,
          description: body.description,
          is_built_in: false,
          is_locked: false,
          permissions: body.permissions,
        };
        roles.push(created);
        await route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify(created) });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          roles,
          catalog: [
            { code: "groups.view_own", group: "groups", label_ar: "عرض حلقاته فقط", label_en: "View own ClassGroups" },
            { code: "library.read", group: "library", label_ar: "قراءة المكتبة", label_en: "Read Library" },
            { code: "logs.recitation", group: "groups", label_ar: "تسجيل التسميع", label_en: "Log recitation" },
          ],
        }),
      });
    });

    await page.route("**/api/v1/academy/rbac/members**", async (route) => {
      if (route.request().method() === "PUT") {
        const body = route.request().postDataJSON() as { role_ids: string[] };
        members[0].role_ids = body.role_ids;
        members[0].effective_permissions = ["groups.view_own", "logs.recitation", "library.read"];
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(members[0]) });
        return;
      }
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ members }) });
    });

    await page.goto("http://alnoor.localhost:3100/dashboard?section=roles");
    await expect(page.getByRole("heading", { name: "الأدوار والصلاحيات (RBAC)" })).toBeVisible();

    await page.getByTestId("rbac-new-role-btn").click();
    await page.getByTestId("rbac-new-role-name").fill("مشرف حفظ");
    await page.getByTestId("rbac-save-custom-role").click();
    await expect(page.getByRole("heading", { name: "مشرف حفظ" })).toBeVisible();

    await page.getByTestId("rbac-tab-members").click();
    const memberCard = page.getByTestId(`rbac-member-${TEACHER_ID}`);
    await expect(memberCard).toBeVisible();
    await memberCard.getByRole("button", { name: "مشرف حفظ" }).click();
    await expect(memberCard).toContainText("إجمالي الصلاحيات الفعلية: 3");
  });
});
