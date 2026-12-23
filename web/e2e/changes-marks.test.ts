// DIF-10。確認した場所に印を付け、進み具合を出し、一覧を写す（#91）
import { expect, test } from "@playwright/test";
import type { Page, Request } from "@playwright/test";

import type { MarkRequest } from "../src/api-types";

import { viewButton } from "./changes-map-helpers";
import {
  answerChanges,
  answerMarks,
  changePlaces,
  changeRows,
  changesHash,
  keepMark,
  marksOf,
  sampleChanges,
  sampleRows,
  worktreeChanges,
} from "./changes-server";
import { chooseDepth } from "./function-map-helpers";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const calcTotal = "shop-api/internal/order.CalcTotal";
const quote = "shop-api/internal/order.Quote";
const noContent = 204;
const serverError = 500;

function check(page: Page, name: string) {
  return changePlaces(page).getByRole("checkbox", { name: `${name} を確認した`, exact: true });
}

function progress(page: Page) {
  return changePlaces(page).locator(".place-count");
}

function box(page: Page, name: string) {
  return page
    .locator("a.changes-box")
    .filter({ has: page.locator(".map-name", { hasText: new RegExp(`^${name}$`, "u") }) });
}

// 1 段だけなら、1 段の関数だけを返す
function changesTo(depth: string) {
  const places = (sampleChanges.places ?? []).filter((place) => depth !== "1" || place.depth === 1);
  return { ...sampleChanges, depth: Number(depth), deeper: depth === "1" ? 0 : sampleChanges.deeper, places };
}

function digestOf(fullName: string) {
  return sampleChanges.places?.find((place) => place.fullName === fullName)?.digest ?? "";
}

async function open(page: Page) {
  await answerChanges(page, changesTo);
  const marks = await answerMarks(page);
  await page.goto(changesHash);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  return marks;
}

test("印を付けると進み具合が変わり、外すと戻る", async ({ page }) => {
  const marks = await open(page);
  await expect(progress(page)).toHaveText(`確認した 0 / ${sampleRows} 件 · 3 段まで。その先に 2 件`);

  await check(page, "CalcTotal").check();
  await check(page, "Quote").check();
  await expect(progress(page)).toContainText(`確認した 2 / ${sampleRows} 件`);
  await check(page, "Quote").uncheck();
  await expect(progress(page)).toContainText(`確認した 1 / ${sampleRows} 件`);

  // 選ばずに開いても、応答のブランチの印として送る
  await expect
    .poll(() => marks.sent)
    .toStrictEqual([
      `feature/bulk-discount ${calcTotal} 付ける`,
      `feature/bulk-discount ${quote} 付ける`,
      `feature/bulk-discount ${quote} 外す`,
    ]);
});

test("開き直しても、一覧と図を切り替えても、深さを変えても、印が残る", async ({ page }) => {
  const marks = await open(page);
  await check(page, "CalcTotal").check();
  await check(page, "Quote").check();
  await expect
    .poll(() => marks.sent)
    .toStrictEqual([`feature/bulk-discount ${calcTotal} 付ける`, `feature/bulk-discount ${quote} 付ける`]);

  await page.reload();
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(check(page, "Quote")).toBeChecked();
  await expect(check(page, "Service.PlaceOrder")).not.toBeChecked();

  await viewButton(page, "図").click();
  await expect(box(page, "CalcTotal")).toContainText("確認した");
  await expect(box(page, "CalcTotal")).toHaveAccessibleName(/CalcTotal 確認した テストあり/u);
  await expect(box(page, "Quote")).toContainText("確認した");
  await expect(box(page, "OrderHandler.Create")).toContainText("テストなし");
  await expect(progress(page)).toContainText(`確認した 2 / ${sampleRows} 件`);

  await viewButton(page, "一覧").click();
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(check(page, "Quote")).toBeChecked();

  // 浅くして一覧から消えた関数の印は、数えない
  await chooseDepth(page, "1 段だけ");
  await expect(progress(page)).toHaveText("確認した 1 / 1 件");
  await chooseDepth(page, "3 段まで");
  await expect(progress(page)).toContainText(`確認した 2 / ${sampleRows} 件`);
});

