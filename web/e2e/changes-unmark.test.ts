// DIF-11。確認した後に中身が変わった関数の印を外す（#92）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { viewButton } from "./changes-map-helpers";
import { answerChanges, answerMarks, changePlaces, changesHash, sampleChanges, sampleRows } from "./changes-server";

const calcTotal = "shop-api/internal/order.CalcTotal";

function check(page: Page, name: string) {
  return changePlaces(page).getByRole("checkbox", { name: `${name} を確認した`, exact: true });
}

function box(page: Page, name: string) {
  return page
    .locator("a.changes-box")
    .filter({ has: page.locator(".map-name", { hasText: new RegExp(`^${name}$`, "u") }) });
}

// CalcTotal の中身か、CalcTotal から届く関数の中身が変わった後の答え
function editedCalcTotal() {
  const places = structuredClone(sampleChanges.places ?? []);
  const edited = places.find(({ fullName }) => fullName === calcTotal);
  if (edited) {
    edited.digest = "edited";
  }
  return { ...sampleChanges, places };
}

test("確認した後に中身が変わった関数の印は外れ、変わらない関数の印は残る", async ({ page }) => {
  let changes = sampleChanges;
  await answerChanges(page, () => changes);
  const marks = await answerMarks(page);
  const progress = changePlaces(page).locator(".place-count");
  await page.goto(changesHash);
  await check(page, "CalcTotal").check();
  await check(page, "Quote").check();
  await expect(progress).toContainText(`確認した 2 / ${sampleRows} 件`);
  await expect.poll(() => [...(marks.saved.get("feature/bulk-discount")?.keys() ?? [])]).toContain(calcTotal);

  changes = editedCalcTotal();
  await page.reload();
  await expect(check(page, "Quote")).toBeChecked();
  await expect(check(page, "CalcTotal")).not.toBeChecked();
  await expect(progress).toContainText(`確認した 1 / ${sampleRows} 件`);
  await viewButton(page, "図").click();
  await expect(box(page, "CalcTotal")).not.toContainText("確認した");
  await expect(box(page, "Quote")).toContainText("確認した");

  // 付け直すと、今の中身で確認したことになる
  await viewButton(page, "一覧").click();
  await check(page, "CalcTotal").check();
  await expect.poll(() => marks.saved.get("feature/bulk-discount")?.get(calcTotal)).toBe("edited");
  await page.reload();
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(progress).toContainText(`確認した 2 / ${sampleRows} 件`);
});
