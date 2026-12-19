// NAV-05。続けて写したときに、最後に押した結果だけを知らせること
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { openSampleTree } from "./function-tree-helpers";
import { placeList } from "./place-list-helpers";

type Settle = (ok: boolean) => void;
type Held = typeof globalThis & { settles: Settle[] };

function copyButton(page: Page) {
  return placeList(page).getByRole("button", { name: "一覧を写す", exact: true });
}

function toast(page: Page) {
  return page.getByRole("status").filter({ hasText: "写しました" });
}

function failure(page: Page) {
  return placeList(page).getByRole("alert");
}

// 書き込みを、settle で決めるまで終わらせない
async function holdWrites(page: Page) {
  await page.addInitScript(() => {
    const settles: Settle[] = [];
    (globalThis as Held).settles = settles;
    navigator.clipboard.writeText = async () => {
      await new Promise<void>((resolve, reject) => {
        settles.push((ok) => (ok ? resolve() : reject(new DOMException("denied", "NotAllowedError"))));
      });
    };
  });
}

// 結果が画面に出るまで待つ
async function settle(page: Page, index: number, ok: boolean) {
  await page.evaluate(
    async ([at, succeeds]) => {
      (globalThis as Held).settles[at]?.(succeeds);
      await new Promise((resolve) => {
        requestAnimationFrame(() => requestAnimationFrame(resolve));
      });
    },
    [index, ok] as const,
  );
}

test("NAV-05。写した後にもう一度押して写せなければ、前の通知を残さない", async ({ page }) => {
  await holdWrites(page);
  await openSampleTree(page);
  await copyButton(page).click();
  await settle(page, 0, true);
  await expect(toast(page)).toBeVisible();

  await copyButton(page).click();
  await settle(page, 1, false);

  await expect(failure(page)).toBeVisible();
  expect(await toast(page).count()).toBe(0);
});

for (const { first, last, name } of [
  { first: false, last: true, name: "失敗、成功" },
  { first: true, last: false, name: "成功、失敗" },
  { first: false, last: false, name: "どちらも失敗" },
]) {
  test(`NAV-05。先に押した分が遅れて終わっても、最後に押した結果だけを知らせる（${name}）`, async ({ page }) => {
    await holdWrites(page);
    await openSampleTree(page);
    await copyButton(page).click();
    await copyButton(page).click();

    await settle(page, 1, last);
    await settle(page, 0, first);

    expect(await toast(page).count()).toBe(last ? 1 : 0);
    expect(await failure(page).count()).toBe(last ? 0 : 1);
  });
}
