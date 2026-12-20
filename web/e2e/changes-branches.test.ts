// DIF-01、DIF-14。「変更の確認」のブランチのメニュー
import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import {
  answerBranches,
  answerChanges,
  branchButton,
  changePlaces,
  changeRows,
  changesHash,
  changesAnalyzing,
  changesIn,
  changesOf,
  madePlace,
  openChanges,
  sampleBranches,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { hashParams } from "./file-map-helpers";
import { textProblemsIn } from "./overlaps";

const serverError = 500;
const manyBranches = 1000;
const shownAtOnce = 6;
// 「作業中の変更」と「比べる先」
const fixedItems = 2;
const other = "fix/quote-rounding";
const otherChanges = changesOf([madePlace("OfOther")], { branch: other, current: false, commits: 1 });

function items(page: Page) {
  return page.getByRole("menuitem");
}

async function choose(page: Page, name: string) {
  await branchButton(page).click();
  await items(page).filter({ hasText: name }).first().click();
}

async function chooseBase(page: Page, name: string) {
  await branchButton(page).click();
  await items(page).filter({ hasText: "比べる先:" }).click();
  await page.getByRole("menu", { name: "比べる先のブランチ" }).getByRole("menuitem").filter({ hasText: name }).click();
}

test("画面案のとおり、ブランチごとにコミットの数と最後の日付を出し、選んでいるものを示す", async ({ page }) => {
  await openChanges(page);
  await branchButton(page).click();

  await expect(items(page)).toHaveText([
    "作業中の変更まだコミットしていない 2ファイル",
    "feature/bulk-discount3件のコミット · 12月7日(月)",
    "fix/quote-rounding1件のコミット · 12月4日(金)",
    "main0件のコミット",
    "比べる先: main押すと、比べる先のブランチを選べます",
  ]);
  await expect(items(page).and(page.locator('[aria-current="true"]'))).toContainText("feature/bulk-discount");
  await expect(items(page).first()).toBeFocused();
  await expect(page.getByRole("searchbox", { name: "ブランチを絞り込む" })).toHaveCount(0);
});

test("ブランチと比べる先を選ぶと、URL と結果が変わり、戻る、開き直しで同じ結果に戻る", async ({ page }) => {
  const asked = await answerChanges(page, (_, { branch, base }) =>
    branch === other ? { ...otherChanges, base: base || "main" } : sampleChanges,
  );
  const bases = await answerBranches(page);
  await page.goto(changesHash);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  // 開いただけでは、URL に入れない
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });

  await choose(page, other);
  await expect(changeRows(page)).toHaveCount(1);
  await expect(branchButton(page)).toHaveText(`${other} → main`);
  await expect(branchButton(page)).toBeFocused();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", branch: other });

  await chooseBase(page, "feature/bulk-discount");
  await expect(branchButton(page)).toHaveText(`${other} → feature/bulk-discount`);
  await expect(branchButton(page)).toBeFocused();
  await expect(changeRows(page)).toHaveCount(1);
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", branch: other, base: "feature/bulk-discount" });
  expect(asked.at(-1)).toBe(`GET 3 ${other} → feature/bulk-discount`);

  // 数は、選んだ比べる先と比べて数え直す
  await branchButton(page).click();
  await expect(items(page).first()).toBeVisible();
  expect(bases.at(-1)).toBe("feature/bulk-discount");

  await page.reload();
  await expect(branchButton(page)).toHaveText(`${other} → feature/bulk-discount`);
  await expect(changeRows(page)).toHaveCount(1);
  await page.goBack();
  await expect(branchButton(page)).toHaveText(`${other} → main`);
  await page.goBack();
  await expect(branchButton(page)).toHaveText("feature/bulk-discount → main");
  await expect(changeRows(page)).toHaveCount(sampleRows);
});

test("もう出ているブランチを選んでも、履歴に積まず、読み直さない", async ({ page }) => {
  const asked = await openChanges(page);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  await choose(page, "feature/bulk-discount");

  await expect(items(page)).toHaveCount(0);
  await expect(branchButton(page)).toBeFocused();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });
  expect(asked).toStrictEqual(["GET 3"]);
});