test("印は、ブランチと作業中の変更で分かれる", async ({ page }) => {
  await answerChanges(page, (_, { worktree }) => (worktree ? worktreeChanges() : sampleChanges));
  const marks = await answerMarks(page);
  await page.goto(changesHash);
  await check(page, "CalcTotal").check();
  await expect.poll(() => marks.sent).toHaveLength(1);

  await page.goto(`${changesHash}&worktree=1`);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await expect(check(page, "CalcTotal")).not.toBeChecked();
  await check(page, "Quote").check();
  await expect.poll(() => marks.sent.at(-1)).toBe(`feature/bulk-discount 作業中 ${quote} 付ける`);

  await page.goto(changesHash);
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(check(page, "Quote")).not.toBeChecked();
});

test("保存できなければ、保存してある印に戻して知らせ、開き直すと知らせを消す", async ({ page }) => {
  await answerChanges(page, (_, { worktree }) => (worktree ? worktreeChanges() : sampleChanges));
  let failing = false;
  const marks = await answerMarks(page, () => failing);
  await page.goto(changesHash);
  await check(page, "CalcTotal").check();
  await expect.poll(() => marks.sent).toHaveLength(1);

  failing = true;
  // 保存に失敗すると印はすぐ外れるので、押した後に付いたかを確かめる check() ではなく click() で押す
  await check(page, "Quote").click();
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);
  await expect(check(page, "Quote")).not.toBeChecked();
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(progress(page)).toContainText("確認した 1 /");

  await page.goto(`${changesHash}&worktree=1`);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await page.goto(changesHash);
  await expect(check(page, "CalcTotal")).toBeChecked();
  await expect(changePlaces(page).getByRole("alert")).toHaveCount(0);
});

