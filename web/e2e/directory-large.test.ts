import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { drawnLines, expectSelectedInView, hashParams, rectOf } from "./file-map-helpers";
import { core, largePackages, openLarge, servicePath } from "./large-server";
import { overlapsIn } from "./overlaps";

// 図にすべてを描く数の上限と、1 つ多いとき。services を 1 にすると、lone のほかに 21 個ある
const whole = 30;
const others = 21;
// 19 個の svc と、テストの箱 5 つのうち、初めの 4 つを除いたもの
const hiddenUsers = 20;
const hiddenTests = 5;
const hub = 300;
const near = 1;
const slots = 5;
const step = 20;
const listStep = 100;
const services = 19;

function boxes(page: Page) {
  return page.locator(".map-card .map-box");
}

function pathBox(page: Page, path: string) {
  return page.locator(`.map-card [data-path="${path}"]`);
}

function more(page: Page, side: string) {
  return page.getByRole("button", { name: new RegExp(`^${side} ほか `, "u") });
}

function less(page: Page, side: string) {
  return page.getByRole("button", { name: new RegExp(`^${side} たたむ`, "u") });
}

const direct = "使っている側 1 段目";
const indirect = "使っている側 2 段目";
const used = "使われる側";

async function drawnPaths(page: Page) {
  return await boxes(page).evaluateAll((all) => all.map((box) => box.dataset.path));
}

test("DIR-01。パッケージが 30 までなら、選んでもすべてを描く。31 からは、選んだものの前後だけを描く", async ({
  page,
}) => {
  await openLarge(page, { services: 1, lone: whole - others, params: { package: core } });
  await expect(boxes(page)).toHaveCount(whole);
  await expect(page.getByText("選んだものの前後だけを出しています")).toHaveCount(0);

  await page.unrouteAll();
  await openLarge(page, { services: 1, lone: whole - others + 1, params: { package: core } });
  await page.reload();
  await expect(page.getByText("選んだものの前後だけを出しています")).toBeVisible();
  await expect(page.locator('[data-path^="m/lone/"]')).toHaveCount(0);
});

test("MAP-06。大きいリポジトリでは、使っている側を段ごとに左に、使う側を右に出し、多い分を「ほか 20」にまとめる", async ({
  page,
}) => {
  await openLarge(page, { params: { package: core } });

  await expect(more(page, direct)).toHaveAccessibleName(
    `${direct} ほか ${hiddenUsers} 押すと開く うちテスト ${hiddenTests}`,
  );
  await expect(more(page, indirect)).toHaveAccessibleName(`${indirect} ほか 4 押すと開く`);
  await expect(more(page, used)).toHaveAccessibleName(`${used} ほか 7 押すと開く`);
  expect((await drawnPaths(page)).toSorted()).toStrictEqual(
    [
      core,
      ...Array.from({ length: slots - 1 }, (_, i) => i).flatMap((i) => [
        servicePath(i),
        `m/internal/flow00${i}`,
        `m/internal/dep00${i}`,
      ]),
    ].toSorted(),
  );
  await expect(pathBox(page, servicePath(0))).toHaveAttribute("data-mark", "direct");
  await expect(pathBox(page, "m/internal/flow000")).toHaveAttribute("data-mark", "indirect");
  const [far, mid, selected, right] = await Promise.all(
    ["m/internal/flow000", servicePath(0), core, "m/internal/dep000"].map(
      async (path) => (await rectOf(pathBox(page, path))).x,
    ),
  );
  expect(far).toBeLessThan(Number(mid));
  expect(mid).toBeLessThan(Number(selected));
  expect(selected).toBeLessThan(Number(right));
  await expectSelectedInView(page, core);
});

test("MAP-07。まとめた箱への線は、中に影響があれば影響の色、テストだけならテストの点線にする", async ({ page }) => {
  await openLarge(page, { services: 4, lone: whole, params: { package: core } });

  // 4 つの svc の箱の後ろに、テストの箱だけが残る
  await expect(more(page, direct)).toHaveAccessibleName(`${direct} ほか ${hiddenTests} 押すと開く すべてテスト`);
  expect((await drawnLines(page)).filter((line) => line.includes("ほか -1 >"))).toStrictEqual([
    `\uFFFFほか -1 > ${core} map-line-test`,
  ]);
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem").last()).toHaveText("テスト");

  await page.getByRole("switch", { name: "テストを隠す" }).click();
  await expect(more(page, direct)).toHaveCount(0);
  await expect(page.locator(".map-line-test")).toHaveCount(0);

  await page.unrouteAll();
  await openLarge(page, { params: { package: core } });
  await page.reload();
  await expect.poll(async () => await drawnLines(page)).toContain(`\uFFFFほか -1 > ${core} map-line-impact`);
  await page.getByRole("switch", { name: "影響範囲を色で示す" }).click();
  await expect.poll(async () => await drawnLines(page)).toContain(`\uFFFFほか -1 > ${core} map-line-plain`);
});