test("どんな名前のブランチも、名前のとおりに頼み、開き直しても同じになる", async ({ page }) => {
  const name = "-a#b&base=x/日本語+50%25 'q'";
  const asked = await answerChanges(page, (_, { branch }) => ({ ...sampleChanges, branch: branch || "main" }));
  await answerBranches(page, { ...sampleBranches, branches: [{ name, commits: 1, last: "2026-12-04T12:00:00Z" }] });
  await page.goto(changesHash);

  await choose(page, name);
  await expect(branchButton(page)).toHaveText(`${name} → main`);
  await page.reload();
  await expect(branchButton(page)).toHaveText(`${name} → main`);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  expect(asked.slice(1)).toStrictEqual([`GET 3 ${name} → `, `GET 3 ${name} → `]);
});

test("前のブランチの答えが後から届いても、選んでいるブランチの結果を出す", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const held: Route[] = [];
  await page.route(/changes\?.*branch=fix/u, (route) => {
    held.push(route);
  });
  await page.goto(changesHash);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  await choose(page, other);
  // 答えを待つ間は、前のブランチの結果を出さない
  await expect(branchButton(page)).toHaveText(other);
  await expect(changeRows(page)).toHaveCount(0);
  await expect(page.locator(".changes-commits")).toHaveCount(0);
  await page.goBack();
  await expect(changeRows(page)).toHaveCount(sampleRows);

  await expect.poll(() => held.length).toBe(1);
  const late = page.waitForResponse(/branch=fix/u);
  await held[0]?.fulfill({ json: otherChanges });
  await (await late).finished();
  await page.evaluate(async () => {
    await new Promise((resolve) => {
      requestAnimationFrame(resolve);
    });
  });
  await expect(changeRows(page)).toHaveCount(sampleRows);
});

test("解析はブランチを選ぶたびに 1 回だけ頼み、前のブランチの分が届いてから次を頼む", async ({ page }) => {
  const asked = await answerChanges(page, () => changesIn("notAnalyzed"));
  const held: Route[] = [];
  await page.route(
    "/api/projects/*/changes",
    (route) => {
      held.push(route);
    },
    { times: 1 },
  );
  await page.goto(changesHash);
  await expect.poll(() => held.length).toBe(1);

  await choose(page, other);
  await expect(branchButton(page)).toHaveText(other);
  await branchButton(page).click();
  await expect(items(page).first()).toBeVisible();
  // 頼んだものが届く前に次を頼むと、サーバーに届く順が入れ替わり、選んでいるほうの解析がやめられる
  expect(asked).toStrictEqual(["GET 3"]);
  await held[0]?.fallback();

  await expect(page.getByRole("heading", { name: "解析が途中で止まりました" })).toBeVisible();
  expect(asked).toStrictEqual(["GET 3", "POST", `GET 3 ${other} → `, `POST ${other} → `, `GET 3 ${other} → `]);
});

for (const { problem, title } of [
  { problem: "branchGone", title: "確かめるブランチ gone が見つかりません" },
  { problem: "baseGone", title: "比べる先のブランチ old が見つかりません" },
]) {
  test(`URL のブランチがなければ（${problem}）、どちらがないのかを出し、選び直せる`, async ({ page }) => {
    await answerChanges(page, (_, { branch, base }) =>
      branch === "gone" ? changesIn("failed", { problem, branch, base }) : otherChanges,
    );
    await page.goto(`${changesHash}&branch=gone&base=old`);

    await expect(page.getByRole("alert")).toContainText(title);
    await expect(branchButton(page)).toHaveText("gone → old");
    await expect(page.locator(".changes-commits")).toHaveCount(0);
    await choose(page, other);

    await expect(changeRows(page)).toHaveCount(1);
  });
}

for (const { name, found } of [
  { name: "解析している", found: changesAnalyzing() },
  { name: "0 件の", found: changesIn("analyzed") },
  { name: "ブランチにいない", found: changesIn("failed", { problem: "detached", branch: "", base: "" }) },
  { name: "読み込めない", found: serverError },
]) {
  test(`${name}ときも、メニューから選べる`, async ({ page }) => {
    await answerChanges(page, (_, { branch }) => (branch === other ? otherChanges : found));
    await page.goto(changesHash);
    await expect(page.locator(".state-view, .state-loading-label, .changes-analyzing")).toBeVisible();

    await choose(page, other);

    await expect(changeRows(page)).toHaveCount(1);
  });
}

