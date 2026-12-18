import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";

const accepted = 202;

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

export const shopApi: ProjectItem = {
  name: "shop-api",
  location: "~/work/shop-api",
  state: "analyzed",
  goVersion: "1.23",
  files: 27,
  finished: "2026-12-07T14:32:00+09:00",
};
export const marketApi: ProjectItem = {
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
export async function answer(page: Page, projects: ProjectItem[] = [shopApi, marketApi, newApi]) {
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

export function switchButton(page: Page) {
  return page.getByRole("banner").getByRole("button", { name: /プロジェクトを選ぶ|-api/u });
}

export function switchMenu(page: Page) {
  return page.getByRole("menu", { name: "プロジェクトを選ぶ" });
}

export async function focusedText(page: Page) {
  return await page.evaluate(() => document.activeElement?.textContent ?? "");
}
