// 「構造のルール」の違反の場所を開く（#110）。画面案 Fin-RulesViolation
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { CodeResponse, RulesResponse } from "../src/api-types";
import { answerCode, tokensOf } from "./code-server";
import { hash, open, violatedRules } from "./rules-server";

const lineCount = 40;

// 違反の行に import を書いた、40 行のファイル。行は、violatedRules の違反の行と合わせる
const importsOf: Record<string, Record<number, string>> = {
  "internal/handler/order.go": { 7: "internal/db" },
  "internal/handler/quote.go": { 8: "internal/db" },
  "internal/model/order.go": { 4: "internal/handler", 5: "internal/order" },
};

function codeOf(file: string): CodeResponse {
  const imports = importsOf[file] ?? {};
  return {
    lines: Array.from({ length: lineCount }, (_, i) => {
      const imported = imports[i + 1];
      return tokensOf(imported === undefined ? `// ${i + 1}` : `\t"shop-api/${imported}"`);
    }),
    functions: [],
    types: 0,
    changed: false,
    definitions: [],
    uses: [],
  };
}

async function openViolations(page: Page, found: RulesResponse = violatedRules) {
  const asked = await answerCode(page, (file) => ({ status: 200, json: codeOf(file) }));
  await open(page, found);
  return asked;
}

function places(page: Page, rule: string) {
  return page.getByRole("list", { name: `${rule} の違反の場所` }).getByRole("link");
}

function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

function pointed(page: Page) {
  return code(page).locator('.code-line[aria-current="location"]');
}

const handlerRule = "handler は db を直接使わない";
const layerRule = "下の層から上の層を使わない";

// RUL-06。import の違反は、ファイルと行と import したフォルダを並べ、押すと、左の atlas.yml の代わりにその行を開く
test("違反の場所を並べ、押すと原因の行を左に開く", async ({ page }) => {
  const asked = await openViolations(page);

  await expect(places(page, handlerRule)).toHaveText([
    "internal/handler/order.go:7internal/db を import",
    "internal/handler/quote.go:8internal/db を import",
  ]);
  await expect(places(page, layerRule)).toHaveText([
    "internal/model/order.go:4internal/handler を import",
    "internal/model/order.go:5internal/order を import",
  ]);
  // テストがない違反は、理由のフォルダから「つながり」で開くので、場所を並べない
  await expect(page.getByRole("list", { name: "どのパッケージにもテストを置く の違反の場所" })).toHaveCount(0);
  await expect(page.getByText("違反の場所を押すと、原因の行を左に開きます。")).toBeVisible();
  await expect(page.getByRole("region", { name: "ルールの設定" })).toBeVisible();
  expect(asked).toEqual([]);

  await places(page, handlerRule).nth(1).click();

  await expect(page).toHaveURL(`${hash}&file=internal%2Fhandler%2Fquote.go&line=8`);
  await expect(page.getByRole("region", { name: "ルールの設定" })).toHaveCount(0);
  await expect(code(page).getByRole("heading", { level: 2 })).toHaveText("internal / handler / quote.go");
  await expect(pointed(page)).toHaveAttribute("data-line", "8");
  await expect(pointed(page)).toContainText('"shop-api/internal/db"');
  await expect(pointed(page)).toBeInViewport();
  await expect(places(page, handlerRule).nth(1)).toHaveAttribute("aria-current", "true");
  await expect(places(page, handlerRule).nth(0)).not.toHaveAttribute("aria-current");
  await expect(code(page).getByText("8行目の import が、ルールに違反しています。")).toBeVisible();
  await expect(code(page).getByRole("link", { name: "つながりで見る" })).toHaveAttribute(
    "href",
    "#/graph?project=shop-api&unit=file&file=internal%2Fhandler%2Fquote.go&line=8",
  );
  expect(asked).toEqual(["internal/handler/quote.go"]);
});

test("同じファイルの別の違反に移るときは、コードを読み直さずに行を移す", async ({ page }) => {
  const asked = await openViolations(page);

  await places(page, layerRule).nth(0).click();
  await expect(pointed(page)).toHaveAttribute("data-line", "4");
  await places(page, layerRule).nth(1).click();

  await expect(pointed(page)).toHaveAttribute("data-line", "5");
  await expect(code(page).getByText("5行目の import が、ルールに違反しています。")).toBeVisible();
  expect(asked).toEqual(["internal/model/order.go"]);
});

// atlas.yml へ戻ったときに、フォーカスを BODY に落とさない。ブラウザの「戻る」では、開いていた行に戻る
test("「atlas.yml へ戻る」で atlas.yml の表示に戻り、ブラウザの「戻る」で違反の行に戻る", async ({ page }) => {
  await openViolations(page);
  await places(page, handlerRule).nth(1).click();
  await expect(pointed(page)).toHaveAttribute("data-line", "8");

  await page.getByRole("link", { name: "atlas.yml へ戻る" }).click();

  await expect(page).toHaveURL(hash);
  await expect(page.getByRole("region", { name: "ルールの設定" })).toBeVisible();
  await expect(code(page)).toHaveCount(0);
  await expect(places(page, handlerRule).nth(1)).not.toHaveAttribute("aria-current");
  await expect(page.locator(".rules-side")).toBeFocused();

  await page.goBack();
  await expect(pointed(page)).toHaveAttribute("data-line", "8");
});

// 解析の後にファイルを消したときなど、コードを読めなくても atlas.yml へ戻れる
test("コードを読めなくても、「atlas.yml へ戻る」で戻れる", async ({ page }) => {
  await answerCode(page, () => ({ status: 500, json: {} }));
  await open(page, violatedRules);
  await places(page, handlerRule).first().click();
  await expect(page.getByRole("heading", { name: "コードを読み込めませんでした" })).toBeVisible();

  await page.getByRole("link", { name: "atlas.yml へ戻る" }).click();

  await expect(page).toHaveURL(hash);
  await expect(page.getByRole("region", { name: "ルールの設定" })).toBeVisible();
  await expect(page.locator(".rules-side")).toBeFocused();
});

// 直して確かめ直した後などに、URL の場所がどの違反にも当たらなければ、atlas.yml を出したままにする
test("URL の場所が違反でなければ、atlas.yml を出す", async ({ page }) => {
  const asked = await answerCode(page, (file) => ({ status: 200, json: codeOf(file) }));
  await open(page, violatedRules);
  await page.goto(`${hash}&file=internal%2Fhandler%2Fquote.go&line=9`);

  await expect(page.getByRole("region", { name: "ルールの設定" })).toBeVisible();
  await expect(code(page)).toHaveCount(0);
  expect(asked).toEqual([]);
});

// 同じ import の行が 2 つのルールに違反していれば、どちらの場所も開いた場所として示す
test("2 つのルールに違反する行を開くと、どちらの場所も開いた場所として示す", async ({ page }) => {
  const modelRule = "model はほかの internal を使わない";
  const twice = structuredClone(violatedRules);
  const [layer, , model] = twice.results ?? [];
  if (layer === undefined || model === undefined) {
    throw new Error("violatedRules にルールがありません");
  }
  model.violations = (layer.violations ?? []).slice(0, 1);
  await openViolations(page, twice);

  await places(page, modelRule).first().click();

  await expect(pointed(page)).toHaveAttribute("data-line", "4");
  await expect(places(page, modelRule).first()).toHaveAttribute("aria-current", "true");
  await expect(places(page, layerRule).first()).toHaveAttribute("aria-current", "true");
  await expect(places(page, layerRule).nth(1)).not.toHaveAttribute("aria-current");
});
