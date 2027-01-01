import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const STUDENT_ID = "01950000-0000-7000-8000-000000000050";

test.describe("Core LMS & Quran/Arabic Progress Logs (Ticket 07)", () => {
  test("Teacher logs a 3-part Quran Recitation Log in /teachers and Student immediately sees it in /student", async ({
    page,
  }) => {
    const savedLogs: Array<Record<string, unknown>> = [];

    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ sessions: [] }),
      });
    });

    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ class_groups: [] }),
      });
    });

    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          students: [
            {
              user_id: STUDENT_ID,
              first_name: "يوسف",
              last_name: "أحمد",
              is_child: true,
              status: "active",
              joined_at: "2027-03-01T00:00:00Z",
            },
          ],
        }),
      });
    });

    await page.route("**/api/v1/academy/curriculum/progress-logs**", async (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON() as Record<string, unknown>;
        const created = {
          id: "01950000-0000-7000-8000-000000000701",
          academy_id: ACADEMY_ID,
          teacher_id: TEACHER_ID,
          logged_at: "2027-04-01T10:00:00Z",
          created_at: "2027-04-01T10:00:00Z",
          ...body,
        };
        savedLogs.push(created);
        await route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify(created),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ progress_logs: savedLogs }),
      });
    });

    // 1. Authenticate as Teacher on /teachers
    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: TEACHER_ID,
            email: "teacher@alnoor.etkan.com",
            first_name: "سلمى",
            last_name: "عادل",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: ["teacher"],
          permissions: ["logs.recitation", "sessions.conduct", "students.view_own"],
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

    await page.goto("http://alnoor.localhost:3100/teachers");
    await expect(page.getByTestId("curriculum-progress-composer")).toBeVisible();
    await page.getByTestId("quran-tajweed-notes").fill("إظهار حلقي ممتاز");
    await page.getByTestId("curriculum-notes").fill("أحسنت يا يوسف اليوم");
    await page.getByTestId("curriculum-save-btn").click();
    await expect(page.getByTestId("curriculum-notice")).toContainText("تم حفظ سجل التسميع بنجاح");

    // 2. Switch identity to Student on /student -> progress tab shows saved log immediately
    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: STUDENT_ID,
            username: "youssef_1",
            first_name: "يوسف",
            last_name: "أحمد",
            is_child: true,
            status: "active",
          },
          user_type: "child_profile",
          roles: ["student"],
          permissions: ["chat.own", "library.read"],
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

    await page.goto("http://alnoor.localhost:3100/student");
    await page.getByRole("button", { name: "حفظي وتقدمي" }).click();
    await expect(page.getByTestId("student-progress-feed")).toBeVisible();
    await expect(page.getByText("إظهار حلقي ممتاز")).toBeVisible();
    await expect(page.getByText("أحسنت يا يوسف اليوم")).toBeVisible();
    await expect(page.getByText("تقييم 5/5")).toBeVisible();
  });
});
