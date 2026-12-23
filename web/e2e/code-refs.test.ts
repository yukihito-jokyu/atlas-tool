import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { CodeResponse, CodeToken } from "../src/api-types";
import { answerCode, sampleCode, servicePath } from "./code-server";
import { fileBox, fileHash, hashParams, pricePath } from "./file-map-helpers";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;
const repositoryPath = "internal/order/repository.go";
const serviceRefs = expected.refs.filter((ref) => ref.file === servicePath);
const calcTotal = expected.functions.find((fn) => fn.file === pricePath && fn.name === "CalcTotal");
const repository = expected.types.find((type) => type.file === repositoryPath && type.name === "Repository");
// service.go の、PlaceOrder の行、fmt.Errorf の行、o.Total と o.Items の行
const placeOrderLine = 18;
const errorfLine = 20;
const totalLine = 23;
// 送ったことがわかるよう、欄に収まらない長さにする
const longLines = 200;
const farLine = 190;
const nearLine = 3;

function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

function line(page: Page, n: number) {
  return code(page).locator(`[data-line="${n}"]`);
}

async function open(page: Page, more: Record<string, string> = {}, body = sampleCode) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, (file) => ({ status: ok, json: body(file) }));
  await page.goto(fileHash(servicePath, more));
  await expect(code(page).getByRole("heading")).toBeVisible();
}

// 2 行目と farLine 行目に、nearLine 行目を指す名前がある、同じファイルの長いコード
function longCode(): CodeResponse {
  const lines: CodeToken[][] = Array.from({ length: longLines }, (_, i) => [{ text: `// ${i + 1}`, kind: "comment" }]);
  lines[farLine - 1] = [
    { text: "var x ", kind: "" },
    { text: "Near", kind: "", definition: 0 },
  ];
  lines[1] = [{ text: "Top", kind: "", definition: 0 }];
  return {
    lines,
    functions: [],
    types: 1,
    changed: false,
    definitions: [{ file: servicePath, line: nearLine, function: "" }],
    uses: [],
  };
}

// 画面案 Fin-Main と Fin-MainDark の .rf の色
const looks = [
  { colorScheme: "light", ref: "rgb(10, 106, 222)" },
  { colorScheme: "dark", ref: "rgb(108, 200, 255)" },
] as const;

for (const look of looks) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("MAP-11。リポジトリの中で定義した名前に下線を付け、標準ライブラリの名前には付けない", async ({ page }) => {
      await open(page);

      await expect(code(page).getByRole("link")).toHaveText(serviceRefs.map((ref) => ref.name));
      // 18 行目の context.Context と error、20 行目の fmt.Errorf、23 行目のフィールドには付けない
      await expect(line(page, placeOrderLine).getByRole("link")).toHaveText(["Service", "Input", "Order"]);
      await expect(line(page, errorfLine).getByRole("link")).toHaveCount(0);
      await expect(line(page, totalLine).getByRole("link")).toHaveText(["CalcTotal"]);
      const ref = code(page).getByRole("link", { name: "CalcTotal" });
      await expect(ref).toHaveCSS("color", look.ref);
      await expect(ref).toHaveCSS("text-decoration-line", "underline");
      await expect(code(page)).toContainText("下線の名前を押すと、右の図で定義先のファイルを選びます。");
    });
  });
}

test("MAP-11。下線の名前を押すと、図で定義先のファイルを選び、関数の行に色を付ける。「戻る」で戻る", async ({
  page,
}) => {
  await open(page);

  await code(page).getByRole("link", { name: "CalcTotal" }).click();

  expect(hashParams(page)).toMatchObject({
    file: pricePath,
    function: calcTotal?.fullName,
    line: String(calcTotal?.startLine),
  });
  await expect(fileBox(page, pricePath)).toHaveAttribute("aria-pressed", "true");
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  await expect(line(page, Number(calcTotal?.startLine))).toHaveAttribute("data-selected", "true");

  await page.goBack();
  await expect(fileBox(page, servicePath)).toHaveAttribute("aria-pressed", "true");
  await expect(code(page).getByRole("heading")).toHaveText("internal / order / service.go");
});