test("一覧を写すと、印と省いた行も含めて写し、写したことを知らせる", async ({ page }) => {
  await open(page);
  await check(page, "CalcTotal").check();
  await page.evaluate(async () => {
    await navigator.clipboard.writeText("押す前から入っていた文");
  });

  await changePlaces(page).getByRole("button", { name: "一覧を写す", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toHaveText(
    `確認する場所 ${sampleRows} 件を写しました`,
  );
  expect(await page.evaluate(async () => await navigator.clipboard.readText())).toBe(
    [
      "確認する場所（feature/bulk-discount → main）",
      "確認した 1 / 5 件 · 3 段まで。その先に 2 件",
      "",
      "- CalcTotal · internal/order/price.go:11 で applyDiscount を呼ぶ · 1 段 · テストあり · 確認した",
      "- Service.PlaceOrder · internal/order/service.go:23 で CalcTotal を呼ぶ · 2 段 · テストあり",
      "- Quote · internal/order/quote.go:41 で CalcTotal を呼ぶ · 2 段 · テストなし",
      "- OrderHandler.Create · internal/handler/order.go:20 で Service.PlaceOrder を呼ぶ · 入口 POST /orders · 3 段 · テストなし",
      "- QuoteHandler.Get · internal/handler/quote.go:22 で Quote を呼ぶ · 入口 GET /quotes · 3 段 · テストなし",
    ].join("\n"),
  );

  // 画面案のとおり、図にはボタンを出さない
  await viewButton(page, "図").click();
  await expect(changePlaces(page).getByRole("button", { name: "一覧を写す" })).toHaveCount(0);
});

// 印の API。held が真の要求は、release を呼ぶまで答えない。止めた PUT は、failing なら 500 を返す
async function holdMarks(page: Page, held: (method: string, name: string) => boolean, failing = false) {
  const saved = new Map<string, Map<string, string>>();
  const sent: string[] = [];
  let release: (() => void) | undefined;
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("/api/projects/*/marks*", async (route) => {
    const request = route.request();
    const branch = new URL(request.url()).searchParams.get("branch") ?? "";
    const marked = saved.get(branch) ?? new Map<string, string>();
    saved.set(branch, marked);
    if (request.method() === "GET") {
      await (held("GET", "") && released);
      await route.fulfill({ json: { functions: marksOf(marked) } });
      return;
    }
    const mark: MarkRequest = request.postDataJSON();
    const isHeld = held("PUT", mark.function);
    await (isHeld && released);
    sent.push(`${mark.function} ${mark.checked ? "付ける" : "外す"}`);
    if (isHeld && failing) {
      await route.fulfill({ status: serverError });
      return;
    }
    keepMark(marked, mark);
    await route.fulfill({ status: noContent });
  });
  return { saved, sent, release: () => release?.() };
}

function isPut(name: string, checked: boolean) {
  return (request: Request) =>
    request.method() === "PUT" &&
    JSON.stringify(request.postDataJSON()) === JSON.stringify({ function: name, checked, digest: digestOf(name) });
}

// 1 秒のうちに送れば真。前の PUT が終わるまで送らないときは、待ちきって偽を返す
async function isSentWithin(page: Page, predicate: (request: Request) => boolean) {
  try {
    await page.waitForRequest(predicate, { timeout: 1000 });
  } catch {
    return false;
  }
  return true;
}

test("送り終わらないうちにブランチを移って戻り、外した印は、開き直しても外れたまま", async ({ page }) => {
  await answerChanges(page, (_, { branch }) => ({ ...sampleChanges, branch: branch || sampleChanges.branch }));
  let puts = 0;
  const marks = await holdMarks(page, (method) => method === "PUT" && (puts += 1) === 1);
  await page.goto(changesHash);
  const sent = page.waitForRequest(isPut(quote, true));
  await check(page, "Quote").check();
  await sent;

  await page.goto(`${changesHash}&branch=other`);
  await expect(check(page, "Quote")).toBeEnabled();
  await page.goto(changesHash);
  await expect(check(page, "Quote")).toBeEnabled();
  await check(page, "Quote").check();
  const unchecked = isSentWithin(page, isPut(quote, false));
  await check(page, "Quote").uncheck();
  await unchecked;
  marks.release();

  await expect.poll(() => marks.sent.at(-1)).toBe(`${quote} 外す`);
  await expect.poll(() => [...(marks.saved.get("feature/bulk-discount")?.keys() ?? [])]).toStrictEqual([]);
  await page.reload();
  await expect(check(page, "Quote")).toBeEnabled();
  await expect(check(page, "Quote")).not.toBeChecked();
});

test("続けて押して前の分だけ保存できなくても、後で保存できた印は消さず、知らせも消す", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const marks = await holdMarks(page, (method, name) => method === "PUT" && name === calcTotal, true);
  await page.goto(changesHash);
  await check(page, "CalcTotal").check();
  await check(page, "Quote").check();
  marks.release();

  await expect.poll(() => marks.sent).toStrictEqual([`${calcTotal} 付ける`, `${quote} 付ける`]);
  await expect(check(page, "Quote")).toBeChecked();
  await expect(check(page, "CalcTotal")).not.toBeChecked();
  await expect(progress(page)).toContainText(`確認した 1 / ${sampleRows} 件`);
  await expect(changePlaces(page).getByRole("alert")).toHaveCount(0);
});

// holding の間の PUT を、release を呼ぶまで止める
async function holdPuts(page: Page) {
  let holding = false;
  let unblock: (() => void) | undefined;
  await page.route("/api/projects/*/marks*", async (route) => {
    if (holding && route.request().method() === "PUT") {
      await new Promise<void>((resolve) => {
        unblock = resolve;
      });
    }
    await route.fallback();
  });
  return {
    hold: () => {
      holding = true;
    },
    release: () => unblock?.(),
  };
}

test("保存できなかった後に押した印は、保存できるまで知らせを残し、保存できたら消す", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  let failing = true;
  await answerMarks(page, () => failing);
  const puts = await holdPuts(page);
  await page.goto(changesHash);
  // 保存に失敗すると印はすぐ外れるので、押した後に付いたかを確かめる check() ではなく click() で押す
  await check(page, "Quote").click();
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);

  failing = false;
  puts.hold();
  const sent = page.waitForRequest(isPut(calcTotal, true));
  await check(page, "CalcTotal").check();
  await sent;
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);

  puts.release();
  await expect(changePlaces(page).getByRole("alert")).toHaveCount(0);
  await expect(check(page, "CalcTotal")).toBeChecked();
});

