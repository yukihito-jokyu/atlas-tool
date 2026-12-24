// 「構造のルール」の「もう一度確かめる」（#109）。画面案 Fin-RulesChecking
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { RulesResponse } from "../src/api-types";
import { hash, invalidRules, layers, sampleRules, sourceLines, violatedRules } from "./rules-server";
import { answer } from "./switch-server";

const serverError = 500;
// 開いたときと、「もう一度確かめる」を押したとき
const askedTwice = 2;
// testdata/sample の atlas.yml のルールの数
const sampleRuleCount = 4;

// 開いたときは first を返し、押した後は、release を呼ぶまで待ってから next を返す
async function openThenRecheck(page: Page, first: RulesResponse, next: RulesResponse | number) {
  await answer(page);
  const asked: string[] = [];
  let release: (() => void) | undefined;
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("/api/projects/shop-api/rules", async (route) => {
    asked.push(route.request().url());
    if (asked.length === 1) {
      await route.fulfill({ json: first });
      return;
    }
    await released;
    await (typeof next === "number" ? route.fulfill({ status: next }) : route.fulfill({ json: next }));
  });
  await page.goto(hash);
  return {
    asked,
    release: () => {
      release?.();
    },
  };
}

function recheckButton(page: Page) {
  return page.getByRole("button", { name: "もう一度確かめる" });
}

function checkStatus(page: Page) {
  return page.getByRole("region", { name: "構造のルール" }).getByRole("status");
}

// RUL-05。前の結果の行の数だけ枠を出し、層の図は確かめ終えるまで前のものを出したままにする
test("押すと、確かめている間の表示を出し、読み直した結果に替える", async ({ page }) => {
  const { asked, release } = await openThenRecheck(page, sampleRules, violatedRules);
  await expect(page.getByText("4件中 3件を守れています", { exact: true })).toBeVisible();

  await recheckButton(page).click();

  await expect(page.getByText("確かめています…", { exact: true })).toBeVisible();
  await expect(page.locator(".rule-checking")).toHaveCount(sampleRuleCount);
  await expect(checkStatus(page)).toHaveText("確かめています");
  await expect(page.getByRole("list", { name: "ルールの確認", exact: true })).toHaveCount(0);
  await expect(recheckButton(page)).toHaveCount(0);
  await expect(page.getByRole("list", { name: "層", exact: true }).locator(":scope > li")).toHaveCount(layers.length);

  release();

  await expect(page.getByText("4件中 1件を守れています", { exact: true })).toBeVisible();
  await expect(page.getByText("確かめています…", { exact: true })).toHaveCount(0);
  await expect(checkStatus(page)).toHaveText("確かめました");
  expect(asked).toHaveLength(askedTwice);
  // 押したボタンは確かめる間は消えるので、出し直したボタンにフォーカスを戻す
  await expect(recheckButton(page)).toBeFocused();
});

// atlas.yml を直した後に、その場で確かめられる
test("書き方の誤りを直してから押すと、ルールの結果と直した atlas.yml を出す", async ({ page }) => {
  const { release } = await openThenRecheck(page, invalidRules, sampleRules);
  release();
  const problems = page.getByRole("list", { name: "atlas.yml の書き方が違います" });
  await expect(problems).toBeVisible();

  await recheckButton(page).click();

  await expect(page.getByText("4件中 3件を守れています", { exact: true })).toBeVisible();
  await expect(problems).toHaveCount(0);
  await expect(page.getByRole("list", { name: "atlas.yml の中身" }).getByRole("listitem")).toHaveText(
    sourceLines.map((line, i) => `${i + 1}${line}`),
  );
  await expect(page.getByRole("list", { name: "層", exact: true })).toBeVisible();
});

test("確かめ直せなければ、理由を出し、もう一度読み込める", async ({ page }) => {
  const { asked, release } = await openThenRecheck(page, sampleRules, serverError);
  release();

  await recheckButton(page).click();

  await expect(page.getByRole("heading", { name: "ルールを確かめられませんでした", level: 2 })).toBeVisible();
  await expect(page.getByRole("button", { name: "もう一度読み込む" })).toBeFocused();
  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect.poll(() => asked.length).toBe(askedTwice + 1);
});
