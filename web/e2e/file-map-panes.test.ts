import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeResponse } from "../src/api-types";
import { answerCode } from "./code-server";
import {
  expectBoxes,
  fileBox,
  fileHash,
  hashParams,
  openFile,
  pricePath,
  rectOf,
  servicePath,
} from "./file-map-helpers";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;
const conflict = 409;
// 送ったことがわかるよう、欄に収まらない長さにする
const longLines = 300;
const readingLine = 150;
const functionLine = 250;
const lineHeight = 22;

test.use({ viewport: { width: 1440, height: 900 } });

function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

function tree(page: Page) {
  return page.getByRole("region", { name: "ファイルの一覧" });
}

function button(page: Page, name: string) {
  return page.getByRole("button", { name, exact: true });
}

function longCode(): CodeResponse {
  return {
    lines: Array.from({ length: longLines }, (_, i) => [{ text: `// ${i + 1}`, kind: "comment" }]),
    functions: [{ fullName: "far", startLine: functionLine, endLine: functionLine }],
    types: 0,
    changed: false,
    definitions: [],
  };
}

async function openLong(page: Page, file = servicePath) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, () => ({ status: ok, json: longCode() }));
  await page.goto(fileHash(file));
  await expect(code(page).getByRole("heading")).toBeVisible();
}

async function widthOf(page: Page) {
  return (await rectOf(page.locator(".map-card"))).width;
}

async function expectSelectedInView(page: Page, path: string) {
  await expect
    .poll(async () => {
      const area = await rectOf(page.locator(".map-scroll"));
      const box = await rectOf(fileBox(page, path));
      return box.x >= area.x && box.x + box.width <= area.x + area.width;
    })
    .toBe(true);
}

for (const pane of [
  { region: code, close: "コードを閉じる", open: "コードを開く", other: tree },
  { region: tree, close: "ファイルの一覧をたたむ", open: "ファイルの一覧を開く", other: code },
]) {
  test(`MAP-03、MAP-04。「${pane.close}」で図を広げ、「${pane.open}」で戻す。キーボードだけででき、フォーカスは代わりのボタンへ移る`, async ({
    page,
  }) => {
    await openFile(page, servicePath);
    await expectBoxes(page, servicePath);
    const before = await widthOf(page);
    const url = page.url();
    const paneWidth = (await rectOf(pane.region(page))).width;
    await expect(button(page, pane.close)).toHaveAttribute("aria-expanded", "true");
    await expect(button(page, pane.open)).toHaveCount(0);

    await button(page, pane.close).focus();
    await page.keyboard.press("Enter");

    await expect(pane.region(page)).toHaveCount(0);
    await expect(pane.other(page)).toBeVisible();
    await expect(button(page, pane.close)).toHaveCount(0);
    await expect(button(page, pane.open)).toBeFocused();
    await expect(button(page, pane.open)).toHaveAttribute("aria-expanded", "false");
    expect(await widthOf(page)).toBeGreaterThanOrEqual(before + paneWidth);
    expect(page.url()).toBe(url);

    await page.keyboard.press("Space");

    await expect(pane.region(page)).toBeVisible();
    await expect(button(page, pane.close)).toBeFocused();
    await expect(button(page, pane.open)).toHaveCount(0);
    expect(await widthOf(page)).toBe(before);
  });
}

test("MAP-03、MAP-04。両方を閉じたまま、図の箱で選び直せる。開くと、選び直したファイルのコードと一覧が出る", async ({
  page,
}) => {
  await openFile(page, servicePath);
  await button(page, "コードを閉じる").click();
  await button(page, "ファイルの一覧をたたむ").click();
  const [card, main] = await Promise.all([rectOf(page.locator(".map-card")), rectOf(page.getByRole("main"))]);
  const padding = 24;
  expect(card.width).toBe(main.width - padding - padding);

  await fileBox(page, pricePath).click();

  await expectBoxes(page, pricePath);
  await expect(code(page)).toHaveCount(0);
  await expect(tree(page)).toHaveCount(0);

  await button(page, "コードを開く").click();
  await button(page, "ファイルの一覧を開く").click();

  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  await expect(page.getByRole("treeitem", { name: /^price\.go /u })).toHaveAttribute("aria-current", "true");
});

test("MAP-03。閉じて開くと、読んでいた行に戻る", async ({ page }) => {
  await openLong(page);
  const line = code(page).locator(`[data-line="${readingLine}"]`);
  await page.locator(".code-body").evaluate((element, top) => element.scrollTo({ top }), readingLine * lineHeight);
  await expect(line).toBeInViewport();

  await button(page, "コードを閉じる").click();
  await page.getByRole("switch", { name: "影響範囲を色で示す" }).click();
  await button(page, "コードを開く").click();

  await expect(line).toBeInViewport();
});

test("MAP-03。閉じている間に関数を選ぶ URL へ移っても、開くとその関数の行を見せる", async ({ page }) => {
  await openLong(page);
  await button(page, "コードを閉じる").click();

  await page.goto(fileHash(pricePath, { function: "far", line: String(functionLine) }));
  await expect(fileBox(page, pricePath)).toHaveAttribute("aria-pressed", "true");
  await button(page, "コードを開く").click();

  await expect(code(page).locator(`[data-line="${functionLine}"]`)).toBeInViewport();
});

