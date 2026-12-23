// プロジェクトの設定の画面のテストが使う、設定の答えと欄（#14、#112）
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ProjectSettings } from "../src/api-types";
import { answer as answerProjects, shopApi } from "./project-server";

export const noContent = 204;
export const settingsAPI = "/api/projects/shop-api/settings";
export const initial: ProjectSettings = {
  branch: "",
  skip: ["vendor/", "testdata/"],
  tests: true,
  depth: "3",
  period: "90d",
};

// 本物の atlas には保存させない。PUT で送られた設定を覚えて、次の GET で返す
export async function answerSettings(page: Page, settings: ProjectSettings = initial) {
  const server = { settings, puts: [] as ProjectSettings[] };
  await page.route(settingsAPI, async (route) => {
    if (route.request().method() === "PUT") {
      server.settings = route.request().postDataJSON() as ProjectSettings;
      server.puts.push(server.settings);
      await route.fulfill({ status: noContent });
      return;
    }
    await route.fulfill({ json: server.settings });
  });
  return server;
}

export async function openSettings(page: Page, settings: ProjectSettings = initial) {
  const projects = await answerProjects(page, [shopApi]);
  const server = await answerSettings(page, settings);
  await page.goto("/#/project-settings?project=shop-api");
  await expect(page.getByRole("heading", { name: "解析", level: 2 })).toBeVisible();
  return { projects, server };
}

export function skipInput(page: Page) {
  return page.getByRole("textbox", { name: "解析しないフォルダ" });
}

export function branchInput(page: Page) {
  return page.getByRole("textbox", { name: "解析するブランチ" });
}

export function testsSwitch(page: Page) {
  return page.getByRole("switch", { name: /^テストも解析する/u });
}

// 1 つ目の PUT を、release を呼ぶまで止める。送られた順ではなく、終わった順に覚えるので、遅れた保存が後の保存を上書きすると、それが残る
export async function holdFirstSave(page: Page) {
  const server = { settings: initial, puts: 0, release: (): boolean => false };
  const held = new Promise((resolve) => {
    server.release = () => {
      resolve(true);
      return true;
    };
  });
  await page.route(settingsAPI, async (route) => {
    if (route.request().method() !== "PUT") {
      await route.fulfill({ json: server.settings });
      return;
    }
    server.puts += 1;
    const sent = route.request().postDataJSON() as ProjectSettings;
    if (server.puts === 1) {
      await held;
    }
    server.settings = sent;
    await route.fulfill({ status: noContent });
  });
  return server;
}
