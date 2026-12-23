// 「注意するファイル」のフォルダとテストの有無の絞り込み（#101）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { answer, codeHead, hash, orderPath, pricePath, rows } from "./hotspots-server";

const quotePath = "internal/order/quote.go";
const discountPath = "internal/order/discount.go";
const servicePath = "internal/order/service.go";
// internal/order の下の行の数
const orderFolderRows = 4;

// コードの見出しは、パスを「 / 」で区切る
const heading = (path: string) => path.replaceAll("/", " / ");

function menuButton(page: Page, name: string) {
  return page.getByRole("button", { name: new RegExp(`^${name} `, "u") });
}

async function choose(page: Page, name: string, label: string) {
  await menuButton(page, name).click();
  await page.getByRole("menu", { name }).getByRole("menuitem", { name: label, exact: true }).click();
}

// 行ごとの「順」と「注意度」
async function rankAndScore(page: Page) {
  return await rows(page).evaluateAll((trs) =>
    trs.map((tr) => {
      const cells = [...tr.querySelectorAll("td")].map((td) => td.textContent);
      return `${cells[0]} ${tr.querySelector(".hotspot-file button")?.textContent} ${cells[3]}`;
    }),
  );
}

test("HOT-05。フォルダとテストの有無を組み合わせて絞り込み、順と注意度は絞り込む前のままにする", async ({ page }) => {
  await answer(page);
  await page.goto(hash);

  await expect(menuButton(page, "フォルダ")).toHaveText("フォルダ: すべて");
  await expect(menuButton(page, "テスト")).toHaveText("テスト: すべて");

  // フォルダは、行のファイルがあるフォルダと、その親
  await menuButton(page, "フォルダ").click();
  await expect(page.getByRole("menu", { name: "フォルダ" }).getByRole("menuitem")).toHaveText([
    "すべて",
    "internal",
    "internal/gen",
    "internal/handler",
    "internal/model",
    "internal/order",
  ]);
  await page.getByRole("menuitem", { name: "internal/order", exact: true }).click();
  await expect(menuButton(page, "フォルダ")).toHaveText("フォルダ: internal/order");
  await expect(menuButton(page, "フォルダ")).toBeFocused();
  await expect
    .poll(async () => await rankAndScore(page))
    .toEqual([`2 ${pricePath} 28`, `3 ${servicePath} 22`, `5 ${quotePath} 12`, `6 ${discountPath} 10.5`]);
  await expect(page.getByText("4ファイル中 4件")).toBeVisible();
  // 選んでいたファイルが外れたら、絞り込んだ中で注意度の最も高いファイルを選ぶ
  await expect(codeHead(page)).toHaveText(heading(pricePath));

  await choose(page, "テスト", "なし");
  await expect(menuButton(page, "テスト")).toHaveText("テスト: なし");
  await expect.poll(async () => await rankAndScore(page)).toEqual([`5 ${quotePath} 12`, `6 ${discountPath} 10.5`]);
  await expect(codeHead(page)).toHaveText(heading(quotePath));
  expect(new URL(page.url()).hash).toContain("folder=internal%2Forder");
  expect(new URL(page.url()).hash).toContain("tests=untested");

  // 並べ方を変えても、順は絞り込む前の、その並べ方での順にする
  await page.getByRole("button", { name: "変更の多さ" }).click();
  await expect.poll(async () => await rankAndScore(page)).toEqual([`4 ${quotePath} 12`, `5 ${discountPath} 10.5`]);

  // 開き直しても同じ条件で出し、「戻る」で 1 つ前の条件に戻る
  await page.reload();
  await expect.poll(async () => await rankAndScore(page)).toEqual([`4 ${quotePath} 12`, `5 ${discountPath} 10.5`]);
  await page.goBack();
  await page.goBack();
  await expect(menuButton(page, "テスト")).toHaveText("テスト: すべて");
  await expect(rows(page)).toHaveCount(orderFolderRows);

  // すべてに戻すと、URL から外す
  await choose(page, "フォルダ", "すべて");
  expect(new URL(page.url()).hash).not.toContain("folder=");
  await expect(rows(page).first()).toContainText(orderPath);
});

