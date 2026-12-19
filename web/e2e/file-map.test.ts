import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import {
  drawnLines,
  expectBoxes,
  expectedLines,
  fileBox,
  fileHash,
  fileLine,
  hashParams,
  openFile,
  pricePath,
  rectOf,
  servicePath,
} from "./file-map-helpers";
import { answerCode } from "./code-server";
import { sampleFileMap } from "./packages-server";

const handlerOrder = "internal/handler/order.go";
const serviceTest = "internal/order/service_test.go";
const mainPath = "cmd/api/main.go";
const unprocessable = 422;

async function xOf(page: Page, path: string) {
  return (await rectOf(fileBox(page, path))).x;
}

test("MAP-06。選んだファイルの前後を、使っている側は段を列にして左に、使われる側は右に出す", async ({ page }) => {
  await openFile(page, servicePath);

  await expectBoxes(page, servicePath);
  const used = (sampleFileMap(servicePath).used ?? []).map(({ path }) => path);
  expect(used).toHaveLength(expected.uses.filter((use) => use.file === servicePath).length);
  const [far, near, nearTest, selected] = await Promise.all(
    [mainPath, handlerOrder, serviceTest, servicePath].map(async (path) => await xOf(page, path)),
  );
  const right = await Promise.all(used.map(async (path) => await xOf(page, path)));
  expect(far).toBeLessThan(Number(near));
  expect(near).toBe(nearTest);
  expect(near).toBeLessThan(Number(selected));
  expect(new Set(right).size).toBe(1);
  expect(right[0]).toBeGreaterThan(Number(selected));
  expect((await drawnLines(page)).map((line) => line.split(" ").slice(0, -1).join(" "))).toStrictEqual(
    expectedLines(servicePath),
  );
});

test("MAP-02。左から、ファイルの一覧、コード、図を並べ、一覧では選んだファイルを示す", async ({ page }) => {
  await openFile(page, servicePath);

  const [tree, code, map] = await Promise.all([
    rectOf(page.getByRole("region", { name: "ファイルの一覧" })),
    rectOf(page.getByRole("region", { name: "コード" })),
    rectOf(page.locator(".map-card")),
  ]);
  expect(tree.x + tree.width).toBeLessThanOrEqual(code.x);
  expect(code.x + code.width).toBeLessThanOrEqual(map.x);
  await expect(page.getByRole("region", { name: "コード" }).getByRole("heading")).toHaveText(
    "internal / order / service.go",
  );
  await expect(page.getByRole("treeitem", { name: /^service\.go /u })).toHaveAttribute("aria-current", "true");
});

test("MAP-07。選択中、直接、間接、テストを、色のほかに、枠の形と文字で分け、線も太さと点線で分ける。凡例は図の下に出す", async ({
  page,
}) => {
  await openFile(page, servicePath);

  await expect(fileBox(page, servicePath)).toHaveCSS("border-top-width", "2px");
  await expect(fileBox(page, mainPath)).toHaveCSS("border-top-style", "dashed");
  await expect(fileBox(page, handlerOrder)).toHaveCSS("border-top-style", "solid");
  await expect(fileBox(page, serviceTest)).toHaveCSS("border-top-style", "solid");
  const impact = fileLine(page, handlerOrder, servicePath);
  const plain = fileLine(page, servicePath, "internal/model/order.go");
  const tested = fileLine(page, serviceTest, servicePath);
  await expect(impact).toHaveClass(/map-line-impact/u);
  await expect(fileLine(page, mainPath, handlerOrder)).toHaveClass(/map-line-impact/u);
  await expect(tested).toHaveClass(/map-line-test/u);
  await expect(plain).toHaveClass(/map-line-plain/u);
  await expect(impact).toHaveCSS("stroke-width", "3px");
  await expect(plain).toHaveCSS("stroke-width", "2px");
  await expect(plain).toHaveCSS("stroke-dasharray", "none");
  await expect(tested).not.toHaveCSS("stroke-dasharray", "none");

  const legend = page.getByRole("list", { name: "凡例" });
  await expect(legend.getByRole("listitem")).toHaveText([
    "使っている",
    "影響が伝わる",
    "選択中",
    "直接に影響",
    "間接に影響",
    "テスト",
  ]);
  const canvas = await rectOf(page.locator(".map-canvas"));
  expect((await rectOf(legend)).y).toBeGreaterThanOrEqual(canvas.y + canvas.height);
});

