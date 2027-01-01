import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";
const OWNER_ID = "01950000-0000-7000-8000-000000000010";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const STUDENT_ID = "01950000-0000-7000-8000-000000000030";

test.describe("Academy Entry, Signup & Role-Based Routing", () => {
  test("root / shows only Sign In & Create Academy tabs, and atomic Owner signup routes to /dashboard", async ({
    page,
  }) => {
    let signedUp = false;

    await page.route("**/api/v1/academies/signup", async (route) => {
      const body = route.request().postDataJSON() as {
        academy_name: string;
        academy_slug: string;
        default_locale: "ar" | "en";
        first_name: string;
        last_name: string;
        email: string;
      };
      signedUp = true;
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({
          academy: {
            id: ACADEMY_ID,
            name: body.academy_name,
            slug: body.academy_slug,
            subdomain: `${body.academy_slug}.etkan.com`,
            plan: "free",
            status: "active",
            default_locale: body.default_locale,
            direction: body.default_locale === "en" ? "ltr" : "rtl",
          },
          user: {
            id: OWNER_ID,
            email: body.email,
            first_name: body.first_name,
            last_name: body.last_name,
            is_child: false,
            status: "active",
          },
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      if (!signedUp) {
        await route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthenticated" }) });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: OWNER_ID, email: "owner@iqra.com", first_name: "أحمد", last_name: "محمود", is_child: false, status: "active" },
          user_type: "tenant_user",
          roles: ["owner"],
          permissions: ["roles.manage", "teachers.manage", "groups.manage", "students.view_all"],
          academy: {
            id: ACADEMY_ID,
            name: "أكاديمية اقرأ",
            slug: "iqra-academy",
            subdomain: "iqra-academy.etkan.com",
            plan: "free",
            status: "active",
            default_locale: "ar",
            direction: "rtl",
          },
        }),
      });
    });

    await page.route("**/api/v1/academy/current**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          academy: {
            id: ACADEMY_ID,
            name: "أكاديمية اقرأ",
            slug: "iqra-academy",
            subdomain: "iqra-academy.etkan.com",
            plan: "free",
            status: "active",
            default_locale: "ar",
            direction: "rtl",
          },
          request_locale: "ar",
          direction: "rtl",
        }),
      });
    });
    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ students: [] }) });
    });
    await page.route("**/api/v1/academy/teachers**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ teachers: [] }) });
    });
    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ class_groups: [] }) });
    });
    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });

    await page.goto("/");
    await expect(page.getByTestId("entry-tab-login")).toBeVisible();
    await expect(page.getByTestId("entry-tab-create")).toBeVisible();
    await expect(page.getByTestId("entry-child-login-link")).toBeVisible();

    await page.getByTestId("entry-tab-create").click();
    await page.getByTestId("signup-academy-name").fill("أكاديمية اقرأ");
    await page.getByTestId("signup-academy-slug").fill("iqra-academy");
    await page.getByTestId("signup-first-name").fill("أحمد");
    await page.getByTestId("signup-last-name").fill("محمود");
    await page.getByTestId("signup-email").fill("owner@iqra.com");
    await page.getByTestId("signup-password").fill("StrongPass123!");
    await page.getByTestId("signup-submit").click();

    await expect(page).toHaveURL(/\/dashboard\?academy=iqra-academy/);
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية اقرأ");
    await expect(page.getByTestId("academy-subdomain")).toHaveText("iqra-academy.etkan.com");
  });

  test("subdomain / hides Create Academy tab, routes Teacher to /teachers, and guards Student from /dashboard", async ({
    page,
  }) => {
    let activeRole: "none" | "teacher" | "student" = "none";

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

    await page.route("**/api/v1/academy/identity/auth/login**", async (route) => {
      activeRole = "teacher";
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          access_token: "tok",
          user: { id: TEACHER_ID, email: "teacher@alnoor.com", first_name: "أحمد", last_name: "سعيد", is_child: false, status: "active" },
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      if (activeRole === "none") {
        await route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthenticated" }) });
        return;
      }
      if (activeRole === "teacher") {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            user: { id: TEACHER_ID, email: "teacher@alnoor.com", first_name: "أحمد", last_name: "سعيد", is_child: false, status: "active" },
            user_type: "tenant_user",
            roles: ["teacher"],
            permissions: ["sessions.conduct", "logs.recitation", "groups.view_own"],
            academy: { id: ACADEMY_ID, name: "أكاديمية النور", slug: "alnoor", subdomain: "alnoor.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl" },
          }),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: STUDENT_ID, first_name: "يوسف", last_name: "علي", username: "youssef_1", is_child: true, status: "active" },
          user_type: "child_profile",
          roles: ["student"],
          permissions: ["chat.own", "library.read"],
          academy: { id: ACADEMY_ID, name: "أكاديمية النور", slug: "alnoor", subdomain: "alnoor.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl" },
        }),
      });
    });

    await page.route("**/api/v1/academy/teaching/**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [], connections: [] }) });
    });
    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ class_groups: [] }) });
    });
    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ students: [] }) });
    });
    await page.route("**/api/v1/academy/curriculum/**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ progress_logs: [], subjects: [] }) });
    });

    // Subdomain entry shows Login only (no Create Academy tab).
    await page.goto("http://alnoor.localhost:3100/");
    await expect(page.getByTestId("entry-tab-create")).toHaveCount(0);
    await expect(page.getByRole("heading", { name: "تسجيل الدخول إلى أكاديمية النور" })).toBeVisible();

    // Teacher logs in -> auto-routed to /teachers (not /dashboard).
    await page.getByTestId("entry-login-email").fill("teacher@alnoor.com");
    await page.getByTestId("entry-login-password").fill("StrongPass123!");
    await page.getByTestId("entry-login-submit").click();
    await expect(page).toHaveURL(/\/teachers/);
    await expect(page.getByTestId("teacher-workspace-root")).toBeVisible();

    // Teacher (non-admin) attempting to visit /dashboard -> auto-redirected back to /teachers.
    await page.goto("http://alnoor.localhost:3100/dashboard");
    await expect(page).toHaveURL(/\/teachers/);

    // Student / Child attempting to visit /dashboard -> auto-redirected to /student.
    activeRole = "student";
    await page.goto("http://alnoor.localhost:3100/dashboard");
    await expect(page).toHaveURL(/\/student/);
    await expect(page.getByTestId("student-workspace-root")).toBeVisible();
  });

  test("renders calm Arabic RTL /dashboard, toggles English LTR, opens mobile drawer, and renders 404 boundary", async ({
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

    await page.goto("http://alnoor.localhost:3100/dashboard");
    const root = page.getByTestId("academy-workspace-root");
    await expect(root).toHaveAttribute("dir", "rtl");
    await expect(root).toHaveAttribute("lang", "ar");
    await expect(page.getByTestId("academy-name")).toHaveText("أكاديمية النور");

    await page.getByTestId("locale-toggle").click();
    await expect(root).toHaveAttribute("dir", "ltr");
    await expect(root).toHaveAttribute("lang", "en");

    await page.setViewportSize({ width: 390, height: 844 });
    await page.getByTestId("mobile-menu-open").click();
    await expect(page.getByTestId("mobile-drawer")).toBeVisible();
    await page.getByTestId("mobile-menu-close").click();
    await expect(page.getByTestId("mobile-drawer")).toHaveCount(0);

    await page.goto("/nonexistent-etkan-route");
    await expect(page.locator("[dir='rtl']").first()).toBeVisible();
    await expect(page.getByRole("heading", { name: "الصفحة المطلوبة غير موجودة" })).toBeVisible();
  });
});
