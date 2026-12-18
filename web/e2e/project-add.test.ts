import { expect, test } from "@playwright/test";
import type { Locator, Page, Request } from "@playwright/test";

import type { AddProjectProblem, AddProjectRequest, ProjectsResponse } from "../src/api-types";

const added: ProjectsResponse = {
  projects: [
    { name: "shop-api", location: "~/work/shop-api", state: "notAnalyzed", goVersion: "", files: 0, finished: "" },
  ],
};

// 押せるものの数より多ければ、どこかで行き止まりになっている
const maxTabs = 15;

type Answer = { status: number; json?: unknown };

// GET の一覧と、POST の追加は同じパスなので、メソッドで分けて答え、送った POST を残す
async function answerAdd(page: Page, answer: Answer) {
  const posts: Request[] = [];
  await page.route("/api/projects", async (route) => {
    if (route.request().method() === "POST") {
      posts.push(route.request());
      await route.fulfill(answer);
      return;
    }
    await route.fulfill({ json: added });
  });
  return posts;
}

function location(page: Page) {
  return page.getByRole("textbox", { name: "リポジトリの場所" });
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

test("画面案の欄が出て、言語は Go だけを選べる", async ({ page }) => {
  await page.goto("/#/project-add");

  await expect(page.getByRole("heading", { name: "プロジェクトを追加", exact: true, level: 1 })).toBeVisible();
  await expect(location(page)).toHaveAccessibleDescription("GitHub の URL か、この端末のフォルダを指定します");

  const languages = page.getByRole("radiogroup", { name: "言語" });
  await expect(languages.getByRole("radio", { name: /^Go/u })).toBeChecked();
  await expect(languages.getByRole("radio", { name: /^TypeScript/u })).toBeDisabled();
  await expect(languages.getByRole("radio", { name: /^Python/u })).toBeDisabled();

  await expect(page.getByRole("textbox", { name: "解析するブランチ" })).toBeDisabled();
  const skip = page.getByRole("textbox", { name: "解析しないフォルダ" });
  await expect(skip).toHaveValue("vendor/, testdata/");
  await expect(skip).toHaveAccessibleDescription("カンマで区切ります");
});

test("フォルダを入れて「解析する」を押すと、登録して一覧に戻る", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "shop-api" } });
  await page.goto("/#/project-add");

  await location(page).fill("~/work/shop-api");
  await page.getByRole("textbox", { name: "解析しないフォルダ" }).fill("vendor/, , internal/gen/ ");
  await page.getByRole("button", { name: "解析する" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/projects");
  await expect(page.getByRole("list", { name: "プロジェクト" })).toContainText("shop-api");

  expect(posts).toHaveLength(1);
  const want: AddProjectRequest = { location: "~/work/shop-api", skip: ["vendor/", "internal/gen/"] };
  expect(posts[0]?.postDataJSON()).toStrictEqual(want);
});

const reasons: Array<{ problem: AddProjectProblem["problem"]; text: string }> = [
  { problem: "notFound", text: "フォルダが見つかりません。/ か ~ から始まる場所を確かめてください。" },
  {
    problem: "noGoMod",
    text: "このフォルダとその下に go.mod が見つかりません。Go のモジュールがあるフォルダを指定してください。",
  },
  { problem: "registered", text: "このフォルダは登録済みです。プロジェクトの一覧から開いてください。" },
  {
    problem: "url",
    text: "GitHub の URL からの追加は準備中です。今は、この端末のフォルダを指定してください。",
  },
];

for (const { problem, text } of reasons) {
  test(`登録できない理由 ${problem} を、場所の欄に出し、画面に残る`, async ({ page }) => {
    await answerAdd(page, { status: 422, json: { problem } });
    await page.goto("/#/project-add");

    await location(page).fill("~/work/shop-api");
    await page.getByRole("button", { name: "解析する" }).click();

    await expect(page.getByRole("alert")).toHaveText(text);
    await expect(location(page)).toHaveAttribute("aria-invalid", "true");
    await expect(location(page)).toHaveAccessibleDescription(new RegExp(`^${text}`, "u"));
    await expect(location(page)).toBeFocused();
    expect(new URL(page.url()).hash).toBe("#/project-add");
  });
}

test("場所が空なら、送らずに入れるよう伝える", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "x" } });
  await page.goto("/#/project-add");

  await page.getByRole("button", { name: "解析する" }).click();

  await expect(page.getByRole("alert")).toHaveText("リポジトリの場所が空です。フォルダの場所を入れてください。");
  expect(posts).toHaveLength(0);
});

test("atlas が答えなければ、もう一度押すよう伝える", async ({ page }) => {
  await answerAdd(page, { status: 500 });
  await page.goto("/#/project-add");

  await location(page).fill("~/work/shop-api");
  await page.getByRole("button", { name: "解析する" }).click();

  await expect(page.getByRole("alert")).toHaveText(
    "追加できませんでした。atlas が動いているかを確かめて、もう一度押してください。",
  );
  await expect(location(page)).not.toHaveAttribute("aria-invalid", "true");
});

test("「やめる」で一覧に戻り、何も送らない", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "x" } });
  await page.goto("/#/project-add");

  await location(page).fill("~/work/shop-api");
  await page.getByRole("link", { name: "やめる" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/projects");
  expect(posts).toHaveLength(0);
});

test("キーボードだけで、場所を入れて登録できる", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "shop-api" } });
  await page.goto("/#/project-add");

  await tabUntilFocused(page, location(page));
  await page.keyboard.type("~/work/shop-api");
  const submit = page.getByRole("button", { name: "解析する" });
  await tabUntilFocused(page, submit);
  expect(await submit.evaluate((element) => getComputedStyle(element).outlineStyle)).toBe("solid");

  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect(posts).toHaveLength(1);
});

test("キーボードだけで、言語の Go を選んだまま「やめる」へ移って戻れる", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "x" } });
  await page.goto("/#/project-add");

  await tabUntilFocused(page, page.getByRole("radio", { name: /^Go/u }));
  const cancel = page.getByRole("link", { name: "やめる" });
  await tabUntilFocused(page, cancel);
  expect(await cancel.evaluate((element) => getComputedStyle(element).outlineStyle)).toBe("solid");

  await page.keyboard.press("Enter");
  expect(new URL(page.url()).hash).toBe("#/projects");
  expect(posts).toHaveLength(0);
});
