import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";

test.describe("Academy Workspace Smoke (Ticket 01)", () => {
  test("renders calm Arabic RTL workspace by default, toggles English LTR, and registers an Academy subdomain", async ({
    page,
  }) => {
    await page.route("**/api/v1/academy/current**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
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
          request_locale: "ar",
          direction: "rtl",
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      await route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthenticated" }) });
    });

    await page.route("**/api/v1/academies", async (route) => {
      const body = route.request().postDataJSON() as { name: string; slug: string; default_locale: "ar" | "en" };
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({
          id: "01950000-0000-7000-8000-000000000002",
          name: body.name,
          slug: body.slug,
          subdomain: `${body.slug}.etkan.com`,
          plan: "free",
          status: "active",
          default_locale: body.default_locale,
          direction: body.default_locale === "en" ? "ltr" : "rtl",
        }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/dashboard");
    const root = page.getByTestId("academy-workspace-root");
    await expect(root).toHaveAttribute("dir", "rtl");
    await expect(root).toHaveAttribute("lang", "ar");
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية النور");
    await expect(page.getByTestId("academy-subdomain")).toHaveText("alnoor.etkan.com");

    const sidebar = page.locator("aside");
    for (const label of [
      "الرئيسية",
      "الحلقات",
      "الطلبة",
      "المعلمون",
      "المحادثات",
      "المكتبة",
      "الأدوار والصلاحيات",
      "سجل المصاريف",
    ]) {
      await expect(sidebar.getByRole("button", { name: label })).toBeVisible();
    }

    await page.getByTestId("locale-toggle").click();
    await expect(root).toHaveAttribute("dir", "ltr");
    await expect(root).toHaveAttribute("lang", "en");
    await expect(sidebar.getByRole("button", { name: "ClassGroups" })).toBeVisible();
    await expect(sidebar.getByRole("button", { name: "Roles & Permissions" })).toBeVisible();

    await page.getByTestId("open-register-academy").click();
    await page.getByTestId("register-academy-name").fill("أكاديمية اقرأ");
    await page.getByTestId("register-academy-slug").fill("iqra-academy");
    await page.getByTestId("register-academy-locale").selectOption("ar");
    await page.getByTestId("register-academy-submit").click();

    await expect(root).toHaveAttribute("dir", "rtl");
    await expect(root).toHaveAttribute("lang", "ar");
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية اقرأ");
    await expect(page.getByTestId("academy-subdomain")).toHaveText("iqra-academy.etkan.com");
  });

  test("opens and closes responsive mobile navigation drawer and renders Arabic RTL 404 boundary", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/dashboard");

    await expect(page.getByTestId("mobile-menu-open")).toBeVisible();
    await page.getByTestId("mobile-menu-open").click();
    await expect(page.getByTestId("mobile-drawer")).toBeVisible();

    await page.getByTestId("mobile-menu-close").click();
    await expect(page.getByTestId("mobile-drawer")).toHaveCount(0);

    await page.goto("/nonexistent-etkan-route");
    await expect(page.locator("[dir='rtl']").first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "الصفحة المطلوبة غير موجودة" })).toBeVisible();
  });
});
