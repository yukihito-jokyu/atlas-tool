import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse, GitResponse, ProjectItem } from "../src/api-types";

const serverError = 500;

const analyzed: AnalysisResponse = {
  state: "analyzed",
  stage: "",
  branch: "",
  started: "",
  reason: "",
  failed: "",
  previous: "",
  files: 21,
  functions: 31,
  calls: 38,
  percent: 0,
  remaining: 0,
};

const project: ProjectItem = {
  name: "shop-api",
  location: "~/work/shop-api",
  state: "analyzed",
  goVersion: "1.27.0",
  files: 21,
  finished: "2026-12-19T02:21:16+09:00",
};

const outside: GitResponse = { problem: "outsideGit" };

// 本物の atlas には解析させず、解析済みと答える。理由は、一覧ではなく、プロジェクトの git の API から読む
async function answer(page: Page, git: GitResponse | number) {
  await page.route("/api/projects/shop-api/analysis", (route) => route.fulfill({ json: analyzed }));
  await page.route("/api/projects", (route) => route.fulfill({ json: { projects: [project] } }));
  await page.route("/api/projects/shop-api/git", (route) =>
    typeof git === "number" ? route.fulfill({ status: git }) : route.fulfill({ json: git }),
  );
}

// ANA-24。git の外のフォルダでも、「つながり」と「入口から見る」は、失敗の画面に回さずに開く
for (const { screen, heading } of [
  { screen: "graph", heading: "つながり" },
  { screen: "entry", heading: "入口から見る" },
]) {
  test(`git の外のフォルダでも、「${heading}」を開く`, async ({ page }) => {
    await answer(page, outside);
    await page.goto(`/#/${screen}?project=shop-api`);

    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    expect(new URL(page.url()).hash).toBe(`#/${screen}?project=shop-api`);
    await expect(page.getByText("git で管理していない")).toHaveCount(0);
  });
}

const reasons = [
  { screen: "diff", heading: "変更の確認", title: "git で管理していないフォルダなので、変更を確かめられません" },
  {
    screen: "hotspot",
    heading: "注意するファイル",
    title: "git で管理していないフォルダなので、変更の回数を数えられません",
  },
];

for (const { screen, heading, title } of reasons) {
  test(`git の外のフォルダでは、「${heading}」に使えない理由と直し方を出す`, async ({ page }) => {
    await answer(page, outside);
    await page.goto(`/#/${screen}?project=shop-api`);

    await expect(page.getByRole("heading", { name: heading, level: 1 })).toBeVisible();
    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
    await expect(page.getByText("git init してコミットする")).toBeVisible();
    await expect(page.getByText("この画面はまだありません")).toHaveCount(0);
  });
}

// git がないときに git init を案内すると、入れても直らない
test("git がないときは、「変更の確認」に git を入れるよう出し、git init を案内しない", async ({ page }) => {
  await answer(page, { problem: "noGit" });
  await page.goto("/#/diff?project=shop-api");

  await expect(
    page.getByRole("heading", { name: "git が見つからないので、変更を確かめられません", level: 2 }),
  ).toBeVisible();
  await expect(page.getByText("https://git-scm.com/downloads")).toBeVisible();
  await expect(page.getByText("git init")).toHaveCount(0);
});

// git を使えるか、わからないときは、git の外と言わない
for (const { name, git } of [
  { name: "git を使える", git: { problem: "" } },
  { name: "理由を読めない", git: serverError },
]) {
  test(`${name}ときは、「注意するファイル」に使えない理由を出さない`, async ({ page }) => {
    await answer(page, git);
    await page.route(/\/api\/projects\/shop-api\/hotspots\?/u, (route) =>
      route.fulfill({ json: { period: "90d", hotspots: [] } }),
    );
    await page.goto("/#/hotspot?project=shop-api");

    await expect(page.getByRole("heading", { name: "注意するファイルはありません", level: 2 })).toBeVisible();
    await expect(page.getByText("git で管理していない")).toHaveCount(0);
  });
}

// 期待する値は、晴天の tokens.json の ink と muted
for (const look of [
  { colorScheme: "light", ink: "rgb(11, 18, 21)", muted: "rgb(86, 98, 111)" },
  { colorScheme: "dark", ink: "rgb(234, 242, 250)", muted: "rgb(154, 173, 189)" },
] as const) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("使えない理由を、晴天の色で出す", async ({ page }) => {
      await answer(page, outside);
      await page.goto("/#/diff?project=shop-api");

      await expect(page.getByRole("heading", { name: reasons[0]?.title ?? "", level: 2 })).toHaveCSS("color", look.ink);
      await expect(page.getByText("git init してコミットする")).toHaveCSS("color", look.muted);
    });
  });
}
