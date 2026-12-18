import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";

test.use({ timezoneId: "Asia/Tokyo" });

const accepted = 202;
const serverError = 500;
const notFound = 404;

const failed: AnalysisResponse = {
  state: "failed",
  stage: "",
  branch: "main",
  started: "",
  reason: "noGoMod",
  failed: "2026-12-08T09:12:00+09:00",
  previous: "2026-12-07T14:32:00+09:00",
  files: 0,
  functions: 0,
  calls: 0,
  percent: 0,
  remaining: 0,
};

const analyzing: AnalysisResponse = {
  ...failed,
  state: "analyzing",
  stage: "readFiles",
  started: "2026-12-07T14:31:00+09:00",
  reason: "",
  failed: "",
};

// 本物の atlas には、解析を始めさせない。answer と postStatus を変えると、次の答えが変わる
async function answerAnalysis(page: Page, answer: AnalysisResponse | number = failed, postStatus = accepted) {
  const state = { posts: 0, answer, postStatus };
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() !== "POST") {
      const current = state.posts > 0 ? analyzing : state.answer;
      await (typeof current === "number" ? route.fulfill({ status: current }) : route.fulfill({ json: current }));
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
const previousLink = (page: Page) => page.getByRole("link", { name: "前回の結果を見る" });
const settingsLink = (page: Page) => page.getByRole("link", { name: "設定を開く" });
const heading = (page: Page) => page.getByRole("heading", { name: "解析できませんでした", level: 1 });

test("go.mod がなければ、理由と直し方、時刻、ブランチ、前回の結果を出す", async ({ page }) => {
  await answerAnalysis(page);
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(heading(page)).toBeVisible();
  await expect(page.getByRole("heading", { name: "shop-api", level: 2 })).toBeVisible();
  await expect(page.getByText("go.mod を読めませんでした。")).toBeVisible();
  await expect(
    page.getByText(
      "main の最新のコミットで go.mod が見つかりません。リポジトリの一番上に go.mod があるか、設定の「解析しないフォルダ」に入っていないかを確かめてください。",
    ),
  ).toBeVisible();
  await expect(
    page.getByText("12月8日(火) 09:12 · main · 前回の結果(12月7日(月) 14:32)はそのまま見られます"),
  ).toBeVisible();
  await expect(again(page)).toBeVisible();
  await expect(previousLink(page)).toBeVisible();
  await expect(settingsLink(page)).toBeVisible();
});

test("作業中のフォルダを解析したときは、ブランチの代わりに作業中のフォルダと書く", async ({ page }) => {
  await answerAnalysis(page, { ...failed, branch: "" });
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByText(/作業中のフォルダで go\.mod が見つかりません。/u)).toBeVisible();
  await expect(page.getByText("12月8日(火) 09:12 · 前回の結果(12月7日(月) 14:32)はそのまま見られます")).toBeVisible();
});

const reasons = [
  { reason: "noGo", title: "Go が見つかりませんでした。" },
  { reason: "noGit", title: "git が見つかりませんでした。" },
  { reason: "noBranch", title: "ブランチ main が見つかりませんでした。" },
  { reason: "partialClone", title: "main のファイルの中身が手元にありませんでした。" },
  { reason: "nothingReadable", title: "読めるパッケージがありませんでした。" },
  { reason: "stopped", title: "解析の途中で atlas を止めました。" },
  { reason: "unreachable", title: "リポジトリから新しいコミットを取得できませんでした。" },
  { reason: "offline", title: "GitHub につながりませんでした。" },
  { reason: "timeout", title: "新しいコミットの取得が 10 分で終わりませんでした。" },
  { reason: "fetchFailed", title: "新しいコミットを取得できませんでした。" },
  { reason: "other", title: "解析の途中で問題が起きました。" },
  { reason: "somethingNew", title: "解析の途中で問題が起きました。" },
];

for (const { reason, title } of reasons) {
  test(`理由が ${reason} なら「${title}」と出す`, async ({ page }) => {
    await answerAnalysis(page, { ...failed, reason });
    await page.goto("/#/analyze-error?project=shop-api");

    await expect(page.getByText(title)).toBeVisible();
  });
}

test("URL から追加したプロジェクトでブランチがなければ、取得元から消えたと案内する", async ({ page }) => {
  const project: ProjectItem = {
    name: "shop-api",
    location: "https://github.com/example/shop-api",
    state: "failed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  };
  await answerAnalysis(page, { ...failed, reason: "noBranch" });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [project] } }));
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByText(/取得元のリポジトリから main が消えています。/u)).toBeVisible();
  await expect(page.getByText(/ローカルにも origin にも/u)).toHaveCount(0);
});

