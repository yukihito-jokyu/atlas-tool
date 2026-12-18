import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";
import { answerPackages } from "./packages-server";

test.use({ timezoneId: "Asia/Tokyo" });

const accepted = 202;
const serverError = 500;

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

const analyzing: AnalysisResponse = {
  ...analyzed,
  state: "analyzing",
  stage: "readFiles",
  started: "2026-12-08T09:11:00+09:00",
  previous: "2026-12-07T14:32:00+09:00",
};

const shopApi: ProjectItem = {
  name: "shop-api",
  location: "~/work/shop-api",
  state: "analyzed",
  goVersion: "1.23",
  files: 27,
  finished: "2026-12-07T14:32:00+09:00",
};

// 本物の atlas には、解析を始めさせない。POST の後は解析中を返し、finish を呼ぶと、新しい時刻で解析済みを返す
async function answer(page: Page, project: ProjectItem = shopApi, postStatus = accepted) {
  const server = { posts: 0, analysis: analyzed, project };
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      server.posts += 1;
      if (postStatus !== accepted) {
        await route.fulfill({ status: postStatus });
        return;
      }
      server.analysis = analyzing;
      server.project = { ...server.project, state: "analyzing" };
      await route.fulfill({ status: accepted, json: analyzing });
      return;
    }
    await route.fulfill({ json: server.analysis });
  });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [server.project] } }));
  await answerPackages(page);
  return {
    server,
    finish() {
      server.analysis = analyzed;
      server.project = { ...server.project, state: "analyzed", finished: "2026-12-08T09:12:00+09:00" };
    },
  };
}

const analyzeButton = (page: Page) => page.getByRole("banner").getByRole("button", { name: "解析する" });

test("ヘッダーに、今のプロジェクトの最終解析の時刻を出す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");

  await expect(page.getByRole("banner").getByText("最終解析 12月7日(月) 14:32")).toBeVisible();
});

test("「解析する」を押すと、解析を始めて「解析しています」へ移り、終わると最終解析の時刻が変わる", async ({ page }) => {
  const { server, finish } = await answer(page);
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("banner").getByText("最終解析 12月7日(月) 14:32")).toBeVisible();

  await analyzeButton(page).click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyzing?project=shop-api");
  expect(server.posts).toBe(1);

  finish();

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await expect(page.getByRole("banner").getByText("最終解析 12月8日(火) 09:12")).toBeVisible();

  // 「解析しています」は履歴を置き換えて「つながり」へ移るので、戻ると押す前の画面に戻る
  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");
});

test("解析中に押すと、動いている解析の「解析しています」へ移る", async ({ page }) => {
  const { server } = await answer(page, { ...shopApi, state: "analyzing" });
  server.analysis = analyzing;
  await page.goto("/#/graph?project=shop-api");

  await analyzeButton(page).click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  await expect(page.getByRole("banner").getByText("最終解析 12月7日(月) 14:32")).toBeVisible();
});

test("解析の結果がなければ、最終解析の時刻を出さない", async ({ page }) => {
  await answer(page, { ...shopApi, state: "failed", goVersion: "", files: 0, finished: "" });
  await page.goto("/#/project-settings?project=shop-api");

  await expect(analyzeButton(page)).toBeVisible();
  await expect(page.getByRole("banner").getByText(/最終解析/u)).toHaveCount(0);
});

test("画面を移った後に一覧を読めなければ、前の時刻を消す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("banner").getByText("最終解析 12月7日(月) 14:32")).toBeVisible();

  await page.route("/api/projects", (route) => route.fulfill({ status: serverError }));
  await page.goto("/#/project-settings?project=shop-api");

  await expect(page.getByRole("banner").getByText(/最終解析/u)).toHaveCount(0);
});

test("キーボードで「解析する」を押せる", async ({ page }) => {
  const { server } = await answer(page);
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("banner").getByText("最終解析 12月7日(月) 14:32")).toBeVisible();

  // 左上から順に Tab で移る。押せるものはヘッダーに 4 つしかない
  await expect(async () => {
    await page.keyboard.press("Tab");
    await expect(analyzeButton(page)).toBeFocused({ timeout: 100 });
  }).toPass();
  await page.keyboard.press("Enter");

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(server.posts).toBe(1);
});

test("始められなければ、ヘッダーに理由を出し、移らない", async ({ page }) => {
  await answer(page, shopApi, serverError);
  await page.goto("/#/graph?project=shop-api");

  await analyzeButton(page).click();

  await expect(page.getByRole("alert")).toHaveText("解析を始められませんでした");
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");
});

test("プロジェクトを選んでいなければ、時刻を出さず、「解析しています」で一覧から開くよう案内する", async ({ page }) => {
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [shopApi] } }));
  await page.goto("/#/graph");

  await expect(page.getByRole("banner").getByText(/最終解析/u)).toHaveCount(0);
  await page.getByRole("banner").getByRole("link", { name: "解析する" }).click();

  await expect(page.getByText("プロジェクトを選んでいません")).toBeVisible();
});
