import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";
const OWNER_ID = "01950000-0000-7000-8000-000000000010";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";

test.describe("Teacher Isolation, Roster Oversight & Reassignment UI (Ticket 04)", () => {
  test("renders Academy Teacher roster in Arabic RTL and reflects strict isolation vs oversight by Role", async ({
    page,
  }) => {
    let mode: "owner" | "teacher" = "owner";

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: mode === "owner" ? OWNER_ID : TEACHER_ID,
            email: mode === "owner" ? "owner@alnoor.etkan.com" : "teacher@alnoor.etkan.com",
            first_name: mode === "owner" ? "أحمد" : "سلمى",
            last_name: mode === "owner" ? "المالك" : "عادل",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: [mode],
          permissions:
            mode === "owner"
              ? ["teachers.manage", "groups.manage", "groups.view_all", "students.invite", "roles.manage"]
              : ["groups.view_own", "sessions.conduct", "logs.recitation"],
          academy: {
            id: ACADEMY_ID,
            name: "أكاديمية النور",
            slug: "alnoor",
            subdomain: "alnoor.etkan.com",
            plan: "starter",
            status: "active",
            default_locale: "ar",
            direction: "rtl",
          },
        }),
      });
    });

    await page.route("**/api/v1/academy/teachers**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          teachers: [
            { user_id: TEACHER_ID, first_name: "سلمى", last_name: "عادل", email: "teacher@alnoor.etkan.com", status: "active", active_class_group_count: 2 },
          ],
        }),
      });
    });
    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ class_groups: [] }) });
    });
    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ students: [] }) });
    });
    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });
    await page.route("**/api/v1/academy/teaching/integrations/meetings**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ connections: [] }) });
    });

    await page.goto("http://alnoor.localhost:3100/dashboard?section=teachers");
    await expect(page.getByRole("heading", { name: "المعلمون وفريق الأكاديمية" })).toBeVisible();
    await expect(page.getByTestId("invite-member-btn")).toBeVisible();

    // Owner visiting /teachers sees Academy-wide scope
    await page.goto("http://alnoor.localhost:3100/teachers");
    await expect(page.getByTestId("teacher-scope-bar")).toContainText("كل حلقات الأكاديمية");

    // Plain Teacher visiting /teachers sees strict teacher-to-teacher isolation
    mode = "teacher";
    await page.goto("http://alnoor.localhost:3100/teachers");
    await expect(page.getByTestId("teacher-scope-bar")).toContainText("حلقاتك وطلبتك فقط");
  });
});
