// NFR-01。件数の多い「変更の確認」
import { expect, test } from "@playwright/test";

import { changeCounts, changePlaces, changeRows, changesOf, madePlace, openChanges } from "./changes-server";

const count = 12_000;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 40;

test("NFR-01。1 万件を超えても、見えている行だけを描き、端まで送れる", async ({ page }) => {
  const names = Array.from({ length: count }, (_, i) => `Use${i}`);
  await openChanges(page, changesOf(names.map((name, i) => madePlace(name, { line: i + 1 }))));

  await expect(changeCounts(page)).toContainText("影響する関数12,000");
  const scroller = page.locator(".changes-scroll");
  await scroller.evaluate((element) => element.scrollTo({ top: element.scrollHeight }));

  const last = changeRows(page).filter({ hasText: `Use${count - 1}` });
  await last.scrollIntoViewIfNeeded();
  await expect(last).toBeInViewport({ ratio: 1 });
  await expect(last).toHaveAttribute("aria-posinset", String(count));
  await expect(last).toHaveAttribute("aria-setsize", String(count));
  expect(await changeRows(page).count()).toBeLessThan(maxRendered);
});

// 描かない行へ送っても、フォーカスしていた行を消すと、キーボードで続きから動けない
test("送って見えなくなっても、フォーカスしている関数を残し、Tab で次の行へ移れる", async ({ page }) => {
  const names = Array.from({ length: count }, (_, i) => `Use${i}`);
  await openChanges(page, changesOf(names.map((name, i) => madePlace(name, { line: i + 1 }))));
  const links = changePlaces(page).getByRole("link");
  // 印を読み終えるまでは、箱を押せず、Tab で飛ばす
  await expect(changePlaces(page).getByRole("checkbox").first()).toBeEnabled();
  await links.first().focus();

  await page.locator(".changes-scroll").evaluate((element) => element.scrollTo({ top: element.scrollHeight }));
  await expect(changeRows(page).filter({ hasText: `Use${count - 1}` })).toBeVisible();

  await expect(links.filter({ hasText: /^Use0$/u })).toBeFocused();
  // 次の行の印、名前の順に移る
  await page.keyboard.press("Tab");
  await expect(
    changePlaces(page)
      .getByRole("checkbox", { name: /^Use1\d+ を確認した$/u })
      .and(page.locator(":focus")),
  ).toHaveCount(1);
  await page.keyboard.press("Tab");
  await expect(links.filter({ hasText: /^Use1\d+$/u }).and(page.locator(":focus"))).toHaveCount(1);
});
