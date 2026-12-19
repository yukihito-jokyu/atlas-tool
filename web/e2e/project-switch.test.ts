import { expect, test } from "@playwright/test";

import { answer, focusedText, marketApi, shopApi, switchButton, switchMenu } from "./switch-server";

test.use({ timezoneId: "Asia/Tokyo" });

const serverError = 500;
const manyProjects = 30;

test("ヘッダーに、URL のプロジェクトの名前と Go の版を出す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");

  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  await expect(switchButton(page)).toHaveAttribute("aria-haspopup", "menu");
});

test("未解析で Go の版がなければ、名前だけを出す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=new-api");

  await expect(switchButton(page)).toHaveText("new-api");
});

test("一覧を読めなければ、URL の名前だけを出し、メニューには一覧、追加、設定を出す", async ({ page }) => {
  await page.route("/api/projects", (route) => route.fulfill({ status: serverError }));
  await page.goto("/#/project-settings?project=shop-api");

  await expect(switchButton(page)).toHaveText("shop-api");
  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem")).toHaveText([
    "プロジェクトの一覧",
    "プロジェクトを追加する",
    "プロジェクトの設定",
  ]);
});

test("プロジェクトを選んでいなければ「プロジェクトを選ぶ」と出し、メニューに印も設定も出さない", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph");

  await expect(switchButton(page)).toHaveText("プロジェクトを選ぶ");
  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem")).toHaveText([
    "shop-api12月7日(月) 14:32 に解析",
    "market-api12月6日(日) 10:05 に解析",
    "new-apiまだ解析していません",
    "プロジェクトの一覧",
    "プロジェクトを追加する",
  ]);
  await expect(switchMenu(page).locator("[aria-current]")).toHaveCount(0);
});

test("メニューに、プロジェクトと最終解析、一覧、追加、設定が並び、今のプロジェクトに印が付く", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");

  await expect(switchButton(page)).toHaveAttribute("aria-expanded", "false");
  await switchButton(page).click();

  await expect(switchButton(page)).toHaveAttribute("aria-expanded", "true");
  const items = switchMenu(page).getByRole("menuitem");
  await expect(items).toHaveText([
    "shop-api12月7日(月) 14:32 に解析",
    "market-api12月6日(日) 10:05 に解析",
    "new-apiまだ解析していません",
    "プロジェクトの一覧",
    "プロジェクトを追加する",
    "プロジェクトの設定",
  ]);
  await expect(items.first()).toHaveAttribute("aria-current", "true");
  await expect(switchMenu(page).locator("[aria-current]")).toHaveCount(1);
  // NAV-07。地の色だけでなく、チェックの形でも示す
  await expect(items.first().locator("svg")).toBeVisible();
  // 画面案のとおり、チェックは名前の右に並べる
  const name = await items.first().getByText("shop-api").boundingBox();
  const check = await items.first().locator("svg").boundingBox();
  expect(check !== null && name !== null && check.x > name.x + name.width && check.y < name.y + name.height).toBe(true);
  await expect(items.nth(1).locator("svg")).toHaveCount(0);

  // メニューの外の、画面の中身の左上を押す。見出しは、左にファイルの一覧があるので、メニューの下に隠れる
  await page.getByRole("main").click({ position: { x: 4, y: 4 } });
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(switchButton(page)).toHaveAttribute("aria-expanded", "false");
});

test("別のプロジェクトを選ぶと、そのプロジェクトの「つながり」へ移り、メニューが閉じる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();

  await expect(page.getByRole("heading", { name: "つながり" })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=market-api");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(switchButton(page)).toHaveText("market-apiGo 1.22");

  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem", { name: /market-api/u })).toHaveAttribute("aria-current", "true");
});

test("未解析のプロジェクトを選ぶと、NAV-04 のとおり「解析しています」へ移る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /new-api/u })
    .click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyzing?project=new-api");
});

test("今のプロジェクトを選ぶと、移らずに閉じ、画面の条件を残す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api&depth=3");

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /shop-api/u })
    .click();

  await expect(switchMenu(page)).toHaveCount(0);
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api&depth=3");
});

const moves = [
  { name: "プロジェクトの一覧", hash: "#/projects", heading: "プロジェクト" },
  { name: "プロジェクトを追加する", hash: "#/project-add", heading: "プロジェクトを追加" },
  { name: "プロジェクトの設定", hash: "#/project-settings?project=shop-api", heading: "プロジェクトの設定" },
];

