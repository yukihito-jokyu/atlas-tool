import { expect, test } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { FileMapResponse } from "../src/api-types";
import {
  drawnLines,
  expectBoxes,
  fileBox,
  hashParams,
  impactSwitch,
  openFile,
  pricePath,
  rectOf,
  servicePath,
} from "./file-map-helpers";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const serviceTest = "internal/order/service_test.go";
// MAP-06。1 つの列に出す箱の数。多い分は、最後の 1 つを「ほか N」にまとめる
const slots = 5;

test("MAP-08。影響の色を消すと、直接と間接の色と文字と、影響の線の色が消え、選択中とテストは残る。URL に入り、「戻る」で戻る", async ({
  page,
}) => {
  await openFile(page, servicePath);
  await expect(impactSwitch(page)).toBeChecked();
  await expectBoxes(page, servicePath);
  const before = await drawnLines(page);

  await impactSwitch(page).focus();
  await page.keyboard.press("Space");

  await expect(impactSwitch(page)).not.toBeChecked();
  expect(hashParams(page).impact).toBe("hide");
  await expectBoxes(page, servicePath, false);
  await expect(page.locator(".map-box[data-mark=direct], .map-box[data-mark=indirect]")).toHaveCount(0);
  expect(await drawnLines(page)).toStrictEqual(before.map((line) => line.replace("map-line-impact", "map-line-plain")));
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem")).toHaveText([
    "使っている",
    "選択中",
    "テスト",
  ]);

  await fileBox(page, pricePath).click();
  await expectBoxes(page, pricePath, false);

  await page.goBack();
  await page.goBack();

  await expect(impactSwitch(page)).toBeChecked();
  await expectBoxes(page, servicePath);
});

test("MAP-08、MAP-09。ディレクトリの図でも、影響の色を消せ、指すと名前の全部を出す", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  await page.goto("/#/graph?project=shop-api&package=shop-api%2Finternal%2Fmodel&impact=hide");

  await expect(impactSwitch(page)).not.toBeChecked();
  await expect(page.locator(".map-box[aria-pressed=true]")).toHaveAccessibleName(/^選択中 internal\/model /u);
  await expect(page.locator(".map-box[data-mark=direct], .map-box[data-mark=indirect]")).toHaveCount(0);
  await expect(page.locator(".map-line-impact")).toHaveCount(0);

  const model = page.locator(".map-box[aria-pressed=true]");
  await model.hover();
  await expect(model.locator(".map-full")).toHaveText("shop-api/internal/model");

  await impactSwitch(page).click();

  const impacts = expected.packageImpacts.find((c) => c.from[0] === "shop-api/internal/model")?.impacts ?? [];
  await expect(page.locator(".map-box[data-mark=direct], .map-box[data-mark=indirect]")).toHaveCount(impacts.length);
});

test("MAP-06。1 つの列に多いときは、名前の順に初めの箱だけを出し、残りを「ほか N」にまとめる", async ({ page }) => {
  await openFile(page, serviceTest);

  const used = expected.uses.filter((use) => use.file === serviceTest).map((use) => use.usedFile);
  expect(used.length).toBeGreaterThan(slots);
  const shown = used.slice(0, slots - 1);
  const folded = used.slice(slots - 1);
  await Promise.all(shown.map(async (path) => await expect(fileBox(page, path)).toBeVisible()));
  await Promise.all(folded.map(async (path) => await expect(fileBox(page, path)).toHaveCount(0)));
  const more = page.locator(".map-fold");
  await expect(more).toHaveText(`ほか ${folded.length}押すと開く`);
  await expect(page.locator(`.map-line[data-from="${serviceTest}"]`)).toHaveCount(slots);
  const [moreRect, ...keptRects] = await Promise.all(
    [more, ...shown.map((path) => fileBox(page, path))].map(async (locator) => await rectOf(locator)),
  );
  expect(keptRects.every((rect) => rect.y < Number(moreRect?.y))).toBe(true);
});

const longFolder = "internal/adapter/web/handlers/projects/analysis/progress";
const longFile = `${longFolder}/estimate_remaining_time_for_large_repositories.go`;

