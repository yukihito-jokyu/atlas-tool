// プロジェクトの設定で、解析するブランチを変える（#112）
import { expect, test } from "@playwright/test";

import { branchInput, holdFirstSave, initial, openSettings, testsSwitch } from "./project-settings-helpers";
import { answer as answerProjects, mailWorker, shopApi } from "./project-server";

test("PRJ-18。解析するブランチは、前後の空白を除き、Enter と欄を離れたときに保存する", async ({ page }) => {
  const { server } = await openSettings(page);

  await expect(branchInput(page)).toHaveValue("");
  await expect(branchInput(page)).toHaveAccessibleDescription("空なら、作業中のフォルダをそのまま解析します");
  await branchInput(page).fill(" feature/pay ");
  await branchInput(page).press("Enter");
  await expect(page.locator(".toast")).toHaveText(
    "保存しました。ブランチ、解析しないフォルダ、テストは、次に解析したときに効きます",
  );
  // 変えていなければ送らない
  await testsSwitch(page).focus();
  await branchInput(page).fill("feature/pay");
  await testsSwitch(page).focus();
  await branchInput(page).fill("");
  await testsSwitch(page).focus();

  await expect
    .poll(() => server.puts)
    .toStrictEqual([
      { ...initial, branch: "feature/pay" },
      { ...initial, branch: "" },
    ]);

  await page.reload();
  await expect(branchInput(page)).toHaveValue("");
});

test("URL から追加したプロジェクトでは、空のときに取得したブランチを解析すると出す", async ({ page }) => {
  await answerProjects(page, [mailWorker]);
  await page.route("/api/projects/mail-worker/settings", (route) =>
    route.fulfill({ json: { ...initial, branch: "develop" } }),
  );
  await page.goto("/#/project-settings?project=mail-worker");

  await expect(branchInput(page)).toHaveValue("develop");
  await expect(branchInput(page)).toHaveAccessibleDescription("空なら、追加したときに取得したブランチを解析します");
});

test("ブランチを変えてすぐ「解析する」を押すと、保存してから、そのブランチの解析を頼む", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  const server = await holdFirstSave(page);
  const analyzed: string[] = [];
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      analyzed.push(server.settings.branch);
    }
    await route.fallback();
  });
  await page.goto("/#/project-settings?project=shop-api");

  await branchInput(page).fill("feature/pay");
  await page.getByRole("button", { name: "解析する", exact: true }).click();
  await page
    .waitForRequest((request) => request.method() === "POST" && request.url().endsWith("/analysis"), {
      timeout: 1000,
    })
    .catch(() => null);
  server.release();

  await expect.poll(() => analyzed).toStrictEqual(["feature/pay"]);
});

test("ブランチの名前として使えない名前は、保存できない理由を、その名前のことと出す", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  await page.route("/api/projects/shop-api/settings", (route) =>
    route.request().method() === "PUT" ? route.fulfill({ status: 400 }) : route.fulfill({ json: initial }),
  );
  await page.goto("/#/project-settings?project=shop-api");

  await branchInput(page).fill("release next");
  await branchInput(page).press("Enter");

  await expect(page.getByRole("alert")).toHaveText(
    "保存できませんでした。ブランチの名前に使えない文字か書き方があります。",
  );
});
