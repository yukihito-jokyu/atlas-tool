// DIF-02。「変更の確認」で、まだコミットしていない変更だけを確かめる
import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import {
  answerBranches,
  answerChanges,
  branchButton,
  brokenIn,
  changePlaces,
  changeRows,
  changesHash,
  changesIn,
  changesOf,
  madePlace,
  sampleBranches,
  sampleChanges,
  sampleRows,
  worktreeChanges,
  worktreeHash,
} from "./changes-server";
import { answerFiles, diffPane, diffRows, fileRows, priceTest, sampleDiffs, sampleFiles } from "./diff-server";
import { hashParams } from "./file-map-helpers";
import { textProblemsIn } from "./overlaps";

const serverError = 500;
const touchMin = 44;
const other = "fix/quote-rounding";
const edited = worktreeChanges(changesOf([madePlace("OfWorktree")]));

function items(page: Page) {
  return page.getByRole("menuitem");
}

function worktreeItem(page: Page) {
  return items(page).filter({ hasText: "作業中の変更" });
}

async function answerBoth(page: Page, worktree = edited) {
  return await answerChanges(page, (_, selected) => (selected.worktree ? worktree : sampleChanges));
}

test("メニューのいちばん上から選ぶと、URL と結果が変わり、戻る、進む、開き直しで同じ結果に戻る", async ({ page }) => {
  const asked = await answerBoth(page);
  const askedFiles = await answerFiles(page);
  await page.goto(`${changesHash}&branch=${other}&base=main&file=${encodeURIComponent(priceTest)}`);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  await branchButton(page).click();
  await expect(items(page).first()).toHaveText("作業中の変更まだコミットしていない 2ファイル");
  await expect(items(page).first()).toBeFocused();
  await expect(worktreeItem(page)).not.toHaveAttribute("aria-current");
  await page.keyboard.press("Enter");

  await expect(changeRows(page)).toHaveCount(1);
  await expect(branchButton(page)).toHaveText("作業中の変更");
  await expect(branchButton(page)).toBeFocused();
  await expect(page.locator(".changes-commits")).toHaveText("feature/bulk-discount の最後のコミットと比べた結果です");
  // ほかのブランチ、比べる先、ファイルは、作業中の変更には使わない
  await expect.poll(() => hashParams(page)).toStrictEqual({ project: "shop-api", worktree: "1" });
  expect(asked.at(-1)).toBe("GET 3 作業中");
  await expect(diffRows(page)).not.toHaveCount(0);
  expect(askedFiles.filter((item) => item.endsWith("作業中"))).toStrictEqual([
    "files b a 作業中",
    "diff internal/order/price.go 作業中",
  ]);

  await page.reload();
  await expect(branchButton(page)).toHaveText("作業中の変更");
  await expect(changeRows(page)).toHaveCount(1);
  await page.goBack();
  await expect(branchButton(page)).toHaveText(`${other} → main`);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await page.goForward();
  await expect(branchButton(page)).toHaveText("作業中の変更");
  await expect(changeRows(page)).toHaveCount(1);
});

test("選んでいる間は、作業中の変更だけに印を付け、今のブランチも選べる", async ({ page }) => {
  await answerBoth(page);
  await page.goto(worktreeHash);
  await expect(changeRows(page)).toHaveCount(1);

  await branchButton(page).click();
  await expect(worktreeItem(page)).toContainText("2ファイル");
  await expect(items(page).and(page.locator('[aria-current="true"]'))).toHaveText(/^作業中の変更/u);
  await expect(worktreeItem(page).locator("svg")).toHaveCount(1);
  // 比べる先は使わないので、選ばせない
  await expect(items(page).filter({ hasText: "比べる先" })).toHaveCount(0);
  await expect(page.getByText("作業中の変更は、今のブランチの最後のコミットと比べます")).toBeVisible();

  await items(page).filter({ hasText: "feature/bulk-discount" }).click();

  await expect(branchButton(page)).toHaveText("feature/bulk-discount → main");
  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", branch: "feature/bulk-discount" });
});

test("「作業中の変更」や worktree という名前のブランチと、取り違えない", async ({ page }) => {
  const asked = await answerChanges(page, (_, { branch, worktree }) =>
    worktree ? edited : { ...sampleChanges, branch: branch || "main" },
  );
  const last = "2026-12-04T12:00:00Z";
  await answerBranches(page, {
    ...sampleBranches,
    branches: ["作業中の変更", "worktree"].map((name) => ({ name, commits: 1, last })),
  });
  await page.goto(changesHash);

  await branchButton(page).click();
  await items(page).filter({ hasText: "作業中の変更1件のコミット" }).click();
  await expect(branchButton(page)).toHaveText("作業中の変更 → main");
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await branchButton(page).click();
  await expect(items(page).and(page.locator('[aria-current="true"]'))).toHaveText(/1件のコミット/u);
  await items(page).filter({ hasText: "worktree" }).click();
  await expect(branchButton(page)).toHaveText("worktree → main");
  await expect(changeRows(page)).toHaveCount(sampleRows);

  expect(asked.slice(1)).toStrictEqual(["GET 3 作業中の変更 → ", "GET 3 worktree → "]);
});

