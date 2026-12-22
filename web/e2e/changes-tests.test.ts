// DIF-12。流すテストのコマンドを写し、テストがない場所の数を知らせる（#93）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { openMap } from "./changes-map-helpers";
import { changesIn, changesOf, madePlace, openChanges, sampleChanges } from "./changes-server";
import { textProblemsIn } from "./overlaps";

// ヘッドレスの Chromium のクリップボードは、ブラウザの中だけにあり、利用者のものを変えない
test.use({ permissions: ["clipboard-read", "clipboard-write"] });

const narrow = 390;
const manyFiles = 8;
const manyTests = 40;

function tests(page: Page) {
  return page.getByRole("region", { name: "流すテスト" });
}

test("コマンド、対象のファイルと件数、テストがない場所の数を出し、コマンドを写せる", async ({ page }) => {
  await openChanges(page);
  await page.evaluate(async () => {
    await navigator.clipboard.writeText("押す前から入っていた文");
  });

  await expect(tests(page).locator(".place-count")).toHaveText("2 ファイル · 3 件");
  await expect(tests(page).locator("code")).toHaveText(sampleChanges.testCommand);
  await expect(tests(page).locator(".changes-tests-text")).toHaveText([
    "internal/order/price_test.go（2 件）、internal/order/service_test.go（1 件）が対象です。",
    "テストがない 3 か所（3 段まで）は、手で動かして確かめてください。",
  ]);

  await tests(page).getByRole("button", { name: "写す", exact: true }).click();
  await expect(page.getByRole("status").filter({ hasText: "写しました" })).toHaveText(
    "流すテストのコマンドを写しました",
  );
  expect(await page.evaluate(async () => await navigator.clipboard.readText())).toBe(sampleChanges.testCommand);
});

test("図のときも出す", async ({ page }) => {
  await openMap(page);
  await expect(page.locator(".changes-box").first()).toBeVisible();
  await expect(tests(page).locator("code")).toHaveText(sampleChanges.testCommand);
});

test("確かめるテストが 1 つもなければ、そのことを出し、写すボタンを出さない", async ({ page }) => {
  await openChanges(page, { ...sampleChanges, tests: [], testCommand: "", current: false });

  await expect(tests(page)).toContainText("変更を確かめるテストは、見つかりませんでした。");
  await expect(tests(page).locator(".place-count")).toHaveCount(0);
  await expect(tests(page).getByRole("button")).toHaveCount(0);
  // 流すコマンドがないので、切り替えるようにも書かない
  await expect(tests(page)).not.toContainText("切り替えて");
  await expect(tests(page)).toContainText("テストがない 3 か所（3 段まで）は、手で動かして確かめてください。");
});

test("どの場所にもテストがあれば、テストがない場所のことは書かない", async ({ page }) => {
  await openChanges(page, changesOf([madePlace("Tested", { tested: true })]));

  await expect(tests(page).locator("code")).toHaveText(sampleChanges.testCommand);
  await expect(tests(page)).not.toContainText("テストがない");
});

test("今いないブランチなら、切り替えてから流すように書く", async ({ page }) => {
  await openChanges(page, { ...sampleChanges, current: false });

  await expect(tests(page)).toContainText(
    "コマンドは、作業中のフォルダのコードで流します。feature/bulk-discount に切り替えてから流してください。",
  );
});

test("作業中の変更では、切り替えるように書かない", async ({ page }) => {
  await openChanges(page, { ...sampleChanges, worktree: true, current: false });

  await expect(tests(page).locator("code")).toBeVisible();
  await expect(tests(page)).not.toContainText("切り替えて");
});

test("ファイルが多ければ、初めの 5 つだけを書く", async ({ page }) => {
  const many = Array.from({ length: manyFiles }, (_, i) => ({ file: `p${i}/p_test.go`, line: 1, name: "TestP" }));
  await openChanges(page, { ...sampleChanges, tests: many });

  await expect(tests(page).locator(".place-count")).toHaveText(`${manyFiles} ファイル · ${manyFiles} 件`);
  await expect(tests(page).locator(".changes-tests-text").first()).toHaveText(
    "p0/p_test.go（1 件）、p1/p_test.go（1 件）、p2/p_test.go（1 件）、p3/p_test.go（1 件）、p4/p_test.go（1 件）、ほか 3 ファイルが対象です。",
  );
});

test.describe(() => {
  test.use({ viewport: { width: narrow, height: 900 } });

  test("幅 390px でも、長いコマンドとファイルの名前が重ならず、はみ出さない", async ({ page }) => {
    const folder = "internal/payments/providers/external-provider-of-the-old-and-the-new-payment-service";
    const command = `cd '/Users/me/work/my shop api' && go -C ${folder} test -run '^(${Array.from({ length: manyTests }, (_, i) => `TestCharge${i}`).join("|")})$'`;
    await openChanges(page, {
      ...sampleChanges,
      tests: [{ file: `${folder}/charge_test.go`, line: 1, name: "TestCharge" }],
      testCommand: command,
    });
    await expect(tests(page).locator("code")).toHaveText(command);

    const sticks = await tests(page).evaluate((box) => box.scrollWidth - box.clientWidth);
    expect(sticks).toBe(0);
    const { problems } = await textProblemsIn(page, ".changes");
    expect(problems).toStrictEqual([]);
  });
});

test("テストだけを変えたときも、変えたテストを流せる", async ({ page }) => {
  const changed = [{ file: "internal/order/price_test.go", line: 32, name: "TestBulkDiscount" }];
  const testCommand = "cd /Users/me/work/shop-api && go -C internal/order test -run '^TestBulkDiscount$'";
  const functions = [
    {
      file: "internal/order/price_test.go",
      functions: [{ id: 0, name: "TestBulkDiscount", status: "added", test: true, line: 32 }],
    },
  ];
  await openChanges(page, changesIn("analyzed", { functions, tests: changed, testCommand }));

  await expect(page.locator(".state-view")).toBeVisible();
  await expect(tests(page).locator("code")).toHaveText(testCommand);
});

test("テストの関数だけを消したときは、確かめるテストがないことを出す", async ({ page }) => {
  const functions = [
    {
      file: "internal/order/price_test.go",
      functions: [{ id: 0, name: "TestBulkDiscount", status: "deleted", test: true, oldLine: 32 }],
    },
  ];
  await openChanges(page, changesIn("analyzed", { functions }));

  await expect(page.getByRole("heading", { name: "テストのほかに、変更した関数はありません", level: 2 })).toBeVisible();
  await expect(tests(page)).toContainText("変更を確かめるテストは、見つかりませんでした。");
  await expect(tests(page).getByRole("button")).toHaveCount(0);
});
