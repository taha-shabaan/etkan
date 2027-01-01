import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";
const GUARDIAN_ID = "01950000-0000-7000-8000-000000000040";
const CHILD_1 = "01950000-0000-7000-8000-000000000051";
const CHILD_2 = "01950000-0000-7000-8000-000000000052";

test.describe("Guardian Profile Switcher & Email-Less Child Profiles (Ticket 03)", () => {
  test("switches between Child Profiles linked to a Guardian", async ({ page }) => {
    const children = [
      { id: CHILD_1, first_name: "يوسف", last_name: "علي", username: "youssef_1", is_child: true, status: "active" },
      { id: CHILD_2, first_name: "مريم", last_name: "علي", username: "maryam_2", is_child: true, status: "active" },
    ];

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: GUARDIAN_ID, email: "guardian@alnoor.etkan.com", first_name: "أبو", last_name: "يوسف", is_child: false, status: "active" },
          user_type: "tenant_user",
          roles: ["guardian"],
          permissions: ["chat.own", "library.read"],
          academy: { id: ACADEMY_ID, name: "أكاديمية النور", slug: "alnoor", subdomain: "alnoor.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl" },
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/guardian/children**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ children }) });
    });

    await page.route("**/api/v1/academy/identity/guardian/switch-child/**", async (route) => {
      const id = route.request().url().endsWith(CHILD_2) ? CHILD_2 : CHILD_1;
      const found = children.find((c) => c.id === id)!;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          access_token: "child-session-token",
          user: { id: found.id, first_name: found.first_name, last_name: found.last_name, username: found.username, is_child: true, status: "active" },
        }),
      });
    });

    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });
    await page.route("**/api/v1/academy/curriculum/progress-logs**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ progress_logs: [] }) });
    });

    await page.goto("http://alnoor.localhost:3100/student");

    const activeName = page.getByTestId("student-active-name");
    const switcher = page.getByTestId("student-profile-switcher");
    await expect(activeName).toHaveText("يوسف علي");
    await expect(switcher).toBeVisible();

    await switcher.selectOption(CHILD_2);
    await expect(activeName).toHaveText("مريم علي");

    await switcher.selectOption(CHILD_1);
    await expect(activeName).toHaveText("يوسف علي");
    await expect(page.getByTestId("student-guardian-badge")).toBeVisible();
  });
});