const longBody: FileMapResponse = {
  selected: longFile,
  selectedTest: false,
  users: [
    {
      path: `${longFolder}/user_of_the_estimate_with_a_long_name.go`,
      test: false,
      depth: 1,
      links: [longFile],
      functions: [],
    },
  ],
  used: [{ path: `${longFolder}/clock_used_by_the_estimate_with_a_long_name.go`, test: false }],
};

for (const path of [longFile, ...(longBody.users ?? []), ...(longBody.used ?? [])].map((f) =>
  typeof f === "string" ? f : f.path,
)) {
  test(`MAP-09。長い名前は箱で省き、マウスを乗せると、図の欄に切られずに全部を出す（${path.split("/").at(-1)}）`, async ({
    page,
  }) => {
    await openFile(page, longFile);
    await page.route("/api/projects/*/file-map*", (route) => route.fulfill({ json: longBody }));
    await page.reload();
    const named = fileBox(page, path);
    const full = named.locator(".map-full");
    await expect(full).toBeHidden();
    expect(await named.locator(".map-file").evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(
      true,
    );

    await named.hover();

    await expect(full).toBeVisible();
    await expect(full).toHaveText(path);
    // 図の欄の外にも出せるので、画面に収まっていればよい
    const tip = await rectOf(full);
    const view = page.viewportSize();
    expect(tip.x).toBeGreaterThanOrEqual(0);
    expect(tip.y).toBeGreaterThanOrEqual(0);
    expect(tip.x + tip.width).toBeLessThanOrEqual(view?.width ?? 0);
    expect(tip.y + tip.height).toBeLessThanOrEqual(view?.height ?? 0);
  });
}

// 「ほか」にまとめた use5.go と use6.go は、use4.go より上の a.go を使うので、交差を減らす並べ替えでは上に動きたがる
const reorderedBody: FileMapResponse = {
  selected: "t.go",
  selectedTest: false,
  users: [
    { path: "a.go", test: false, depth: 1, links: ["t.go"], functions: [] },
    { path: "b.go", test: false, depth: 1, links: ["t.go"], functions: [] },
    ...["use1.go", "use2.go", "use3.go", "use5.go", "use6.go"].map((path) => ({
      path,
      test: false,
      depth: 2,
      links: ["a.go"],
      functions: [],
    })),
    { path: "use4.go", test: false, depth: 2, links: ["b.go"], functions: [] },
  ],
  used: [],
};

test("MAP-06。並べ替えで交差が減るときも、「ほか N」は列の末尾に置く", async ({ page }) => {
  await openFile(page, "t.go");
  await page.route("/api/projects/*/file-map*", (route) => route.fulfill({ json: reorderedBody }));
  await page.reload();

  const more = await rectOf(page.locator(".map-fold"));
  const kept = await Promise.all(
    ["use1.go", "use2.go", "use3.go", "use4.go"].map(async (path) => await rectOf(fileBox(page, path))),
  );
  expect(kept.every((rect) => rect.y < more.y)).toBe(true);
});
// 本体の 4 ファイルが名前の順で先に並ぶので、テストの 2 ファイルは「ほか 2」にまとまる
const foldedTestsBody: FileMapResponse = {
  selected: "t.go",
  selectedTest: false,
  users: ["a1.go", "a2.go", "a3.go", "a4.go", "b1_test.go", "b2_test.go"].map((path) => ({
    path,
    test: path.endsWith("_test.go"),
    depth: 1,
    links: ["t.go"],
    functions: [],
  })),
  used: [],
};

test("MAP-07。テストを「ほか N」にまとめても、凡例にテストを出す", async ({ page }) => {
  await openFile(page, "t.go");
  await page.route("/api/projects/*/file-map*", (route) => route.fulfill({ json: foldedTestsBody }));
  await page.reload();

  await expect(page.locator(".map-line-test")).toHaveCount(1);
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem")).toHaveText([
    "使っている",
    "影響が伝わる",
    "選択中",
    "直接に影響",
    "間接に影響",
    "テスト",
  ]);
});

for (const impact of ["show", "hide"]) {
  test(`MAP-07。テストのファイルを選んでも、選択中の箱にテストと出す（impact=${impact}）`, async ({ page }) => {
    await openFile(page, serviceTest, { impact });

    await expect(fileBox(page, serviceTest)).toHaveAccessibleName("選択中 テスト service_test.go internal/order");
    await expect(fileBox(page, serviceTest).locator(".map-mark")).toHaveText("選択中 テスト");
  });
}
