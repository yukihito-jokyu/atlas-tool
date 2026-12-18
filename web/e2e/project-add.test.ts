import { expect, test } from "@playwright/test";
import type { Locator, Page, Request } from "@playwright/test";

import type { AddProjectProblem, AddProjectRequest, AnalysisResponse, ProjectsResponse } from "../src/api-types";

const added: ProjectsResponse = {
  projects: [
    {
      name: "shop-api",
      location: "~/work/shop-api",
      state: "notAnalyzed",
      goVersion: "",
      files: 0,
      finished: "",
      gitProblem: "",
    },
  ],
};

// 押せるものの数より多ければ、どこかで行き止まりになっている
const maxTabs = 15;

type Answer = { status: number; json?: unknown };

// GET の一覧と、POST の追加は同じパスなので、メソッドで分けて答え、送った POST を残す。
// answered を渡すと、それが終わるまで POST に答えない
async function answerAdd(page: Page, answer: Answer, answered?: Promise<unknown>) {
  const posts: Request[] = [];
  await page.route("/api/projects", async (route) => {
    if (route.request().method() === "POST") {
      posts.push(route.request());
      await answered;
      // 画面がやめた送信には、もう答えられない
      await route.fulfill(answer).catch(() => null);
      return;
    }
    await route.fulfill({ json: added });
  });
  // 追加の後に移る「解析しています」で、本物の atlas に解析を始めさせない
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
  await page.route("/api/projects/*/analysis", (route) => route.fulfill({ json: analyzing }));
  return posts;
}

async function expectAnalyzing(page: Page, project: string) {
  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe(`#/analyzing?project=${project}`);
}

function location(page: Page) {
  return page.getByRole("textbox", { name: "リポジトリの場所" });
}

function branch(page: Page) {
  return page.getByRole("textbox", { name: "解析するブランチ" });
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

  await expect(branch(page)).toBeDisabled();
  await expect(branch(page)).toHaveAccessibleDescription(
    "GitHub の URL から追加するときに入れます。空なら既定のブランチを解析します",
  );
  const skip = page.getByRole("textbox", { name: "解析しないフォルダ" });
  await expect(skip).toHaveValue("vendor/, testdata/");
  await expect(skip).toHaveAccessibleDescription("カンマで区切ります");
});

test("フォルダを入れて「解析する」を押すと、登録して解析を始める", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "shop-api" } });
  await page.goto("/#/project-add");

  await location(page).fill("~/work/shop-api");
  await page.getByRole("textbox", { name: "解析しないフォルダ" }).fill("vendor/, , internal/gen/ ");
  await page.getByRole("button", { name: "解析する" }).click();

  await expectAnalyzing(page, "shop-api");

  expect(posts).toHaveLength(1);
  const want: AddProjectRequest = { location: "~/work/shop-api", branch: "", skip: ["vendor/", "internal/gen/"] };
  expect(posts[0]?.postDataJSON()).toStrictEqual(want);
});

for (const url of [
  "https://github.com/golang/example",
  "git@github.com:golang/example.git",
  "github.com/golang/example",
]) {
  test(`URL ${url} を入れると、解析するブランチを入れられる`, async ({ page }) => {
    await page.goto("/#/project-add");

    await location(page).fill(url);
    await expect(branch(page)).toBeEnabled();

    await location(page).fill("~/work/shop-api");
    await expect(branch(page)).toBeDisabled();
  });
}

test("URL から追加する間は取得していることを出し、終われば解析を始める", async ({ page }) => {
  const release: Array<() => void> = [];
  const answered = new Promise((resolve) => {
    release.push(() => resolve(null));
  });
  const posts = await answerAdd(page, { status: 201, json: { name: "example" } }, answered);
  await page.goto("/#/project-add");

  await location(page).fill("https://github.com/golang/example");
  await branch(page).fill(" dev ");
  await page.getByRole("button", { name: "解析する" }).click();

  await expect(page.getByRole("status")).toHaveText("GitHub から取得しています。大きなリポジトリは数分かかります。");
  await page.getByRole("button", { name: "解析する" }).click();
  release[0]?.();

  await expectAnalyzing(page, "example");
  expect(posts).toHaveLength(1);
  const want: AddProjectRequest = {
    location: "https://github.com/golang/example",
    branch: "dev",
    skip: ["vendor/", "testdata/"],
  };
  expect(posts[0]?.postDataJSON()).toStrictEqual(want);
});

