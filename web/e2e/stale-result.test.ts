// SET-05。解析しないフォルダかテストを変えたら、解析し直すまで、結果が古いことをヘッダーに出す（#113）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { AnalysisResponse, ProjectSettings } from "../src/api-types";
import { answerPackages } from "./packages-server";
import { shopApi } from "./project-server";
import { initial, noContent, settingsAPI, testsSwitch } from "./project-settings-helpers";

const accepted = 202;
const unavailable = 503;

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

function sameScope(a: ProjectSettings, b: ProjectSettings) {
  return a.tests === b.tests && JSON.stringify(a.skip) === JSON.stringify(b.skip);
}

// 本物の atlas には、保存も解析もさせない。一覧は、atlas と同じく、結果を作った設定と今の設定を比べて stale を返す
async function answer(page: Page) {
  const server = { settings: initial, analyzedWith: initial, analysis: analyzed };
  await page.route("/api/projects", (route) =>
    route.fulfill({
      json: { projects: [{ ...shopApi, stale: !sameScope(server.settings, server.analyzedWith) }] },
    }),
  );
  await page.route(settingsAPI, async (route) => {
    if (route.request().method() === "PUT") {
      server.settings = route.request().postDataJSON() as ProjectSettings;
      await route.fulfill({ status: noContent });
      return;
    }
    await route.fulfill({ json: server.settings });
  });
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      server.analysis = { ...analyzed, state: "analyzing", stage: "readFiles", started: "2026-12-08T09:11:00+09:00" };
      await route.fulfill({ status: accepted, json: server.analysis });
      return;
    }
    await route.fulfill({ json: server.analysis });
  });
  await answerPackages(page);
  return {
    finish() {
      server.analysis = analyzed;
      server.analyzedWith = server.settings;
    },
  };
}

const stale = (page: Page) => page.getByRole("banner").getByText("設定を変える前の結果です");

test("テストの設定を変えると、ヘッダーに古い結果だと出し、元に戻すと消す", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await expect(page.getByRole("heading", { name: "解析", level: 2 })).toBeVisible();
  await expect(page.getByRole("banner").getByText(/最終解析/u)).toBeVisible();
  await expect(stale(page)).toHaveCount(0);

  // 画面を移らなくても、保存したら出す
  await testsSwitch(page).click();
  await expect(stale(page)).toBeVisible();

  await testsSwitch(page).click();
  await expect(stale(page)).toHaveCount(0);
});

test("解析しないフォルダを変えた後、ほかの画面でも出し、解析し直すと消す", async ({ page }) => {
  const { finish } = await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  const skip = page.getByRole("textbox", { name: "解析しないフォルダ" });
  await skip.fill("vendor/");
  await skip.press("Enter");
  await expect(stale(page)).toBeVisible();

  await page.getByRole("navigation", { name: "機能" }).getByRole("link", { name: "つながり" }).click();
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await expect(stale(page)).toBeVisible();

  await page.getByRole("banner").getByRole("button", { name: "解析する" }).click();
  await expect(page.getByRole("heading", { name: "解析しています", level: 1 })).toBeVisible();
  finish();

  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  await expect(stale(page)).toHaveCount(0);
});

test("知らせは、前から置いてある読み上げの入れ物に入れて、支援技術に伝える", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await expect(page.getByRole("banner").getByText(/最終解析/u)).toBeVisible();
  // 読み上げの入れ物が、文を入れるときに増えると、読み上げない支援技術がある
  const regions = await page.getByRole("banner").getByRole("status").count();

  await testsSwitch(page).click();
  await expect(
    page.getByRole("banner").getByRole("status").filter({ hasText: "設定を変える前の結果です" }),
  ).toBeVisible();
  await expect(page.getByRole("banner").getByRole("status")).toHaveCount(regions);
});

test("結果に関わらない設定を保存した後、一覧を読み直せなくても、知らせを消さない", async ({ page }) => {
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await testsSwitch(page).click();
  await expect(stale(page)).toBeVisible();

  await page.route("/api/projects", (route) => route.fulfill({ status: unavailable }));
  const failed = page.waitForResponse((response) => response.url().endsWith("/api/projects"));
  await page.getByRole("button", { name: /^たどる深さの初めの値 /u }).click();
  await page
    .getByRole("menu", { name: "たどる深さの初めの値" })
    .getByRole("menuitem", { name: /^1 段だけ/u })
    .click();
  await failed;
  // 読めなかった答えを描き終えるまで待つ
  await page.evaluate(
    async () =>
      await new Promise((resolve) => {
        requestAnimationFrame(() => requestAnimationFrame(resolve));
      }),
  );

  await expect(stale(page)).toBeVisible();
});

test("幅 320px でも、知らせを横にはみ出さずに出す", async ({ page }) => {
  const width = 320;
  await page.setViewportSize({ width, height: 900 });
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await testsSwitch(page).click();
  await expect(stale(page)).toBeVisible();

  const box = await stale(page).boundingBox();
  expect(box?.x).toBeGreaterThanOrEqual(0);
  expect((box?.x ?? 0) + (box?.width ?? Infinity)).toBeLessThanOrEqual(width);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
});

// 「解析する」の文字が、何行に折れて、ボタンからはみ出していないか
function analyzeLines(page: Page) {
  return page
    .getByRole("banner")
    .getByRole("button", { name: "解析する" })
    .evaluate((button) => {
      const range = document.createRange();
      range.selectNodeContents(button);
      const rects = [...range.getClientRects()];
      const inside = button.getBoundingClientRect();
      const fits = rects.every(
        ({ left, right, top, bottom }) =>
          left >= inside.left && right <= inside.right && top >= inside.top && bottom <= inside.bottom,
      );
      return `${new Set(rects.map(({ top }) => Math.round(top))).size} 行${fits ? "" : "、はみ出す"}`;
    });
}

test("知らせを出しても、「解析する」の文字の折れ方を変えない", async ({ page }) => {
  const narrowest = 320;
  const widest = 1024;
  const step = 32;
  const widths = Array.from({ length: (widest - narrowest) / step + 1 }, (_, index) => narrowest + index * step);
  await answer(page);
  await page.goto("/#/project-settings?project=shop-api");
  await expect(page.getByRole("banner").getByText(/最終解析/u)).toBeVisible();
  await page.evaluate(async () => await document.fonts.ready);

  async function measure() {
    const lines: Record<number, string> = {};
    for (const width of widths) {
      // oxlint-disable-next-line no-await-in-loop
      await page.setViewportSize({ width, height: 900 });
      // oxlint-disable-next-line no-await-in-loop
      lines[width] = await analyzeLines(page);
    }
    return lines;
  }

  const without = await measure();
  await testsSwitch(page).click();
  await expect(stale(page)).toBeVisible();

  expect(await measure()).toEqual(without);
});
