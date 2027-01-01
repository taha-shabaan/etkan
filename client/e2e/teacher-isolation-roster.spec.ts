import { expect, test } from "@playwright/test";

test.describe("Teacher Isolation, Roster Oversight & Reassignment UI (Ticket 04)", () => {
  test("renders Academy Teacher roster in Arabic RTL and toggles strict isolation vs oversight by Role", async ({
    page,
  }) => {
    await page.goto("/dashboard?section=teachers");

    await expect(
      page.getByRole("heading", { name: "المدرسين وفريق الأكاديمية" })
    ).toBeVisible();
    await expect(
      page.getByText("لكل مدرس طلابه وحلقاته المعزولة، مع ربط حسابه الخاص بـ Zoom أو Google Meet")
    ).toBeVisible();
    await expect(
      page.getByRole("button", { name: "إضافة مدرس" })
    ).toBeVisible();

    // Navigate to Teacher Portal and verify default Teacher strict isolation
    await page.goto("/teachers");
    await expect(
      page.getByText("حلقاتك وطلبتك فقط (عزل كامل بين المدرسين)")
    ).toBeVisible();

    const memberSwitcher = page.getByTitle("بدّل العضو لتجربة صلاحيات الأدوار");
    await expect(memberSwitcher).toBeVisible();

    // Switch to Academy Owner + Teacher (holds groups.view_all) -> isolation expands
    await memberSwitcher.selectOption("mem_ahmad");
    await expect(
      page.getByText("كل حلقات الأكاديمية (بفضل دور إضافي)")
    ).toBeVisible();

    // Switch back to plain Teacher -> strict teacher-to-teacher isolation restored
    await memberSwitcher.selectOption("mem_salma");
    await expect(
      page.getByText("حلقاتك وطلبتك فقط (عزل كامل بين المدرسين)")
    ).toBeVisible();
  });
});
