import { expect, test } from "@playwright/test";

test("画面を開くと、名前と版が出る", async ({ page }) => {
  await page.goto("/#/graph");

  await expect(page.getByRole("heading", { name: "atlas" })).toBeVisible();
  await expect(page.getByText("devel", { exact: true })).toBeVisible();
});