test("MAP-09。箱を押すと選び直し、コードと一覧も移る。「戻る」で前のファイルに戻る", async ({ page }) => {
  await openFile(page, servicePath);
  await expectBoxes(page, servicePath);

  await fileBox(page, pricePath).click();

  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: pricePath });
  await expectBoxes(page, pricePath);
  await expect(page.getByRole("treeitem", { name: /^price\.go /u })).toHaveAttribute("aria-current", "true");

  await page.goBack();

  await expectBoxes(page, servicePath);
  expect(hashParams(page).file).toBe(servicePath);
});

// 名前の全部は、箱のすぐ下に出す
const near = 12;

test("MAP-09。キーボードで箱に移って Enter で選び直し、フォーカスした箱は名前の全部を出す", async ({ page }) => {
  await openFile(page, servicePath);
  await expectBoxes(page, servicePath);
  const full = fileBox(page, handlerOrder).locator(".map-full");
  await expect(full).toBeHidden();

  await fileBox(page, handlerOrder).focus();
  await expect(full).toBeVisible();
  await expect(full).toHaveText(handlerOrder);
  // フォーカスしたまま別の箱を指しても、名前はそれぞれの箱の下に出る
  await fileBox(page, mainPath).hover();
  const [own, tip, other, otherTip] = await Promise.all(
    [fileBox(page, handlerOrder), full, fileBox(page, mainPath), fileBox(page, mainPath).locator(".map-full")].map(
      async (locator) => await rectOf(locator),
    ),
  );
  expect(Math.abs(Number(tip?.y) - (Number(own?.y) + Number(own?.height)))).toBeLessThan(near);
  expect(Math.abs(Number(otherTip?.y) - (Number(other?.y) + Number(other?.height)))).toBeLessThan(near);
  await page.keyboard.press("Enter");

  expect(hashParams(page).file).toBe(handlerOrder);
  await expect(fileBox(page, handlerOrder)).toHaveAttribute("aria-pressed", "true");
});

test("ファイルを選ばずに開いたときと、解析の結果にないファイルのときは、一覧から選ぶよう文で出す", async ({ page }) => {
  await openFile(page, "");
  await expect(page.getByRole("heading", { name: "ファイルを選んでいません", level: 2 })).toBeVisible();
  await expect(page.getByRole("tree", { name: "フォルダとファイル" })).toBeVisible();
  await expect(page.getByRole("region", { name: "コード" })).toHaveCount(0);

  await answerCode(page, () => ({ status: unprocessable, json: { problem: "notInAnalysis" } }));
  await page.goto(fileHash("internal/order/missing.go"));
  await expect(page.getByRole("heading", { name: "図に出せるファイルがありません", level: 2 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "このファイルは解析の結果にありません", level: 2 })).toBeVisible();
});

test("MAP-09。選び直して答えを待つ間は、前のファイルの図を選択中として出さず、前のコードも出さない", async ({
  page,
}) => {
  await openFile(page, servicePath);
  await expectBoxes(page, servicePath);
  const gate: { open?: () => void } = {};
  const held = new Promise<boolean>((resolve) => {
    gate.open = () => resolve(true);
  });
  await page.route(/\/api\/projects\/[^/]+\/(file-map|code)/u, async (route) => {
    await held;
    await route.fallback();
  });

  await fileBox(page, pricePath).click();

  expect(hashParams(page).file).toBe(pricePath);
  await expect(page.getByText("ファイルの図を読み込んでいます")).toBeVisible();
  await expect(page.locator(".map-box[aria-pressed=true]")).toHaveCount(0);
  await expect(page.getByRole("region", { name: "コード" })).toHaveCount(0);

  gate.open?.();

  await expectBoxes(page, pricePath);
  await expect(page.getByRole("region", { name: "コード" })).toBeVisible();
});
