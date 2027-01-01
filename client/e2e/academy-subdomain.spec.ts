import { expect, test } from "@playwright/test";

test.describe("Academy Workspace Smoke (Ticket 01)", () => {
  test("renders calm Arabic RTL workspace by default, toggles English LTR, and registers an Academy subdomain", async ({
    page,
  }) => {
    await page.goto("/dashboard");
    const root = page.getByTestId("academy-workspace-root");
    await expect(root).toHaveAttribute("dir", "rtl");
    await expect(root).toHaveAttribute("lang", "ar");
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية النور");
    await expect(page.getByTestId("academy-subdomain")).toHaveText(
      "alnoor.etkan.com"
    );

    // Verify core navigation sections exist in the calm Variant A sidebar
    const sidebar = page.locator("aside");
    for (const label of [
      "الرئيسية",
      "الحلقات",
      "الطلبة",
      "المدرسين",
      "المحادثات",
      "المكتبة",
      "الأدوار والصلاحيات",
      "المصاريف",
    ]) {
      await expect(sidebar.getByRole("button", { name: label })).toBeVisible();
    }

    // Toggle to English LTR and verify direction + translated labels
    await page.getByTestId("locale-toggle").click();
    await expect(root).toHaveAttribute("dir", "ltr");
    await expect(root).toHaveAttribute("lang", "en");
    await expect(
      sidebar.getByRole("button", { name: "ClassGroups" })
    ).toBeVisible();
    await expect(
      sidebar.getByRole("button", { name: "Roles & Permissions" })
    ).toBeVisible();

    // Register a new Academy and verify subdomain + default locale update
    await page.getByTestId("open-register-academy").click();
    await page.getByTestId("register-academy-name").fill("أكاديمية اقرأ");
    await page.getByTestId("register-academy-slug").fill("iqra-academy");
    await page.getByTestId("register-academy-locale").selectOption("ar");
    await page.getByTestId("register-academy-submit").click();

    await expect(root).toHaveAttribute("dir", "rtl");
    await expect(root).toHaveAttribute("lang", "ar");
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية اقرأ");
    await expect(page.getByTestId("academy-subdomain")).toHaveText(
      "iqra-academy.etkan.com"
    );
  });
});
