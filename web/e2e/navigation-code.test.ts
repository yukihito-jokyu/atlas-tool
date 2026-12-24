// NAV-08（#116）。左にコードを出すすべての画面に「つながりで見る」があり、左のファイルを選んだ「つながり」へ移る
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { arrivals, expectGraphLink, screens } from "./navigation-routes";
import type { Screen } from "./navigation-routes";
import { answerWorld } from "./navigation-world";

type CodeScreen = { screen: Screen & keyof typeof arrivals; hash: string; change: (page: Page) => Promise<void> };

// 「つながり」のほかで、リポジトリの Go のファイルを左に出す画面。変更の確認の差分は対象にしない（要件定義書 4.4 の NAV-08 の段落）
const codeScreens: CodeScreen[] = [
  {
    screen: "entry",
    hash: "/#/entry?project=shop-api",
    change: async (page) =>
      await page
        .getByRole("tree", { name: "呼ばれる順" })
        .getByRole("treeitem", { name: /^\d+ CalcTotal/u })
        .click(),
  },
  {
    screen: "hotspot",
    hash: "/#/hotspot?project=shop-api",
    change: async (page) =>
      await page.getByRole("table").getByRole("button", { name: "internal/order/price.go", exact: true }).click(),
  },
  {
    screen: "tour",
    hash: "/#/tour?project=shop-api",
    change: async (page) => await page.getByRole("button", { name: "次へ" }).click(),
  },
  {
    screen: "violation",
    hash: "/#/rules?project=shop-api&file=internal%2Fhandler%2Forder.go&line=7",
    change: async (page) =>
      await page
        .getByRole("list", { name: /の違反の場所$/u })
        .getByRole("link")
        .last()
        .click(),
  },
];

function codeHead(page: Page) {
  return page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 });
}

for (const { screen, hash, change } of codeScreens) {
  test(`${screens[screen]}で、左のファイルを変えても「つながりで見る」があり、押すとそのファイルを選んだ「つながり」へ移る`, async ({
    page,
  }) => {
    await answerWorld(page);
    await page.goto(hash);
    await arrivals[screen](page);
    await expectGraphLink(page, screen);
    const first = await codeHead(page).textContent();

    await change(page);
    await expect(codeHead(page)).not.toHaveText(first ?? "");
    await expectGraphLink(page, screen);
    const path = (await codeHead(page).textContent())?.replaceAll(" / ", "/") ?? "";

    await page.getByRole("link", { name: "つながりで見る", exact: true }).click();
    await arrivals.file(page);
    expect(new URLSearchParams(new URL(page.url()).hash.split("?")[1]).get("file")).toBe(path);
    await expect(
      page.getByRole("tree", { name: "フォルダとファイル" }).locator('[aria-current="true"]'),
    ).toHaveAccessibleName(new RegExp(`^${path.split("/").at(-1)?.replaceAll(".", "\\.")}`, "u"));
  });
}
