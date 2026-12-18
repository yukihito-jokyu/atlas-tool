import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse } from "../src/api-types";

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
  started: "2026-12-07T14:31:00+09:00",
};

const failed: AnalysisResponse = {
  ...analyzed,
  state: "failed",
  reason: "noGoMod",
  failed: "2026-12-08T09:12:00+09:00",
};

// 本物の atlas には、解析を始めさせない。POST の後は、解析中と答える
async function answerAnalysis(page: Page, answer: AnalysisResponse | number) {
  const state = { posts: 0, gets: 0, answer };
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      state.posts += 1;
      state.answer = analyzing;
      await route.fulfill({ status: accepted, json: analyzing });
      return;
    }
    state.gets += 1;
    const current = state.answer;
    await (typeof current === "number" ? route.fulfill({ status: current }) : route.fulfill({ json: current }));
  });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [] } }));
  return state;
}

// NAV-04。使える解析結果がなければ、解析の様子に合う画面へ、履歴を置き換えて移る
const moves = [
  { name: "解析中", answer: analyzing, screen: "analyzing", heading: "解析しています", posts: 0 },
  { name: "失敗", answer: failed, screen: "analyze-error", heading: "解析できませんでした", posts: 0 },
  {
    name: "未解析",
    answer: { ...analyzed, state: "notAnalyzed" },
    screen: "analyzing",
    heading: "解析しています",
    posts: 1,
  },
];

for (const { name, answer, screen, heading, posts } of moves) {
  test(`${name}のプロジェクトの「つながり」を開くと、「${heading}」を出す`, async ({ page }) => {
    const server = await answerAnalysis(page, answer);
    await page.goto("/#/projects");
    await page.goto("/#/graph?project=shop-api");

    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    expect(new URL(page.url()).hash).toBe(`#/${screen}?project=shop-api`);
    await expect.poll(() => server.posts).toBe(posts);

    await page.goBack();
    expect(new URL(page.url()).hash).toBe("#/projects");
  });
}

const opens = [
  { name: "解析済み", answer: analyzed },
  { name: "失敗したが前回の結果がある", answer: { ...failed, previous: "2026-12-07T14:32:00+09:00" } },
  { name: "解析中だが前回の結果がある", answer: { ...analyzing, previous: "2026-12-07T14:32:00+09:00" } },
];

for (const { name, answer } of opens) {
  test(`${name}プロジェクトは、「つながり」をそのまま開く`, async ({ page }) => {
    const server = await answerAnalysis(page, answer);
    await page.goto("/#/graph?project=shop-api");

    await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
    expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");
    expect(server.posts).toBe(0);
  });
}

test("「変更の確認」も、使える解析結果がなければ失敗の画面を出す", async ({ page }) => {
  await answerAnalysis(page, failed);
  await page.goto("/#/diff?project=shop-api");

  await expect(page.getByRole("heading", { name: "解析できませんでした", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyze-error?project=shop-api");
});

test("プロジェクトの設定は、失敗していても開ける", async ({ page }) => {
  const server = await answerAnalysis(page, failed);
  await page.goto("/#/project-settings?project=shop-api");

  await expect(page.getByRole("heading", { name: "プロジェクトの設定", level: 1 })).toBeVisible();
  expect(server.gets).toBe(0);
});

test("解析の様子を読み込めなければ、もう一度読み込める", async ({ page }) => {
  const server = await answerAnalysis(page, serverError);
  await page.goto("/#/graph?project=shop-api");

  await expect(page.getByRole("alert")).toContainText("解析の結果を読み込めませんでした");

  server.answer = analyzed;
  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
});
