import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const CHILD_ID = "01950000-0000-7000-8000-000000000050";

test.describe("Gamification Layer & 3 Mini-Game Templates (Ticket 08)", () => {
  test("Teacher assigns a challenge in /teachers, Child Profile completes it in /student, and toggles Leaderboard pseudonym privacy", async ({
    page,
  }) => {
    const challenges: Array<Record<string, unknown>> = [];
    const profile = {
      academy_id: ACADEMY_ID,
      student_id: CHILD_ID,
      total_xp: 0,
      level: 1,
      current_streak: 0,
      longest_streak: 0,
      leaderboard_opt_in: true,
      display_mode: "real_name" as "real_name" | "pseudonym",
      pseudonym: "نجم إتقان",
      badges: [] as Array<{ code: string; earned_at: string }>,
    };

    await page.route("**/api/v1/academy/teaching/sessions**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ sessions: [] }) });
    });
    await page.route("**/api/v1/academy/class-groups**", async (route) => {
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ class_groups: [] }) });
    });
    await page.route("**/api/v1/academy/students**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          students: [
            {
              user_id: CHILD_ID,
              first_name: "يوسف",
              last_name: "علي",
              is_child: true,
              status: "active",
              joined_at: "2027-03-01T00:00:00Z",
            },
          ],
        }),
      });
    });

    await page.route("**/api/v1/academy/gamification/**", async (route) => {
      const url = route.request().url();
      const method = route.request().method();

      if (url.includes("/challenges") && method === "POST" && !url.includes("/complete")) {
        const body = route.request().postDataJSON() as Record<string, unknown>;
        const created = {
          id: "01950000-0000-7000-8000-000000000801",
          academy_id: ACADEMY_ID,
          created_by: TEACHER_ID,
          status: "active",
          created_at: "2027-05-01T10:00:00Z",
          ...body,
        };
        challenges.push(created);
        await route.fulfill({ status: 201, contentType: "application/json", body: JSON.stringify(created) });
        return;
      }

      if (url.includes("/challenges") && url.includes("/complete")) {
        profile.total_xp = 60;
        profile.level = 1;
        profile.current_streak = 1;
        profile.badges = [{ code: "first_challenge", earned_at: "2027-05-01T10:05:00Z" }];
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ already_awarded: false, xp_awarded: 60, profile }),
        });
        return;
      }

      if (url.includes("/challenges")) {
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ challenges }) });
        return;
      }

      if (url.includes("/profile/privacy") && method === "PATCH") {
        const body = route.request().postDataJSON() as { display_mode: "real_name" | "pseudonym"; pseudonym?: string };
        profile.display_mode = body.display_mode;
        if (body.pseudonym) profile.pseudonym = body.pseudonym;
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(profile) });
        return;
      }

      if (url.includes("/profile")) {
        await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(profile) });
        return;
      }

      if (url.includes("/leaderboard")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            leaderboard: [
              {
                student_id: CHILD_ID,
                display_name: profile.display_mode === "pseudonym" ? profile.pseudonym : "يوسف علي",
                display_mode: profile.display_mode,
                total_xp: profile.total_xp,
                level: profile.level,
                current_streak: profile.current_streak,
                rank: 1,
              },
            ],
          }),
        });
        return;
      }

      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({}) });
    });

    // 1. Teacher assigns a challenge in /teachers
    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: TEACHER_ID,
            email: "teacher@alnoor.etkan.com",
            first_name: "أحمد",
            last_name: "المعلم",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: ["teacher"],
          permissions: ["games.assign", "sessions.conduct", "students.view_own"],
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
    await page.getByRole("button", { name: "تحديات الألعاب" }).click();
    await expect(page.getByTestId("challenge-assigner-card")).toBeVisible();
    await page.getByTestId("challenge-title-input").fill("ترتيب آيات الملك");
    await page.getByTestId("challenge-assign-btn").click();
    await expect(page.getByTestId("challenge-notice")).toContainText("ترتيب آيات الملك");

    // 2. Child Profile plays and completes the challenge in /student + switches Leaderboard to pseudonym
    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: CHILD_ID,
            username: "youssef_1",
            first_name: "يوسف",
            last_name: "علي",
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
    await page.getByRole("button", { name: "الألعاب التعليمية" }).click();
    await expect(page.getByTestId("live-gamification-panel")).toBeVisible();
    await page.getByTestId("challenge-complete-01950000-0000-7000-8000-000000000801").click();
    await expect(page.getByTestId("gamification-xp")).toHaveText("60");
    await expect(page.getByTestId("gamification-notice")).toContainText("+60 XP");

    await page.getByTestId("leaderboard-pseudonym-input").fill("فارس القرآن");
    await page.getByTestId("leaderboard-mode-pseudonym").click();
    await expect(page.getByTestId("leaderboard-list")).toContainText("فارس القرآن");
  });

  test("shows idempotent replay notice when replaying an already-completed challenge", async ({
    page,
  }) => {
    const CH_ID = "01950000-0000-7000-8000-000000000802";
    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: CHILD_ID,
            username: "youssef_1",
            first_name: "يوسف",
            last_name: "علي",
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

    await page.route("**/api/v1/academy/gamification/**", async (route) => {
      const url = route.request().url();
      if (url.includes("/complete")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            already_awarded: true,
            xp_awarded: 0,
            profile: {
              academy_id: ACADEMY_ID,
              student_id: CHILD_ID,
              total_xp: 60,
              level: 1,
              current_streak: 1,
              longest_streak: 1,
              leaderboard_opt_in: true,
              display_mode: "pseudonym",
              pseudonym: "فارس القرآن",
              badges: [{ code: "first_challenge", earned_at: "2027-05-01T10:05:00Z" }],
            },
          }),
        });
        return;
      }
      if (url.includes("/challenges")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            challenges: [
              {
                id: CH_ID,
                academy_id: ACADEMY_ID,
                subject_code: "arabic",
                template: "match",
                title: "مطابقة المفردات",
                content_payload: { pairs: [] },
                xp_reward: 50,
                is_practice: false,
                created_by: TEACHER_ID,
                status: "active",
                created_at: "2027-05-01T10:00:00Z",
              },
            ],
          }),
        });
        return;
      }
      if (url.includes("/profile")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            academy_id: ACADEMY_ID,
            student_id: CHILD_ID,
            total_xp: 60,
            level: 1,
            current_streak: 1,
            longest_streak: 1,
            leaderboard_opt_in: true,
            display_mode: "pseudonym",
            pseudonym: "فارس القرآن",
            badges: [{ code: "first_challenge", earned_at: "2027-05-01T10:05:00Z" }],
          }),
        });
        return;
      }
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ leaderboard: [] }) });
    });

    await page.goto("http://alnoor.localhost:3100/student");
    await page.getByRole("button", { name: "الألعاب التعليمية" }).click();
    await page.getByTestId(`challenge-complete-${CH_ID}`).click();
    await expect(page.getByTestId("gamification-notice")).toContainText("لا تُحتسب النقاط مرتين");
    await expect(page.getByTestId("gamification-xp")).toHaveText("60");
  });
});
