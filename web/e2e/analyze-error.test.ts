import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse } from "../src/api-types";

const accepted = 202;
const serverError = 500;
const notFound = 404;

const failed: AnalysisResponse = {
  state: "failed",
  stage: "",
  branch: "",
  started: "",
  files: 0,
  functions: 0,
  calls: 0,
};

const analyzing: AnalysisResponse = {
  ...failed,
  state: "analyzing",
  stage: "readFiles",
  started: "2026-12-07T14:31:00+09:00",
};

// 本物の atlas には、解析を始めさせない。postStatus を変えると、POST の答えが変わる
async function answerAnalysis(page: Page, postStatus = accepted) {
  const state = { posts: 0, postStatus };
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() !== "POST") {
      await route.fulfill({ json: state.posts > 0 ? analyzing : failed });
      return;
    }
    state.posts += 1;
    await (state.postStatus === accepted
      ? route.fulfill({ status: accepted, json: analyzing })
      : route.fulfill({ status: state.postStatus }));
  });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [] } }));
  return state;
}

const again = (page: Page) => page.getByRole("button", { name: "もう一度解析する" });

test("「もう一度解析する」を押すと、解析を始めて「解析しています」へ移り、戻るで一覧に戻る", async ({ page }) => {
  const server = await answerAnalysis(page);
  await page.goto("/#/projects");
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByRole("heading", { name: "解析できませんでした", level: 1 })).toBeVisible();
  await again(page).click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyzing?project=shop-api");
  expect(server.posts).toBe(1);

  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/projects");
});

test("始められなければ、理由を出し、もう一度押せる", async ({ page }) => {
  const server = await answerAnalysis(page, serverError);
  await page.goto("/#/analyze-error?project=shop-api");

  await again(page).click();
  await expect(page.getByRole("alert")).toHaveText(
    "解析を始められませんでした。atlas が動いているかを確かめて、もう一度押してください。",
  );

  server.postStatus = accepted;
  await again(page).click();
  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
});

test("登録していないプロジェクトは、ないことを文で出す", async ({ page }) => {
  await answerAnalysis(page, notFound);
  await page.goto("/#/analyze-error?project=shop-api");

  await again(page).click();
  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
  await expect(again(page)).toHaveCount(0);
});

test("プロジェクトを選んでいなければ、一覧から開くよう案内する", async ({ page }) => {
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [] } }));
  await page.goto("/#/analyze-error");

  await expect(page.getByRole("heading", { name: "プロジェクトを選んでいません", level: 2 })).toBeVisible();
  await expect(again(page)).toHaveCount(0);
});