test("MAP-11。型を押すと、そのファイルを選び、型の行を見せる。色は付けない", async ({ page }) => {
  await open(page, { function: "shop-api/internal/order.newOrder", line: "25" });

  await code(page).getByRole("link", { name: "Repository" }).click();

  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    unit: "file",
    file: repositoryPath,
    line: String(repository?.line),
  });
  await expect(fileBox(page, repositoryPath)).toHaveAttribute("aria-pressed", "true");
  await expect(line(page, Number(repository?.line))).toBeInViewport();
  await expect(code(page).locator("[data-selected]")).toHaveCount(0);
});

test("MAP-11。同じファイルの名前を押すと、その行へ送る", async ({ page }) => {
  await open(page, { line: String(farLine) }, longCode);
  await expect(line(page, farLine)).toBeInViewport();

  await code(page).getByRole("link", { name: "Near" }).click();

  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    unit: "file",
    file: servicePath,
    line: String(nearLine),
  });
  await expect(line(page, nearLine)).toBeInViewport();

  // URL が変わらない 2 度目も、その行へ送る
  await code(page)
    .locator(".code-body")
    .evaluate((body) => body.scrollTo({ top: body.scrollHeight }));
  await code(page).getByRole("link", { name: "Near" }).click();
  await expect(line(page, nearLine)).toBeInViewport();
});

for (const target of [servicePath, pricePath]) {
  test(`NAV-03。${target} の名前を押した後に「戻る」と、押す前に見ていた行に戻る`, async ({ page }) => {
    await open(page, {}, (file) =>
      file === servicePath
        ? { ...longCode(), definitions: [{ file: target, line: nearLine, function: "" }] }
        : { ...longCode(), definitions: [] },
    );
    await code(page)
      .locator(".code-body")
      .evaluate((body) => body.scrollTo({ top: body.scrollHeight }));
    await code(page).getByRole("link", { name: "Near" }).click();
    await expect(line(page, nearLine)).toBeInViewport();

    await page.goBack();

    await expect(code(page).getByRole("link", { name: "Near" })).toBeInViewport();
  });
}

// 手で書いた URL の file は、画面が作る URL と違い、/ を %2F にしていないことがある
test("MAP-11。URL の書き方が違っても、今見せている定義の名前を押すと、その行へ送る", async ({ page }) => {
  await open(page, { line: String(nearLine) }, longCode);
  await expect(line(page, nearLine)).toBeInViewport();
  await page.evaluate(() => {
    globalThis.location.hash = globalThis.location.hash.replaceAll("%2F", "/");
  });
  await code(page)
    .locator(".code-body")
    .evaluate((body) => body.scrollTo({ top: body.scrollHeight }));
  await expect(line(page, nearLine)).not.toBeInViewport();

  await code(page).getByRole("link", { name: "Near" }).click();

  await expect(line(page, nearLine)).toBeInViewport();
});

test("MAP-11。キーで欄を送り、Tab で下線の名前に移って Enter で押せる", async ({ page }) => {
  await open(page, {}, longCode);
  const body = code(page).locator(".code-body");

  // 描いた行に下線の名前があっても、欄そのものが Tab の順に入り、キーで送れる
  await code(page).getByRole("link", { name: "Top" }).focus();
  await page.keyboard.press("Shift+Tab");
  await expect(body).toBeFocused();
  await page.keyboard.press("End");
  await expect(line(page, longLines)).toBeInViewport();

  // Tab で回るのは、描いた行の名前だけ
  await page.keyboard.press("Tab");
  await expect(code(page).getByRole("link", { name: "Near" })).toBeFocused();
  await page.keyboard.press("Enter");

  await expect.poll(() => hashParams(page)).toMatchObject({ line: String(nearLine) });
  await expect(line(page, nearLine)).toBeInViewport();
});

// 型を押した後の URL の line は、図と一覧で選び直したファイルには使わない
test("MAP-11。型の行を見せた後に、図か一覧で選び直したファイルは、初めの行から見せる", async ({ page }) => {
  await open(page, { line: String(farLine) }, longCode);
  await expect(line(page, farLine)).toBeInViewport();

  await fileBox(page, pricePath).click();

  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: pricePath });
  await expect(line(page, 1)).toBeInViewport();

  await page.goBack();
  await expect(line(page, farLine)).toBeInViewport();
  await page
    .getByRole("region", { name: "ファイルの一覧" })
    .getByRole("treeitem", { name: /^price\.go/u })
    .click();

  await expect(code(page).getByRole("heading")).toHaveText("internal / order / price.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: pricePath });
  await expect(line(page, 1)).toBeInViewport();
});
