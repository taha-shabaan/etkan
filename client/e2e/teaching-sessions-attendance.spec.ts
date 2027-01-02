import { expect, test, type Page } from "@playwright/test";

const SESSION_ID = "01950000-0000-7000-8000-000000000001";
const GROUP_ID = "01950000-0000-7000-8000-000000000010";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const STUDENT_1_ID = "01950000-0000-7000-8000-000000000031";
const STUDENT_2_ID = "01950000-0000-7000-8000-000000000032";
const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";

async function mockAuthenticatedTeachingApi(
  page: Page,
  options: { roles?: string[]; permissions?: string[] } = {}
) {
  let timezone = "Africa/Cairo";
  let sessionStatus: "scheduled" | "live" | "completed" | "cancelled" = "scheduled";
  const attendanceStatuses: Record<string, "scheduled" | "present" | "absent" | "excused"> = {
    [STUDENT_1_ID]: "scheduled",
    [STUDENT_2_ID]: "scheduled",
  };
  const captured = {
    sessionsSlugHeader: null as string | null,
    lastTimezone: null as string | null,
    lastAttendanceBody: null as { status?: string } | null,
    startedCount: 0,
    completedCount: 0,
  };

  const localFor = (tz: string) =>
    tz === "America/New_York"
      ? { start: "2027-01-15T10:00:00-05:00", end: "2027-01-15T11:00:00-05:00" }
      : { start: "2027-01-15T17:00:00+02:00", end: "2027-01-15T18:00:00+02:00" };

  const buildSession = () => {
    const loc = localFor(timezone);
    return {
      id: SESSION_ID,
      academy_id: ACADEMY_ID,
      class_group_id: GROUP_ID,
      teacher_id: TEACHER_ID,
      starts_at: "2027-01-15T15:00:00Z",
      ends_at: "2027-01-15T16:00:00Z",
      starts_at_local: loc.start,
      ends_at_local: loc.end,
      timezone,
      status: sessionStatus,
      meeting_url: "https://zoom.us/j/123456",
    };
  };

  const buildDetail = () => ({
    ...buildSession(),
    attendance: [
      { student_id: STUDENT_1_ID, status: attendanceStatuses[STUDENT_1_ID] },
      { student_id: STUDENT_2_ID, status: attendanceStatuses[STUDENT_2_ID] },
    ],
  });

  await page.route("**/api/v1/academy/identity/me", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        user: {
          id: TEACHER_ID,
          email: "ahmed@alnoor.etkan.com",
          first_name: "أحمد",
          last_name: "سعيد",
          is_child: false,
          status: "active",
        },
        user_type: "tenant_user",
        roles: options.roles ?? ["teacher"],
        permissions: options.permissions ?? ["groups.view_own", "sessions.conduct", "sessions.attendance"],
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

  await page.route("**/api/v1/academy/current", async (route) => {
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

  await page.route("**/api/v1/academy/class-groups**", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        class_groups: [
          {
            id: GROUP_ID,
            academy_id: ACADEMY_ID,
            name: "حلقة الفجر (تلاوة)",
            subject_code: "quran",
            teacher_id: TEACHER_ID,
            max_students: 4,
            status: "active",
            created_at: "2027-01-01T09:00:00Z",
            updated_at: "2027-01-01T09:00:00Z",
          },
        ],
      }),
    });
  });

  await page.route("**/api/v1/academy/students", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        students: [
          {
            user_id: STUDENT_1_ID,
            first_name: "يوسف",
            last_name: "علي",
            is_child: true,
            status: "active",
            joined_at: "2027-01-01T09:00:00Z",
          },
          {
            user_id: STUDENT_2_ID,
            first_name: "سلمى",
            last_name: "حسن",
            is_child: true,
            status: "active",
            joined_at: "2027-01-01T09:00:00Z",
          },
        ],
      }),
    });
  });

  await page.route("**/api/v1/academy/teaching/timezone", async (route) => {
    const body = route.request().postDataJSON() as { timezone: string };
    timezone = body.timezone;
    captured.lastTimezone = timezone;
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ timezone }),
    });
  });

  await page.route(`**/api/v1/academy/teaching/sessions/${SESSION_ID}/start`, async (route) => {
    captured.startedCount += 1;
    sessionStatus = "live";
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(buildSession()),
    });
  });

  await page.route(`**/api/v1/academy/teaching/sessions/${SESSION_ID}/complete`, async (route) => {
    captured.completedCount += 1;
    sessionStatus = "completed";
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(buildSession()),
    });
  });

  await page.route(
    `**/api/v1/academy/teaching/sessions/${SESSION_ID}/attendance/**`,
    async (route) => {
      const url = route.request().url();
      const studentId = url.split("/").pop() ?? "";
      const body = route.request().postDataJSON() as {
        status: "scheduled" | "present" | "absent" | "excused";
      };
      captured.lastAttendanceBody = body;
      attendanceStatuses[studentId] = body.status;
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(buildDetail()),
      });
    }
  );

  await page.route(`**/api/v1/academy/teaching/sessions/${SESSION_ID}`, async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(buildDetail()),
    });
  });

  await page.route("**/api/v1/academy/teaching/sessions", async (route) => {
    if (route.request().method() === "POST") {
      await route.fulfill({
        status: 409,
        contentType: "application/json",
        body: JSON.stringify({
          error: "teacher already has a conflicting session in this time window",
        }),
      });
      return;
    }
    captured.sessionsSlugHeader = route.request().headers()["x-academy-slug"] ?? null;
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ sessions: [buildSession()] }),
    });
  });

  return captured;
}

