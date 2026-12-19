// NFR-01。件数の多い「直したら見る場所」
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { functionMapOf } from "./function-server";
import { openMade } from "./function-map-helpers";
import { placeCount, placeList, placeRows, placesOf } from "./place-list-helpers";
import { openCoreFile } from "./zoom-helpers";

const users = 300;
const tests = 2;
const callers = 4000;
// 引数に広げて渡せない数
const manyLines = 140_000;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 60;
const longName = "PaymentConfirmationHandler.HandleConfirmationFromTheExternalProvider";
const longFile = "internal/adapter/web/handlers/projects/analysis/payment_confirmation_test.go";

test("MAP-06、MAP-10。「ほか N」にまとめたファイルも、一覧と件数に入れる。開いても件数は変わらない", async ({
  page,
}) => {
  await openCoreFile(page);

  await expect(placeCount(page)).toHaveText(`${users} 件 · テスト ${tests} 件`);
  const listed = (await placesOf(page)).map(({ id }) => id);
  expect(listed).toHaveLength(users + tests);
  await openCoreFile(page, { open: "left1-400" });
  await expect(page.locator(".map-fold")).toHaveCount(1);
  const boxes = await page
    .locator('.map-card [data-path]:not([aria-pressed="true"])')
    .evaluateAll((all) => all.map((box) => (box as HTMLElement).dataset.path ?? ""));
  expect(boxes.toSorted()).toStrictEqual(listed.toSorted());
  await expect(placeCount(page)).toHaveText(`${users} 件 · テスト ${tests} 件`);
});

// 行の中の部品が、行からはみ出さず、互いに重ならず、名前を読める幅があるか
async function problemsIn(page: Page) {
  return await placeList(page)
    .getByRole("tree")
    .evaluate(async (tree) => {
      await document.fonts.ready;
      const least = 48;
      const found: string[] = [];
      const { left: start } = tree.getBoundingClientRect();
      for (const row of tree.querySelectorAll('[role="treeitem"]')) {
        const parts = [...row.children].map((part) => part.getBoundingClientRect()).filter(({ width }) => width > 0);
        const edges = [start, ...parts.flatMap(({ left, right }) => [left, right]), start + tree.clientWidth];
        if (edges.some((edge, i) => edge > (edges[i + 1] ?? edge) + 1)) {
          found.push(`overlap ${row.ariaLabel}`);
        }
        const name = row.querySelector(".map-last");
        if (name === null || (name.scrollWidth > name.clientWidth && name.clientWidth < least)) {
          found.push(`narrow ${row.ariaLabel}`);
        }
      }
      return found;
    });
}

// 1100 は、左の 2 つの欄を開いたままで、図の欄が最も狭くなる幅
for (const { width } of [{ width: 1440 }, { width: 1100 }]) {
  test(`NFR-01。幅 ${width} で、数千件でも、見えている行だけを描き、欄の中で端まで送れる`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    const names = Array.from({ length: callers }, (_, i) => (i === callers - 1 ? longName : `Use${i}`));
    const made = names.map((name) => ({ name, depth: 1, file: name === longName ? longFile : "m/m.go" }));
    await openMade(
      page,
      functionMapOf(
        [{ name: "Root", depth: 0 }, ...made],
        names.map((name) => `${name} > Root`),
      ),
    );

    await expect(placeCount(page)).toHaveText("3,999 件 · テスト 1 件");
    expect(await problemsIn(page)).toStrictEqual([]);
    const { height } = (await placeList(page).boundingBox()) ?? { height: Number.NaN };
    expect(height).toBeLessThan(page.viewportSize()?.height ?? 0);

    await placeList(page).getByRole("tree").focus();
    await page.keyboard.press("End");

    const last = placeRows(page).filter({ hasText: longName });
    await expect(last).toBeInViewport({ ratio: 1 });
    await expect(last).toHaveAttribute("title", new RegExp(`${longName}.*${longFile}:${callers}$`, "u"));
    expect(await problemsIn(page)).toStrictEqual([]);
    expect(await placeRows(page).count()).toBeLessThan(maxRendered);
  });
}

test("NFR-01。1 つの関数から、とても多くの行で呼んでいても、一覧を出す", async ({ page }) => {
  const data = functionMapOf(
    [
      { name: "Root", depth: 0 },
      { name: "Generated", depth: 1 },
    ],
    ["Generated > Root"],
  );
  const lines = Array.from({ length: manyLines }, (_, i) => i + 1);
  await openMade(page, { ...data, calls: [{ from: 1, to: 0, lines }] });

  await expect(placeRows(page)).toContainText(`ほか ${manyLines - 1} 行`);
});
