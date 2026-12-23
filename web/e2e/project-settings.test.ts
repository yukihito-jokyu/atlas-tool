// プロジェクトの設定（#14）
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ProjectSettings } from "../src/api-types";
import { answerChanges, changesHash, sampleChanges } from "./changes-server";
import { hashParams } from "./file-map-helpers";
import { answerAll, chooseDepth, chosen, depthButton, functionHash } from "./function-map-helpers";
import { answerFunctionMap, calcTotal, sampleFunctionMap } from "./function-server";
import { answer as answerHotspots, hash as hotspotHash, sampleResponse } from "./hotspots-server";
import { answer as answerProjects, newApi, serverError, shopApi } from "./project-server";
import {
  answerSettings,
  holdFirstSave,
  initial,
  noContent,
  openSettings,
  settingsAPI,
  skipInput,
  testsSwitch,
} from "./project-settings-helpers";

async function choose(page: Page, name: string, label: string) {
  await page.getByRole("button", { name: new RegExp(`^${name} `, "u") }).click();
  await page
    .getByRole("menu", { name })
    .getByRole("menuitem", { name: new RegExp(`^${label}`, "u") })
    .click();
}

test("SET-03。保存した設定を出し、変えるたびに、すべての設定を送って保存する", async ({ page }) => {
  const { server } = await openSettings(page);

  await expect(skipInput(page)).toHaveValue("vendor/, testdata/");
  await expect(testsSwitch(page)).toBeChecked();
  await expect(page.getByRole("button", { name: /^たどる深さの初めの値 /u })).toHaveText("3 段まで");
  await expect(page.getByRole("button", { name: /^注意するファイルの期間 /u })).toHaveText("90日");

  await skipInput(page).fill(" vendor/, internal/db/ ,, ");
  await skipInput(page).press("Enter");
  await expect(page.locator(".toast")).toHaveText(
    "保存しました。ブランチ、解析しないフォルダ、テストは、次に解析したときに効きます",
  );
  await testsSwitch(page).click();
  await choose(page, "たどる深さの初めの値", "1 段だけ");
  await choose(page, "注意するファイルの期間", "1年");

  await expect
    .poll(() => server.puts)
    .toStrictEqual([
      { ...initial, skip: ["vendor/", "internal/db/"] },
      { ...initial, skip: ["vendor/", "internal/db/"], tests: false },
      { branch: "", skip: ["vendor/", "internal/db/"], tests: false, depth: "1", period: "90d" },
      { branch: "", skip: ["vendor/", "internal/db/"], tests: false, depth: "1", period: "1y" },
    ]);

  // 開き直しても、保存した設定が出る
  await page.reload();
  await expect(skipInput(page)).toHaveValue("vendor/, internal/db/");
  await expect(testsSwitch(page)).not.toBeChecked();
  await expect(page.getByRole("button", { name: /^たどる深さの初めの値 /u })).toHaveText("1 段だけ");
  await expect(page.getByRole("button", { name: /^注意するファイルの期間 /u })).toHaveText("1年");
});

test("解析しないフォルダは、欄を離れたときにも保存し、変えていなければ送らない", async ({ page }) => {
  const { server } = await openSettings(page);

  await skipInput(page).focus();
  await testsSwitch(page).focus();
  await skipInput(page).fill("vendor/");
  await testsSwitch(page).focus();

  await expect.poll(() => server.puts).toStrictEqual([{ ...initial, skip: ["vendor/"] }]);
});

test("保存できなければ、その理由を出す", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  await page.route(settingsAPI, (route) =>
    route.request().method() === "PUT" ? route.fulfill({ status: 500 }) : route.fulfill({ json: initial }),
  );
  await page.goto("/#/project-settings?project=shop-api");

  await testsSwitch(page).click();

  await expect(page.getByRole("alert")).toHaveText("保存できませんでした。atlas が動いているかを確かめてください。");
});

