// 「構造のルール」の「もう一度確かめる」（#109）。画面案 Fin-RulesChecking
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { RulesResponse } from "../src/api-types";
import {
  hash,
  invalidRules,
  layers,
  missingRules,
  sampleRules,
  sourceLines,
  unreadableRules,
  violatedRules,
} from "./rules-server";
import { answer } from "./switch-server";

const serverError = 500;
const notFound = 404;
const notAnalyzed = { status: 409, json: { problem: "notAnalyzed" } };
// 開いたときと、「もう一度確かめる」を押したとき
const askedTwice = 2;
// testdata/sample の atlas.yml のルールの数
const sampleRuleCount = 4;
// 答えが早く来ても枠を出す長さ。タイマーと時計の丸め方の違いで数ミリ秒短く測れることがあるので、少し緩める
const checkingAtLeastMs = 290;

// 開いたときは first を返し、押した後は、release を呼ぶまで待ってから next を返す
async function openThenRecheck(
  page: Page,
  first: RulesResponse,
  next: RulesResponse | number | { status: number; json: unknown },
) {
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
    if (typeof next === "number") {
      await route.fulfill({ status: next });
      return;
    }
    await route.fulfill("status" in next ? next : { json: next });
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

// 確かめ直した答えが何でも読み上げるよう、ルールの欄の外に置く
function checkStatus(page: Page) {
  return page.getByRole("main").getByRole("status");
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

// 確かめ直すと、答えによってはルールの欄ごと替わる。それでもフォーカスを画面に残し、確かめ終えたことを読み上げる
for (const [name, next, heading] of [
  ["atlas.yml がない", missingRules, "atlas.yml がありません"],
  ["atlas.yml を読めない", unreadableRules("directory"), "atlas.yml を読めません"],
  ["プロジェクトがない", notFound, "プロジェクトが見つかりません"],
  ["解析の結果がない", notAnalyzed, "使える解析の結果がありません"],
] as const) {
  test(`確かめ直して${name}ときも、フォーカスを画面に残し、確かめ終えたことを読み上げる`, async ({ page }) => {
    const { release } = await openThenRecheck(page, sampleRules, next);
    await recheckButton(page).click();
    await expect(checkStatus(page)).toHaveText("確かめています");
    const status = await checkStatus(page).elementHandle();

    release();

    await expect(page.getByRole("heading", { name: heading, level: 2 })).toBeVisible();
    await expect(checkStatus(page)).toHaveText("確かめました");
    // 中身を入れて置き直した output は読み上げないことがあるので、確かめている間のものが残っていること
    expect(await status?.evaluate((element) => element.isConnected)).toBe(true);
    await expect(page.getByRole("main").locator(":focus")).toHaveCount(1);
  });
}

// 来たらすぐ消すと、枠が一瞬だけ出てちらつく
for (const [name, next] of [
  ["確かめられた", violatedRules],
  ["確かめ直せなかった", serverError],
] as const) {
  test(`${name}答えが早く来ても、枠を出したままにする`, async ({ page }) => {
    const { release } = await openThenRecheck(page, sampleRules, next);
    release();
    await expect(recheckButton(page)).toBeVisible();

    // 枠が一瞬で消えても見落とさないよう、描き替えるたびに調べる
    const shownMs = await page.evaluate(
      async (label) =>
        await new Promise<number>((resolve) => {
          let shownAt: number | undefined;
          const observer = new MutationObserver(() => {
            const shown = document.body.textContent.includes(label);
            if (shown && shownAt === undefined) {
              shownAt = performance.now();
            } else if (!shown && shownAt !== undefined) {
              observer.disconnect();
              resolve(performance.now() - shownAt);
            }
          });
          observer.observe(document.body, { subtree: true, childList: true, characterData: true });
          const button = [...document.querySelectorAll("button")].find((b) => b.textContent === "もう一度確かめる");
          button?.click();
        }),
      "確かめています…",
    );

    expect(shownMs).toBeGreaterThanOrEqual(checkingAtLeastMs);
  });
}

// 幅 480px 以下では、見出しの行が折り返し、ルールの行も高くなる
const phone = 390;
const wrapped = 480;
const wide = 1280;
const widths = [phone, wrapped, wide];
// ボタンを、窓の下の端からこれだけ上に出す
const fromBottom = 100;

// 押したボタンが動かないよう、フォーカスを預けるときも戻すときも、ページを送らない
for (const width of widths) {
  test(`幅 ${width}px で、押してもページを送らない`, async ({ page }) => {
    await page.setViewportSize({ width, height: 700 });
    const { release } = await openThenRecheck(page, sampleRules, sampleRules);
    // ボタンが窓の下の方に見える所まで送る
    await recheckButton(page).evaluate((button, below) => {
      window.scrollTo(0, button.getBoundingClientRect().bottom + window.scrollY - window.innerHeight + below);
    }, fromBottom);
    const scrolled = await page.evaluate(() => window.scrollY);

    await recheckButton(page).click();

    await expect(page.getByText("確かめています…", { exact: true })).toBeVisible();
    expect(await page.evaluate(() => window.scrollY)).toBe(scrolled);
    release();
    await expect(recheckButton(page)).toBeFocused();
    expect(await page.evaluate(() => window.scrollY)).toBe(scrolled);
  });
}

for (const width of widths) {
  for (const [name, rules] of [
    ["ない", sampleRules],
    ["ある", violatedRules],
  ] as const) {
    test(`幅 ${width}px で、違反が${name}ときも、確かめている間に層の図を動かさない`, async ({ page }) => {
      await page.setViewportSize({ width, height: 900 });
      const { release } = await openThenRecheck(page, rules, rules);
      const layerMap = page.getByRole("list", { name: "層", exact: true });
      // ページの送りに左右されないよう、右の欄の上端から測る
      const layerMapTop = async () =>
        await layerMap.evaluate((map) =>
          Math.round(map.getBoundingClientRect().top - (map.closest(".rules-check")?.getBoundingClientRect().top ?? 0)),
        );
      await expect(recheckButton(page)).toBeVisible();
      // 字は読み込むまで別の字で出すので、読み込んでから測る。ボタンを出す前に待つと、まだ読み込み始めていないことがある
      await page.evaluate(async () => await document.fonts.ready);
      const before = await layerMapTop();

      await recheckButton(page).click();

      await expect(page.getByText("確かめています…", { exact: true })).toBeVisible();
      expect(await layerMapTop()).toBe(before);
      release();
      await expect(recheckButton(page)).toBeVisible();
      expect(await layerMapTop()).toBe(before);
    });
  }
}
