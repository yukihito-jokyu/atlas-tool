import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { answerCode, serviceCode } from "./code-server";
import { answerPackages, sampleFiles } from "./packages-server";
import { answer } from "./switch-server";

function tree(page: Page) {
  return page.getByRole("tree", { name: "フォルダとファイル" });
}

async function open(page: Page, hash = "#/graph?project=shop-api") {
  await answer(page);
  await answerPackages(page);
  await page.goto(`/${hash}`);
  await expect(tree(page).getByRole("treeitem").first()).toBeVisible();
}

function item(page: Page, name: string) {
  return tree(page).getByRole("treeitem", { name: new RegExp(`^${name} `, "u") });
}

function filesUnder(dir: string) {
  return expected.files.filter((path) => path.startsWith(`${dir}/`)).length;
}

// 画面案のとおり、フォルダだけを持つ最上位のフォルダを開いて出す。cmd は api だけを持つので、1 行にまとめる
const internals = ["auth", "db", "handler", "model", "order", "payment"];
const firstRows = [
  `cmd/api ${filesUnder("cmd/api")}ファイル`,
  `internal ${filesUnder("internal")}ファイル`,
  ...internals.map((name) => `${name} ${filesUnder(`internal/${name}`)}ファイル`),
];

function hashParams(page: Page) {
  return Object.fromEntries(new URLSearchParams(new URL(page.url()).hash.split("?")[1]));
}

test("DIR-02。フォルダとファイルの木を出し、フォルダにはその下のファイルの数を出す", async ({ page }) => {
  await open(page);

  await expect(page.getByRole("region", { name: "ファイルの一覧" })).toContainText(
    `${expected.packages.length}パッケージ · ${expected.files.length}ファイル`,
  );
  const rows = tree(page).getByRole("treeitem");
  await expect(rows).toHaveCount(firstRows.length);
  expect(await rows.evaluateAll((all) => all.map((row) => row.getAttribute("aria-label")))).toStrictEqual(firstRows);
  await expect(item(page, "internal")).toHaveAttribute("aria-expanded", "true");
  await expect(item(page, "order")).toHaveAttribute("aria-expanded", "false");
  await expect(item(page, "order")).toHaveAttribute("aria-level", "2");

  await item(page, "order").click();

  const order = sampleFiles().files?.filter((f) => f.path.startsWith("internal/order/")) ?? [];
  await expect(item(page, "order")).toHaveAttribute("aria-expanded", "true");
  await Promise.all(
    order.map(async (file) => {
      const name = file.path.split("/").at(-1) ?? "";
      const size = file.test ? `テスト · 関数 ${file.functions}` : `関数 ${file.functions}`;
      await expect(item(page, name.replace(".", "\\."))).toHaveAccessibleName(`${name} ${size}`);
      await expect(item(page, name.replace(".", "\\."))).toHaveAttribute("aria-level", "3");
    }),
  );
  await expect(rows).toHaveCount(firstRows.length + order.length);

  await item(page, "order").click();
  await expect(rows).toHaveCount(firstRows.length);
});

test("DIR-02。ファイルを押すと、URL でそのファイルを示して、ファイルの単位に切り替え、「戻る」で木に戻る", async ({
  page,
}) => {
  await answerCode(page, () => ({ status: 200, json: serviceCode() }));
  await open(page, "#/graph?project=shop-api&package=shop-api%2Finternal%2Forder");
  await item(page, "order").click();

  await item(page, "service\\.go").click();

  expect(hashParams(page)).toStrictEqual({
    project: "shop-api",
    package: "shop-api/internal/order",
    unit: "file",
    file: "internal/order/service.go",
  });
  await expect(
    page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name: "ファイル" }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(page.getByRole("region", { name: "コード" }).getByRole("heading")).toHaveText(
    "internal / order / service.go",
  );

  await page.goBack();

  await expect(item(page, "order")).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", package: "shop-api/internal/order" });
});

