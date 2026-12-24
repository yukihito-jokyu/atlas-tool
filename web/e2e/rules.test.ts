// 「構造のルール」（#13）。画面案 Fin-Rules
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import {
  endOfFileRules,
  hash,
  invalidRules,
  layers,
  lineBreakRules,
  misspelledRules,
  missingRules,
  open,
  sourceLines,
  uncheckedRules,
  unreadableRules,
  violatedRules,
} from "./rules-server";

const serverError = 500;
// 開いたときと、「もう一度読み込む」を押したとき
const loadedTwice = 2;

function rules(page: Page) {
  return page.getByRole("list", { name: "ルールの確認", exact: true }).getByRole("listitem");
}

function rule(page: Page, name: string) {
  return rules(page).filter({ hasText: name });
}

function source(page: Page) {
  return page.getByRole("list", { name: "atlas.yml の中身" }).getByRole("listitem");
}

// RUL-03。testdata/sample では、画面案のとおり、テストがない 3 件のほかは守れている
test("ルールごとに、守れているかと違反の数と理由を出す", async ({ page }) => {
  await open(page);

  await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
  await expect(page.getByText("4件中 3件を守れています", { exact: true })).toBeVisible();
  await expect(rules(page)).toHaveText([
    "下の層から上の層を使わない7件の import をすべて確かめました守れています",
    "handler は db を直接使わないinternal/handler が使うのは internal/auth と internal/order です守れています",
    "model はほかの internal を使わないinternal/model は、リポジトリの中のパッケージを import していません守れています",
    "どのパッケージにもテストを置くテストがない: cmd/api、internal/handler、internal/model3件の違反",
  ]);

  // テストがないパッケージは、つながりのディレクトリで、そのパッケージを選んで開く
  const untested = rule(page, "どのパッケージにもテストを置く").getByRole("link");
  await expect(untested).toHaveText(["cmd/api", "internal/handler", "internal/model"]);
  await untested.first().click();
  await expect(page).toHaveURL("/#/graph?project=shop-api&package=shop-api%2Fcmd%2Fapi");
});

// RUL-03。deny の A に当たるパッケージがなければ、守れているとしたまま、A の書き損じに気づけるように出す
test("deny の A に当たるパッケージがないときは、そう出す", async ({ page }) => {
  await open(page, misspelledRules);

  await expect(rule(page, "model はほかの internal を使わない")).toHaveText(
    "model はほかの internal を使わないinternal/models に当たるパッケージがありません。deny に書いたフォルダを確かめてください守れています",
  );
});

// RUL-03。import の違反は、行ごとに数え、理由には同じフォルダの組を 1 つにまとめて出す
test("import の違反の数と、違反している import のフォルダの組を出す", async ({ page }) => {
  await open(page, violatedRules);

  await expect(page.getByText("4件中 1件を守れています", { exact: true })).toBeVisible();
  await expect(rule(page, "下の層から上の層を使わない")).toHaveText(
    "下の層から上の層を使わない違反の import: internal/model → internal/handler、internal/model → internal/order2件の違反" +
      "internal/model/order.go:4internal/handler を importinternal/model/order.go:5internal/order を import",
  );
  await expect(rule(page, "handler は db を直接使わない")).toHaveText(
    "handler は db を直接使わない違反の import: internal/handler → internal/db2件の違反" +
      "internal/handler/order.go:7internal/db を importinternal/handler/quote.go:8internal/db を import",
  );
});

// RUL-01。左に atlas.yml を、行の番号とともに出す。メニューでは、今いる画面を示す
test("atlas.yml の中身を行ごとに出し、メニューの「構造のルール」を今いる画面にする", async ({ page }) => {
  await open(page);

  await expect(source(page)).toHaveText(sourceLines.map((line, i) => `${i + 1}${line}`));
  await expect(page.getByRole("region", { name: "ルールの設定" }).getByText("ルール 4")).toBeVisible();

  const menuLink = page.getByRole("navigation", { name: "機能" }).getByRole("link", { name: "構造のルール" });
  await expect(menuLink).toHaveAttribute("aria-current", "page");
  await expect(menuLink).toHaveAttribute("href", "#/rules?project=shop-api");
});

// RUL-04。層の図は atlas.yml の layers の順で、同じ層のフォルダは 1 段に並べる
test("層の図を、上の層から atlas.yml の順に出し、同じ層のフォルダを 1 段に並べる", async ({ page }) => {
  await open(page);

  const steps = page.getByRole("list", { name: "層", exact: true }).locator(":scope > li");
  await expect(steps).toHaveText(layers.map((folders, i) => `${i + 1}${folders.join("")}`));

  // 4 段目の [internal/auth, internal/payment, internal/db]
  const same = steps.filter({ hasText: "internal/auth" }).getByRole("listitem");
  await expect(same).toHaveText(["internal/auth", "internal/payment", "internal/db"]);
  const tops = await Promise.all((await same.all()).map(async (folder) => (await folder.boundingBox())?.y));
  expect(new Set(tops).size).toBe(1);

  // 段は上から順に、下へ並ぶ
  const stepTops = await Promise.all((await steps.all()).map(async (step) => (await step.boundingBox())?.y ?? 0));
  expect(stepTops).toEqual(stepTops.toSorted((a, b) => a - b));
});

