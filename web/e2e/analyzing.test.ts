import { expect, test } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

import type { AnalysisResponse, ProjectItem } from "../src/api-types";

test.use({ timezoneId: "Asia/Tokyo" });

const notFound = 404;
const serverError = 500;
const stageCount = 4;
const halves = 2;
// 画面は 1 秒ごとに読むので、2 回は読む長さ
const pollTwice = 2500;

const analyzing: AnalysisResponse = {
  state: "analyzing",
  stage: "traceCalls",
  branch: "main",
  started: "2026-12-07T14:31:00+09:00",
  reason: "",
  failed: "",
  previous: "",
  files: 27,
  functions: 58,
  calls: 0,
  percent: 0,
  remaining: 0,
};

const shopApi = { name: "shop-api", location: "~/work/shop-api", state: "analyzing", goVersion: "", files: 0 };

const projects: ProjectItem[] = [
  { ...shopApi, finished: "", gitProblem: "" },
  {
    name: "market-api",
    location: "~/work/market-api",
    state: "analyzed",
    goVersion: "1.26",
    files: 3180,
    finished: "2026-12-06T00:05:00Z",
    gitProblem: "",
  },
];

// 本物の atlas には、解析を始めさせない。answer を書き換えると、次に読んだときの答えが変わる
async function answerAnalysis(page: Page, first: AnalysisResponse | number) {
  const state = { answer: first, posts: 0 };
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      state.posts += 1;
      state.answer = { ...analyzing, stage: "readFiles", files: 0, functions: 0, percent: 0, remaining: 0 };
    }
    const { answer } = state;
    await (typeof answer === "number" ? route.fulfill({ status: answer }) : route.fulfill({ json: answer }));
  });
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects } }));
  return state;
}

function stage(page: Page, name: string) {
  return page.getByRole("list", { name: "解析の段階" }).getByRole("listitem").filter({ hasText: name });
}

test("4 段階の進み具合を、終わった段階の数とともに出す", async ({ page }) => {
  const server = await answerAnalysis(page, analyzing);
  await page.goto("/#/analyzing?project=shop-api");

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  await expect(page.getByText("shop-api · main · 開始 14:31")).toBeVisible();
  await expect(page.getByRole("list", { name: "解析の段階" }).getByRole("listitem")).toHaveText([
    /ファイルを読む\s*27$/u,
    /関数を見つける\s*58$/u,
    /つながりを調べる\s*進めています$/u,
    /テストを対応づける\s*待っています$/u,
  ]);
  await expect(page.getByRole("status")).toHaveText("つながりを調べるを進めています");
  await expect(page.getByText("終わると「つながり」を開きます。この画面を離れても解析は続きます。")).toBeVisible();
  expect(server.posts).toBe(0);
});

// 残り時間が変わるたびには読み上げないので、段階の 1 行は変わらない
async function expectEstimate(page: Page, percent: string, text: string) {
  await expect(page.getByRole("heading", { name: `${percent}%`, level: 2 })).toBeVisible();
  await expect(page.getByText(text, { exact: true })).toBeVisible();
  await expect(page.getByRole("progressbar", { name: "解析の進み具合" })).toHaveJSProperty("value", Number(percent));
  await expect(page.getByRole("status")).toHaveText("つながりを調べるを進めています");
}

// ANA-19
test("見積もれたら、終わった割合と残り時間を出し、残り時間は進むにつれて減る", async ({ page }) => {
  const server = await answerAnalysis(page, { ...analyzing, percent: 20, remaining: 130 });
  await page.goto("/#/analyzing?project=shop-api");
  await expectEstimate(page, "20", "あと3分ほど");

  server.answer = { ...analyzing, percent: 64, remaining: 30 };
  await expectEstimate(page, "64", "あと30秒ほど");

  server.answer = { ...analyzing, percent: 90, remaining: 8 };
  await expectEstimate(page, "90", "あと10秒ほど");

  server.answer = { ...analyzing, percent: 97, remaining: 3 };
  await expectEstimate(page, "97", "もうすぐ");

  server.answer = { ...analyzing, percent: 99, remaining: 0 };
  await expectEstimate(page, "99", "もうすぐ");
});

test("見積もれないうちは、割合も残り時間も出さない", async ({ page }) => {
  await answerAnalysis(page, { ...analyzing, stage: "readFiles", files: 0, functions: 0 });
  await page.goto("/#/analyzing?project=shop-api");

  await expect(stage(page, "ファイルを読む")).toContainText("進めています");
  await expect(page.getByRole("progressbar")).toHaveCount(0);
  await expect(page.getByText(/^(あと|もうすぐ)/u)).toHaveCount(0);
  await expect(page.getByText(/%$/u)).toHaveCount(0);
});

