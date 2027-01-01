import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";
const OWNER_ID = "01950000-0000-7000-8000-000000000010";
const STUDENT_ID = "01950000-0000-7000-8000-000000000050";

test.describe("Dual-Scope Library (Ticket 10)", () => {
  test("Owner publishes Academy Library article & sees storage quota; Student sees only all_members items", async ({
    page,
  }) => {
    const items: Array<Record<string, unknown>> = [
      {
        id: "01950000-0000-7000-8000-000000001001",
        scope: "platform",
        subject_code: "quran",
        content_type: "article",
        audience: "all_members",
        title: "أحكام النون الساكنة — منصة إتقان",
        description: "دليل ميسر",
        article_body: "شرح الأحكام الأربعة",
        created_at: "2027-06-01T10:00:00Z",
        updated_at: "2027-06-01T10:00:00Z",
      },
      {
        id: "01950000-0000-7000-8000-000000001003",
        scope: "platform",
        subject_code: "quran",
        content_type: "article",
        audience: "teachers_only",
        title: "دليل المعلم السري",
        description: "للمعلمين فقط",
        article_body: "إرشادات خاصة بالمعلمين",
        created_at: "2027-06-01T10:00:00Z",
        updated_at: "2027-06-01T10:00:00Z",
      },
    ];

    let currentRole: "owner" | "student" = "owner";

    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });
    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ class_groups: [] }) });
    });
    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ students: [] }) });
    });

    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: currentRole === "owner" ? OWNER_ID : STUDENT_ID,
            email: currentRole === "owner" ? "owner@alnoor.etkan.com" : "student@alnoor.etkan.com",
            first_name: currentRole === "owner" ? "أحمد" : "يوسف",
            last_name: "علي",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: [currentRole],
          permissions:
            currentRole === "owner"
              ? ["library.read", "library.publish", "sessions.conduct"]
              : ["library.read"],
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

    await page.route("**/api/v1/academy/library/**", async (route) => {
      const url = route.request().url();
      const method = route.request().method();
      if (url.includes("/storage-usage")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ used_bytes: 1048576, quota_bytes: 104857600 }),
        });
        return;
      }
      if (url.includes("/articles") && method === "POST") {
        const body = route.request().postDataJSON() as Record<string, unknown>;
        const created = {
          id: "01950000-0000-7000-8000-000000001099",
          academy_id: ACADEMY_ID,
          scope: "academy",
          content_type: "article",
          description: "",
          created_at: "2027-06-01T11:00:00Z",
          updated_at: "2027-06-01T11:00:00Z",
          ...body,
        };
        items.push(created);
        await route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify(created) });
        return;
      }
      const visible =
        currentRole === "owner" ? items : items.filter((it) => it.audience === "all_members");
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ items: visible }) });
    });

    // 1. Owner opens /teachers -> Library -> sees teachers_only item + publishes a new Academy article
    await page.goto("http://alnoor.localhost:3100/teachers");
    await page.getByRole("button", { name: "المكتبة" }).click();
    await expect(page.getByTestId("dual-scope-library-panel")).toBeVisible();
    await expect(page.getByTestId("library-storage-usage")).toContainText("1.00 / 100 MB");
    await expect(page.getByText("دليل المعلم السري")).toBeVisible();

    await page.getByTestId("library-title-input").fill("خطة حفظ سورة الملك");
    await page.getByTestId("library-body-input").fill("حفظ خمس آيات يومياً");
    await page.getByTestId("library-publish-btn").click();
    await expect(page.getByTestId("library-notice")).toContainText("خطة حفظ سورة الملك");

    // 2. Student opens /student -> Library -> sees public items only, NEVER teachers_only or publish form
    currentRole = "student";
    await page.goto("http://alnoor.localhost:3100/student");
    await page.getByRole("button", { name: "المكتبة" }).click();
    await expect(page.getByTestId("dual-scope-library-panel")).toBeVisible();
    await expect(page.getByText("خطة حفظ سورة الملك")).toBeVisible();
    await expect(page.getByText("دليل المعلم السري")).toHaveCount(0);
    await expect(page.getByTestId("library-publish-form")).toHaveCount(0);
  });
});
