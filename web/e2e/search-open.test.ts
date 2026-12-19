import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { calcTotal } from "./function-server";
import { chosen, functionHash } from "./function-map-helpers";
import { activeOption, answerNames, candidates, madeNames, options, placeOf, searchBox } from "./search-helpers";

const graph = "/#/graph?project=shop-api";
const priceFile = "internal/order/price.go";

for (const screen of ["diff", "project-settings", "analyzing"]) {
  test(`「${screen}」からファイルを選ぶと「つながり」で開き、戻ると元の画面に戻る`, async ({ page }) => {
    await answerNames(page);
    // 解析しているプロジェクトでなければ、「解析しています」は「つながり」へ移る
    await page.route("/api/projects/*/analysis", (route) =>
      route.fulfill({ json: { state: screen === "analyzing" ? "analyzing" : "analyzed", stage: "readFiles" } }),
    );
    await page.goto(`/#/${screen}?project=shop-api`);

    await searchBox(page).fill("price.go");
    await options(page).first().click();

    await expect
      .poll(() => placeOf(page))
      .toStrictEqual({ screen: "#/graph", project: "shop-api", unit: "file", file: priceFile });
    await expect(candidates(page)).toHaveCount(0);

    await page.goBack();
    await expect.poll(() => placeOf(page)).toStrictEqual({ screen: `#/${screen}`, project: "shop-api" });
  });
}

test("「つながり」では、深さとテストを隠す条件を残し、前の関数と開いた列を引き継がない", async ({ page }) => {
  await answerNames(page);
  const kept = { depth: "1", tests: "hide" };
  await page.goto(functionHash({ ...kept, ...chosen(calcTotal), open: "left1-20" }));
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("CalcTotal");

  await searchBox(page).fill("price.go");
  await expect(activeOption(page)).toContainText("price.go");
  await page.keyboard.press("Enter");

  await expect
    .poll(() => placeOf(page))
    .toStrictEqual({ screen: "#/graph", project: "shop-api", unit: "file", file: priceFile, ...kept });
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("price.go");
});

test("今開いている関数を選び直しても、開いた列を閉じ、深さは残す", async ({ page }) => {
  await answerNames(page);
  await page.goto(functionHash({ depth: "1", ...chosen(calcTotal), open: "left1-20" }));

  await searchBox(page).fill("calctotal");
  await expect(activeOption(page)).toContainText("CalcTotal");
  await page.keyboard.press("Enter");

  await expect
    .poll(() => placeOf(page))
    .toStrictEqual({ screen: "#/graph", project: "shop-api", unit: "function", depth: "1", ...chosen(calcTotal) });
});

test("同じファイルのいくつもの init を、行で見分けて開ける", async ({ page }) => {
  await answerNames(page, madeNames(["b/b.go:3 init", "a/a.go:12 init", "a/a.go:3 init"]));
  await page.goto(graph);

  await searchBox(page).fill("init");
  await expect(options(page)).toHaveText(["inita/a.go:3", "inita/a.go:12", "initb/b.go:3"]);
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");

  await expect.poll(() => placeOf(page)).toMatchObject({ file: "a/a.go", function: "m.init", line: "12" });
});

test("今開いているものを選んでも、閉じて検索欄を空にする", async ({ page }) => {
  await answerNames(page);
  await page.goto(functionHash(chosen(calcTotal)));

  await searchBox(page).fill("calctotal");
  await expect(activeOption(page)).toContainText("CalcTotal");
  await page.keyboard.press("Enter");

  await expect(searchBox(page)).toHaveValue("");
  await expect(candidates(page)).toHaveCount(0);
});

test("候補の外を押すか、Tab で外へ出ると閉じ、検索欄を押すと開き直す", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);
  await searchBox(page).fill("calc");
  await expect(candidates(page)).toBeVisible();

  await page.getByText(/^最終解析/u).click();
  await expect(candidates(page)).toHaveCount(0);
  await searchBox(page).click();
  await expect(candidates(page)).toBeVisible();

  // 見出しを押しても、候補を閉じない
  await candidates(page).getByText("関数 2").click();
  await expect(candidates(page)).toBeVisible();
  await expect(searchBox(page)).toBeFocused();

  await page.keyboard.press("Tab");
  await expect(candidates(page)).toHaveCount(0);
  await expect(page.getByRole("button", { name: "解析する" })).toBeFocused();
});

test("修飾キーを付けて押すと、今の画面を残して、別のタブで開く", async ({ page, context }) => {
  await answerNames(page);
  await page.goto(graph);
  await searchBox(page).fill("calctotal");
  const opened = context.waitForEvent("page");

  await options(page)
    .first()
    .click({ modifiers: ["ControlOrMeta"] });

  const other = await opened;
  await expect.poll(() => placeOf(other)).toMatchObject({ screen: "#/graph", unit: "function", ...chosen(calcTotal) });
  expect(placeOf(page)).toStrictEqual({ screen: "#/graph", project: "shop-api" });
});

const widths = { 画面案: 1440, 狭い: 700 };
const edge = 2;
const times = 12;

// 見えるまで送ってから、左の端、真ん中、右の端を指したときに、ほかのものに当たるか、枠からはみ出す候補
function coveredOption(option: Element, inset: number) {
  option.scrollIntoView({ block: "nearest" });
  const { left, right, top, bottom, width, height } = option.getBoundingClientRect();
  const isTop = (x: number) => option.contains(document.elementFromPoint(x, bottom - height / inset));
  const fits = option.scrollWidth <= option.clientWidth && right <= document.documentElement.clientWidth && top >= 0;
  return fits && [left + inset, left + width / inset, right - inset].every((x) => isTop(x)) ? "" : option.textContent;
}

async function coveredOptions(page: Page) {
  const all = await options(page).all();
  return await Promise.all(all.map((option) => option.evaluate(coveredOption, edge)));
}

for (const [name, width] of Object.entries(widths)) {
  test(`${name}幅でも、長い名前を含むすべての候補が、ほかの部品に隠れず、枠からはみ出さない`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const folder = `internal/${"very_long_folder_name/".repeat(times)}`;
    const functions = [`${folder}a.go:120 ${"VeryLong".repeat(times)}`, "a.go:1 OrderA", "a.go:2 OrderB"];
    await answerNames(page, madeNames(functions, [`${folder}long.go`, "order.go", "order_test.go"]));
    // 箱と、押せる倍率の部品のある図の上に開く
    await page.goto(functionHash(chosen(calcTotal)));
    await expect(page.locator('.map-box[aria-pressed="true"]')).toBeVisible();

    for (const query of ["long", "order"]) {
      // oxlint-disable-next-line no-await-in-loop
      await searchBox(page).fill(query);
      // oxlint-disable-next-line no-await-in-loop
      await expect(activeOption(page)).toContainText(new RegExp(query, "iu"));
      // oxlint-disable-next-line no-await-in-loop
      const covered = await coveredOptions(page);
      expect(covered.length).toBeGreaterThan(1);
      expect(covered.filter((text) => text !== "")).toStrictEqual([]);
    }
  });
}
