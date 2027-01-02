import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000001";
const OWNER_ID = "01950000-0000-7000-8000-000000000010";
const GUARDIAN_ID = "01950000-0000-7000-8000-000000000040";
const STUDENT_ID = "01950000-0000-7000-8000-000000000050";
const GROUP_ID = "01950000-0000-7000-8000-000000000060";
const INVITE_ID = "01950000-0000-7000-8000-000000000070";

test.describe("Student & Guardian Self-Registration and Onboarding Controls", () => {
  test("Guardian self-registers on subdomain, creates first Child Profile in 1-step onboarding, and lands in /student", async ({
    page,
  }) => {
    let registered = false;
    let createdChildUsername: string | null = null;

    await page.route("**/api/v1/academy/current**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          academy: {
            id: ACADEMY_ID,
            name: "أكاديمية الهدى",
            slug: "alhuda",
            subdomain: "alhuda.etkan.com",
            plan: "starter",
            status: "active",
            default_locale: "ar",
            direction: "rtl",
            allow_self_registration: true,
          },
          request_locale: "ar",
          direction: "rtl",
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/register**", async (route) => {
      const body = route.request().postDataJSON() as { role_code: string };
      expect(body.role_code).toBe("guardian");
      registered = true;
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({
          access_token: "guard-tok",
          user: { id: GUARDIAN_ID, email: "mom@alhuda.com", first_name: "أم", last_name: "يوسف", is_child: false, status: "active" },
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      if (!registered) {
        await route.fulfill({ status: 401, contentType: "application/json", body: JSON.stringify({ error: "unauthenticated" }) });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: GUARDIAN_ID, email: "mom@alhuda.com", first_name: "أم", last_name: "يوسف", is_child: false, status: "active" },
          user_type: "tenant_user",
          roles: ["guardian"],
          permissions: ["chat.own", "library.read"],
          academy: { id: ACADEMY_ID, name: "أكاديمية الهدى", slug: "alhuda", subdomain: "alhuda.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl", allow_self_registration: true },
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/children**", async (route) => {
      const payload = route.request().postDataJSON() as { username?: string };
      createdChildUsername = payload.username ?? null;
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({ id: STUDENT_ID, first_name: "يوسف", last_name: "علي", username: "youssef_1", is_child: true, status: "active" }),
      });
    });

    await page.route("**/api/v1/academy/identity/guardian/children**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          children: [{ id: STUDENT_ID, first_name: "يوسف", last_name: "علي", username: "youssef_1", is_child: true, status: "active" }],
        }),
      });
    });
    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });
    await page.route("**/api/v1/academy/curriculum/progress-logs**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ progress_logs: [] }) });
    });

    await page.goto("http://alhuda.localhost:3100/");
    await expect(page.getByTestId("entry-tab-self-register")).toBeVisible();
    await page.getByTestId("entry-tab-self-register").click();

    await page.getByTestId("self-reg-role-guardian").click();
    await page.getByTestId("self-reg-first-name").fill("أم");
    await page.getByTestId("self-reg-last-name").fill("يوسف");
    await page.getByTestId("self-reg-email").fill("mom@alhuda.com");
    await page.getByTestId("self-reg-password").fill("StrongPass123!");
    await page.getByTestId("self-reg-submit").click();

    await expect(page.getByTestId("guardian-first-child-step")).toBeVisible();
    await page.getByTestId("first-child-first-name").fill("يوسف");
    await page.getByTestId("first-child-last-name").fill("علي");
    await page.getByTestId("first-child-username").fill("youssef_1");
    await page.getByTestId("first-child-pin").fill("1234");
    await page.getByTestId("first-child-submit").click();

    await expect(page).toHaveURL(/\/student/);
    await expect(page.getByTestId("student-active-name")).toHaveText("يوسف علي");
    expect(createdChildUsername).toBe("youssef_1");
  });

  test("Owner toggles self-registration, generates & revokes multi-use invite, and enrolls a student from /dashboard?section=students", async ({
    page,
  }) => {
    let allowSelfReg = true;
    const invitations: Array<Record<string, unknown>> = [];
    let enrolledStudentId: string | null = null;

    await page.route("**/api/v1/academy/identity/me**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: { id: OWNER_ID, email: "owner@alhuda.com", first_name: "عمر", last_name: "حسن", is_child: false, status: "active" },
          user_type: "tenant_user",
          roles: ["owner"],
          permissions: ["roles.manage", "students.invite", "students.view_all", "groups.manage"],
          academy: { id: ACADEMY_ID, name: "أكاديمية الهدى", slug: "alhuda", subdomain: "alhuda.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl", allow_self_registration: allowSelfReg },
        }),
      });
    });

    await page.route("**/api/v1/academy/current**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          academy: { id: ACADEMY_ID, name: "أكاديمية الهدى", slug: "alhuda", subdomain: "alhuda.etkan.com", plan: "starter", status: "active", default_locale: "ar", direction: "rtl", allow_self_registration: allowSelfReg },
          request_locale: "ar",
          direction: "rtl",
        }),
      });
    });

    await page.route("**/api/v1/academy/settings/registration", async (route) => {
      const body = route.request().postDataJSON() as { allow_self_registration: boolean };
      allowSelfReg = body.allow_self_registration;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          id: ACADEMY_ID,
          name: "أكاديمية الهدى",
          slug: "alhuda",
          subdomain: "alhuda.etkan.com",
          plan: "starter",
          status: "active",
          default_locale: "ar",
          direction: "rtl",
          allow_self_registration: allowSelfReg,
        }),
      });
    });

    await page.route("**/api/v1/academy/identity/invitations", async (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON() as { role_code: string; max_uses: number };
        invitations.unshift({
          id: INVITE_ID,
          role_code: body.role_code,
          max_uses: body.max_uses,
          used_count: 0,
          expires_at: "2027-01-10T00:00:00Z",
          created_at: "2027-01-01T00:00:00Z",
        });
        await route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify({
            id: INVITE_ID,
            code: "WA-GROUP-20",
            join_url: "https://alhuda.etkan.com/join/WA-GROUP-20",
            role_code: body.role_code,
            max_uses: body.max_uses,
            expires_at: "2027-01-10T00:00:00Z",
          }),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ invitations }),
      });
    });

    await page.route(`**/api/v1/academy/identity/invitations/${INVITE_ID}/revoke`, async (route) => {
      invitations[0] = { ...invitations[0], revoked_at: "2027-01-01T12:00:00Z" };
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ status: "revoked" }) });
    });

    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          students: [{ user_id: STUDENT_ID, first_name: "بلال", last_name: "سالم", email: "bilal@alhuda.com", is_child: false, status: "active", joined_at: "2027-01-01T00:00:00Z" }],
        }),
      });
    });

    await page.route("**/api/v1/academy/class-groups", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          class_groups: [{ id: GROUP_ID, academy_id: ACADEMY_ID, name: "حلقة الفجر", subject_code: "quran", teacher_id: OWNER_ID, max_students: 5, status: "active", created_at: "2027-01-01T00:00:00Z", updated_at: "2027-01-01T00:00:00Z" }],
        }),
      });
    });

    await page.route(`**/api/v1/academy/class-groups/${GROUP_ID}/students`, async (route) => {
      const body = route.request().postDataJSON() as { student_id: string };
      enrolledStudentId = body.student_id;
      await route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify({ status: "enrolled" }) });
    });

    await page.goto("http://alhuda.localhost:3100/dashboard?section=students");
    await expect(page.getByTestId("students-onboarding-card")).toBeVisible();

    // Toggle self-registration OFF
    const toggle = page.getByTestId("toggle-self-registration");
    await expect(toggle).toHaveAttribute("aria-checked", "true");
    await toggle.click();
    await expect(toggle).toHaveAttribute("aria-checked", "false");

    // Generate a 20-use WhatsApp Guardian invite
    await page.getByTestId("students-invite-toggle").click();
    await page.getByTestId("students-invite-role").selectOption("guardian");
    await page.getByTestId("students-invite-max-uses").selectOption("20");
    await page.getByTestId("students-invite-submit").click();
    await expect(page.getByTestId("students-last-invite-url")).toContainText("WA-GROUP-20");

    // Revoke the generated invite
    await page.getByTestId(`revoke-invite-${INVITE_ID}`).click();
    await expect(page.getByTestId(`invite-row-${INVITE_ID}`)).toContainText("مبطَل");

    // Enroll student into ClassGroup
    await page.getByTestId(`enroll-student-${STUDENT_ID}`).click();
    await expect(page.getByTestId("students-notice")).toContainText("تم إلحاق الطالب بالحلقة");
    expect(enrolledStudentId).toBe(STUDENT_ID);
  });
});
