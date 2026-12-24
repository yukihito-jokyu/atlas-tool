// 画面の移り方を通しでたどる e2e（#116）の答え。どの画面へ移っても、同じプロジェクトの同じ結果を返す
import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";
import { answerChanges, sampleChanges } from "./changes-server";
import { answerEntry } from "./entry-server";
import { answer as answerHotspots } from "./hotspots-server";
import { initial } from "./project-settings-helpers";
import { violatedRules } from "./rules-server";
import { answerSearch, noHits, sampleNames } from "./search-helpers";
import { answerRead, sampleTour } from "./tour-helpers";

const created = 201;
const accepted = 202;
const notFound = 404;
// /api/projects/{name} の name が、パスの何番目か
const nameSegment = 3;

export const analyzed: AnalysisResponse = {
  state: "analyzed",
  stage: "",
  branch: "main",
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
export const analyzing: AnalysisResponse = {
  ...analyzed,
  state: "analyzing",
  stage: "readFiles",
  started: "2026-12-07T14:31:00+09:00",
};
// 前回の結果があるので、「前回の結果を見る」で「つながり」を開ける
export const failed: AnalysisResponse = {
  ...analyzed,
  state: "failed",
  reason: "noGoMod",
  failed: "2026-12-08T09:12:00+09:00",
  previous: "2026-12-07T14:32:00+09:00",
};
const notAnalyzed: AnalysisResponse = { ...analyzed, state: "notAnalyzed" };

const sampleFiles = 27;

function item(name: string, analysis: AnalysisResponse): ProjectItem {
  const finished = analysis.state === "analyzed" ? "2026-12-07T14:32:00+09:00" : analysis.previous;
  return {
    name,
    location: `~/work/${name}`,
    state: analysis.state,
    goVersion: finished === "" ? "" : "1.23",
    files: finished === "" ? 0 : sampleFiles,
    finished,
  };
}

function nameOf(url: string) {
  return decodeURIComponent(new URL(url).pathname.split("/")[nameSegment] ?? "");
}

export const listed = { "shop-api": analyzed, "mail-worker": failed, "shop-batch": analyzing };

// 答えていない API は、本物の atlas（保存先が空）へ流さずに記録する。流すと、黙って別の画面になる
async function catchMissed(page: Page) {
  const missed: string[] = [];
  await page.route("/api/**", async (route) => {
    const url = new URL(route.request().url());
    // 「つながり」はプロジェクトを選んでいないときに版を出す。版は本物の atlas が答える
    if (url.pathname === "/api/version") {
      await route.continue();
      return;
    }
    missed.push(`${route.request().method()} ${url.pathname}`);
    await route.fulfill({ status: notFound });
  });
  return missed;
}

async function answerScreens(page: Page) {
  await answerChanges(page, () => sampleChanges);
  await answerEntry(page);
  await answerHotspots(page);
  await answerRead(page);
  await page.route("/api/projects/*/tour", (route) => route.fulfill({ json: sampleTour }));
  await page.route("/api/projects/*/rules", (route) => route.fulfill({ json: violatedRules }));
  await page.route("/api/projects/*/settings", (route) => route.fulfill({ json: initial }));
  await answerSearch(page, (route) => route.fulfill({ json: noHits }));
  await page.route("/api/projects/*/names", (route) => route.fulfill({ json: sampleNames() }));
}

// 本物の atlas には、登録も解析もさせない。解析の様子は set で変え、画面は次に読んだときに知る
async function answerProjects(page: Page, first: Record<string, AnalysisResponse>) {
  const analyses = new Map(Object.entries(first));
  await page.route("/api/projects", async (route) => {
    if (route.request().method() === "POST") {
      analyses.set("shop-api", notAnalyzed);
      await route.fulfill({ status: created, json: { name: "shop-api" } });
      return;
    }
    await route.fulfill({ json: { projects: [...analyses].map(([name, analysis]) => item(name, analysis)) } });
  });
  await page.route("/api/projects/*/analysis", async (route) => {
    const name = nameOf(route.request().url());
    if (route.request().method() === "POST") {
      analyses.set(name, analyzing);
      await route.fulfill({ status: accepted, json: analyzing });
      return;
    }
    const found = analyses.get(name);
    await (found === undefined ? route.fulfill({ status: notFound }) : route.fulfill({ json: found }));
  });
  return {
    set(name: string, analysis: AnalysisResponse) {
      analyses.set(name, analysis);
    },
  };
}

export type World = Awaited<ReturnType<typeof answerProjects>> & { missed: string[] };

// 後に足した route が先に当たるので、受け皿を最初に、プロジェクトと解析の様子を最後に足す
export async function answerWorld(page: Page, projects: Record<string, AnalysisResponse> = listed): Promise<World> {
  const missed = await catchMissed(page);
  await answerScreens(page);
  const world = await answerProjects(page, projects);
  return { ...world, missed };
}