// テストを解析しない設定では has-test を確かめず、違反にも、守れているにも数えない
test("テストを解析しない設定では、テストがあることのルールを確かめていないと出す", async ({ page }) => {
  await open(page, uncheckedRules);

  await expect(page.getByText("4件中 3件を守れています（1件は確かめていません）")).toBeVisible();
  await expect(rule(page, "どのパッケージにもテストを置く")).toHaveText(
    "どのパッケージにもテストを置くテストを解析しない設定なので、確かめていません。プロジェクトの設定でテストを解析すると確かめます確かめていません",
  );
  await expect(page.getByText("件の違反")).toHaveCount(0);
});

// RUL-08。書き方が違えば、誤りの行と理由を出し、ルールの結果と層の図は出さない
test("atlas.yml の書き方が違うときは、行と理由を出す", async ({ page }) => {
  await open(page, invalidRules);

  const found = page.getByRole("list", { name: "atlas.yml の書き方が違います" }).getByRole("listitem");
  await expect(found).toHaveText([
    "2行目rule は書けない鍵です。一番上には layers と rules を、ルールには name、kind、deny を書けます",
    "3行目フォルダの書き方が違います。リポジトリの一番上から / で区切って書き、. と .. や、import path に使えない文字を書かないでください",
    "YAML として読めません。字下げ、: の後の空白、かっこの閉じ忘れを確かめてください",
    "3行目書き方が違います",
  ]);
  await expect(page.getByRole("region", { name: "ルールの設定" }).getByText("誤り 4")).toBeVisible();

  // 誤りのある行に、色のほかに読み上げの文でも印を付ける
  await expect(source(page)).toHaveText(["1layers:", "2誤りのある行: rule: x", "3誤りのある行: # end"]);
  await expect(source(page).nth(0)).not.toHaveAttribute("data-marked");
  await expect(source(page).nth(1)).toHaveAttribute("data-marked", "true");

  await expect(page.getByRole("list", { name: "ルールの確認", exact: true })).toHaveCount(0);
  await expect(page.getByRole("list", { name: "層", exact: true })).toHaveCount(0);
});

// 部品は、最後の改行の後の行を指すことがある。右に出した行は、左にも出して印を付ける
test("誤りが最後の改行の後の行を指すときも、左にその行を出して印を付ける", async ({ page }) => {
  await open(page, endOfFileRules);

  const found = page.getByRole("list", { name: "atlas.yml の書き方が違います" }).getByRole("listitem");
  await expect(found).toHaveText([
    "2行目YAML として読めません。字下げ、: の後の空白、かっこの閉じ忘れを確かめてください",
  ]);
  await expect(source(page)).toHaveText(["1layers: [a, b", "2誤りのある行:"]);
  await expect(source(page).nth(1)).toHaveAttribute("data-marked", "true");
});

test("CR、CRLF、U+2028 も改行として行を分け、誤りの行に印を付ける", async ({ page }) => {
  await open(page, lineBreakRules);

  await expect(source(page)).toHaveText(["1誤りのある行: layers:", "2  - a", "3# x", "4誤りのある行: rule: x"]);
  await expect(source(page).last()).toHaveAttribute("data-marked", "true");
});

// 500 の「atlas が動いているか」ではなく、atlas.yml を読めない理由と、直したら開き直すことを出す
const unreadableTexts = [
  [
    "outside",
    "atlas.yml が、リポジトリの外か、絶対パスを指すリンクです。atlas は、リポジトリの中を相対パスで指すリンクだけをたどります。",
  ],
  ["loop", "atlas.yml のリンクが輪になっていて、指す先のファイルにたどり着けません。"],
  ["not-file", "atlas.yml が、ファイルでなく、フォルダなどになっています。"],
  ["too-large", "atlas.yml が 4MB より大きいので、読みません。"],
  ["someday", "atlas.yml を読めません。"],
];
for (const [reason = "", text = ""] of unreadableTexts) {
  test(`atlas.yml を読めないときは、理由（${reason}）を出す`, async ({ page }) => {
    await open(page, unreadableRules(reason));

    await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { name: "atlas.yml を読めません", level: 2 })).toBeVisible();
    await expect(page.getByText(`${text}直したら、この画面を開き直してください。`, { exact: true })).toBeVisible();
    await expect(page.getByRole("heading", { name: "ルールを確かめられませんでした" })).toHaveCount(0);
  });
}

// RUL-07 の画面（#111）を作るまでは、ないことと、置けば確かめられることだけを出す
test("atlas.yml がないときは、ないことを文で出す", async ({ page }) => {
  await open(page, missingRules);

  await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "atlas.yml がありません", level: 2 })).toBeVisible();
});

test("ルールを確かめられなければ、理由を出し、もう一度読み込める", async ({ page }) => {
  const { asked } = await open(page, serverError);

  await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "ルールを確かめられませんでした", level: 2 })).toBeVisible();
  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect.poll(() => asked.length).toBe(loadedTwice);
  await expect(page).toHaveURL(hash);
});
