// DIF-10。確認した印を保存できないときと読めないときの知らせ（#91、#236）
import { expect, test } from "./fixtures";
import type { Page } from "@playwright/test";

import {
  calcTotal,
  check,
  holdMarks,
  isPut,
  isSentWithin,
  progress,
  quote,
  serverError,
} from "./changes-marks-helpers";
import {
  answerChanges,
  answerMarks,
  changePlaces,
  changeRows,
  changesHash,
  sampleChanges,
  sampleRows,
  worktreeChanges,
} from "./changes-server";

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

test("続けて押して前の分だけ保存できなくても、待つ間は知らせ、後で保存できた印は消さず、知らせも消す", async ({
  page,
}) => {
  await answerChanges(page, () => sampleChanges);
  const marks = await holdMarks(page, (method, name) => method === "PUT" && name === calcTotal, true);
  let unblock: (() => void) | undefined;
  await page.route("/api/projects/*/marks*", async (route) => {
    if (route.request().method() === "PUT" && route.request().postDataJSON().function === quote) {
      await new Promise<void>((resolve) => {
        unblock = resolve;
      });
    }
    await route.fallback();
  });
  await page.goto(changesHash);
  await check(page, "CalcTotal").check();
  await check(page, "Quote").check();
  const sent = page.waitForRequest(isPut(quote, true));
  marks.release();
  await sent;
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);

  unblock?.();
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
  await expect(check(page, "Quote")).toBeEnabled();
  // 保存できなかった後の読み直しを、止める前に終わらせる。止めると、同じ列に並ぶ開き直した後の読み込みが送られない（#277）
  const reread = page.waitForResponse(
    (response) => response.request().method() === "GET" && response.url().includes("/marks"),
  );
  // 保存に失敗すると印はすぐ外れるので、押した後に付いたかを確かめる check() ではなく click() で押す
  await check(page, "Quote").click();
  await expect(changePlaces(page).getByRole("alert")).toHaveText(/保存できなかった/u);
  await reread;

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
