import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { OverviewResponse } from "../src/api-types";
import { answerPackages, sampleOverview, widePackages } from "./packages-server";
import { answer } from "./switch-server";

// 循環の経路は、この数まで出す
const shownCycles = 10;
const hiddenCycles = 2;

async function open(page: Page, overview?: OverviewResponse) {
  await answer(page);
  await answerPackages(page);
  if (overview !== undefined) {
    await page.route("/api/projects/*/overview", (route) => route.fulfill({ json: overview }));
  }
  await page.goto("/#/graph?project=shop-api");
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
}

function totals(page: Page) {
  return page.getByRole("list", { name: "全体の数" }).getByRole("listitem");
}

function wideList(page: Page) {
  return page.getByRole("region", { name: "直すと影響が広いパッケージ" }).getByRole("button");
}

const dirOf = new Map(expected.packages.map((pkg) => [pkg.path, pkg.dir]));

test("DIR-03。パッケージ、ファイル、関数（テスト以外）、循環する依存の数を出す", async ({ page }) => {
  await open(page);

  const { packages, files, functions, cycles } = expected.totals;
  await expect(totals(page)).toHaveText([
    `パッケージ${packages}`,
    `ファイル${files}`,
    `関数(テスト以外)${functions}`,
    `循環する依存${cycles.length}なし`,
  ]);
  await expect(page.getByRole("region", { name: "循環する依存" })).toHaveCount(0);
});

test("DIR-04。直すと影響が広いパッケージを、届くパッケージの数の多い順に 5 件まで出す", async ({ page }) => {
  await open(page);

  const wide = expected.widePackages.slice(0, widePackages);
  await expect(wideList(page)).toHaveText(
    wide.map(({ name, direct, indirect }) => {
      const dir = dirOf.get(name) ?? "";
      return new RegExp(`^${dir}.*${direct.length + indirect.length}パッケージ$`, "u");
    }),
  );
  await expect(wideList(page).first()).toHaveText(
    "internal/modelinternal/auth と internal/order が import。さらに internal/handler、cmd/api まで届きます4パッケージ",
  );
  await expect(wideList(page).filter({ hasText: /^internal\/auth/u })).toHaveText(
    "internal/authinternal/handler が import。さらに cmd/api まで届きます2パッケージ",
  );
});

test("DIR-04。一覧のパッケージを押すと、図でそのパッケージを選ぶ", async ({ page }) => {
  await open(page);

  const db = wideList(page).filter({ hasText: /^internal\/db/u });
  await db.click();

  await expect(page).toHaveURL(/[?&]package=shop-api%2Finternal%2Fdb(&|$)/u);
  await expect(db).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".map-card").getByRole("button", { name: /^選択中 internal\/db /u })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await expect(wideList(page).first()).toHaveAttribute("aria-pressed", "false");
});

test("DIR-03。循環する依存があれば、数と経路を出し、多いときは初めの 10 本にする", async ({ page }) => {
  const cycles = Array.from({ length: shownCycles + hiddenCycles }, (_, i) => [`a${i}`, `b${i}`, `a${i}`]);
  await open(page, { ...sampleOverview(), cycles });

  await expect(totals(page).last()).toHaveText(`循環する依存${cycles.length}あり`);
  const region = page.getByRole("region", { name: "循環する依存" });
  await expect(region.getByRole("listitem")).toHaveText(cycles.slice(0, shownCycles).map((cycle) => cycle.join(" → ")));
  await expect(region).toContainText(`ほか ${hiddenCycles} 本`);
});

test("どこにも届くパッケージがなければ、影響が広いパッケージの代わりに、そのことを出す", async ({ page }) => {
  await open(page, { ...sampleOverview(), widePackages: [] });

  await expect(wideList(page)).toHaveCount(0);
  await expect(page.getByRole("region", { name: "直すと影響が広いパッケージ" })).toContainText(
    "ほかのパッケージから import されているパッケージがありません。",
  );
});

test("DIR-04。import するパッケージが多いときは、初めの 3 つの名前と、残りの数を出す", async ({ page }) => {
  const direct = ["a", "b", "c", "d", "e"];
  const wide = { path: "m/x", dir: "x", direct, indirect: ["f", "g"] };
  await open(page, { ...sampleOverview(), widePackages: [wide] });

  await expect(wideList(page)).toHaveText(`xa、b、c ほか 2 が import。さらに f、g まで届きます7パッケージ`);
});
