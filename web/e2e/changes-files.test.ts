// DIF-04。「変更の確認」の、変更したファイルの一覧と差分
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import {
  answerChanges,
  branchButton,
  changesAnalyzing,
  changesHash,
  changesIn,
  openChanges,
  sampleChanges,
} from "./changes-server";
import { answerFiles, changedFile, diffLine, diffPane, diffRows, fileDiff, fileRows, priceTest } from "./diff-server";
import { hashParams } from "./file-map-helpers";

const commitLength = 40;
const serverError = 500;
const pollsBeforeResult = 2;
const other = "fix/quote-rounding";

async function choose(page: Page, name: string) {
  await branchButton(page).click();
  await page.getByRole("menuitem").filter({ hasText: name }).first().click();
}

function selectedFile(page: Page) {
  return fileRows(page).and(page.locator('[aria-current="true"]'));
}

test("DIF-04。変更したファイルを行数を付けて並べ、初めのファイルの差分を、画面案と同じに出す", async ({ page }) => {
  await openChanges(page);

  await expect(diffPane(page).getByRole("heading", { name: "変更したファイル 2" })).toBeVisible();
  await expect(fileRows(page)).toHaveText(["internal/order/price.go+3−3", "internal/order/price_test.go+12−0"]);
  await expect(selectedFile(page)).toHaveText("internal/order/price.go+3−3");
  await expect(diffPane(page).getByRole("heading", { name: "internal / order / price.go" })).toBeVisible();
  await expect(diffRows(page)).toHaveText([
    "1212 行目 \treturn sum * 110 / 100",
    "1313 行目 }",
    "1414 行目 ",
    "15−消した行、変える前の 15 行目 // applyDiscount は5点以上で5%引きにする。",
    "15+足した行、15 行目 // applyDiscount は10点以上で10%引きにする。",
    "1616 行目 func applyDiscount(sum, n int) int {",
    "17−消した行、変える前の 17 行目 \tif n >= 5 {",
    "18−消した行、変える前の 18 行目 \t\treturn sum * 95 / 100",
    "17+足した行、17 行目 \tif n >= 10 {",
    "18+足した行、18 行目 \t\treturn sum * 90 / 100",
    "1919 行目 \t}",
    "2020 行目 \treturn sum",
    "2121 行目 }",
  ]);
  await expect(diffRows(page).locator("b")).toHaveText(["applyDiscount"]);
  await expect(diffPane(page).getByText("変更した関数 applyDiscount")).toBeVisible();
  // 開いただけでは、URL に入れない
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });
});

test("DIF-04。押したファイルの差分を出して URL に入れ、戻る、開き直しで同じに戻す", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const asked = await answerFiles(page);
  await page.goto(changesHash);
  await expect(diffRows(page).first()).toBeVisible();

  // 初めから出ているファイルを押しても、履歴に積まない
  await fileRows(page).first().click();
  await fileRows(page).nth(1).click();
  await expect(diffPane(page).getByRole("heading", { name: "internal / order / price_test.go" })).toBeVisible();
  await expect(diffPane(page).getByText("変更したテスト TestBulkDiscount（追加）。数には入れていません")).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", file: priceTest });

  // 出ているファイルを押しても、履歴に積まず、読み直さない
  await fileRows(page).nth(1).click();
  await page.reload();
  await expect(selectedFile(page)).toContainText("price_test.go");
  await page.goBack();
  await expect(selectedFile(page)).toHaveText("internal/order/price.go+3−3");
  await expect(diffPane(page).getByRole("heading", { name: "internal / order / price.go" })).toBeVisible();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });
  expect(asked).toStrictEqual([
    "files b a",
    "diff internal/order/price.go",
    `diff ${priceTest}`,
    "files b a",
    `diff ${priceTest}`,
    "diff internal/order/price.go",
  ]);
});

