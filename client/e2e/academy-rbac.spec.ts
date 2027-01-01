import { expect, test } from "@playwright/test";

test.describe("Academy RBAC Matrix & Multi-Role Assignment (Ticket 02)", () => {
  test("creates a Custom Role, updates permission matrix, and assigns multiple Roles to a member", async ({
    page,
  }) => {
    await page.goto("/dashboard?section=roles");

    await expect(
      page.getByRole("heading", { name: "الأدوار والصلاحيات (RBAC)" })
    ).toBeVisible();

    // Create a Custom Role from the permission catalog
    await page.getByTestId("rbac-new-role-btn").click();
    await page.getByTestId("rbac-new-role-name").fill("مشرف حفظ");
    await page.getByTestId("rbac-save-custom-role").click();

    await expect(
      page.getByRole("heading", { name: "مشرف حفظ" })
    ).toBeVisible();

    // Switch to Members tab and verify multi-role assignment updates effective permissions
    await page.getByTestId("rbac-tab-members").click();
    const firstMemberCard = page.locator("div.rounded-xl.border").first();
    await expect(firstMemberCard).toBeVisible();
    const customRoleChip = firstMemberCard.getByRole("button", {
      name: "مشرف حفظ",
    });
    await expect(customRoleChip).toBeVisible();
    await customRoleChip.click();
    await expect(
      page.getByText("إجمالي الصلاحيات الفعلية:").first()
    ).toBeVisible();
  });
});
