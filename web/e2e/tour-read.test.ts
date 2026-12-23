// 「読む順番」の読んだ印の保存（#105）。一覧から外したとき、保存できないとき、読めないとき
import { expect, test } from "@playwright/test";

import { answerCode, sampleCode } from "./code-server";
import { answerPackages } from "./packages-server";
import { answer as answerRemove, menu, moreButton } from "./project-server";
import { answer } from "./switch-server";
import {
  answerRead,
  count,
  files,
  hash,
  hold,
  list,
  main,
  ok,
  open,
  order,
  row,
  sampleTour,
  service,
} from "./tour-helpers";

test("一覧から外すと、そのプロジェクトの読んだ印も消える", async ({ page }) => {
  // 解析の状態は open の答えで上書きし、外すことだけを答えさせる
  const server = await answerRemove(page);
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  await page.evaluate(() => (location.hash = "#/projects"));
  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "一覧から外す" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(server.deletes).toStrictEqual(["shop-api"]);
  // 印は保存の答えより先に付くので、保存が済んでから消す
  await expect.poll(() => read.saved).toStrictEqual([main]);
  // atlas は外すときに、保存した読んだ記録を消す
  read.saved.length = 0;
  await page.evaluate(() => (location.hash = "#/tour?project=shop-api"));

  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
  await expect(row(page, main)).not.toHaveAttribute("data-read");
});

test("ほかのタブで外して足し直したプロジェクトは、開き直すと前の印を出さない", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  // 印は保存の答えより先に付くので、保存が済んでから消す
  await expect.poll(() => read.saved).toStrictEqual([main]);
  // ほかのタブで外して足し直すと、atlas の保存先から記録が消える
  read.saved.length = 0;
  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await page.goBack();

  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
  await expect(row(page, main)).not.toHaveAttribute("data-read");
});

test("保存できなければ、保存してある印に戻し、保存できなかったことを出す", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
  // 印は保存の答えより先に付くので、1 件目の保存が済んでから、次の保存を失敗させる
  await expect.poll(() => read.saved).toStrictEqual([main]);

  read.failing = "送る";
  await page.getByRole("button", { name: "次へ" }).click();

  await expect(page.getByRole("alert")).toHaveText(
    "読んだ印を保存できなかったので、保存してある印に戻しました。もう一度そのファイルを開いてから移ってください。",
  );
  await expect(row(page, order)).not.toHaveAttribute("data-read");
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);

  // 次に保存できたら、知らせを消す。答えを待つ間は残す
  read.failing = "";
  const next = hold("PUT");
  read.held = next;
  await page.getByRole("button", { name: "前へ" }).click();
  await expect.poll(() => read.sent).toStrictEqual([main, order, service]);
  await expect(page.getByRole("alert")).toBeVisible();
  next.answer();
  await expect(row(page, service)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 2 / ${files.length}`);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("保存できなかった後に、続けて送ったファイルを保存できたら、知らせを消す", async ({ page }) => {
  const { read } = await open(page);
  const first = hold("PUT");
  read.failing = "送る";
  read.held = first;
  await page.getByRole("button", { name: "次へ" }).click();
  await expect.poll(() => read.sent).toStrictEqual([main]);
  read.failing = "";
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, service)).toHaveAttribute("aria-current", "step");

  first.answer();

  await expect.poll(() => read.sent).toStrictEqual([main, order]);
  await expect(row(page, order)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("同じタブで外して足し直すと、外す前に送るのを待っていた印を、足し直したプロジェクトに送らない", async ({
  page,
}) => {
  const server = await answerRemove(page);
  const { read } = await open(page);
  const first = hold("PUT");
  read.held = first;
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
  await page.getByRole("button", { name: "次へ" }).click();
  // 印は、答えを待つ間も付いて見える
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 2 / ${files.length}`);
  expect(read.sent).toStrictEqual([main]);

  await page.evaluate(() => (location.hash = "#/projects"));
  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "一覧から外す" }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
  expect(server.deletes).toStrictEqual(["shop-api"]);
  // atlas は外すときに、保存した読んだ記録を消す。外した後に同じ名前で足し直した
  read.saved.length = 0;
  const answered = page.waitForResponse((response) => response.request().method() === "PUT");
  first.answer();
  await answered;
  await page.evaluate(() => (location.hash = "#/tour?project=shop-api"));
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);

  await page.reload();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 0 / ${files.length}`);
  expect(read.sent).toStrictEqual([main]);
});

test("開き直して印を読み直す間は数を出さず、その間に移ったファイルも、読み終えてから送る", async ({ page }) => {
  const { read } = await open(page);
  read.saved.push(main);
  await page.reload();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();

  // ほかのタブで外して足し直すと、atlas の保存先から記録が消える
  read.saved.length = 0;
  const reread = hold("GET");
  read.held = reread;
  await page.goBack();
  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(list(page).getByText(`${files.length}ファイル`, { exact: true })).toBeVisible();
  await expect(count(page)).toHaveCount(0);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");

  reread.answer();

  await expect.poll(() => read.sent).toStrictEqual([main]);
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
});

test("読んだ印を読めなければ、数を出さず、読めなかったことを出して、送らない", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const read = await answerRead(page);
  read.failing = "読む";
  await page.route("/api/projects/shop-api/tour", (route) => route.fulfill({ json: sampleTour }));
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
  await page.goto(hash);

  await expect(page.getByRole("alert")).toHaveText(
    "読んだ印を読み込めませんでした。atlas が動いているかを確かめて、開き直してください。",
  );
  await expect(count(page)).toHaveCount(0);
  await expect(list(page).getByText(`${files.length}ファイル`, { exact: true })).toBeVisible();

  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await expect(row(page, main)).not.toHaveAttribute("data-read");
  expect(read.sent).toStrictEqual([]);
});

test("前の読み直しが終わっても、最後に開き直した分を読み終えるまで数を出さず、その間に移ったファイルも送る", async ({
  page,
}) => {
  const { read } = await open(page);
  read.saved.push(main);
  await page.reload();
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();

  const first = hold("GET");
  read.held = first;
  await page.goBack();
  await expect.poll(() => read.held).toBeUndefined();
  // 前の読み直しは、外して足し直す前の印を持ったまま待っている
  read.saved.length = 0;
  const second = hold("GET");
  read.held = second;
  await page.getByRole("link", { name: "つながりで見る" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await page.goBack();
  await expect(row(page, main)).toHaveAttribute("aria-current", "step");

  const secondAsked = page.waitForRequest(
    (request) => request.url().endsWith("/tour/read") && request.method() === "GET",
  );
  first.answer();
  await secondAsked;
  await expect(count(page)).toHaveCount(0);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");

  second.answer();

  await expect.poll(() => read.sent).toStrictEqual([main]);
  await expect(row(page, main)).toHaveAttribute("data-read", "true");
  await expect(count(page)).toHaveText(`${files.length}ファイル · 読んだ 1 / ${files.length}`);
});