test("開き直しても、前に開いたときの保存が終わってから読み、後の変更を残す", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  const server = await holdFirstSave(page);
  await page.goto("/#/project-settings?project=shop-api");

  await skipInput(page).fill("internal/db/");
  const first = page.waitForRequest((request) => request.method() === "PUT");
  await skipInput(page).press("Enter");
  await first;
  await page.evaluate(() => {
    globalThis.location.hash = "/projects";
  });
  await expect(skipInput(page)).toHaveCount(0);
  await page.evaluate(() => {
    globalThis.location.hash = "/project-settings?project=shop-api";
  });
  // 直す前は、保存が止まっている間に設定を読んで出していた。直した後は、保存が終わるまで出さない
  await testsSwitch(page)
    .waitFor({ timeout: 1000 })
    .catch(() => null);
  server.release();
  await testsSwitch(page).click();

  await expect.poll(() => server.settings).toStrictEqual({ ...initial, skip: ["internal/db/"], tests: false });
});

test("解析しないフォルダを変えてすぐ「解析する」を押すと、保存してから解析を頼む", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  const server = await holdFirstSave(page);
  const analyzed: Array<string[] | null> = [];
  await page.route("/api/projects/shop-api/analysis", async (route) => {
    if (route.request().method() === "POST") {
      analyzed.push(server.settings.skip);
    }
    await route.fallback();
  });
  await page.goto("/#/project-settings?project=shop-api");

  await skipInput(page).fill("internal/db/");
  await page.getByRole("button", { name: "解析する", exact: true }).click();
  // 直す前は、保存が止まっている間に解析を頼んでいた。頼まなければ、待ってから保存を進める
  await page
    .waitForRequest((request) => request.method() === "POST" && request.url().endsWith("/analysis"), {
      timeout: 1000,
    })
    .catch(() => null);
  server.release();

  await expect.poll(() => analyzed).toStrictEqual([["internal/db/"]]);
});

