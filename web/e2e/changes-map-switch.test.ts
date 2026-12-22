// DIF-09、NAV-03。一覧と図を切り替えても、ほかのものが変わらないこと
import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import {
  changedBoxes,
  drawnMap,
  moreButton,
  openMap,
  placeBox,
  placeBoxes,
  viewButton,
  wideChanges,
} from "./changes-map-helpers";
import {
  answerChanges,
  branchButton,
  changeCounts,
  changePlaces,
  changeRows,
  changesHash,
  changesOf,
  madePlace,
  openChanges,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { answerFiles, changedFile, diffLine, diffPane, fileDiff } from "./diff-server";
import { button, expectSelectedInView, hashParams, rectOf } from "./file-map-helpers";
import { chooseDepth } from "./function-map-helpers";
import { overlapsIn, textProblemsIn } from "./overlaps";
import { press } from "./zoom-helpers";

const firstColumns = 8;
const openedFirst = 16;
const manyLines = 200;
const sent = 600;
const near = 1;
const by = 40;
const zoomPresses = 2;

async function expectView(page: Page, view: "一覧" | "図") {
  await expect(viewButton(page, view)).toHaveAttribute("aria-pressed", "true");
  await (view === "図" ? expect(placeBoxes(page)) : expect(changeRows(page))).toHaveCount(sampleRows);
}

test("切り替えても、ブランチ、深さ、選んだファイル、差分の送った位置が変わらず、何も読み直さない", async ({ page }) => {
  const asked = await answerChanges(page, () => sampleChanges);
  const lines = Array.from({ length: manyLines }, (_, i) => diffLine(`+line ${i}`));
  await answerFiles(
    page,
    () => [changedFile("a.go"), changedFile("b.go", { added: manyLines })],
    () => fileDiff(lines),
  );
  const others: string[] = [];
  page.on("request", (request) => others.push(request.url()));
  const selected = { project: "shop-api", branch: "feature/bulk-discount", base: "main", depth: "3", file: "b.go" };
  await page.goto(`/#/diff?${new URLSearchParams(selected).toString()}`);
  await expectView(page, "一覧");
  const diff = diffPane(page).getByRole("group", { name: "差分の行" });
  await diff.evaluate((box, top) => box.scrollTo(0, top), sent);
  const before = others.length;

  await viewButton(page, "図").click();
  await expectView(page, "図");
  await expect.poll(() => hashParams(page)).toStrictEqual({ ...selected, view: "map" });
  expect(await diff.evaluate((box) => box.scrollTop)).toBe(sent);
  await viewButton(page, "一覧").click();
  await expectView(page, "一覧");
  expect(await diff.evaluate((box) => box.scrollTop)).toBe(sent);

  await expect(branchButton(page)).toHaveText("feature/bulk-discount → main");
  expect(others).toHaveLength(before);
  expect(asked).toStrictEqual(["GET 3 feature/bulk-discount → main"]);
});

test("見せ方は URL に入り、「戻る」と開き直しで同じに戻る", async ({ page }) => {
  await openChanges(page);
  await expectView(page, "一覧");
  expect(hashParams(page).view).toBeUndefined();

  await viewButton(page, "図").click();
  await expectView(page, "図");
  await page.reload();
  await expectView(page, "図");
  await page.goBack();
  await expectView(page, "一覧");
  await page.goForward();
  await expectView(page, "図");

  await page.goto(`${changesHash}&view=tree`);
  await expectView(page, "一覧");
});

test("開いた列は、差分のファイルを選んでも残り、ブランチを変えると閉じ、「戻る」で戻る", async ({ page }) => {
  const other = changesOf(wideChanges.places?.map((place) => ({ ...place, name: `other${place.name}` })) ?? [], {
    branch: "main",
    base: "feature/a",
  });
  await answerChanges(page, (_, { branch }) => (branch === "main" ? other : wideChanges));
  await page.goto(`${changesHash}&view=map`);
  await expect(placeBoxes(page)).toHaveCount(firstColumns);
  await moreButton(page, "影響する関数 1 段目").click();
  await expect(placeBoxes(page)).toHaveCount(openedFirst);

  await page.getByRole("treeitem").last().click();
  await expect.poll(() => hashParams(page).file).not.toBeUndefined();
  await expect(placeBoxes(page)).toHaveCount(openedFirst);

  await branchButton(page).click();
  await page.getByRole("menuitem", { name: /^main/u }).click();
  await expect(placeBox(page, "othernear00")).toBeVisible();
  await expect(placeBoxes(page)).toHaveCount(firstColumns);

  await page.goBack();
  await expect(placeBox(page, "near00")).toBeVisible();
  await expect(placeBoxes(page)).toHaveCount(openedFirst);
});

test("深さを変えても図のままで、待つ間は前の段までを前の深さの名前で出し、倍率を初めに戻す", async ({ page }) => {
  const places = sampleChanges.places ?? [];
  const one = { ...sampleChanges, places: places.slice(0, 1), depth: 1, deeper: 6 };
  await answerChanges(page, () => sampleChanges);
  const held: Route[] = [];
  await page.route(/changes\?depth=1$/u, (route) => {
    held.push(route);
  });
  await page.goto(`${changesHash}&view=map`);
  await expectView(page, "図");
  await button(page, "縮小する").click();

  await chooseDepth(page, "1 段だけ");
  await expect.poll(() => held.length).toBe(1);
  await expect(placeBoxes(page)).toHaveCount(sampleRows);
  await expect(changeCounts(page)).toContainText("影響する関数53 段まで");
  await held[0]?.fulfill({ json: one });

  await expect(placeBoxes(page)).toHaveCount(1);
  await expect(changedBoxes(page)).toHaveCount(1);
  await expect(changePlaces(page).locator(".place-count")).toHaveText("確認した 0 / 1 件 · 1 段だけ。その先に 6 件");
  await expect(page.getByRole("status", { name: "図の倍率" })).toHaveText("100%");
  await page.goBack();
  await expect(placeBoxes(page)).toHaveCount(sampleRows);
});

test("箱の上をつかんで動かすと、図が動き、「つながり」へ移らない。その後は、押すと移る", async ({ page }) => {
  await openMap(page, wideChanges);
  await press(page, "拡大する", zoomPresses);
  const box = placeBox(page, "near01");
  await box.scrollIntoViewIfNeeded();
  const before = await rectOf(box);

  await page.mouse.move(before.x + by, before.y + by);
  await page.mouse.down();
  await page.mouse.move(before.x + by + by, before.y + by, { steps: 5 });
  // 捕まえていられなくなると、離したときの click が、リンクの箱に届く
  await page.locator(".map-scroll").evaluate((area) => area.releasePointerCapture(1));
  await page.mouse.up();
  await page.evaluate(async () => {
    await new Promise((resolve) => {
      requestAnimationFrame(resolve);
    });
  });

  expect(Math.abs((await rectOf(box)).x - before.x - by)).toBeLessThanOrEqual(near);
  expect(new URL(page.url()).hash).toContain("#/diff?");
  await box.click();
  await expect.poll(() => new URL(page.url()).hash).toContain("#/graph?");
});

const long = "PaymentConfirmationHandler.HandleConfirmationFromTheExternalProviderOfTheOldAndTheNewPaymentService";
const longEntry = {
  method: "POST",
  path: "/organizations/{organizationId}/projects/{projectId}/payments/{paymentId}",
  file: "main.go",
  line: 3,
  before: true,
};
const crowded = changesOf(
  [
    ...(wideChanges.places ?? []),
    madePlace(long, { entries: [0], before: true }),
    madePlace(long, { entries: [0], line: 12 }),
  ],
  { entries: [longEntry] },
);

for (const { width, colorScheme } of [
  { width: 1440, colorScheme: "light" },
  { width: 1440, colorScheme: "dark" },
  { width: 1200, colorScheme: "light" },
  { width: 1024, colorScheme: "light" },
  { width: 768, colorScheme: "light" },
  { width: 390, colorScheme: "light" },
] as const) {
  test(`幅 ${width}、${colorScheme} で、長い名前でも、箱も文字も重ならず、はみ出さない`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width, height: 1000 });
    await openMap(page, crowded, "&open=left1-20");
    await expect(placeBoxes(page).first()).toBeVisible();
    const boxes = await page.locator(".changes-map :is(.changes-box, .map-fold)").count();

    const { compared, problems } = await overlapsIn(page, ".changes-map");
    expect(compared).toBeGreaterThan(boxes);
    expect(problems).toStrictEqual([]);
    expect((await textProblemsIn(page, ".changes")).problems).toStrictEqual([]);
    // 初めに、変更した関数が見える
    await expectSelectedInView(page, "changed0-000000");
    expect((await drawnMap(page)).columns.at(-1)?.heading).toBe("変更した関数");
  });
}