test("キーボードだけで、ファイルを選び、差分を送れる", async ({ page }) => {
  await openChanges(page);
  await answerFiles(page, undefined, (file) =>
    fileDiff(Array.from({ length: 200 }, (_, i) => diffLine(`+line ${i} of ${file}`))),
  );
  // 見出しの行の最後は「PRに貼る報告を作る」で、次がファイルの一覧
  await page.getByRole("link", { name: "PRに貼る報告を作る" }).focus();
  await page.keyboard.press("Tab");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).file).toBe(priceTest);
  await expect(diffRows(page).first()).toContainText(`line 0 of ${priceTest}`);

  await page.keyboard.press("Tab");
  const lines = diffPane(page).getByRole("group", { name: "差分の行" });
  await expect(lines).toBeFocused();
  await page.keyboard.press("End");
  await expect(diffRows(page).last()).toContainText("line 199");
  await expect(diffRows(page).last()).toBeInViewport();
});

test("キーボードで選んだ後に「戻る」と、キーボードで動く行も戻り、一覧の見える所に出す", async ({ page }) => {
  const paths = Array.from({ length: 12 }, (_, i) => `f${i}.go`);
  await openChanges(page);
  await answerFiles(page, () => paths.map((path) => changedFile(path)));
  await page.reload();
  await fileRows(page).first().click();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(selectedFile(page)).toContainText("f11.go");

  await page.goBack();
  const active = fileRows(page).and(page.locator('[aria-selected="true"]'));
  await expect(selectedFile(page)).toContainText("f0.go");
  await expect(active).toContainText("f0.go");
  await expect(active).toBeInViewport();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect.poll(() => hashParams(page).file).toBe("f1.go");
});

test("ブランチか比べる先を変えると、選んだファイルを外し、新しいブランチの一覧を出す", async ({ page }) => {
  const head = "c".repeat(commitLength);
  await answerChanges(page, (_, { branch }) =>
    branch === other ? { ...sampleChanges, branch: other, headCommit: head } : sampleChanges,
  );
  await answerFiles(
    page,
    (asked) => (asked === head ? [changedFile("other.go")] : [changedFile("a.go"), changedFile("b.go")]),
    (file) => fileDiff([diffLine(`+of ${file}`)]),
  );
  await page.goto(`${changesHash}&file=b.go`);
  await expect(diffRows(page)).toContainText("of b.go");

  await choose(page, other);
  await expect(diffRows(page)).toContainText("of other.go");
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", branch: other });

  // 1 回戻るだけで、ブランチもファイルも戻る
  await page.goBack();
  await expect(diffRows(page)).toContainText("of b.go");

  await branchButton(page).click();
  await page.getByRole("menuitem", { name: /比べる先/u }).click();
  await page.getByRole("menuitem").filter({ hasText: other }).first().click();
  await expect.poll(() => hashParams(page)).toStrictEqual({ project: "shop-api", base: other });
});

test("遅れて届いた、前のファイルと前のブランチの答えを出さない", async ({ page }) => {
  const head = "c".repeat(commitLength);
  await answerChanges(page, (_, { branch }) =>
    branch === other ? { ...sampleChanges, branch: other, headCommit: head } : sampleChanges,
  );
  let release: (() => void) | undefined;
  const slow = new Promise<void>((resolve) => {
    release = resolve;
  });
  const asked = await answerFiles(
    page,
    (found) => (found === head ? [changedFile("other.go")] : [changedFile("a.go"), changedFile("b.go")]),
    async (file) => {
      if (file === "a.go") {
        await slow;
      }
      return fileDiff([diffLine(`+of ${file}`)]);
    },
  );
  await page.goto(changesHash);
  await expect.poll(() => asked).toContain("diff a.go");
  await fileRows(page).nth(1).click();
  await expect(diffRows(page)).toContainText("of b.go");

  const late = page.waitForResponse((response) => response.url().includes("file=a.go"));
  release?.();
  await (await late).finished();
  await expect(diffRows(page)).toContainText("of b.go");

  await choose(page, other);
  await expect(diffRows(page)).toContainText("of other.go");
});