test.describe("ClassGroups, Live Sessions & Per-Student Attendance (Ticket 05)", () => {
  test("shows sign-in gate in Arabic RTL on /teachers and /dashboard when unauthenticated", async ({ page }) => {
    await page.goto("/teachers");

    await expect(page.locator("[dir='rtl']").first()).toBeVisible();
    await expect(page.getByTestId("auth-required-card")).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "سجّل الدخول إلى بوابة المعلم" })
    ).toBeVisible();

    await page.goto("/dashboard?section=groups");
    await expect(page.locator("[dir='rtl']").first()).toBeVisible();
    await expect(page.getByTestId("auth-required-card")).toBeVisible();
  });

  test("wires live teaching API on /teachers: timezone DST switch, 409 overlap error, attendance independence, and start/complete lifecycle", async ({
    page,
  }) => {
    const captured = await mockAuthenticatedTeachingApi(page);

    await page.goto("http://alnoor.localhost:3100/teachers");

    await expect(page.getByTestId("live-sessions-panel")).toBeVisible();
    await expect(page.getByText("أحمد سعيد")).toBeVisible();
    await expect(page.getByTestId("active-session-local-time")).toHaveText(
      "2027-01-15T17:00:00+02:00"
    );
    expect(captured.sessionsSlugHeader).toBe("alnoor");

    // DST timezone switch to America/New_York updates local rendered time
    await page.getByTestId("teaching-timezone-select").selectOption("America/New_York");
    await expect(page.getByTestId("active-session-local-time")).toHaveText(
      "2027-01-15T10:00:00-05:00"
    );
    expect(captured.lastTimezone).toBe("America/New_York");

    // Mark Student 1 absent -> session stays scheduled
    await page.getByTestId(`attendance-${STUDENT_1_ID}-absent`).click();
    await expect(page.getByTestId("active-session-status")).toHaveText("مجدولة");
    expect(captured.lastAttendanceBody).toEqual({ status: "absent" });

    // Scheduling overlapping slot surfaces GiST 409 conflict clearly
    await page.getByTestId("teaching-schedule-toggle").click();
    await page.getByTestId("teaching-schedule-submit").click();
    await expect(page.getByTestId("teaching-error")).toContainText("409 Conflict");

    // Start -> Live -> Complete (locks attendance controls)
    await page.getByTestId("session-start-btn").click();
    await expect(page.getByTestId("active-session-status")).toHaveText("مباشر الآن");
    expect(captured.startedCount).toBe(1);

    await page.getByTestId("session-complete-btn").click();
    await expect(page.getByTestId("active-session-status")).toHaveText("مكتملة");
    expect(captured.completedCount).toBe(1);
    await expect(page.getByTestId(`attendance-${STUDENT_2_ID}-present`)).toBeDisabled();
  });

  test("renders live Sessions & attendance controls on /dashboard?section=groups when authenticated", async ({
    page,
  }) => {
    await mockAuthenticatedTeachingApi(page, {
      roles: ["owner"],
      permissions: ["roles.manage", "groups.manage", "sessions.conduct", "sessions.attendance"],
    });

    await page.goto("http://alnoor.localhost:3100/dashboard?section=groups");
    await expect(page.getByTestId("live-sessions-panel")).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "الحلقات والحصص المباشرة" })
    ).toBeVisible();
    await expect(page.getByText("يوسف علي")).toBeVisible();
    await expect(page.getByText("سلمى حسن")).toBeVisible();
  });
});