test("取得の間に「やめる」を押すと、一覧に戻り、取得をやめる", async ({ page }) => {
  const never = new Promise(() => {
    // 答えないまま、画面がやめるのを待つ
  });
  const posts = await answerAdd(page, { status: 201, json: { name: "example" } }, never);
  await page.goto("/#/project-add");

  await location(page).fill("https://github.com/golang/example");
  await page.getByRole("button", { name: "解析する" }).click();
  await expect(page.getByRole("status")).toBeVisible();

  const failed = page.waitForEvent("requestfailed", (request) => request.method() === "POST");
  await page.getByRole("link", { name: "やめる" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect((await failed).url()).toMatch(/\/api\/projects$/u);
  expect(posts).toHaveLength(1);
});

const reasons: Array<{ problem: AddProjectProblem["problem"]; text: string }> = [
  { problem: "notFound", text: "フォルダが見つかりません。/ か ~ から始まる場所を確かめてください。" },
  {
    problem: "noGoMod",
    text: "このフォルダとその下に go.mod が見つかりません。Go のモジュールがあるフォルダを指定してください。",
  },
  { problem: "registered", text: "このフォルダは登録済みです。プロジェクトの一覧から開いてください。" },
  {
    problem: "badUrl",
    text: "GitHub のリポジトリの URL として読めません。https://github.com/持ち主/名前 か git@github.com:持ち主/名前.git の形で入れてください。",
  },
  {
    problem: "credentials",
    text: "URL に名前かトークンが入っています。atlas はトークンを受け取らないので、外して入れてください。非公開のリポジトリは、端末の git の権限で取得します。",
  },
  { problem: "repoRegistered", text: "このリポジトリは登録済みです。プロジェクトの一覧から開いてください。" },
  {
    problem: "repoNoGoMod",
    text: "このリポジトリに go.mod が見つかりません。Go のモジュールがあるリポジトリを指定してください。",
  },
  {
    problem: "unreachable",
    text: "リポジトリが見つからないか、この端末の git に読む権限がありません。URL と、端末で git clone できるかを確かめてください。",
  },
  { problem: "offline", text: "GitHub につながりません。ネットワークを確かめて、もう一度押してください。" },
  {
    problem: "noGit",
    text: "git が見つからないので、取得できません。https://git-scm.com/downloads から入れて、もう一度押してください。",
  },
  {
    problem: "timeout",
    text: "取得が 10 分で終わりませんでした。端末で git clone したフォルダを指定してください。",
  },
  {
    problem: "fetchFailed",
    text: "取得できませんでした。端末で git clone できるかを確かめて、もう一度押してください。",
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

test("ブランチがなければ、ブランチの欄に理由を出す", async ({ page }) => {
  await answerAdd(page, { status: 422, json: { problem: "noBranch" } });
  await page.goto("/#/project-add");

  await location(page).fill("https://github.com/golang/example");
  await branch(page).fill("missing");
  await page.getByRole("button", { name: "解析する" }).click();

  const text = "このブランチがリポジトリにありません。名前を確かめるか、空にして既定のブランチを解析してください。";
  await expect(page.getByRole("alert")).toHaveText(text);
  await expect(branch(page)).toHaveAttribute("aria-invalid", "true");
  await expect(branch(page)).toHaveAccessibleDescription(new RegExp(`^${text}`, "u"));
  await expect(branch(page)).toBeFocused();
  await expect(location(page)).not.toHaveAttribute("aria-invalid", "true");
});

test("場所が空なら、送らずに入れるよう伝える", async ({ page }) => {
  const posts = await answerAdd(page, { status: 201, json: { name: "x" } });
  await page.goto("/#/project-add");

  await page.getByRole("button", { name: "解析する" }).click();

  await expect(page.getByRole("alert")).toHaveText(
    "リポジトリの場所が空です。GitHub の URL か、フォルダの場所を入れてください。",
  );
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
  await expectAnalyzing(page, "shop-api");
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