test("解析しないフォルダを保存できなければ、同じ値でも送り直せる", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  const puts: ProjectSettings[] = [];
  await page.route(settingsAPI, async (route) => {
    if (route.request().method() !== "PUT") {
      await route.fulfill({ json: initial });
      return;
    }
    puts.push(route.request().postDataJSON() as ProjectSettings);
    await route.fulfill({ status: puts.length === 1 ? serverError : noContent });
  });
  await page.goto("/#/project-settings?project=shop-api");

  await skipInput(page).fill("internal/db/");
  await skipInput(page).press("Enter");
  await expect(page.getByRole("alert")).toBeVisible();
  await skipInput(page).press("Enter");

  await expect
    .poll(() => puts)
    .toStrictEqual([
      { ...initial, skip: ["internal/db/"] },
      { ...initial, skip: ["internal/db/"] },
    ]);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("幅 320px でも、区切りのない長いプロジェクトの名前を折り返して収める", async ({ page }) => {
  const name = "verylongrepositorynameverylongrepositorynameverylongrepositorynameverylongrepositoryname";
  const width = 320;
  await page.setViewportSize({ width, height: 900 });
  await answerProjects(page, [{ ...shopApi, name }]);
  await page.route(`/api/projects/${name}/settings`, (route) => route.fulfill({ json: initial }));
  await page.goto(`/#/project-settings?project=${name}`);

  const box = await page.locator(".project-settings-title").getByText(name).boundingBox();
  expect(box?.x).toBeGreaterThanOrEqual(0);
  expect((box?.x ?? 0) + (box?.width ?? Infinity)).toBeLessThanOrEqual(width);
});

test("SET-04。設定から一覧から外すと、確かめてから外し、一覧へ移る", async ({ page }) => {
  const projects = await answerProjects(page, [shopApi, newApi]);
  await answerSettings(page);
  await page.goto("/#/project-settings?project=shop-api");

  await page.getByRole("button", { name: "一覧から外す" }).click();
  const dialog = page.getByRole("dialog", { name: "shop-api を一覧から外しますか" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "一覧から外す" }).click();

  await expect(page.getByRole("heading", { name: "プロジェクト", exact: true, level: 1 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/projects");
  expect(projects.deletes).toStrictEqual(["shop-api"]);
  await expect(page.getByRole("list", { name: "プロジェクト" }).getByRole("listitem")).toHaveCount(1);
  await expect(page.getByText("shop-api")).toHaveCount(0);
});

test("一覧から外すのをやめると、外さずに、押したボタンへ戻る", async ({ page }) => {
  const { projects } = await openSettings(page);

  const remove = page.getByRole("button", { name: "一覧から外す" });
  await remove.click();
  await page.getByRole("dialog").getByRole("button", { name: "キャンセル" }).click();

  await expect(remove).toBeFocused();
  expect(projects.deletes).toStrictEqual([]);
});

test("登録していないプロジェクトの設定は、ないことを文で出す", async ({ page }) => {
  await answerProjects(page, [shopApi]);
  await page.goto("/#/project-settings?project=gone");

  await expect(page.getByRole("heading", { name: "プロジェクトが見つかりません", level: 2 })).toBeVisible();
});

test("SET-03。深さの初めの値は、URL に depth がないときのつながりの深さになる", async ({ page }) => {
  await answerAll(page);
  await answerSettings(page, { ...initial, depth: "1" });
  const asked = await answerFunctionMap(page, ({ file, fullName, depth }) => ({
    json: sampleFunctionMap(file, fullName, depth),
  }));
  await page.goto(functionHash(chosen(calcTotal)));

  await expect(depthButton(page)).toHaveText("1 段だけ");
  await expect.poll(() => asked.map(({ depth }) => depth)).toStrictEqual(["1"]);
  expect(hashParams(page).depth).toBeUndefined();

  // 初めの値と違う 3 段までを選ぶと、URL に入れる（5.5 の #79 の段落）
  await chooseDepth(page, "3 段まで");
  await expect(depthButton(page)).toHaveText("3 段まで");
  expect(hashParams(page).depth).toBe("3");
  expect(asked.at(-1)?.depth).toBe("3");
});

test("SET-03。深さの初めの値は、URL に depth がないときの変更の確認の深さにもなる", async ({ page }) => {
  const asked = await answerChanges(page, () => ({ ...sampleChanges, depth: 1 }));
  await answerSettings(page, { ...initial, depth: "1" });
  await page.goto(changesHash);

  await expect(depthButton(page)).toHaveText("1 段だけ");
  const gets = () => asked.filter((request) => request.startsWith("GET"));
  await expect.poll(() => gets().length).toBeGreaterThan(0);
  expect(gets().every((request) => request.startsWith("GET 1"))).toBe(true);
  expect(hashParams(page).depth).toBeUndefined();
});

test("URL の depth は、深さの初めの値より優先する", async ({ page }) => {
  await answerAll(page);
  await answerSettings(page, { ...initial, depth: "1" });
  const asked = await answerFunctionMap(page, ({ file, fullName, depth }) => ({
    json: sampleFunctionMap(file, fullName, depth),
  }));
  await page.goto(functionHash({ ...chosen(calcTotal), depth: "all" }));

  await expect(depthButton(page)).toHaveText("すべて");
  await expect.poll(() => asked.map(({ depth }) => depth)).toStrictEqual(["all"]);
});

test("SET-03。期間の初めの値は、URL に period がないときの注意するファイルの期間になる", async ({ page }) => {
  const { asked } = await answerHotspots(page, { ...sampleResponse, period: "30d" });
  await answerSettings(page, { ...initial, period: "30d" });
  await page.goto(hotspotHash);

  await expect(page.getByRole("button", { name: /^変更を数える期間 /u })).toHaveText("30日");
  await expect(page.getByText("変更は、この 30 日のコミットで数えています。")).toBeVisible();
  expect(asked.map((url) => new URL(url).searchParams.get("period"))).toStrictEqual(["30d"]);
  expect(hashParams(page).period).toBeUndefined();
});

test("設定を読めなくても、画面案の初めの値で結果を開く", async ({ page }) => {
  const { asked } = await answerHotspots(page);
  await page.route(settingsAPI, (route) => route.fulfill({ status: 500 }));
  await page.goto(hotspotHash);

  await expect(page.getByRole("button", { name: /^変更を数える期間 /u })).toHaveText("90日");
  // 一覧を描いてから、注意するファイルを読むので、届くのを待つ
  await expect.poll(() => asked.map((url) => new URL(url).searchParams.get("period"))).toStrictEqual(["90d"]);
});
