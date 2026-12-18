import { expect, test } from "@playwright/test";

import { answer, menu, moreButton, row, serverError, shopApi } from "./project-server";

test("一覧から外すは確かめてから外し、キャンセルと Esc では外さずに「…」へ戻る", async ({ page }) => {
  const server = await answer(page);
  await page.goto("/#/projects");
  const button = moreButton(page, "shop-api");
  const dialog = page.getByRole("dialog", { name: "shop-api を一覧から外しますか" });

  await button.click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("解析結果と確認した印を消します。リポジトリのフォルダは消えません。");
  await expect(dialog.getByRole("button", { name: "キャンセル" })).toBeFocused();

  await dialog.getByRole("button", { name: "キャンセル" }).click();
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();

  await page.keyboard.press("Enter");
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(button).toBeFocused();

  expect(server.deletes).toStrictEqual([]);
  await expect(row(page, "shop-api")).toHaveCount(1);
});

test("解析中の URL のプロジェクトを外すときは、解析をやめ、取得した写しも消すと書く", async ({ page }) => {
  await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "mail-worker").click();
  await menu(page, "mail-worker")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();

  const dialog = page.getByRole("dialog", { name: "mail-worker を一覧から外しますか" });
  await expect(dialog).toContainText(
    "解析結果と確認した印と、GitHub から取得したリポジトリの写しを消します。GitHub のリポジトリは消えません。",
  );
  await expect(dialog).toContainText("解析をやめてから外します。");
});

test("外すと、一覧からその行が消え、数が減る", async ({ page }) => {
  const server = await answer(page);
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "一覧から外す" }).click();

  await expect(row(page, "shop-api")).toHaveCount(0);
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await expect(page.getByText("2", { exact: true })).toBeVisible();
  await expect(row(page, "mail-worker")).toHaveCount(1);
  expect(server.deletes).toStrictEqual(["shop-api"]);
});

test("最後の 1 つを外すと、ホームが出る", async ({ page }) => {
  await answer(page, [shopApi]);
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  await page.getByRole("dialog").getByRole("button", { name: "一覧から外す" }).click();

  await expect(page.getByRole("heading", { name: "ホーム", exact: true, level: 1 })).toBeVisible();
});

test("外せなければ、確認の中に理由を出し、一覧に残す", async ({ page }) => {
  await answer(page, [shopApi], serverError);
  await page.goto("/#/projects");

  await moreButton(page, "shop-api").click();
  await menu(page, "shop-api")
    .getByRole("menuitem", { name: /一覧から外す/u })
    .click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("button", { name: "一覧から外す" }).click();

  await expect(dialog.getByRole("alert")).toHaveText(
    "一覧から外せませんでした。atlas が動いているかを確かめてください。",
  );
  await dialog.getByRole("button", { name: "キャンセル" }).click();
  await expect(row(page, "shop-api")).toHaveCount(1);
});

// 期待する値は、晴天の surface、ink、muted、danger、on-danger
const looks = [
  {
    colorScheme: "light",
    surface: "rgb(255, 255, 255)",
    ink: "rgb(11, 18, 21)",
    muted: "rgb(86, 98, 111)",
    danger: "rgb(194, 30, 90)",
    onDanger: "rgb(255, 255, 255)",
  },
  {
    colorScheme: "dark",
    surface: "rgb(16, 28, 39)",
    ink: "rgb(234, 242, 250)",
    muted: "rgb(154, 173, 189)",
    danger: "rgb(255, 126, 166)",
    onDanger: "rgb(7, 17, 15)",
  },
] as const;

function colors(element: Element) {
  const style = getComputedStyle(element);
  return { background: style.backgroundColor, color: style.color };
}

for (const look of looks) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("メニューと確認が、晴天の色で読める", async ({ page }) => {
      await answer(page);
      await page.goto("/#/projects");

      await moreButton(page, "shop-api").click();
      const opened = menu(page, "shop-api");
      expect(await opened.evaluate(colors)).toStrictEqual({ background: look.surface, color: look.ink });
      const hint = opened.getByText("リポジトリのフォルダは消えません");
      expect(await hint.evaluate((element) => getComputedStyle(element).color)).toBe(look.muted);

      await opened.getByRole("menuitem", { name: /一覧から外す/u }).click();
      const dialog = page.getByRole("dialog");
      expect(await dialog.evaluate(colors)).toStrictEqual({ background: look.surface, color: look.ink });
      const remove = dialog.getByRole("button", { name: "一覧から外す" });
      expect(await remove.evaluate(colors)).toStrictEqual({ background: look.danger, color: look.onDanger });
    });
  });
}