test("SSH の URL から追加したプロジェクトでブランチがなければ、取得元から消えたと案内する", async ({ page }) => {
  const project: ProjectItem = {
    name: "shop-api",
    location: "git@github.com:example/shop-api.git",
    state: "failed",
    goVersion: "",
    files: 0,
    finished: "",
    gitProblem: "",
  };
  await answerAnalysis(page, { ...failed, reason: "noBranch" });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [project] } }));
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByText(/取得元のリポジトリから main が消えています。/u)).toBeVisible();
  await expect(page.getByText(/ローカルにも origin にも/u)).toHaveCount(0);
});

test("フォルダから追加したプロジェクトでブランチがなければ、ローカルにも origin にもないと案内する", async ({
  page,
}) => {
  await answerAnalysis(page, { ...failed, reason: "noBranch" });
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByText(/ローカルにも origin にも main がありません。/u)).toBeVisible();
});

test("止められた解析は、失敗した時刻を出さない", async ({ page }) => {
  await answerAnalysis(page, { ...failed, reason: "stopped", failed: "" });
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(
    page.getByText("main · 前回の結果(12月7日(月) 14:32)はそのまま見られます", { exact: true }),
  ).toBeVisible();
});

test("「前回の結果を見る」を押すと、前回の結果で「つながり」を開き、戻るで失敗の画面に戻る", async ({ page }) => {
  await answerAnalysis(page);
  await page.goto("/#/analyze-error?project=shop-api");

  await previousLink(page).click();
  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");

  await page.goBack();
  await expect(heading(page)).toBeVisible();
});

test("前回の結果がなければ、「前回の結果を見る」を出さず、ないことを書く", async ({ page }) => {
  await answerAnalysis(page, { ...failed, previous: "" });
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByText("12月8日(火) 09:12 · main · 前回の結果はありません")).toBeVisible();
  await expect(previousLink(page)).toHaveCount(0);
  await expect(again(page)).toBeVisible();
});

test("「設定を開く」を押すと、そのプロジェクトの設定へ移る", async ({ page }) => {
  await answerAnalysis(page);
  await page.goto("/#/analyze-error?project=shop-api");

  await settingsLink(page).click();
  await expect(page.getByRole("heading", { name: "プロジェクトの設定", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/project-settings?project=shop-api");
});

test("3 つの操作は、キーボードで押せる", async ({ page }) => {
  const server = await answerAnalysis(page);
  await page.goto("/#/analyze-error?project=shop-api");

  await previousLink(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  await page.goBack();

  await settingsLink(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "プロジェクトの設定", level: 1 })).toBeVisible();
  await page.goBack();

  await again(page).focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(server.posts).toBe(1);
});

test("「もう一度解析する」を押すと、解析を始めて「解析しています」へ移り、戻るで一覧に戻る", async ({ page }) => {
  const server = await answerAnalysis(page);
  await page.goto("/#/projects");
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(heading(page)).toBeVisible();
  await again(page).click();

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyzing?project=shop-api");
  expect(server.posts).toBe(1);

  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/projects");
});

test("始められなければ、理由を出し、もう一度押せる", async ({ page }) => {
  const server = await answerAnalysis(page, failed, serverError);
  await page.goto("/#/analyze-error?project=shop-api");

  await again(page).click();
  await expect(page.getByRole("alert")).toHaveText(
    "解析を始められませんでした。atlas が動いているかを確かめて、もう一度押してください。",
  );

  server.postStatus = accepted;
  await again(page).click();
  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
});

test("押した後に登録が消えていたら、ないことを文で出す", async ({ page }) => {
  await answerAnalysis(page, failed, notFound);
  await page.goto("/#/analyze-error?project=shop-api");

  await again(page).click();
  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
  await expect(again(page)).toHaveCount(0);
});

test("登録していないプロジェクトは、ないことを文で出す", async ({ page }) => {
  await answerAnalysis(page, notFound);
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
  await expect(again(page)).toHaveCount(0);
});

test("理由を読み込めなければ、もう一度読み込める", async ({ page }) => {
  const server = await answerAnalysis(page, serverError);
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByRole("alert")).toContainText("解析の結果を読み込めませんでした");

  server.answer = failed;
  await page.getByRole("button", { name: "もう一度読み込む" }).click();
  await expect(page.getByText("go.mod を読めませんでした。")).toBeVisible();
});

test("失敗していなければ、今の様子に合う画面へ、履歴を置き換えて移る", async ({ page }) => {
  await answerAnalysis(page, { ...analyzing, state: "analyzed", stage: "", started: "", previous: "" });
  await page.goto("/#/projects");
  await page.goto("/#/analyze-error?project=shop-api");

  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");

  await page.goBack();
  expect(new URL(page.url()).hash).toBe("#/projects");
});

test("プロジェクトを選んでいなければ、一覧から開くよう案内する", async ({ page }) => {
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [] } }));
  await page.goto("/#/analyze-error");

  await expect(page.getByRole("heading", { name: "プロジェクトを選んでいません", level: 2 })).toBeVisible();
  await expect(again(page)).toHaveCount(0);
});