test("MAP-06。「ほか 20」を押すと開き、初めの箱も選んだ箱も動かず、フォーカスは開いた初めの箱へ移る。たたむと戻る", async ({
  page,
}) => {
  await openLarge(page, { params: { package: core } });
  await more(page, direct).focus();
  const before = await rectOf(more(page, direct));
  const selected = await rectOf(pathBox(page, core));

  await page.keyboard.press("Enter");

  await expect(more(page, direct)).toHaveCount(0);
  await expect(page.locator('.map-card [data-path^="m/internal/very_long_area_name/"].map-box')).toHaveCount(services);
  await expect(page.locator(".map-test")).toHaveCount(hiddenTests);
  await expect(pathBox(page, servicePath(slots - 1))).toBeFocused();
  await expect(page.getByRole("status").filter({ hasText: "20 開きました" })).toHaveCount(1);
  const first = await rectOf(pathBox(page, servicePath(slots - 1)));
  expect(Math.abs(first.y - before.y)).toBeLessThanOrEqual(near);
  expect(Math.abs(first.x - before.x)).toBeLessThanOrEqual(near);
  expect(Math.abs((await rectOf(pathBox(page, core))).y - selected.y)).toBeLessThanOrEqual(near);
  // 開いた列は、上から名前の順に読める
  const ys = await Promise.all(
    Array.from({ length: services }, async (_, i) => (await rectOf(pathBox(page, servicePath(i)))).y),
  );
  expect(ys).toStrictEqual(ys.toSorted((a, b) => a - b));

  await less(page, direct).click();

  await expect(more(page, direct)).toBeFocused();
  await expect(less(page, direct)).toHaveCount(0);
  await expect(more(page, direct)).toBeInViewport();
});

test("NFR-01。300 のパッケージが使うときは、20 ずつ開き、選んだ箱は図の欄に見え、箱も文字も重ならない", async ({
  page,
}) => {
  await openLarge(page, { services: hub, params: { package: core } });
  await expect(more(page, direct)).toHaveAccessibleName(
    `${direct} ほか ${hub + hiddenTests - slots + 1} 押すと ${step} ずつ開く うちテスト ${hiddenTests}`,
  );
  const drawn = await boxes(page).count();

  await more(page, direct).click();
  await expect(boxes(page)).toHaveCount(drawn + step);
  await expectSelectedInView(page, core);
  await more(page, direct).click();
  await expect(boxes(page)).toHaveCount(drawn + step + step);
  await expectSelectedInView(page, core);

  const { compared, problems } = await overlapsIn(page);
  expect(compared).toBeGreaterThan(drawn);
  expect(problems).toStrictEqual([]);
});

test("NAV-03。開いたことは URL に入り、履歴には積まない。選び直すとたたみ、「戻る」と開き直しで開いた形に戻る", async ({
  page,
}) => {
  // 図より低い窓では、図が縮むと、選んだ箱が窓の外に残る
  await page.setViewportSize({ width: 1280, height: 300 });
  await openLarge(page, { services: hub, params: { package: core } });
  const drawn = 13;
  await expect(boxes(page)).toHaveCount(drawn);

  await more(page, direct).click();
  await more(page, direct).click();
  await expect(boxes(page)).toHaveCount(drawn + step + step);
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", package: core, open: "left1-40" });

  await pathBox(page, servicePath(slots + step)).click();
  await expect(pathBox(page, servicePath(slots + step))).toHaveAttribute("aria-pressed", "true");
  await expect(pathBox(page, servicePath(slots + step))).toBeFocused();
  await expect(pathBox(page, servicePath(slots + step))).toBeInViewport();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api", package: servicePath(slots + step) });

  await page.goBack();
  await expect(boxes(page)).toHaveCount(drawn + step + step);
  await page.reload();
  await expect(boxes(page)).toHaveCount(drawn + step + step);
});