test("印を読み終えるまでは、一覧を写せない", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const marks = await holdMarks(page, (method) => method === "GET");
  marks.saved.set("feature/bulk-discount", new Map([[quote, digestOf(quote)]]));
  await page.goto(changesHash);
  const copy = changePlaces(page).getByRole("button", { name: "一覧を写す", exact: true });
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await expect(copy).toBeDisabled();

  marks.release();
  await expect(copy).toBeEnabled();
  await copy.click();
  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toBeVisible();
  expect(await page.evaluate(async () => await navigator.clipboard.readText())).toContain(
    "- Quote · internal/order/quote.go:41 で CalcTotal を呼ぶ · 2 段 · テストなし · 確認した",
  );
});

// 作業中の変更でない GET を、release を呼ぶまで止める。answer があれば、止めた GET にその番号で答える
async function holdBranchReads(page: Page, answer?: number) {
  let holding = false;
  let unblock: (() => void) | undefined;
  await page.route("/api/projects/*/marks*", async (route) => {
    const request = route.request();
    if (!holding || request.method() !== "GET" || new URL(request.url()).searchParams.get("worktree") === "1") {
      await route.fallback();
      return;
    }
    await new Promise<void>((resolve) => {
      unblock = resolve;
    });
    await (answer === undefined ? route.fallback() : route.fulfill({ status: answer }));
  });
  return {
    hold: () => {
      holding = true;
    },
    release: () => unblock?.(),
  };
}

test("保存できなかった後に開き直すと、読み終える前に知らせを消す", async ({ page }) => {
  await answerChanges(page, (_, { worktree }) => (worktree ? worktreeChanges() : sampleChanges));
  let failing = true;
  await answerMarks(page, () => failing);
  const reads = await holdBranchReads(page);
  await page.goto(changesHash);
  // 保存に失敗すると印はすぐ外れるので、押した後に付いたかを確かめる check() ではなく click() で押す
  await check(page, "Quote").click();
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);

  failing = false;
  reads.hold();
  await page.goto(`${changesHash}&worktree=1`);
  await expect(changeRows(page)).toHaveCount(sampleRows);
  const read = page.waitForRequest((request) => request.method() === "GET" && request.url().includes("/marks"));
  await page.goto(changesHash);
  await read;
  await expect(changePlaces(page).getByRole("alert")).toHaveCount(0);
  reads.release();
});

test("開き直して読む前に押し、読めなかったら、押した印を送らない", async ({ page }) => {
  await answerChanges(page, (_, { worktree }) => (worktree ? worktreeChanges() : sampleChanges));
  const marks = await answerMarks(page);
  const reads = await holdBranchReads(page, serverError);
  await page.goto(changesHash);
  await expect(check(page, "Quote")).toBeEnabled();
  await page.goto(`${changesHash}&worktree=1`);
  await expect(changeRows(page)).toHaveCount(sampleRows);

  reads.hold();
  const read = page.waitForRequest((request) => request.method() === "GET" && request.url().includes("/marks"));
  await page.goto(changesHash);
  await read;
  await check(page, "Quote").check();
  const sent = isSentWithin(page, isPut(quote, true));
  reads.release();

  await expect(changePlaces(page).getByRole("alert")).toHaveText(/読み込めませんでした/u);
  expect(await sent).toBe(false);
  expect(marks.sent).toStrictEqual([]);
});