for (const { name, hash, heading } of moves) {
  test(`「${name}」を選ぶと、その画面へ移る`, async ({ page }) => {
    await answer(page);
    await page.goto("/#/graph?project=shop-api");

    await switchButton(page).click();
    await switchMenu(page).getByRole("menuitem", { name }).click();

    await expect(page.getByRole("heading", { name: heading, exact: true, level: 1 })).toBeVisible();
    expect(new URL(page.url()).hash).toBe(hash);
  });
}

test("キーボードで開き、矢印、Home、End で選び、Esc で閉じてボタンへ戻る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  // 一覧を読み終える前に開くと、最初の項目はまだ無いプロジェクトでなく「プロジェクトの一覧」になる
  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("Enter");
  expect(await focusedText(page)).toMatch(/^shop-api/u);
  await page.keyboard.press("ArrowDown");
  expect(await focusedText(page)).toMatch(/^market-api/u);
  await page.keyboard.press("End");
  expect(await focusedText(page)).toBe("プロジェクトの設定");
  await page.keyboard.press("ArrowDown");
  expect(await focusedText(page)).toMatch(/^shop-api/u);
  await page.keyboard.press("ArrowUp");
  expect(await focusedText(page)).toBe("プロジェクトの設定");
  await page.keyboard.press("Home");
  expect(await focusedText(page)).toMatch(/^shop-api/u);

  await page.keyboard.press("Escape");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();

  await page.keyboard.press("ArrowUp");
  expect(await focusedText(page)).toBe("プロジェクトの設定");
  await page.keyboard.press("ArrowUp");
  expect(await focusedText(page)).toBe("プロジェクトを追加する");
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "プロジェクトを追加", exact: true, level: 1 })).toBeVisible();
});

test("プロジェクトが多くても、一覧、追加、設定は画面の中に残り、プロジェクトの部分がスクロールする", async ({
  page,
}) => {
  const projects = Array.from({ length: manyProjects }, (_, index) => ({
    ...marketApi,
    name: `p${index}-api`,
  }));
  await answer(page, [shopApi, ...projects]);
  await page.goto("/#/graph?project=shop-api");

  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem", { name: "プロジェクトの設定" })).toBeInViewport();
  await expect(switchMenu(page).getByRole("menuitem", { name: "プロジェクトを追加する" })).toBeInViewport();
  // 下のほうのプロジェクトは、プロジェクトの部分の枠に隠れている
  const last = switchMenu(page).getByRole("menuitem", { name: /p29-api/u });
  await expect(last).not.toBeInViewport();
  await page.keyboard.press("End");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  await expect(last).toBeFocused();
  await expect(last).toBeInViewport();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "つながり" })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=p29-api");
});

// 期待する値は、晴天の tokens.json の surface、tint、ink、muted
const looks = [
  {
    colorScheme: "light",
    surface: "rgb(255, 255, 255)",
    tint: "rgb(225, 237, 255)",
    ink: "rgb(11, 18, 21)",
    muted: "rgb(86, 98, 111)",
    link: "rgb(10, 106, 222)",
  },
  {
    colorScheme: "dark",
    surface: "rgb(16, 28, 39)",
    tint: "rgb(15, 42, 61)",
    ink: "rgb(234, 242, 250)",
    muted: "rgb(154, 173, 189)",
    link: "rgb(108, 200, 255)",
  },
] as const;

for (const look of looks) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("メニューが晴天の色で読め、今のプロジェクトが地の色とチェックで示される", async ({ page }) => {
      await answer(page);
      await page.goto("/#/graph?project=shop-api");

      await switchButton(page).click();
      const menu = switchMenu(page);
      const colors = await menu.evaluate((element) => {
        const read = (target: Element | null) => {
          const style = getComputedStyle(target ?? element);
          return { background: style.backgroundColor, color: style.color };
        };
        const current = element.querySelector("[aria-current]");
        return {
          menu: read(element),
          current: read(current),
          hint: getComputedStyle(current?.querySelector(":scope > span > span") ?? element).color,
          check: getComputedStyle(current?.querySelector("svg") ?? element).color,
        };
      });
      expect(colors).toStrictEqual({
        menu: { background: look.surface, color: look.ink },
        current: { background: look.tint, color: look.ink },
        hint: look.muted,
        check: look.link,
      });
    });
  });
}

test("メニューは、画面案の幅で、ボタンの左端にそろえて、一覧の「…」のメニューより前に出る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  await switchButton(page).click();

  const style = await switchMenu(page).evaluate((element) => {
    const { width, zIndex } = getComputedStyle(element);
    return { width, zIndex };
  });
  expect(style).toStrictEqual({ width: "352px", zIndex: "2" });
  const menuBox = await switchMenu(page).boundingBox();
  const buttonBox = await switchButton(page).boundingBox();
  expect(menuBox?.x).toBe(buttonBox?.x);
});