test("MAP-04。一覧をたたんで開いても、開いたフォルダと絞り込みが残る", async ({ page }) => {
  await openFile(page, servicePath);
  await page.getByRole("treeitem", { name: /^cmd\/api /u }).click();
  await page.getByRole("searchbox", { name: "フォルダを絞る" }).fill("cmd");
  await expect(page.getByRole("treeitem", { name: /^main\.go /u })).toBeVisible();

  await button(page, "ファイルの一覧をたたむ").click();
  await button(page, "ファイルの一覧を開く").click();

  await expect(page.getByRole("searchbox", { name: "フォルダを絞る" })).toHaveValue("cmd");
  await expect(page.getByRole("treeitem", { name: /^main\.go /u })).toBeVisible();
});

test("MAP-04。一覧をたたんでいる間に選び直したファイルの行を、開いたときに見せる", async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 500 });
  await openFile(page, "cmd/api/main.go");
  await expect(page.getByRole("treeitem", { name: /^main\.go /u })).toBeInViewport();
  await button(page, "ファイルの一覧をたたむ").click();

  await page.goto(fileHash("internal/payment/client.go"));
  await expect(fileBox(page, "internal/payment/client.go")).toHaveAttribute("aria-pressed", "true");
  await button(page, "ファイルの一覧を開く").click();

  await expect(page.getByRole("treeitem", { name: /^client\.go /u })).toBeInViewport();
});

test("MAP-14。閉じて図が広がっても、開いて狭くなっても、選んだ箱が図の欄の中に見える", async ({ page }) => {
  await openFile(page, expected.firstFile);
  await expectSelectedInView(page, expected.firstFile);

  await button(page, "コードを閉じる").click();
  await button(page, "ファイルの一覧をたたむ").click();
  await expectSelectedInView(page, expected.firstFile);

  await button(page, "ファイルの一覧を開く").click();
  await button(page, "コードを開く").click();
  await expectSelectedInView(page, expected.firstFile);
});

test("ファイルの単位で閉じていても、ディレクトリの単位では一覧を出し、たたむボタンは出さない。戻ると閉じたままにする", async ({
  page,
}) => {
  await openFile(page, servicePath);
  await button(page, "ファイルの一覧をたたむ").click();
  await button(page, "コードを閉じる").click();

  await button(page, "ディレクトリ").click();

  await expect(page.getByRole("tree", { name: "フォルダとファイル" })).toBeVisible();
  await expect(page.getByRole("button", { name: /を閉じる|をたたむ|を開く/u })).toHaveCount(0);

  await button(page, "ファイル").click();

  await expectBoxes(page, servicePath);
  await expect(tree(page)).toHaveCount(0);
  await expect(code(page)).toHaveCount(0);
  expect(Object.keys(hashParams(page)).toSorted()).toStrictEqual(["file", "project", "unit"]);
});

test("コードを閉じているときに解析の結果を読めなくなったら、理由を図の場所に出す", async ({ page }) => {
  await openFile(page, servicePath);
  await button(page, "コードを閉じる").click();
  await answerCode(page, () => ({ status: conflict, json: { problem: "notAnalyzed" } }));
  await page.route("/api/projects/*/file-map*", (route) =>
    route.fulfill({ status: conflict, json: { problem: "notAnalyzed" } }),
  );
  const reason = page.getByRole("heading", { name: "使える解析の結果がありません", level: 2 });

  await fileBox(page, pricePath).click();
  await expect(reason).toBeVisible();

  await button(page, "コードを開く").click();
  await expect(reason).toHaveCount(1);
  await expect(button(page, "コードを閉じる")).toBeFocused();
});

test("一覧をたたんでいるときに解析の結果を読めなくなったら、出すもののない一覧を開くボタンも出さない", async ({
  page,
}) => {
  await openFile(page, servicePath);
  await button(page, "ファイルの一覧をたたむ").click();
  await expect(button(page, "ファイルの一覧を開く")).toBeVisible();
  // 最後の解析は済んでいても、保存した結果を読めないプロジェクト
  await page.route(/\/api\/projects\/market-api\/(?:files|code|file-map)/u, (route) =>
    route.fulfill({ status: conflict, json: { problem: "notAnalyzed" } }),
  );

  await page.goto(fileHash(servicePath, { project: "market-api" }));

  await expect(page.getByRole("heading", { name: "使える解析の結果がありません" })).toBeVisible();
  await expect(button(page, "ファイルの一覧を開く")).toBeHidden();
});

test("MAP-14。一覧をたたんでいて、出すファイルがなくても、一覧を開いて選べる", async ({ page }) => {
  await openFile(page, servicePath);
  await button(page, "ファイルの一覧をたたむ").click();

  await page.goto(fileHash("internal/order/missing.go"));
  await expect(page.getByRole("heading", { name: "図に出せるファイルがありません", level: 2 })).toBeVisible();
  await button(page, "ファイルの一覧を開く").click();
  await page.getByRole("treeitem", { name: /^price\.go /u }).click();

  await expectBoxes(page, pricePath);
});

test("MAP-04。左のメニューは、アイコンだけにし、名前は支援技術と、指したときに伝える", async ({ page }) => {
  await openFile(page, servicePath);
  const links = page.getByRole("navigation", { name: "機能" }).getByRole("link");
  const count = 7;
  const menuWidth = 64;

  await expect(links).toHaveCount(count);
  await expect(links).toHaveText(Array.from({ length: count }, () => ""));
  await expect(links.locator("svg")).toHaveCount(count);
  await expect(links.first()).toHaveAccessibleName("つながり");
  await expect(links.first()).toHaveAttribute("title", "つながり");
  expect((await rectOf(page.getByRole("navigation", { name: "機能" }))).width).toBe(menuWidth);
});