// 棒の色は疑似要素で描くので、計算した値ではなく、描いた画像の両端を読む
async function readBarEnds(bar: Locator) {
  const image = await bar.screenshot();
  return await bar.evaluate(
    async (_, { png, parts }) => {
      const picture = new Image();
      picture.src = `data:image/png;base64,${png}`;
      await picture.decode();
      const canvas = document.createElement("canvas");
      canvas.width = picture.width;
      canvas.height = picture.height;
      const context = canvas.getContext("2d");
      context?.drawImage(picture, 0, 0);
      const middle = Math.floor(picture.height / parts);
      const edge = Math.floor(picture.height);
      return [edge, picture.width - edge].map((x) => {
        const [red, green, blue] = context?.getImageData(x, middle, 1, 1).data ?? [];
        return `rgb(${red}, ${green}, ${blue})`;
      });
    },
    { png: image.toString("base64"), parts: halves },
  );
}

// 期待する値は、晴天の tokens.json の ink、muted、tint
for (const look of [
  { colorScheme: "light", ink: "rgb(11, 18, 21)", muted: "rgb(86, 98, 111)", tint: "rgb(225, 237, 255)" },
  { colorScheme: "dark", ink: "rgb(234, 242, 250)", muted: "rgb(154, 173, 189)", tint: "rgb(15, 42, 61)" },
] as const) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("割合と残り時間を、晴天の色で出す", async ({ page }) => {
      await answerAnalysis(page, { ...analyzing, percent: 64, remaining: 30 });
      await page.goto("/#/analyzing?project=shop-api");

      const bar = page.getByRole("progressbar", { name: "解析の進み具合" });
      await expect(page.getByRole("heading", { name: "64%", level: 2 })).toHaveCSS("color", look.ink);
      await expect(page.getByText("あと30秒ほど")).toHaveCSS("color", look.muted);
      expect(await readBarEnds(bar)).toStrictEqual([look.ink, look.tint]);
    });
  });
}

test("まだ解析していなければ、解析を始めて、最初の段階から出す", async ({ page }) => {
  const server = await answerAnalysis(page, { ...analyzing, state: "notAnalyzed", stage: "", started: "" });
  await page.goto("/#/analyzing?project=shop-api");

  await expect(stage(page, "ファイルを読む")).toContainText("進めています");
  await expect(stage(page, "関数を見つける")).toContainText("待っています");
  expect(server.posts).toBeGreaterThanOrEqual(1);
});

test("ほかのプロジェクトの解析を待つ間は、どの段階も待っていると出す", async ({ page }) => {
  await answerAnalysis(page, { ...analyzing, stage: "waiting", files: 0, functions: 0 });
  await page.goto("/#/analyzing?project=shop-api");

  await expect(page.getByRole("list", { name: "解析の段階" }).getByText("待っています")).toHaveCount(stageCount);
  await expect(page.getByRole("status")).toHaveText("ほかのプロジェクトの解析が終わるのを待っています");
});

test("画面を離れても解析は続き、戻ると今の段階を出す", async ({ page }) => {
  const server = await answerAnalysis(page, { ...analyzing, stage: "readFiles", files: 0, functions: 0 });
  await page.goto("/#/projects");
  await page.getByRole("link", { name: "様子を見る" }).click();
  await expect(stage(page, "ファイルを読む")).toContainText("進めています");

  await page.getByRole("link", { name: "プロジェクトの一覧へ" }).click();
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  server.answer = analyzing;

  await page.goBack();
  await expect(stage(page, "ファイルを読む")).toContainText("27");
  await expect(stage(page, "つながりを調べる")).toContainText("進めています");
  expect(server.posts).toBe(0);
});

test("解析が終わると「つながり」を開き、戻るで「解析しています」に戻らない", async ({ page }) => {
  const server = await answerAnalysis(page, analyzing);
  await page.goto("/#/projects");
  await page.getByRole("link", { name: "様子を見る" }).click();
  await expect(stage(page, "つながりを調べる")).toContainText("進めています");

  server.answer = { ...analyzing, state: "analyzed", stage: "", started: "" };

  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");

  await page.goBack();
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
});

test("解析に失敗すると「解析できませんでした」へ移る", async ({ page }) => {
  await answerAnalysis(page, { ...analyzing, state: "failed", stage: "", started: "" });
  await page.goto("/#/analyzing?project=shop-api");

  await expect(page.getByRole("heading", { name: "解析できませんでした", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/analyze-error?project=shop-api");
});

test("解析している間も、ほかのプロジェクトを開ける", async ({ page }) => {
  await answerAnalysis(page, analyzing);
  await page.route("/api/projects/market-api/analysis", (route) =>
    route.fulfill({ json: { ...analyzing, state: "analyzed", stage: "", started: "" } }),
  );
  await page.goto("/#/analyzing?project=shop-api");
  await expect(stage(page, "つながりを調べる")).toContainText("進めています");

  await page.getByRole("link", { name: "プロジェクトの一覧へ" }).click();
  await page.getByRole("listitem").filter({ hasText: "market-api" }).getByRole("link", { name: "開く" }).click();

  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=market-api");
});

test("登録していないプロジェクトは、ないことを文で出す", async ({ page }) => {
  await answerAnalysis(page, notFound);
  await page.goto("/#/analyzing?project=shop-api");

  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
});

test("プロジェクトを選んでいなければ、一覧から開くよう案内する", async ({ page }) => {
  await page.goto("/#/analyzing");

  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "プロジェクトを選んでいません", level: 2 })).toBeVisible();
});

