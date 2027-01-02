import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const GROUP_ID = "01950000-0000-7000-8000-000000000010";

test.describe("Per-Teacher Zoom & Google Meet OAuth + Manual Fallback (Ticket 06)", () => {
  test("displays live Zoom/Meet status in sidebar, disconnects, surfaces 502 error, and falls back to manual link", async ({
    page,
  }) => {
    let zoomConnected = true;
    let attempt = 0;
    const captured: {
      lastScheduleBody: Record<string, unknown> | null;
      createdSession: Record<string, unknown> | null;
    } = {
      lastScheduleBody: null,
      createdSession: null,
    };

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
          roles: ["teacher"],
          permissions: ["groups.view_own", "sessions.conduct", "sessions.attendance"],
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

    await page.route("**/api/v1/academy/teaching/integrations/meetings", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          connections: [
            {
              provider: "zoom",
              configured: true,
              connected: zoomConnected,
              account_email: zoomConnected ? "ahmed@zoom.example" : undefined,
            },
            {
              provider: "google_meet",
              configured: true,
              connected: false,
            },
          ],
        }),
      });
    });

    await page.route("**/api/v1/academy/teaching/integrations/meetings/zoom", async (route) => {
      if (route.request().method() === "DELETE") {
        zoomConnected = false;
        await route.fulfill({ status: 204 });
      }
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
              name: "حلقة الإتقان",
              subject_code: "quran",
              teacher_id: TEACHER_ID,
              max_students: 3,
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
        body: JSON.stringify({ students: [] }),
      });
    });

    await page.route("**/api/v1/academy/teaching/sessions/*", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          id: "01950000-0000-7000-8000-000000000055",
          academy_id: ACADEMY_ID,
          class_group_id: GROUP_ID,
          teacher_id: TEACHER_ID,
          starts_at: "2027-01-21T15:00:00Z",
          ends_at: "2027-01-21T16:00:00Z",
          starts_at_local: "2027-01-21T17:00:00+02:00",
          ends_at_local: "2027-01-21T18:00:00+02:00",
          timezone: "Africa/Cairo",
          status: "scheduled",
          meeting_url: "https://meet.jit.si/etkan-manual",
          meeting_provider: "manual",
          attendance: [],
        }),
      });
    });

    await page.route("**/api/v1/academy/teaching/sessions", async (route) => {
      if (route.request().method() === "GET") {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            sessions: captured.createdSession ? [captured.createdSession] : [],
          }),
        });
        return;
      }
      attempt += 1;
      captured.lastScheduleBody = route.request().postDataJSON() as Record<string, unknown>;
      if (attempt === 1) {
        await route.fulfill({
          status: 502,
          contentType: "application/json",
          body: JSON.stringify({ error: "failed to communicate with meeting provider" }),
        });
        return;
      }
      captured.createdSession = {
        id: "01950000-0000-7000-8000-000000000055",
        academy_id: ACADEMY_ID,
        class_group_id: GROUP_ID,
        teacher_id: TEACHER_ID,
        starts_at: "2027-01-21T15:00:00Z",
        ends_at: "2027-01-21T16:00:00Z",
        starts_at_local: "2027-01-21T17:00:00+02:00",
        ends_at_local: "2027-01-21T18:00:00+02:00",
        timezone: "Africa/Cairo",
        status: "scheduled",
        meeting_url: captured.lastScheduleBody.meeting_url,
        meeting_provider: "manual",
      };
      await route.fulfill({
        status: 201,
        contentType: "application/json",
        body: JSON.stringify({
          ...captured.createdSession,
          attendance: [],
        }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/teachers?meeting_connected=zoom");

    await expect(page.getByTestId("meeting-oauth-banner")).toContainText("Zoom");
    await expect(page.getByTestId("meeting-connections-card")).toBeVisible();
    await expect(page.getByText("ahmed@zoom.example")).toBeVisible();
    await expect(page.getByTestId("meeting-connect-google_meet")).toBeVisible();

    // First schedule attempt hits 502 provider failure -> guides teacher to manual fallback
    await page.getByTestId("teaching-schedule-toggle").click();
    await page.getByTestId("teaching-schedule-submit").click();
    await expect(page.getByTestId("teaching-error")).toContainText("رابط يدوي");

    // Manual fallback succeeds with meeting_url preserved
    await page.getByTestId("teaching-meeting-url").fill("https://meet.jit.si/etkan-manual");
    await page.getByTestId("teaching-schedule-submit").click();
    await expect(page.getByTestId("active-session-detail")).toBeVisible();
    expect(captured.lastScheduleBody?.meeting_url).toBe("https://meet.jit.si/etkan-manual");

    // Disconnect Zoom updates sidebar immediately
    await page.getByTestId("meeting-disconnect-zoom").click();
    await expect(page.getByTestId("meeting-connect-zoom")).toBeVisible();
  });
});