for (const { name, json, hint } of [
  { name: "0 件", json: { problem: "", files: 0 }, hint: "まだコミットしていない変更はありません" },
  { name: "多い", json: { problem: "", files: 12_345 }, hint: "まだコミットしていない 12,345ファイル" },
  { name: "比べられない", json: { problem: "noBranch", files: 0 }, hint: "まだコミットしていない変更" },
]) {
  test(`変わったファイルが${name}ときも、メニューから選べる`, async ({ page }) => {
    await answerBoth(page);
    await page.route("/api/projects/*/changes/worktree", (route) => route.fulfill({ json }));
    await page.goto(changesHash);
    await branchButton(page).click();

    await expect(worktreeItem(page)).toHaveText(`作業中の変更${hint}`);
    await worktreeItem(page).click();

    await expect(changeRows(page)).toHaveCount(1);
  });
}

// 大きいファイルがあると、数えるのに何秒もかかる
test("数を待つ間も、数えられなくても、メニューから選べる", async ({ page }) => {
  await answerBoth(page);
  const held: Route[] = [];
  await page.route("/api/projects/*/changes/worktree", (route) => {
    held.push(route);
  });
  await page.goto(changesHash);
  await branchButton(page).click();

  await expect(items(page)).toHaveText(
    ["作業中の変更", "feature", "fix", "main", "比べる先"].map((name) => new RegExp(`^${name}`, "u")),
  );
  await expect(worktreeItem(page)).toHaveText("作業中の変更まだコミットしていない変更");
  await expect.poll(() => held.length).toBe(1);
  await held[0]?.fulfill({ status: serverError });
  await expect(worktreeItem(page)).toHaveText("作業中の変更まだコミットしていない変更");
  await worktreeItem(page).click();

  await expect(changeRows(page)).toHaveCount(1);
});

test("GitHub から取得したプロジェクトでは、メニューに出さない", async ({ page }) => {
  await answerBoth(page);
  await answerBranches(page, { ...sampleBranches, worktree: false });
  await page.goto(changesHash);
  await branchButton(page).click();

  await expect(items(page).first()).toContainText("feature/bulk-discount");
  await expect(worktreeItem(page)).toHaveCount(0);
});

test("ブランチを絞り込む間は、作業中の変更を出さない", async ({ page }) => {
  await answerBoth(page);
  const branches = Array.from({ length: 7 }, (_, i) => ({ name: `b${i}`, commits: 1, last: "2026-12-04T12:00:00Z" }));
  await answerBranches(page, { ...sampleBranches, branches });
  await page.goto(changesHash);
  await branchButton(page).click();
  await expect(worktreeItem(page)).toHaveCount(1);

  await page.getByRole("searchbox").fill("b3");
  await expect(items(page).first()).toContainText("b3");
  await page.getByRole("searchbox").fill("作業");
  await expect(worktreeItem(page)).toHaveCount(1);
});

for (const press of ["クリック", "Enter"]) {
  test(`未コミットの注意から、${press}で作業中の変更へ移れ、フォーカスをブランチのメニューに残す`, async ({ page }) => {
    await answerChanges(page, (_, { worktree }) => (worktree ? edited : { ...sampleChanges, uncommitted: true }));
    await page.goto(`${changesHash}&branch=feature/bulk-discount`);

    const button = page.getByRole("button", { name: "作業中の変更を確かめる" });
    await (press === "Enter" ? button.press(press) : button.click());

    await expect(branchButton(page)).toHaveText("作業中の変更");
    await expect(changeRows(page)).toHaveCount(1);
    await expect(branchButton(page)).toBeFocused();
    await expect.poll(() => hashParams(page)).toStrictEqual({ project: "shop-api", worktree: "1" });
  });
}

test("調べ直すと、今の中身を解析し、前の結果を残さない", async ({ page }) => {
  const state = { answer: edited };
  const asked = await answerChanges(page, () => state.answer);
  await page.goto(worktreeHash);
  await expect(changeRows(page)).toHaveCount(1);

  state.answer = worktreeChanges(changesIn("notAnalyzed", { worktree: true }));
  await page.getByRole("button", { name: "調べ直す" }).click();
  await expect(changeRows(page)).toHaveCount(0);
  await expect.poll(() => asked.filter((item) => item === "POST 作業中").length).toBe(1);

  // 解析している間にまた変わっても、自分からは頼み直さない
  const alert = page.getByRole("alert");
  await expect(alert).toContainText("解析が途中で止まりました");
  await expect(alert).toContainText("作業中のフォルダが変わったか");
  expect(asked.filter((item) => item === "POST 作業中")).toHaveLength(1);

  state.answer = edited;
  await alert.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect(changeRows(page)).toHaveCount(1);
});

