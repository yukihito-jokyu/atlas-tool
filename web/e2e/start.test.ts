import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

import type { ProjectItem, ProjectsResponse } from "../src/api-types";

const projects: ProjectItem[] = [
  {
    name: "shop-api",
    location: "~/work/shop-api",
    state: "notAnalyzed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  },
  {
    name: "mail-worker",
    location: "~/work/mail-worker",
    state: "notAnalyzed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  },
];

// 押せるものの数より多ければ、どこかで行き止まりになっている
const maxTabs = 10;

async function answerProjects(page: Page, body: ProjectsResponse) {
  await page.route("/api/projects", (route) => route.fulfill({ json: body }));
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

test("1 つもないときに開くと、ホームが出て、追加するよう案内する", async ({ page }) => {
  await answerProjects(page, { projects: [] });
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "ホーム", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toHaveCount(1);
  await expect(page.getByText("まだプロジェクトがありません。")).toBeVisible();
  await expect(page.getByText("リポジトリを追加すると、ファイルと関数のつながりを解析します。")).toBeVisible();
  await expect(page.getByText("今は Go に対応しています。ほかの言語は準備中です。")).toBeVisible();
  await expect(page.getByRole("link", { name: "プロジェクトを追加" })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "全体の設定" })).toHaveCount(0);
});

test("一覧の画面を開いても、1 つもなければ同じホームが出る", async ({ page }) => {
  await answerProjects(page, { projects: [] });
  await page.goto("/#/projects");

  await expect(page.getByRole("heading", { name: "ホーム", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByRole("link", { name: "追加する", exact: true })).toBeVisible();
});

test("ホームの「追加する」で、プロジェクトを追加の画面へ移る", async ({ page }) => {
  await answerProjects(page, { projects: [] });
  await page.goto("/");

  await page.getByRole("link", { name: "追加する", exact: true }).click();

  await expect(page.getByRole("heading", { name: "プロジェクトを追加", exact: true, level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/project-add");
});

test("キーボードだけで、ホームの「追加する」へ移って開ける", async ({ page }) => {
  await answerProjects(page, { projects: [] });
  await page.goto("/");
  const target = page.getByRole("link", { name: "追加する", exact: true });
  await expect(target).toBeVisible();

  await tabUntilFocused(page, target);
  expect(await target.evaluate((element) => getComputedStyle(element).outlineStyle)).toBe("solid");

  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "プロジェクトを追加", exact: true, level: 1 })).toBeVisible();
});

test("1 つでもあるときに開くと、プロジェクトの一覧が出る", async ({ page }) => {
  await answerProjects(page, { projects });
  await page.goto("/");

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  await expect(page.getByRole("list", { name: "プロジェクト" }).getByRole("listitem")).toHaveCount(projects.length);
  await expect(page.getByRole("heading", { name: "ホーム" })).toHaveCount(0);
});