test("比べる先が見つからなければ、数の代わりに最後のコミットの日付を出し、比べる先を選べる", async ({ page }) => {
  await openChanges(page, changesIn("failed", { problem: "noBase", base: "" }));
  await answerBranches(page, { ...sampleBranches, base: "" });
  await branchButton(page).click();

  await expect(items(page)).toContainText([
    "作業中の変更",
    "最後のコミット 12月7日(月)",
    "最後のコミット 12月4日(金)",
    "最後のコミット 2025年12月1日(月)",
    "比べる先: 選んでいません",
  ]);
  await items(page).last().click();
  await items(page).filter({ hasText: other }).click();

  await expect.poll(() => hashParams(page).base).toBe(other);
});

test("ブランチを読めなければ、理由を出し、開き直すと読み直す", async ({ page }) => {
  await openChanges(page);
  await answerBranches(page, serverError);
  await branchButton(page).click();
  await expect(page.getByRole("alert")).toContainText("ブランチを読み込めませんでした");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(branchButton(page)).toBeFocused();

  await answerBranches(page);
  await branchButton(page).click();
  await expect(items(page).first()).toBeFocused();
});

test("キーボードだけで、多いブランチを絞り込み、比べる先を選べる", async ({ page }) => {
  const branches = Array.from({ length: manyBranches }, (_, i) => ({
    name: `feature/Task-${i}`,
    commits: 1,
    last: "2026-12-04T12:00:00Z",
  }));
  await openChanges(page);
  await answerBranches(page, { ...sampleBranches, branches });
  const filter = page.getByRole("searchbox", { name: "ブランチを絞り込む" });

  await branchButton(page).focus();
  await page.keyboard.press("Enter");
  await expect(filter).toBeFocused();
  await expect(items(page)).toHaveCount(manyBranches + fixedItems);
  await page.keyboard.press("ArrowUp");
  await expect(items(page).last()).toBeFocused();
  await page.keyboard.press("Enter");

  await expect(page.getByRole("menu", { name: "比べる先のブランチ" })).toBeVisible();
  await expect(filter).toBeFocused();
  await page.keyboard.type("task-99x");
  await expect(page.getByText("当てはまるブランチがありません")).toBeVisible();
  await page.keyboard.press("Backspace");
  await expect(items(page)).toHaveCount("99,990,991,992,993,994,995,996,997,998,999".split(",").length);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");

  await expect.poll(() => hashParams(page).base).toBe("feature/Task-990");
  await expect(branchButton(page)).toBeFocused();
});

test("狭い画面でも、長い名前を折り返し、メニューの文字が重ならず、はみ出さない", async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 1000 });
  const name = "feature/confirm-payments-from-the-external-provider-of-the-old-and-the-new-payment-service";
  const branches = Array.from({ length: shownAtOnce + 1 }, (_, i) => ({
    name: `${name}-${i}`,
    commits: 12_345,
    last: "2025-12-04T12:00:00Z",
  }));
  await openChanges(page, { ...sampleChanges, branch: `${name}-0`, base: `${name}-1` });
  await answerBranches(page, { ...sampleBranches, branches });
  await branchButton(page).click();
  await expect(items(page)).toHaveCount(branches.length + fixedItems);

  const menu = page.locator(".branch-menu");
  await expect(menu).toBeInViewport({ ratio: 1 });
  const hidden = await page.locator(".branch-list").evaluate((box) => box.scrollWidth - box.clientWidth);
  expect(hidden).toBe(0);
  const { compared, problems } = await textProblemsIn(page, ".branch-menu");
  expect(compared).toBeGreaterThan(shownAtOnce);
  expect(problems).toStrictEqual([]);
});

// つながりは、作業中のフォルダを解析した結果を見せる
test("今いるブランチでないときだけ、「つながり」のコードと違うことがあると知らせる", async ({ page }) => {
  await answerChanges(page, (_, { branch }) => (branch === other ? otherChanges : sampleChanges));
  await page.goto(changesHash);
  const note = changePlaces(page).getByText("作業中のフォルダを解析した結果です");
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await expect(note).toHaveCount(0);

  await choose(page, other);

  await expect(note).toBeVisible();
});