test("比べたときの中身がもうなければ、差分の代わりに、変わったことを出す", async ({ page }) => {
  await answerBoth(page);
  const moved = { before: "", after: "", hunks: [], omitted: 0, replaced: false, problem: "worktreeMoved" };
  await answerFiles(
    page,
    () => sampleFiles,
    (file) => (file === priceTest ? moved : (sampleDiffs[file] ?? serverError)),
  );
  await page.goto(worktreeHash);
  await expect(diffRows(page)).not.toHaveCount(0);

  await fileRows(page).filter({ hasText: "price_test.go" }).click();

  const title = diffPane(page).getByRole("heading", { name: "比べたときの中身が、もう残っていません" });
  await expect(title).toBeVisible();
  await expect(diffRows(page)).toHaveCount(0);
});

for (const { name, more, texts } of [
  {
    name: "変更がないとき",
    more: changesIn("analyzed", { files: 0, goFiles: 0 }),
    texts: ["まだコミットしていない変更はありません", "最後のコミットと同じです"],
  },
  {
    name: "Go のファイルを変えていないとき",
    more: changesIn("analyzed", { files: 2, goFiles: 0 }),
    texts: ["Go のファイルは変わっていません"],
  },
  {
    name: "まだコミットがないとき",
    more: changesIn("failed", { problem: "noBranch", baseCommit: "", headCommit: "" }),
    texts: ["まだコミットがないので、比べられません"],
  },
  {
    name: "読めないファイルがあるとき",
    more: changesIn("failed", { problem: "worktreeUnreadable", baseCommit: "", headCommit: "" }),
    texts: ["作業中のファイルを読めませんでした"],
  },
  {
    name: "すべて構文が壊れているとき",
    more: changesIn("failed", { problem: "nothingReadable", unreadable: [brokenIn("after")] }),
    texts: ["読めるパッケージがありません", "internal/broken/a.go:12", "誤りを直してから"],
  },
  {
    name: "go.mod がないとき",
    more: changesIn("failed", { problem: "noGoMod" }),
    texts: ["go.mod が見つかりません", "作業中のフォルダ"],
  },
  {
    name: "ほかの理由で解析できないとき",
    more: changesIn("failed", { problem: "other" }),
    texts: ["作業中の変更を解析できませんでした"],
  },
]) {
  test(`${name}は、作業中の変更に合う理由を出す`, async ({ page }) => {
    // ブランチにいないときは、ブランチの名前がどちらも空になる
    await answerBoth(page, worktreeChanges({ ...more, worktree: true, branch: "", base: "" }));
    await page.goto(worktreeHash);

    const view = page.locator(".changes-body .state-view");
    await expect(view).toBeVisible();
    await Promise.all(texts.map((text) => expect(view).toContainText(text)));
    await expect(view).not.toContainText(/コミットしてから|確かめるブランチ|比べる先/u);
    await expect(branchButton(page)).toHaveText("作業中の変更");
  });
}

test("書きかけで構文が壊れたパッケージは、コミットしなくても、直せば結果に入ると伝える", async ({ page }) => {
  await answerBoth(page, { ...edited, unreadable: [brokenIn("after")] });
  await page.goto(worktreeHash);

  const notice = page.getByRole("list", { name: "結果に入っていないもの" });
  await expect(notice).toContainText("構文の誤り、internal/broken/a.go:12");
  await expect(notice).toContainText("誤りを直して調べ直すと、結果に入ります");
  await expect(notice).not.toContainText("コミットすると");
  await expect(changePlaces(page)).toContainText("最後にプロジェクトを解析したときの結果です");
});

test("ブランチにいなくても、何と比べているかと、ファイルの一覧を出す", async ({ page }) => {
  await answerBoth(page, { ...edited, branch: "", base: "", current: false });
  await page.goto(worktreeHash);

  await expect(page.locator(".changes-commits")).toHaveText("最後のコミットと比べた結果です");
  await expect(fileRows(page).filter({ hasText: "price.go" })).toBeVisible();
});

for (const [name, width] of Object.entries({ 広い: 1440, スマートフォンの: 390 })) {
  test(`${name}幅で、作業中の変更の文字が重ならず、はみ出さない`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const branch = "feature/confirm-payments-from-the-external-provider-of-the-old-and-the-new-payment-service";
    await answerBoth(page, { ...edited, branch });
    await page.goto(worktreeHash);
    await expect(changeRows(page)).toHaveCount(1);
    expect((await textProblemsIn(page, ".changes")).problems).toStrictEqual([]);

    await branchButton(page).click();
    await expect(worktreeItem(page)).toContainText("2ファイル");
    const box = await worktreeItem(page).boundingBox();
    expect(box?.height).toBeGreaterThanOrEqual(touchMin);
    await expect(page.locator(".branch-menu")).toBeInViewport({ ratio: 1 });
    expect((await textProblemsIn(page, ".branch-menu")).problems).toStrictEqual([]);
  });
}
