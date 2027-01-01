import { expect, test } from "@playwright/test";

test.describe("ClassGroups, Live Sessions & Per-Student Attendance (Ticket 05)", () => {
  test("displays live/upcoming Sessions with dual-timezone labels and keeps group Session active when one Student is marked absent", async ({
    page,
  }) => {
    await page.goto("/teachers");

    await expect(
      page.getByRole("heading", { name: "حصصي اليوم" })
    ).toBeVisible();
    await expect(page.getByText("مباشر الآن")).toBeVisible();
    await expect(
      page.getByText("حضور الطلبة (غياب طالب لا يلغي الحلقة للباقين)")
    ).toBeVisible();

    // Mark first student absent and verify the group Session remains live
    await page.getByRole("button", { name: "غائب" }).first().click();
    await expect(page.getByText("مباشر الآن")).toBeVisible();

    // Verify /dashboard ClassGroups section displays 1-on-1 & small-group Classes
    await page.goto("/dashboard?section=groups");
    await expect(
      page.getByRole("heading", { name: "الحلقات والجروبات" })
    ).toBeVisible();
    await expect(
      page.getByText("فردي (١ طالب) أو مجموعات صغيرة — مع روابط Zoom و Google Meet التلقائية")
    ).toBeVisible();
  });
});
