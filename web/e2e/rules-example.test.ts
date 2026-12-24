// 「構造のルール」の atlas.yml がないとき（#111、RUL-07）。画面案 Fin-RulesEmpty
import { expect, test } from "@playwright/test";

import { example, exampleLines, hasTestMissingRules, missingRules, open } from "./rules-server";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

test("atlas.yml がないときは、フォルダから作った例を行の番号とともに出す", async ({ page }) => {
  await open(page, missingRules);

  await expect(page.getByRole("heading", { name: "構造のルール", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "atlas.yml がありません", level: 2 })).toBeVisible();
  await expect(page.getByText("下は、このリポジトリのフォルダから作った例です。", { exact: false })).toBeVisible();

  const lines = page.getByRole("list", { name: "atlas.yml の例" }).getByRole("listitem");
  await expect(lines).toHaveText(exampleLines.map((text, i) => `${i + 1}${text}`));
});

test("「例を写す」を押すと、例をそのままクリップボードに入れ、写したと知らせる", async ({ page }) => {
  await open(page, missingRules);
  // 同じブラウザで前に流れたテストの写した文が残っているので、別の文に替えてから押す
  await page.evaluate(async () => await navigator.clipboard.writeText("押す前から入っていた文"));

  await page.getByRole("button", { name: "例を写す", exact: true }).click();

  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toHaveText("atlas.yml の例を写しました");
  expect(await page.evaluate(async () => await navigator.clipboard.readText())).toBe(example);
});

const untestedText = "テストのないパッケージは、置くと違反に出ます。テストを解析しない設定では、確かめません。";

test("層に入れるパッケージがなく、例が has-test だけのときは、テストのないパッケージが違反に出ると知らせる", async ({
  page,
}) => {
  await open(page, hasTestMissingRules);

  await expect(page.getByText(untestedText, { exact: false })).toBeVisible();
});

test("例に層があるときは、テストのないパッケージの知らせを出さない", async ({ page }) => {
  await open(page, missingRules);

  await expect(page.getByRole("list", { name: "atlas.yml の例" })).toBeVisible();
  await expect(page.getByText(untestedText, { exact: false })).toHaveCount(0);
});