for (const { name, found } of [
  { name: "解析中", found: changesAnalyzing() },
  { name: "解析に失敗したとき", found: changesIn("failed", { problem: "noGo" }) },
  { name: "変更した関数がないとき", found: changesIn("analyzed") },
]) {
  test(`${name}も、変更したファイルと差分を出す`, async ({ page }) => {
    const asked = await openChanges(page, found);

    await expect(fileRows(page)).toHaveText(["internal/order/price.go+3−3", "internal/order/price_test.go+12−0"]);
    await expect(diffRows(page).first()).toContainText("return sum");
    const told = diffPane(page).getByText("変更した関数はありません");
    await expect(told).toHaveCount(found.state === "analyzed" ? 1 : 0);
    expect(asked[0]).toBe("GET 3");
  });
}

test("解析の様子を聞き直す間も、一覧と差分を読み直さない", async ({ page }) => {
  let reads = 0;
  const asked = await answerChanges(page, () => {
    reads += 1;
    return reads > pollsBeforeResult ? sampleChanges : changesAnalyzing();
  });
  const files = await answerFiles(page);
  await page.goto(changesHash);

  await expect(diffPane(page).getByText("変更した関数 applyDiscount")).toBeVisible();
  expect(asked.length).toBeGreaterThan(pollsBeforeResult);
  expect(files).toStrictEqual(["files b a", "diff internal/order/price.go"]);
});

for (const { name, found } of [
  { name: "比べられないとき", found: changesIn("failed", { problem: "noBase", baseCommit: "", headCommit: "" }) },
  { name: "確かめるブランチと比べる先が同じとき", found: changesIn("analyzed", { branch: "main" }) },
]) {
  test(`${name}は、変更したファイルの欄を出さない`, async ({ page }) => {
    await openChanges(page, found);

    await expect(page.locator(".state-view")).toBeVisible();
    await expect(diffPane(page)).toHaveCount(0);
  });
}

test("NAV-06。変わったファイルがなければ、文で出す", async ({ page }) => {
  await openChanges(page, changesIn("analyzed"));
  await answerFiles(page, () => []);
  await page.reload();

  await expect(diffPane(page).getByRole("heading", { name: "変更したファイル 0" })).toBeVisible();
  await expect(diffPane(page)).toContainText("main から分かれた後に変わったファイルはありません");
});

test("URL のファイルが変更になければ、文で出し、一覧から選べる", async ({ page }) => {
  await answerChanges(page, () => sampleChanges);
  const asked = await answerFiles(page);
  await page.goto(`${changesHash}&file=../secret.txt`);

  await expect(diffPane(page).getByRole("heading", { name: "../secret.txt は、この変更にありません" })).toBeVisible();
  await expect(selectedFile(page)).toHaveCount(0);
  // 変更にないとわかっているファイルは、頼まない
  expect(asked).toStrictEqual(["files b a"]);
  await fileRows(page).first().click();
  await expect(diffRows(page).first()).toContainText("return sum");
});

test("一覧と差分を読めなければ、それぞれ読み直せて、右の結果はそのまま出す", async ({ page }) => {
  await openChanges(page);
  let status: "files" | "diff" | "" = "files";
  await answerFiles(
    page,
    () => (status === "files" ? serverError : [changedFile("a.go")]),
    () => (status === "diff" ? serverError : fileDiff([diffLine("+done")])),
  );
  await page.reload();
  const retry = diffPane(page).getByRole("button", { name: "もう一度読み込む" });

  await expect(diffPane(page).getByRole("alert")).toContainText("変更したファイルを読み込めませんでした");
  await expect(page.getByRole("list", { name: "変更の数" })).toBeVisible();
  status = "diff";
  await retry.click();
  await expect(diffPane(page).getByRole("alert")).toContainText("差分を読み込めませんでした");
  await retry.click();
  await expect(diffPane(page).getByRole("alert")).toBeVisible();
  await expect(retry).toBeFocused();
  status = "";
  await retry.click();
  await expect(diffRows(page)).toContainText("done");
});
