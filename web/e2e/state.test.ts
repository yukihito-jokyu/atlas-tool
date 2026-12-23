import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

// release を呼ぶまで版の応答を止めておき、読み込み中の表示を確かめる
async function holdVersion(page: Page) {
  const held: Route[] = [];
  await page.route("/api/version", (route) => {
    held.push(route);
  });
  return () => Promise.all(held.map((route) => route.continue()));
}

// 時計を止める時刻。ページを開く前なら、いつでもよい
const pausedAtMs = 1000;
// 枠を出すまでの 0.3 秒の前後
const beforeDelayMs = 250;
const pastDelayMs = 100;

function animatedParts(page: Page) {
  return page
    .getByRole("main")
    .getByRole("status")
    .evaluate((element) =>
      [...element.querySelectorAll("*")].filter((part) => getComputedStyle(part).animationName !== "none"),
    )
    .then((parts) => parts.length);
}

test("0.3 秒を超える読み込みでは、読み込んでいることを文で知らせ、終われば版を出す", async ({ page }) => {
  // install だけでは時計が進み続けるので、止めてから開く
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(pausedAtMs);
  const release = await holdVersion(page);
  await page.goto("/#/graph");
  const status = page.getByRole("main").getByRole("status");

  await page.clock.runFor(beforeDelayMs);
  await expect(status).toHaveText("");

  await page.clock.runFor(pastDelayMs);
  await expect(status).toHaveText("版を読み込んでいます");

  await release();
  await expect(page.getByText("devel", { exact: true })).toBeVisible();
  await expect(status).toHaveCount(0);
});

test("読み込み中の枠は明滅し、動きを減らす設定では止まる", async ({ page }) => {
  const release = await holdVersion(page);
  await page.goto("/#/graph");
  await expect(page.getByRole("main").getByRole("status")).toHaveText("版を読み込んでいます");
  expect(await animatedParts(page)).toBeGreaterThan(0);

  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await animatedParts(page)).toBe(0);
  await release();
});

test("読み込めなければ、理由とすることを文で出し、「もう一度読み込む」で読み直す", async ({ page }) => {
  const calls: string[] = [];
  await page.route("/api/version", async (route) => {
    calls.push(route.request().url());
    await (calls.length === 1 ? route.fulfill({ status: 500 }) : route.continue());
  });
  await page.goto("/#/graph");

  const alert = page.getByRole("alert");
  await expect(alert.getByRole("heading", { name: "版を読み込めませんでした", level: 2 })).toBeVisible();
  await expect(alert).toContainText("atlas が動いているかを確かめて、もう一度読み込んでください。");

  await alert.getByRole("button", { name: "もう一度読み込む" }).click();

  await expect(page.getByText("devel", { exact: true })).toBeVisible();
  await expect(alert).toHaveCount(0);
  expect(calls).toHaveLength(["失敗", "読み直し"].length);
});

test("キーボードで「もう一度読み込む」を押すと、また失敗してもボタンに居続け、読めたら版の近くに居る", async ({
  page,
}) => {
  const failures = ["失敗", "読み直しの失敗"].length;
  let calls = 0;
  await page.route("/api/version", async (route) => {
    calls += 1;
    await (calls <= failures ? route.fulfill({ status: 500 }) : route.continue());
  });
  await page.goto("/#/graph");
  const retry = page.getByRole("button", { name: "もう一度読み込む" });
  await expect(retry).toBeVisible();

  await retry.focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => calls).toBe(failures);
  await expect(retry).toBeFocused();

  await page.keyboard.press("Enter");
  await expect(page.getByText("devel", { exact: true })).toBeVisible();
  expect(calls).toBe(failures + 1);
  expect(await page.evaluate(() => document.activeElement?.tagName)).not.toBe("BODY");
  await expect(page.locator(":focus")).toContainText("devel");
});

test("読み直しを待つ間にほかへ移ったら、また失敗してもフォーカスを奪い返さない", async ({ page }) => {
  const requests = ["失敗", "読み直し"];
  const held: Route[] = [];
  await page.route("/api/version", async (route) => {
    held.push(route);
    // 読み直しの応答は、ほかへ移ってから返す
    if (held.length < requests.length) {
      await route.fulfill({ status: 500 });
    }
  });
  await page.goto("/#/graph");
  const retry = page.getByRole("button", { name: "もう一度読み込む" });
  await retry.focus();
  await page.keyboard.press("Enter");
  await expect.poll(() => held.length).toBe(requests.length);

  const elsewhere = page.getByRole("button", { name: "プロジェクトを選ぶ" });
  await elsewhere.focus();
  await held.at(-1)?.fulfill({ status: 500 });

  await expect(retry).toBeVisible();
  await expect(elsewhere).toBeFocused();
});

test("まだない画面は、空白にせず、ないことを文で出す", async ({ page }) => {
  await page.goto("/#/rules");

  await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "この画面はまだありません", level: 2 })).toBeVisible();
  await expect(
    page.getByText(
      "今は「つながり」「変更の確認」「入口から見る」「注意するファイル」「読む順番」「プロジェクトの設定」「プロジェクト」「全体の設定」の画面だけを使えます。",
    ),
  ).toBeVisible();
});