test("HOT-05。テストのあるファイルだけにすると、テストのあるファイルを出す", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&tests=tested`);

  await expect.poll(async () => await rankAndScore(page)).toEqual([`2 ${pricePath} 28`, `3 ${servicePath} 22`]);
});

test("NAV-06。絞り込んで 0 件のときは、そのことと条件を変えることを出す", async ({ page }) => {
  await answer(page);
  await page.goto(hash);

  await choose(page, "フォルダ", "internal/model");
  await expect(rows(page)).toHaveCount(1);
  await choose(page, "テスト", "あり");

  await expect(page.getByText("条件に合うファイルはありません")).toBeVisible();
  await expect(
    page.getByText("internal/model の下に、テストがあるファイルはありません。フォルダかテストの条件を変えてください。"),
  ).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "コード" })).toHaveCount(0);
  // 条件を変えられるよう、メニューは残す
  await expect(menuButton(page, "テスト")).toBeFocused();
  await choose(page, "テスト", "すべて");
  await expect(rows(page)).toHaveCount(1);
  await expect(codeHead(page)).toHaveText(heading(orderPath));
});

test("HOT-06。絞り込みで一度 0 件になっても、出していた件数を減らさない", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&folder=internal%2Fgen`);

  await page.getByRole("button", { name: "続きを見る" }).click();
  await expect(page.getByText("44ファイル中 40件")).toBeVisible();
  await choose(page, "テスト", "あり");
  await expect(page.getByText("条件に合うファイルはありません")).toBeVisible();
  await choose(page, "テスト", "すべて");

  await expect(page.getByText("44ファイル中 40件")).toBeVisible();
});

for (const [name, param] of [
  ["テスト", "tests=hide"],
  ["フォルダ", "folder=nothing"],
  ["テスト", "tests="],
  ["フォルダ", "folder="],
] as const) {
  test(`HOT-05。URL の ${param} を開いて「すべて」を選ぶと、URL から外す`, async ({ page }) => {
    await answer(page);
    await page.goto(`${hash}&${param}`);
    await expect(rows(page).first()).toContainText(orderPath);

    await choose(page, name, "すべて");

    await expect(page).not.toHaveURL(new RegExp(param, "u"));
  });
}

test("HOT-05。解析の結果にないフォルダは、すべてとして扱う", async ({ page }) => {
  await answer(page);
  await page.goto(`${hash}&folder=nothing`);

  await expect(menuButton(page, "フォルダ")).toHaveText("フォルダ: すべて");
  await expect(rows(page).first()).toContainText(orderPath);
});

// 画面のいちばん狭い幅と、メニューを行の左ではなくボタンの左に揃え始める幅から、テストのボタンが右に寄った幅まで
const narrowest = 320;
const buttonAligned = 480;
const middle = 500;
const wide = 540;

for (const [name, width] of [
  ["フォルダ", narrowest],
  ["テスト", narrowest],
  ["フォルダ", middle],
  ["テスト", buttonAligned],
  ["テスト", middle],
  ["テスト", wide],
] as const) {
  test(`幅 ${width}px でも、${name}のメニューは画面に収まる`, async ({ page }) => {
    await page.setViewportSize({ width, height: 640 });
    await answer(page);
    await page.goto(hash);

    await menuButton(page, name).click();
    const box = await page.getByRole("menu", { name }).boundingBox();
    expect(box?.x).toBeGreaterThanOrEqual(0);
    expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(width);
  });
}

test("幅 320px でも、長いフォルダを選んだボタンは画面に収まる", async ({ page }) => {
  const width = 320;
  await page.setViewportSize({ width, height: 640 });
  await answer(page);
  await page.goto(`${hash}&folder=internal%2Fhandler&tests=untested`);

  await expect(menuButton(page, "フォルダ")).toHaveAccessibleName("フォルダ internal/handler");
  const box = await menuButton(page, "フォルダ").boundingBox();
  expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(width);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
});