test("読み込めなければ、キーボードで「もう一度読み込む」を押して読み直せる", async ({ page }) => {
  const server = await answerAnalysis(page, serverError);
  await page.goto("/#/analyzing?project=shop-api");

  const alert = page.getByRole("alert");
  await expect(alert.getByRole("heading", { name: "解析の様子を読み込めませんでした", level: 2 })).toBeVisible();

  server.answer = analyzing;
  await alert.getByRole("button", { name: "もう一度読み込む" }).focus();
  await page.keyboard.press("Enter");

  await expect(stage(page, "つながりを調べる")).toContainText("進めています");
});

function notYet() {
  return false;
}

// ANA-20。やめる API は、やめた後の様子を返す。release を呼ぶまで答えない
async function answerCancel(page: Page, after: AnalysisResponse | number) {
  const state = { cancels: 0, release: notYet };
  const released = new Promise((resolve) => {
    state.release = () => {
      resolve(true);
      return true;
    };
  });
  await page.route("/api/projects/shop-api/analysis/cancel", async (route) => {
    expect(route.request().method()).toBe("POST");
    state.cancels += 1;
    await released;
    await (typeof after === "number" ? route.fulfill({ status: after }) : route.fulfill({ json: after }));
  });
  return state;
}

const analyzed: AnalysisResponse = {
  ...analyzing,
  state: "analyzed",
  stage: "",
  branch: "",
  started: "",
  files: 0,
  functions: 0,
};
const notAnalyzed: AnalysisResponse = { ...analyzed, state: "notAnalyzed" };

test("「やめる」を押すと解析をやめ、前回の結果があれば「つながり」を開き、戻るで「解析しています」に戻らない", async ({
  page,
}) => {
  const server = await answerAnalysis(page, { ...analyzing, previous: "2026-12-06T09:05:00+09:00" });
  const cancel = await answerCancel(page, analyzed);
  await page.goto("/#/projects");
  await page.getByRole("link", { name: "様子を見る" }).click();
  await expect(page.getByText("やめると、前回の結果が残ります。")).toBeVisible();

  await page.getByRole("button", { name: "やめる" }).click();
  server.answer = analyzed;
  cancel.release();

  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api");
  expect(cancel.cancels).toBe(1);

  await page.goBack();
  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
});

test("前回の結果がなければ、やめると一覧へ移り、解析を始め直さない", async ({ page }) => {
  const server = await answerAnalysis(page, analyzing);
  const cancel = await answerCancel(page, notAnalyzed);
  await page.goto("/#/analyzing?project=shop-api");
  await expect(stage(page, "つながりを調べる")).toContainText("進めています");
  await expect(page.getByText("やめると、前回の結果が残ります。")).toHaveCount(0);

  await page.getByRole("button", { name: "やめる" }).click();
  // やめた後は未解析と答えるので、読み続けると解析を始め直してしまう
  server.answer = notAnalyzed;
  await page.waitForTimeout(pollTwice);
  cancel.release();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/projects");
  expect(server.posts).toBe(0);
});

test("キーボードで「やめる」を押せ、続けて押しても 1 回だけやめる", async ({ page }) => {
  const server = await answerAnalysis(page, analyzing);
  const cancel = await answerCancel(page, analyzed);
  await page.goto("/#/analyzing?project=shop-api");

  const button = page.getByRole("button", { name: "やめる" });
  await button.focus();
  await page.keyboard.press("Enter");
  await page.keyboard.press("Enter");
  await button.dispatchEvent("click");

  await expect(button).toBeDisabled();
  expect(cancel.cancels).toBe(1);

  server.answer = analyzed;
  cancel.release();
  await expect(page.getByRole("heading", { name: "atlas", level: 1 })).toBeVisible();
});

test("やめられなければ、理由を出し、もう一度押せる", async ({ page }) => {
  await answerAnalysis(page, analyzing);
  const cancel = await answerCancel(page, serverError);
  cancel.release();
  await page.goto("/#/analyzing?project=shop-api");

  const button = page.getByRole("button", { name: "やめる" });
  await button.click();

  await expect(page.getByRole("alert")).toHaveText(
    "解析をやめられませんでした。atlas が動いているかを確かめて、もう一度押してください。",
  );
  await expect(button).toBeEnabled();
  await expect(stage(page, "つながりを調べる")).toContainText("進めています");
});
