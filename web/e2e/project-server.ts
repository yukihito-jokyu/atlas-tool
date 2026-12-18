import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";

export const noContent = 204;
export const serverError = 500;

export const shopApi: ProjectItem = {
  name: "shop-api",
  location: "~/work/shop-api",
  state: "analyzed",
  goVersion: "1.23",
  files: 27,
  finished: "2026-12-07T14:32:00+09:00",
};
export const mailWorker: ProjectItem = {
  name: "mail-worker",
  location: "https://github.com/example/mail-worker",
  state: "analyzing",
  goVersion: "",
  files: 0,
  finished: "",
};
export const newApi: ProjectItem = {
  name: "new-api",
  location: "~/work/new-api",
  state: "notAnalyzed",
  goVersion: "",
  files: 0,
  finished: "",
};

const analyzing: AnalysisResponse = {
  state: "analyzing",
  stage: "readFiles",
  branch: "",
  started: "2026-12-08T09:11:00+09:00",
  reason: "",
  failed: "",
  previous: "",
  files: 0,
  functions: 0,
  calls: 0,
  percent: 0,
  remaining: 0,
};

// /api/projects/{name} の name が、パスの何番目か
const nameSegment = 3;

function nameOf(url: string) {
  return decodeURIComponent(new URL(url).pathname.split("/")[nameSegment] ?? "");
}

export const defaultProjects = [shopApi, mailWorker, newApi];

// 本物の atlas には、解析も外すこともさせない。外すと、その名前を一覧から除いて答える
export async function answer(page: Page, projects: ProjectItem[] = defaultProjects, deleteStatus = noContent) {
  const server = { projects, posts: [] as string[], deletes: [] as string[] };
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: server.projects } }));
  await page.route("/api/projects/*/analysis", async (route) => {
    if (route.request().method() === "POST") {
      server.posts.push(nameOf(route.request().url()));
    }
    await route.fulfill({ status: 202, json: analyzing });
  });
  await page.route("/api/projects/*", async (route) => {
    if (route.request().method() !== "DELETE") {
      await route.fallback();
      return;
    }
    const name = nameOf(route.request().url());
    server.deletes.push(name);
    if (deleteStatus === noContent) {
      server.projects = server.projects.filter((project) => project.name !== name);
    }
    await route.fulfill({ status: deleteStatus });
  });
  return server;
}

export function row(page: Page, name: string) {
  return page.getByRole("list", { name: "プロジェクト" }).getByRole("listitem").filter({ hasText: name });
}

export function moreButton(page: Page, name: string) {
  return page.getByRole("button", { name: `${name} の操作` });
}

export function menu(page: Page, name: string) {
  return page.getByRole("menu", { name: `${name} の操作` });
}

export async function isFocused(page: Page, name: string) {
  return await page.evaluate((label) => document.activeElement?.textContent?.startsWith(label) ?? false, name);
}
