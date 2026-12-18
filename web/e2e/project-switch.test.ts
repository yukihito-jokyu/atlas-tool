import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";

test.use({ timezoneId: "Asia/Tokyo" });

const accepted = 202;
const serverError = 500;
const manyProjects = 30;

const analyzed: AnalysisResponse = {
  state: "analyzed",
  stage: "",
  branch: "",
  started: "",
  reason: "",
  failed: "",
  previous: "",
  files: 0,
  functions: 0,
  calls: 0,
  percent: 0,
  remaining: 0,
};

const shopApi: ProjectItem = {
  name: "shop-api",
  location: "~/work/shop-api",
  state: "analyzed",
  goVersion: "1.23",
  files: 27,
  finished: "2026-12-07T14:32:00+09:00",
};
const marketApi: ProjectItem = {
  name: "market-api",
  location: "~/work/market-api",
  state: "analyzed",
  goVersion: "1.22",
  files: 12,
  finished: "2026-12-06T10:05:00+09:00",
};
const newApi: ProjectItem = {
  name: "new-api",
  location: "~/work/new-api",
  state: "notAnalyzed",
  goVersion: "",
  files: 0,
  finished: "",
};

// /api/projects/{name}/analysis の name が、パスの何番目か
const nameSegment = 3;

// 本物の atlas には解析させない。一覧で解析済みのものは解析済みと、ほかは解析中と答える
async function answer(page: Page, projects: ProjectItem[] = [shopApi, marketApi, newApi]) {
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects } }));
  await page.route("/api/projects/*/analysis", async (route) => {
    const name = decodeURIComponent(new URL(route.request().url()).pathname.split("/")[nameSegment] ?? "");
    const found = projects.find((project) => project.name === name);
    if (found?.state === "analyzed") {
      await route.fulfill({ json: analyzed });
      return;
    }
    await route.fulfill({ status: accepted, json: { ...analyzed, state: "analyzing", stage: "readFiles" } });
  });
}

function switchButton(page: Page) {
  return page.getByRole("banner").getByRole("button", { name: /プロジェクトを選ぶ|-api/u });
}

function switchMenu(page: Page) {
  return page.getByRole("menu", { name: "プロジェクトを選ぶ" });
}

async function focusedText(page: Page) {
  return await page.evaluate(() => document.activeElement?.textContent ?? "");
}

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

  await page.getByRole("heading", { name: "atlas" }).click();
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

  await expect(page.getByRole("heading", { name: "atlas" })).toBeVisible();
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
  await expect(page.getByRole("heading", { name: "atlas" })).toBeVisible();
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

test("「検索の候補」からプロジェクトを選んでも、一覧は 1 回だけ読み直す", async ({ page }) => {
  await answer(page);
  let reads = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/projects" && request.method() === "GET") {
      reads += 1;
    }
  });
  await page.goto("/#/search");
  await switchButton(page).click();
  await expect(switchMenu(page).getByRole("menuitem", { name: /market-api/u })).toBeVisible();
  expect(reads).toBe(1);

  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();

  await expect(switchButton(page)).toHaveText("market-apiGo 1.22");
  // 余分に読むなら、移った直後に頼むので、少し待てば数に入る
  await page.waitForTimeout(500);
  expect(reads).toBe(2);
});

test("最初の項目から Shift+Tab でボタンへ戻ると閉じ、開いているときにボタンを押しても閉じる", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Shift+Tab");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
  await expect(button).toHaveAttribute("aria-expanded", "false");

  await button.click();
  await expect(switchMenu(page)).toBeVisible();
  await button.click();
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});

test("メニューを開いたまま履歴を戻ると、メニューが閉じてボタンにフォーカスが残る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await expect(switchButton(page)).toHaveText("market-apiGo 1.22");

  await switchButton(page).focus();
  await page.keyboard.press("Enter");
  await page.goBack();

  await expect(switchButton(page)).toHaveText("shop-apiGo 1.23");
  await expect(switchMenu(page)).toHaveCount(0);
  await expect(switchButton(page)).toBeFocused();
});

test("今のプロジェクトを Enter で選ぶと、閉じてボタンへ戻る", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  const button = switchButton(page);

  await button.focus();
  await page.keyboard.press("Enter");
  expect(await focusedText(page)).toMatch(/^shop-api/u);
  await page.keyboard.press("Enter");

  await expect(switchMenu(page)).toHaveCount(0);
  await expect(button).toBeFocused();
});
