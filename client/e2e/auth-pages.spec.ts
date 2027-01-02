import { expect, test } from "@playwright/test";

test.describe("Onboarding & Auth Pages (Tickets 01-04)", () => {
  test("renders calm Arabic RTL /login and toggles English LTR", async ({ page }) => {
    await page.goto("/login");

    await expect(
      page.getByRole("heading", { name: "تسجيل الدخول إلى الأكاديمية" })
    ).toBeVisible();
    await expect(page.getByTestId("login-academy-slug")).toBeVisible();
    await expect(page.getByTestId("login-email")).toBeVisible();
    await expect(page.getByTestId("login-password")).toBeVisible();
    await expect(page.getByTestId("login-child-link")).toBeVisible();

    await page.getByTestId("auth-locale-toggle").click();
    await expect(
      page.getByRole("heading", { name: "Sign in to your Academy" })
    ).toBeVisible();
  });

  test("renders /join/[code] displaying invite code and multi-Academy onboarding form", async ({
    page,
  }) => {
    await page.goto("/join/INVITE123?academy=alnoor");

    await expect(
      page.getByRole("heading", { name: "قبول دعوة الانضمام" })
    ).toBeVisible();
    await expect(page.getByText("INVITE123")).toBeVisible();
    await expect(page.getByTestId("join-academy-slug")).toHaveValue("alnoor");
    await expect(page.getByTestId("join-email")).toBeVisible();
    await expect(page.getByTestId("join-password")).toBeVisible();
  });

  test("renders child-friendly /child-login with 4-6 digit touch PIN pad", async ({
    page,
  }) => {
    await page.goto("/child-login?academy=alnoor");

    await expect(page.getByRole("heading", { name: "أهلًا بك يا بطل" })).toBeVisible();
    const submitBtn = page.getByTestId("child-login-submit");
    await expect(submitBtn).toBeDisabled();

    await page.getByTestId("child-username").fill("omar_hifz");
    await page.getByTestId("pin-key-1").click();
    await page.getByTestId("pin-key-2").click();
    await page.getByTestId("pin-key-3").click();
    await expect(submitBtn).toBeDisabled();

    await page.getByTestId("pin-key-4").click();
    await expect(submitBtn).toBeEnabled();

    await page.getByTestId("pin-key-back").click();
    await expect(submitBtn).toBeDisabled();
  });

  test("submits /login using subdomain Host without showing slug input and sends X-Academy-Slug", async ({
    page,
  }) => {
    let capturedSlugHeader: string | null = null;
    await page.route("**/api/v1/academy/identity/auth/login", async (route) => {
      capturedSlugHeader = route.request().headers()["x-academy-slug"] ?? null;
      await route.fulfill({
        status: 401,
        contentType: "application/json",
        body: JSON.stringify({ error: "invalid credentials" }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/login");
    await expect(page.getByTestId("login-academy-slug")).toHaveCount(0);

    await page.getByTestId("login-email").fill("teacher@alnoor.etkan.com");
    await page.getByTestId("login-password").fill("Secret123!");
    await page.getByTestId("login-submit").click();

    await expect(page.getByTestId("login-error")).toBeVisible();
    expect(capturedSlugHeader).toBe("alnoor");
  });
});
