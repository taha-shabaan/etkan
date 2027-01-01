import { expect, test } from "@playwright/test";

const ACADEMY_ID = "01950000-0000-7000-8000-000000000099";
const GUARDIAN_ID = "01950000-0000-7000-8000-000000000040";
const TEACHER_ID = "01950000-0000-7000-8000-000000000020";
const CONV_CHILD_DM = "01950000-0000-7000-8000-000000000101";
const CONV_OWN_DM = "01950000-0000-7000-8000-000000000102";

test.describe("Child-Safe Real-Time Chat & Guardian Auto-Visibility (Ticket 09)", () => {
  test("displays Guardian read-only observer banner on Child DM and allows sending text on own DM", async ({
    page,
  }) => {
    const messagesByConv: Record<string, Array<Record<string, unknown>>> = {
      [CONV_CHILD_DM]: [
        {
          id: "01950000-0000-7000-8000-000000000201",
          conversation_id: CONV_CHILD_DM,
          sender_id: TEACHER_ID,
          message_type: "voice_note",
          body: "ملاحظة تجويد لسورة الملك",
          attachment_url: "https://cdn.etkan.com/voice/1.webm",
          duration_seconds: 18,
          created_at: "2027-03-01T10:00:00Z",
        },
      ],
      [CONV_OWN_DM]: [],
    };

    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: GUARDIAN_ID,
            email: "guardian@alnoor.etkan.com",
            first_name: "أبو",
            last_name: "يوسف",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: ["guardian"],
          permissions: ["chat.own"],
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

    await page.route("**/api/v1/academy/communication/conversations**", async (route) => {
      const url = route.request().url();
      if (url.includes("/messages")) {
        const convId = url.includes(CONV_CHILD_DM) ? CONV_CHILD_DM : CONV_OWN_DM;
        if (route.request().method() === "POST") {
          const body = route.request().postDataJSON() as { body: string };
          const msg = {
            id: "01950000-0000-7000-8000-000000000202",
            conversation_id: convId,
            sender_id: GUARDIAN_ID,
            message_type: "text",
            body: body.body,
            created_at: "2027-03-01T10:05:00Z",
          };
          messagesByConv[convId].push(msg);
          await route.fulfill({
            status: 201,
            contentType: "application/json",
            body: JSON.stringify(msg),
          });
          return;
        }
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ messages: messagesByConv[convId] }),
        });
        return;
      }

      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          conversations: [
            {
              id: CONV_CHILD_DM,
              academy_id: ACADEMY_ID,
              kind: "direct",
              title: "محادثة المعلم مع يوسف (طفلك)",
              created_by: TEACHER_ID,
              created_at: "2027-03-01T09:00:00Z",
              updated_at: "2027-03-01T10:00:00Z",
              read_only: true,
            },
            {
              id: CONV_OWN_DM,
              academy_id: ACADEMY_ID,
              kind: "direct",
              title: "محادثتي مع المعلم أحمد",
              created_by: GUARDIAN_ID,
              created_at: "2027-03-01T09:00:00Z",
              updated_at: "2027-03-01T09:30:00Z",
              read_only: false,
            },
          ],
        }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/chat");

    await expect(page.getByTestId("live-chat-panel")).toBeVisible();
    await expect(page.getByTestId("chat-readonly-banner")).toBeVisible();
    await expect(page.getByText("تسجيل صوتي (18 ث)")).toBeVisible();
    await expect(page.getByTestId("chat-composer-form")).toHaveCount(0);

    // Switch to guardian's own DM -> composer is enabled and sends message
    await page.getByTestId(`chat-conv-${CONV_OWN_DM}`).click();
    await expect(page.getByTestId("chat-composer-form")).toBeVisible();
    await page.getByTestId("chat-composer-input").fill("جزاك الله خيراً يا أستاذ");
    await page.getByTestId("chat-send-btn").click();
    await expect(page.getByText("جزاك الله خيراً يا أستاذ")).toBeVisible();
  });

  test("supports Academy Owner moderation toggle and announcement creation", async ({
    page,
  }) => {
    const OWNER_ID = "01950000-0000-7000-8000-000000000010";
    const MOD_CONV = "01950000-0000-7000-8000-000000000301";
    const ANN_CONV = "01950000-0000-7000-8000-000000000302";
    const seenScopes: string[] = [];

    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: OWNER_ID,
            email: "owner@alnoor.etkan.com",
            first_name: "أحمد",
            last_name: "المدير",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: ["owner"],
          permissions: ["chat.own", "chat.moderate_all"],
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

    await page.route("**/api/v1/academy/communication/conversations**", async (route) => {
      const reqUrl = route.request().url();
      if (reqUrl.includes("/announcements") && route.request().method() === "POST") {
        const body = route.request().postDataJSON() as { title: string };
        await route.fulfill({
          status: 201,
          contentType: "application/json",
          body: JSON.stringify({
            id: ANN_CONV,
            academy_id: ACADEMY_ID,
            kind: "announcement",
            title: body.title,
            created_by: OWNER_ID,
            created_at: "2027-03-01T11:00:00Z",
            updated_at: "2027-03-01T11:00:00Z",
            read_only: false,
          }),
        });
        return;
      }
      if (reqUrl.includes("/messages")) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ messages: [] }),
        });
        return;
      }
      const isAll = reqUrl.includes("scope=all");
      seenScopes.push(isAll ? "all" : "own");
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          conversations: isAll
            ? [
                {
                  id: MOD_CONV,
                  academy_id: ACADEMY_ID,
                  kind: "direct",
                  title: "محادثة المعلم والطالب",
                  created_by: TEACHER_ID,
                  created_at: "2027-03-01T09:00:00Z",
                  updated_at: "2027-03-01T10:00:00Z",
                  read_only: true,
                },
              ]
            : [],
        }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/chat");
    await page.getByTestId("chat-moderate-toggle").click();
    await expect(page.getByTestId("chat-readonly-banner")).toContainText("وضع الإشراف على الأكاديمية");
    expect(seenScopes).toContain("all");

    await page.getByTestId("chat-new-announcement").click();
    await page.getByPlaceholder("عنوان الإعلان (مثال: جدول شهر رمضان)").fill("جدول رمضان");
    await page.getByRole("button", { name: "إنشاء" }).click();
    await expect(page.getByTestId("chat-notice")).toContainText("تم إنشاء قناة الإعلان بنجاح");
  });

  test("inherits LTR direction, blocks unsafe attachment URLs, shows announcement read-only banner, and surfaces 403 send errors", async ({
    page,
  }) => {
    const STUDENT_ID = "01950000-0000-7000-8000-000000000055";
    const ANN_ID = "01950000-0000-7000-8000-000000000401";
    const DM_ID = "01950000-0000-7000-8000-000000000402";

    await page.route("**/api/v1/academy/identity/me", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          user: {
            id: STUDENT_ID,
            email: "student@alnoor.etkan.com",
            first_name: "Omar",
            last_name: "Ali",
            is_child: false,
            status: "active",
          },
          user_type: "tenant_user",
          roles: ["student"],
          permissions: ["chat.own"],
          academy: {
            id: ACADEMY_ID,
            name: "Al Noor Academy",
            slug: "alnoor",
            subdomain: "alnoor.etkan.com",
            plan: "starter",
            status: "active",
            default_locale: "en",
            direction: "ltr",
          },
        }),
      });
    });

    await page.route("**/api/v1/academy/communication/conversations**", async (route) => {
      const reqUrl = route.request().url();
      if (reqUrl.includes(`${ANN_ID}/messages`)) {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            messages: [
              {
                id: "01950000-0000-7000-8000-000000000501",
                conversation_id: ANN_ID,
                sender_id: TEACHER_ID,
                message_type: "file",
                body: "Unsafe link check",
                attachment_url: "javascript:alert(1)",
                created_at: "2027-03-01T10:00:00Z",
              },
            ],
          }),
        });
        return;
      }
      if (reqUrl.includes(`${DM_ID}/messages`)) {
        if (route.request().method() === "POST") {
          await route.fulfill({
            status: 403,
            contentType: "application/json",
            body: JSON.stringify({ error: "forbidden: direct student-to-student messages are disabled for child safety" }),
          });
          return;
        }
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({ messages: [] }),
        });
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          conversations: [
            {
              id: ANN_ID,
              academy_id: ACADEMY_ID,
              kind: "announcement",
              title: "Ramadan Schedule",
              created_by: TEACHER_ID,
              created_at: "2027-03-01T09:00:00Z",
              updated_at: "2027-03-01T10:00:00Z",
              read_only: true,
            },
            {
              id: DM_ID,
              academy_id: ACADEMY_ID,
              kind: "direct",
              title: "Teacher DM",
              created_by: TEACHER_ID,
              created_at: "2027-03-01T09:00:00Z",
              updated_at: "2027-03-01T09:30:00Z",
              read_only: false,
            },
          ],
        }),
      });
    });

    await page.goto("http://alnoor.localhost:3100/chat");
    await expect(page.locator('div[dir="ltr"]').filter({ has: page.getByTestId("live-chat-panel") })).toBeVisible();
    await expect(page.getByTestId("chat-readonly-banner")).toContainText("قناة إعلانات أحادية الاتجاه");
    await expect(page.getByText("Unsafe link check")).toBeVisible();
    await expect(page.locator('a[href^="javascript:"]')).toHaveCount(0);
    await expect(page.getByTestId("chat-composer-form")).toHaveCount(0);

    await page.getByTestId(`chat-conv-${DM_ID}`).click();
    await page.getByTestId("chat-composer-input").fill("blocked message");
    await page.getByTestId("chat-send-btn").click();
    await expect(page.getByTestId("chat-error")).toContainText("child safety");
  });
});
