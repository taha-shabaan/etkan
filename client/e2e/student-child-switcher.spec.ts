import { expect, test } from "@playwright/test";

test.describe("Guardian Profile Switcher & Email-Less Child Profiles (Ticket 03)", () => {
  test("switches between Child Profiles linked to a Guardian and adult Student profiles", async ({
    page,
  }) => {
    await page.goto("/student");

    const activeName = page.getByTestId("student-active-name");
    const switcher = page.getByTestId("student-profile-switcher");
    await expect(activeName).toBeVisible();
    await expect(switcher).toBeVisible();

    const currentVal = await switcher.inputValue();
    const options = switcher.locator("option");
    const count = await options.count();
    expect(count).toBeGreaterThanOrEqual(2);

    let otherVal: string | null = null;
    for (let i = 0; i < count; i++) {
      const val = await options.nth(i).getAttribute("value");
      if (val && val !== currentVal) {
        otherVal = val;
        break;
      }
    }
    expect(otherVal).toBeTruthy();

    const initialName = (await activeName.textContent()) ?? "";
    await switcher.selectOption(otherVal!);
    await expect(activeName).not.toHaveText(initialName);

    // Switch back to the original Child Profile and confirm Guardian attribution badge is visible
    await switcher.selectOption(currentVal);
    await expect(activeName).toHaveText(initialName);
    await expect(page.getByTestId("student-guardian-badge")).toBeVisible();
  });
});