test("DIR-02。木は、矢印で動き、左右で開閉し、Enter でファイルを開ける", async ({ page }) => {
  await open(page);
  const active = async () => await tree(page).getAttribute("aria-activedescendant");
  const activeName = async () => await page.locator(`[id="${await active()}"]`).getAttribute("aria-label");

  await tree(page).focus();
  expect(await activeName()).toBe(firstRows[0]);

  await page.keyboard.press("End");
  expect(await activeName()).toBe(firstRows.at(-1));
  await page.keyboard.press("Home");
  await page.keyboard.press("ArrowDown");
  expect(await activeName()).toBe(firstRows[1]);

  // 開いたフォルダで ← を押すと閉じ、閉じたフォルダで → を押すと開く
  await page.keyboard.press("ArrowLeft");
  await expect(item(page, "internal")).toHaveAttribute("aria-expanded", "false");
  await expect(tree(page).getByRole("treeitem")).toHaveCount(["cmd/api", "internal"].length);
  await page.keyboard.press("ArrowRight");
  await expect(item(page, "internal")).toHaveAttribute("aria-expanded", "true");

  // 開いたフォルダで → を押すと、最初の子へ移る。子で ← を押すと、親へ戻る
  await page.keyboard.press("ArrowRight");
  expect(await activeName()).toBe(firstRows[2]);
  await page.keyboard.press("ArrowLeft");
  expect(await activeName()).toBe(firstRows[1]);

  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  expect(await activeName()).toBe("auth.go 関数 2");
  await page.keyboard.press("Enter");

  await expect
    .poll(() => hashParams(page))
    .toStrictEqual({ project: "shop-api", unit: "file", file: "internal/auth/auth.go" });
});

test("DIR-05。フォルダの名前の一部で、大文字と小文字を分けずに絞り込み、一致したフォルダの親を残す", async ({
  page,
}) => {
  await open(page);
  const filter = page.getByRole("searchbox", { name: "フォルダを絞る" });

  await filter.fill("ORD");

  const rows = tree(page).getByRole("treeitem");
  expect(await rows.evaluateAll((all) => all.map((row) => row.getAttribute("aria-label")))).toStrictEqual([
    `internal ${filesUnder("internal")}ファイル`,
    `order ${filesUnder("internal/order")}ファイル`,
  ]);

  // 一致したフォルダの中は、絞らずに出す
  const internalAndOrder = 2;
  await item(page, "order").click();
  await expect(rows).toHaveCount(internalAndOrder + filesUnder("internal/order"));

  await filter.fill("api");
  expect(await rows.evaluateAll((all) => all.map((row) => row.getAttribute("aria-label")))).toStrictEqual([
    `cmd/api ${filesUnder("cmd/api")}ファイル`,
  ]);

  await filter.fill("zzz");
  await expect(rows).toHaveCount(0);
  await expect(page.getByRole("region", { name: "ファイルの一覧" })).toContainText(
    "「zzz」を名前に含むフォルダはありません",
  );

  await filter.fill("");
  await expect(rows).toHaveCount(firstRows.length + filesUnder("internal/order"));
});

test("DIR-05。親も子も一致したら、親を開いて子も出す", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const files = ["internal/http/a.go", "internal/http/httptrace/b.go", "internal/db/c.go"].map((path) => ({
    path,
    test: false,
    functions: 1,
  }));
  await page.route("/api/projects/*/files", (route) => route.fulfill({ json: { files } }));
  await page.goto("/#/graph?project=shop-api");
  await page.getByRole("searchbox", { name: "フォルダを絞る" }).fill("http");

  const rows = tree(page).getByRole("treeitem");
  await expect(rows).toHaveCount(["internal", "http", "httptrace"].length);
  await expect(item(page, "http")).toHaveAttribute("aria-expanded", "true");
  await expect(item(page, "httptrace")).toBeVisible();
});

test("DIR-02。テストを隠しても、木にはテストのファイルを出す", async ({ page }) => {
  await open(page, "#/graph?project=shop-api&tests=hide");

  await item(page, "order").click();

  await expect(item(page, "price_test\\.go")).toHaveAccessibleName("price_test.go テスト · 関数 1");
});
