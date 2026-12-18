import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem, ProjectsResponse } from "../src/api-types";

test.use({ timezoneId: "Asia/Tokyo" });

const shopApi: ProjectItem = {
  name: "shop-api",
  location: "https://github.com/example/shop-api",
  state: "analyzed",
  goVersion: "1.23",
  files: 27,
  finished: "2026-12-07T14:32:00+09:00",
  gitProblem: "",
};

const projects: ProjectItem[] = [
  shopApi,
  {
    name: "market-api",
    location: "~/work/market-api",
    state: "analyzed",
    goVersion: "1.26",
    files: 3180,
    finished: "2026-12-06T00:05:00Z",
    gitProblem: "",
  },
  {
    name: "shop-batch",
    location: "~/work/shop-batch",
    state: "analyzing",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  },
  {
    name: "mail-worker",
    location: "https://github.com/example/mail-worker",
    state: "failed",
    goVersion: "1.25",
    files: 12,
    finished: "2026-12-08T00:12:00Z",
    gitProblem: "",
  },
  {
    name: "new-api",
    location: "~/work/new-api",
    state: "notAnalyzed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  },
];

// 押せるものの数より多ければ、どこかで行き止まりになっている
const maxTabs = 30;

async function answerProjects(page: Page, body: ProjectsResponse) {
  await page.route("/api/projects", (route) => route.fulfill({ json: body }));
  // 「解析しています」へ移っても、本物の atlas に解析を始めさせない
  const analyzing: AnalysisResponse = {
    state: "analyzing",
    stage: "readFiles",
    branch: "",
    started: "2026-12-07T14:31:00+09:00",
    reason: "",
    failed: "",
    previous: "",
    files: 0,
    functions: 0,
    calls: 0,
    percent: 0,
    remaining: 0,
  };
  // NAV-04 で戻されないよう、一覧の状態と同じ様子を答える
  const answers: Record<string, AnalysisResponse> = {
    analyzed: { ...analyzing, state: "analyzed", stage: "", started: "" },
    failed: { ...analyzing, state: "failed", stage: "", started: "", reason: "noGoMod" },
  };
  await page.route("/api/projects/*/analysis", async (route) => {
    const name = decodeURIComponent(new URL(route.request().url()).pathname.split("/")[3] ?? "");
    const state = body.projects?.find((project) => project.name === name)?.state ?? "";
    await route.fulfill({ json: answers[state] ?? analyzing });
  });
}

function rows(page: Page) {
  return page.getByRole("list", { name: "プロジェクト" }).getByRole("listitem");
}

function row(page: Page, name: string) {
  return rows(page).filter({ hasText: name });
}

async function tabUntilFocused(page: Page, target: Locator, remaining = maxTabs): Promise<void> {
  if (remaining === 0) {
    throw new Error("Tab を押しても、目当ての場所に移らない");
  }
  await page.keyboard.press("Tab");
  if (await target.evaluate((element) => element === document.activeElement)) {
    return;
  }
  await tabUntilFocused(page, target, remaining - 1);
}

test("プロジェクトが、場所、Go の版、ファイルの数、最終解析、状態とともに並ぶ", async ({ page }) => {
  await answerProjects(page, { projects });
  await page.goto("/#/projects");

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByText(String(projects.length), { exact: true })).toBeVisible();
  await expect(rows(page)).toHaveCount(projects.length);

  await expect(row(page, "shop-api")).toContainText("https://github.com/example/shop-api");
  await expect(row(page, "shop-api")).toContainText("Go 1.23 · 27ファイル");
  await expect(row(page, "shop-api")).toContainText("最終解析 12月7日(月) 14:32");
  await expect(row(page, "shop-api")).toContainText("解析済み");

  await expect(row(page, "market-api")).toContainText("~/work/market-api");
  await expect(row(page, "market-api")).toContainText("Go 1.26 · 3,180ファイル");
  await expect(row(page, "market-api")).toContainText("最終解析 12月6日(日) 09:05");

  await expect(row(page, "shop-batch")).toContainText("解析中");
  await expect(row(page, "mail-worker")).toContainText("失敗");
  await expect(row(page, "new-api")).toContainText("まだ解析していません");
  await expect(row(page, "new-api")).toContainText("未解析");
});

const actions = [
  { name: "shop-api", action: "開く", screen: "graph", heading: "atlas" },
  { name: "shop-batch", action: "様子を見る", screen: "analyzing", heading: "解析しています" },
  { name: "mail-worker", action: "理由を見る", screen: "analyze-error", heading: "解析できませんでした" },
  { name: "new-api", action: "開く", screen: "analyzing", heading: "解析しています" },
];

for (const { name, action, screen, heading } of actions) {
  test(`${name} の行に「${action}」が出て、押すとそのプロジェクトの画面へ移る`, async ({ page }) => {
    await answerProjects(page, { projects });
    await page.goto("/#/projects");

    const link = row(page, name).getByRole("link", { name: action, exact: true });
    await expect(link).toHaveAccessibleDescription(name);
    await link.click();

    await expect(page.getByRole("heading", { name: heading, exact: true, level: 1 })).toBeVisible();
    expect(new URL(page.url()).hash).toBe(`#/${screen}?project=${name}`);
  });
}

test("行ごとの操作のボタンと、プロジェクトを追加が出る", async ({ page }) => {
  await answerProjects(page, { projects });
  await page.goto("/#/projects");

  await expect(rows(page).getByRole("button", { name: /の操作$/u })).toHaveCount(projects.length);
  await expect(row(page, "shop-api").getByRole("button", { name: "shop-api の操作" })).toBeVisible();

  await page.getByRole("link", { name: "プロジェクトを追加" }).click();
  await expect(page.getByRole("heading", { name: "プロジェクトを追加", exact: true, level: 1 })).toBeVisible();
});

test("キーボードだけで、行の「理由を見る」へ移って開ける", async ({ page }) => {
  await answerProjects(page, { projects });
  await page.goto("/#/projects");
  const target = row(page, "mail-worker").getByRole("link", { name: "理由を見る" });

  await tabUntilFocused(page, target);
  const ring = await target.evaluate((element) => getComputedStyle(element).outlineStyle);
  expect(ring).toBe("solid");

  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "解析できませんでした", level: 1 })).toBeVisible();
});

test("読み込めなければ、理由とすることを文で出し、「もう一度読み込む」で読み直す", async ({ page }) => {
  let calls = 0;
  await page.route("/api/projects", async (route) => {
    calls += 1;
    await (calls === 1 ? route.fulfill({ status: 500 }) : route.fulfill({ json: { projects } }));
  });
  await page.goto("/#/projects");

  const alert = page.getByRole("alert");
  await expect(alert.getByRole("heading", { name: "プロジェクトを読み込めませんでした", level: 2 })).toBeVisible();
  await expect(alert).toContainText("atlas が動いているかを確かめて、もう一度読み込んでください。");

  await alert.getByRole("button", { name: "もう一度読み込む" }).focus();
  await page.keyboard.press("Enter");

  await expect(rows(page)).toHaveCount(projects.length);
  await expect(alert).toHaveCount(0);
  expect(await page.locator(":focus").evaluate((element) => getComputedStyle(element).outlineStyle)).toBe("none");
});

test("知らない状態が返ってきたら、読み込めなかったことにする", async ({ page }) => {
  await answerProjects(page, { projects: [{ ...shopApi, state: "paused" }] });
  await page.goto("/#/projects");

  await expect(page.getByRole("heading", { name: "プロジェクトを読み込めませんでした", level: 2 })).toBeVisible();
});
