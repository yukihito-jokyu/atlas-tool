import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { answerCode, serviceCode } from "./code-server";
import { expectBoxes, fileHash, hashParams, openFile, pricePath, servicePath } from "./file-map-helpers";
import { answerPackages, sampleFiles } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;

const unitButton = (page: Page, name: string) =>
  page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name, exact: true });

async function answerAll(page: Page) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, () => ({ status: ok, json: serviceCode() }));
}

// 後に足した route が先に当たるので、answerAll の後に呼ぶと、ファイルの一覧の答えを差し替える
async function answerFiles(page: Page, files: string[], mostUsed: string) {
  const all = sampleFiles().files ?? [];
  await page.route("/api/projects/*/files", (route) =>
    route.fulfill({ json: { files: all.filter(({ path }) => files.includes(path)), mostUsed } }),
  );
}

test("MAP-14。初めてファイルの単位を開くと、最も多くの場所から使われているファイルを、履歴を積まずに選ぶ", async ({
  page,
}) => {
  await answerAll(page);
  await page.goto("/#/graph?project=shop-api");

  await unitButton(page, "ファイル").click();

  await expect.poll(() => hashParams(page).file).toBe(expected.firstFile);
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", unit: "file", file: expected.firstFile });
  await expectBoxes(page, expected.firstFile);
  await expect(page.getByRole("region", { name: "コード" })).toBeVisible();

  await page.goBack();

  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });
});

test("MAP-14。前に選んでいたファイルを、単位を切り替えて戻ったときと、開き直したときに出す", async ({ page }) => {
  await openFile(page, pricePath);
  await expectBoxes(page, pricePath);

  await unitButton(page, "ディレクトリ").click();
  await unitButton(page, "ファイル").click();
  await expect.poll(() => hashParams(page).file).toBe(pricePath);
  await expectBoxes(page, pricePath);

  await page.goto("/#/graph?project=shop-api&unit=file");
  await page.reload();
  await expect.poll(() => hashParams(page).file).toBe(pricePath);
  await expectBoxes(page, pricePath);
});

test("MAP-14。URL のファイルは、前に選んでいたファイルより先にする", async ({ page }) => {
  await openFile(page, pricePath);
  await expectBoxes(page, pricePath);

  await page.goto(fileHash(servicePath));

  await expectBoxes(page, servicePath);
  expect(hashParams(page).file).toBe(servicePath);
});

test("MAP-14。前に選んでいたファイルは、プロジェクトごとに覚え、解析し直して無くなったら使わない", async ({ page }) => {
  await openFile(page, pricePath);
  await expectBoxes(page, pricePath);

  await page.goto("/#/graph?project=market-api&unit=file");
  await expect.poll(() => hashParams(page).file).toBe(expected.firstFile);

  await answerFiles(
    page,
    expected.files.filter((path) => path !== pricePath),
    expected.firstFile,
  );
  await page.goto("/#/graph?project=shop-api&unit=file");
  await expect.poll(() => hashParams(page).file).toBe(expected.firstFile);
  await expectBoxes(page, expected.firstFile);
});

test("MAP-14。前に選んだものも、使われているファイルもないときは、一覧から選ぶよう文で出す", async ({ page }) => {
  await answerAll(page);
  await answerFiles(page, expected.files, "");
  await page.goto("/#/graph?project=shop-api&unit=file");

  await expect(page.getByRole("heading", { name: "ファイルを選んでいません", level: 2 })).toBeVisible();
  await expect(page.getByRole("tree", { name: "フォルダとファイル" })).toBeVisible();
  await expect(page.getByRole("region", { name: "コード" })).toHaveCount(0);
  expect(hashParams(page).file).toBeUndefined();
});