test("選び直した答えを待つ間は、前の図を、開いた形のまま出しておく", async ({ page }) => {
  await openLarge(page, { services: hub, params: { package: core, open: "left1-20" } });
  const drawn = 33;
  await expect(boxes(page)).toHaveCount(drawn);
  const gate: { open?: () => void } = {};
  const held = new Promise<boolean>((resolve) => {
    gate.open = () => resolve(true);
  });
  await page.route("/api/projects/*/packages*", async (route) => {
    await held;
    await route.fallback();
  });

  // 読み直しは、URL の変わった画面を描いた後に始まる
  const asked = page.waitForRequest(/\/packages\?package=.*svc000/u);
  await pathBox(page, servicePath(0)).click();
  await asked;
  expect(await boxes(page).count()).toBe(drawn);
  await expect(pathBox(page, core)).toHaveAttribute("aria-pressed", "true");

  gate.open?.();
  await expect(pathBox(page, servicePath(0))).toHaveAttribute("aria-pressed", "true");
});

for (const open of ["left1", "left1-x", "left99-20", "-", "left1--3", "left1-1234567"]) {
  test(`NAV-03。URL の open が「${open}」のときは、たたんだまま出す`, async ({ page }) => {
    await openLarge(page, { params: { package: core, open } });
    await expect(more(page, direct)).toBeVisible();
    await expect(less(page, direct)).toHaveCount(0);
  });
}

test("DIR-01。大きいリポジトリで選んでいないときは、パッケージの一覧から選べ、前後の図から一覧に戻れる", async ({
  page,
}) => {
  await openLarge(page, { services: hub });
  const total = largePackages(hub, 0).packages?.length ?? 0;
  await expect(
    page.getByText(
      `パッケージが ${total} あるので、図には、選んだものの前後だけを描きます。1 つ押して選んでください。`,
    ),
  ).toBeVisible();
  await expect(page.locator(".map-line")).toHaveCount(0);
  await expect(boxes(page)).toHaveCount(step);

  expect((await overlapsIn(page)).problems).toStrictEqual([]);

  const list = "パッケージの一覧";
  await more(page, list).click();
  await expect(boxes(page)).toHaveCount(step + listStep);
  await expect(boxes(page).nth(step)).toBeFocused();
  await more(page, list).click();
  await more(page, list).click();
  await expect(boxes(page)).toHaveCount(total);
  await expect(more(page, list)).toHaveCount(0);
  expect((await overlapsIn(page)).problems).toStrictEqual([]);

  const last = servicePath(hub - 1);
  await pathBox(page, last).click();
  await expect(page.getByText("選んだものの前後だけを出しています")).toBeVisible();
  await expect(pathBox(page, last)).toBeFocused();
  await expect(pathBox(page, last)).toBeInViewport();

  await page.getByRole("button", { name: "パッケージの一覧に戻る" }).click();
  await expect(boxes(page)).toHaveCount(step);
  await expect(page.getByRole("group", { name: list })).toBeFocused();
  expect(hashParams(page)).toStrictEqual({ project: "shop-api" });

  await page.goBack();
  await expect(pathBox(page, last)).toHaveAttribute("aria-pressed", "true");
});

test("DIR-06。テストのファイルだけのパッケージを選ぶと、テストの線で使う側へつなぎ、隠しても選んだ箱は残る", async ({
  page,
}) => {
  await openLarge(page, { params: { package: "m/e2e" } });
  await page.route("/api/projects/*/packages*", (route) => {
    const data = largePackages(services, 0);
    const e2e = { path: "m/e2e", dir: "e2e", files: 1, functions: 0, testFiles: 1, testImports: [core] };
    return route.fulfill({ json: { ...data, packages: [...(data.packages ?? []), e2e], selected: "m/e2e" } });
  });
  await page.reload();

  await expect(pathBox(page, "m/e2e")).toHaveAccessibleName("選択中 テスト e2e 1ファイル · 関数 0");
  expect(await drawnLines(page)).toStrictEqual([`m/e2e > ${core} map-line-test`]);

  await page.getByRole("switch", { name: "テストを隠す" }).click();
  await expect(page).toHaveURL(/tests=hide/u);
  await expect(pathBox(page, "m/e2e")).toBeVisible();
  expect(await drawnLines(page)).toStrictEqual([`m/e2e > ${core} map-line-test`]);
});
