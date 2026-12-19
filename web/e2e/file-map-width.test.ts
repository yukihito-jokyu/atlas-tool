import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import {
  button,
  code,
  expectBoxes,
  expectSelectedInView,
  fileHash,
  openFile,
  rectOf,
  servicePath,
  tree,
} from "./file-map-helpers";

const initial = 360;
const narrowest = 240;
const narrowestGraph = 360;
const wider = 200;
const widened = initial + wider;
const step = 20;
const far = 2000;
const half = 2;
const viewport = { width: 1440, height: 900 };
const small = { width: 1100, height: 900 };

test.use({ viewport });

function splitter(page: Page) {
  return page.getByRole("separator", { name: "コードの幅を変える" });
}

async function codeWidth(page: Page) {
  return (await rectOf(code(page))).width;
}

async function graphWidth(page: Page) {
  return (await rectOf(page.locator(".map-card"))).width;
}

async function open(page: Page, file = servicePath) {
  await openFile(page, file);
  await expectBoxes(page, file);
  await expect(code(page)).toBeVisible();
}

// 境目をつかんで、横に by だけ動かす。離さない
async function grab(page: Page, by: number) {
  const { x, y, width } = await rectOf(splitter(page));
  const from = { x: x + width / half, y: y + width };
  await page.mouse.move(from.x, from.y);
  await page.mouse.down();
  await page.mouse.move(from.x + by, from.y, { steps: 5 });
  return from;
}

async function drag(page: Page, by: number) {
  await grab(page, by);
  await page.mouse.up();
}

async function saveAndReload(page: Page, saved: Record<string, string>) {
  await page.evaluate((items) => {
    for (const [key, value] of Object.entries(items)) {
      localStorage.setItem(key, value);
    }
  }, saved);
  await page.reload();
  await expectBoxes(page, servicePath);
}

test("MAP-03。境目を動かすと、コードの幅が動かした分だけ変わり、残りが図になる。離した後は動かない", async ({
  page,
}) => {
  await open(page);
  const graph = await graphWidth(page);
  expect(await codeWidth(page)).toBe(initial);

  const from = await grab(page, wider);
  expect(await codeWidth(page)).toBe(widened);
  expect(await graphWidth(page)).toBe(graph - wider);
  await page.mouse.up();
  await page.mouse.move(from.x, from.y);

  expect(await codeWidth(page)).toBe(widened);
  await expect(splitter(page)).toHaveAttribute("aria-valuenow", String(widened));
});

test("MAP-03。欄や窓の外まで動かしても、コードも図も使える幅で止まり、外で離すと終わる", async ({ page }) => {
  await open(page);

  await grab(page, far);
  expect(await graphWidth(page)).toBe(narrowestGraph);
  await page.mouse.move(-far, -far);
  expect(await codeWidth(page)).toBe(narrowest);
  await page.mouse.up();
  await page.mouse.move(viewport.width / half, viewport.height / half);

  expect(await codeWidth(page)).toBe(narrowest);
});

test("MAP-03。動かしている途中で取り消されたら、元の幅に戻り、その後のマウスに付いて動かない", async ({ page }) => {
  await open(page);
  const from = await grab(page, wider);

  await splitter(page).dispatchEvent("pointercancel", { pointerId: 1 });
  await page.mouse.move(from.x - wider, from.y);

  expect(await codeWidth(page)).toBe(initial);
  await page.mouse.up();
  await page.reload();
  await expectBoxes(page, servicePath);
  expect(await codeWidth(page)).toBe(initial);
});

test("MAP-03。左のボタンを離したら、右のボタンを押していても、そこで終わる", async ({ page }) => {
  await open(page);
  const from = await grab(page, wider);

  await page.mouse.down({ button: "right" });
  await page.mouse.up({ button: "left" });
  await page.mouse.move(from.x - wider, from.y);
  expect(await codeWidth(page)).toBe(widened);
  await page.mouse.up({ button: "right" });

  await page.reload();
  await expectBoxes(page, servicePath);
  expect(await codeWidth(page)).toBe(widened);
});

test("MAP-03。押したまま動きを受け取れなくなったら、元の幅に戻す", async ({ page }) => {
  await open(page);
  const from = await grab(page, wider);

  await splitter(page).evaluate((element) => element.releasePointerCapture(1));
  await page.mouse.move(from.x + wider + step, from.y);

  expect(await codeWidth(page)).toBe(initial);
  await page.mouse.up();
  expect(await codeWidth(page)).toBe(initial);
});

test("MAP-03。右のボタンでは動かさない", async ({ page }) => {
  await open(page);
  const { x, y, width } = await rectOf(splitter(page));
  await page.mouse.move(x + width / half, y + width);
  await page.mouse.down({ button: "right" });
  await page.mouse.move(x + wider, y + width);
  await page.mouse.up({ button: "right" });

  expect(await codeWidth(page)).toBe(initial);
});

test("MAP-03。キーボードだけで、矢印で少しずつ、Home と End で端まで動かし、Enter で閉じられる", async ({ page }) => {
  await open(page);
  const separator = splitter(page);
  // 図の側の、いちばん前のボタンの 1 つ手前
  await button(page, "ディレクトリ").focus();
  await page.keyboard.press("Shift+Tab");
  await expect(separator).toBeFocused();
  await expect(separator).toHaveAttribute("aria-orientation", "vertical");
  await expect(separator).toHaveAttribute("aria-valuemin", String(narrowest));

  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  expect(await codeWidth(page)).toBe(initial + step + step);
  await page.keyboard.press("ArrowLeft");
  expect(await codeWidth(page)).toBe(initial + step);
  await expect(separator).toHaveAttribute("aria-valuenow", String(initial + step));

  await page.keyboard.press("End");
  expect(await graphWidth(page)).toBe(narrowestGraph);
  await expect(separator).toHaveAttribute("aria-valuemax", String(await codeWidth(page)));
  await page.keyboard.press("Home");
  expect(await codeWidth(page)).toBe(narrowest);

  await page.keyboard.press("Enter");
  await expect(code(page)).toHaveCount(0);
  await expect(separator).toHaveCount(0);
  await expect(button(page, "コードを開く")).toBeFocused();
  await page.keyboard.press("Enter");
  expect(await codeWidth(page)).toBe(narrowest);
});

test("MAP-05。変えた幅は、読み直しても、別のタブでも、別のプロジェクトでも残る", async ({ page, context }) => {
  await open(page);
  await drag(page, wider);
  const url = page.url();

  await page.reload();
  await expectBoxes(page, servicePath);
  expect(await codeWidth(page)).toBe(widened);

  const other = await context.newPage();
  await openFile(other, servicePath, { project: "market-api" });
  await expectBoxes(other, servicePath);
  expect(await codeWidth(other)).toBe(widened);
  expect(page.url()).toBe(url);
});

test("MAP-05。2 つのタブで幅と閉じた状態を別々に変えても、どちらも残る", async ({ page, context }) => {
  await open(page);
  const other = await context.newPage();
  await open(other);

  await button(other, "ファイルの一覧をたたむ").click();
  await drag(page, wider);
  expect(await codeWidth(other)).toBe(initial);

  await page.reload();
  await expectBoxes(page, servicePath);
  await expect(tree(page)).toHaveCount(0);
  expect(await codeWidth(page)).toBe(widened);
});

test("MAP-05。閉じた状態は、読み直しても残り、開いた欄が一瞬でも見えない。開いた状態も残る", async ({ page }) => {
  await page.addInitScript(() => {
    const seen: string[] = [];
    Object.assign(globalThis, { seenPanes: seen });
    new MutationObserver(() => {
      for (const pane of document.querySelectorAll<HTMLElement>(".file-tree, .connections-code")) {
        if (!pane.hidden) {
          seen.push(pane.className);
        }
      }
    }).observe(document, { subtree: true, childList: true, attributes: true });
  });
  await open(page);
  await button(page, "コードを閉じる").click();
  await button(page, "ファイルの一覧をたたむ").click();

  await page.reload();
  await expectBoxes(page, servicePath);
  expect(await page.evaluate(() => (globalThis as unknown as { seenPanes: string[] }).seenPanes)).toStrictEqual([]);
  await expect(button(page, "コードを開く")).toBeVisible();

  await button(page, "コードを開く").click();
  await button(page, "ファイルの一覧を開く").click();
  await page.reload();
  await expectBoxes(page, servicePath);
  await expect(code(page)).toBeVisible();
  await expect(tree(page)).toBeVisible();
});

test("MAP-05。保存した幅が窓に合わないときは、見せる幅だけを収め、窓を広げると保存した幅に戻る", async ({ page }) => {
  await open(page);
  await drag(page, wider);

  await page.setViewportSize(small);
  await expect.poll(() => graphWidth(page)).toBe(narrowestGraph);
  await page.reload();
  await expectBoxes(page, servicePath);
  expect(await graphWidth(page)).toBe(narrowestGraph);
  // 端にいて動かせない向きのキーと、押しただけの境目では、保存した幅を書き換えない
  await splitter(page).press("ArrowRight");
  await drag(page, 0);

  await button(page, "ファイルの一覧をたたむ").click();
  expect(await codeWidth(page)).toBeGreaterThan(narrowestGraph);
  expect(await graphWidth(page)).toBeGreaterThanOrEqual(narrowestGraph);
  await button(page, "ファイルの一覧を開く").click();

  await page.setViewportSize(viewport);
  await expect.poll(() => codeWidth(page)).toBe(widened);
});

for (const broken of ["", "abc", "-100", "1e3", "NaN", "239", "9".repeat(far)]) {
  test(`MAP-05。保存した値が壊れていれば（${broken.slice(0, step)}）、最初の幅で、開いた状態で出す`, async ({
    page,
  }) => {
    await open(page);
    await saveAndReload(page, {
      "atlas-tool:graph:code-width": broken,
      "atlas-tool:graph:closed:code": broken,
      "atlas-tool:graph:closed:tree": broken,
    });

    expect(await codeWidth(page)).toBe(initial);
    await expect(tree(page)).toBeVisible();
  });
}

test("MAP-05。localStorage を使えなくても、幅を変えて、閉じて開ける", async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(globalThis, "localStorage", {
      get() {
        throw new DOMException("denied", "SecurityError");
      },
    });
  });
  await open(page);

  await drag(page, wider);
  expect(await codeWidth(page)).toBe(widened);
  await button(page, "コードを閉じる").click();
  await button(page, "コードを開く").click();

  expect(await codeWidth(page)).toBe(widened);
});

test("MAP-14。境目を動かし終えたときと、キーで動かしたときに、選んだ箱を図の欄に見せる。動かしている間は、送った位置を戻さない", async ({
  page,
}) => {
  await open(page, expected.firstFile);
  const scroll = page.locator(".map-scroll");

  const from = await grab(page, step);
  await scroll.evaluate((element) => element.scrollTo({ left: 0 }));
  await page.mouse.move(from.x + wider, from.y, { steps: 5 });
  expect(await scroll.evaluate((element) => element.scrollLeft)).toBe(0);
  await page.mouse.up();
  await expectSelectedInView(page, expected.firstFile);

  await scroll.evaluate((element) => element.scrollTo({ left: 0 }));
  await splitter(page).press("End");
  await expectSelectedInView(page, expected.firstFile);
});

test("MAP-05。両方を閉じたまま、ファイルを選ばずに開いても、一覧を開いて選べる", async ({ page }) => {
  await open(page);
  await button(page, "コードを閉じる").click();
  await button(page, "ファイルの一覧をたたむ").click();
  await page.evaluate(() => localStorage.removeItem("atlas-tool:graph:file:shop-api"));
  await page.route("/api/projects/*/files", (route) =>
    route.fulfill({ json: { files: [{ path: servicePath, test: false, functions: 1 }], mostUsed: "" } }),
  );

  await page.goto(fileHash(""));
  await page.reload();
  await expect(page.getByRole("heading", { name: "ファイルを選んでいません" })).toBeVisible();
  await button(page, "ファイルの一覧を開く").click();
  await page.getByRole("treeitem").first().click();
  await page.getByRole("treeitem", { name: /^service\.go /u }).click();

  await expectBoxes(page, servicePath);
  await expect(button(page, "コードを開く")).toBeVisible();
});

for (const closed of [true, false]) {
  test(`MAP-05。ファイルを選ばずに開き、解析の結果を読めないときは、理由を出す（${closed ? "閉じた" : "開いた"}まま）`, async ({
    page,
  }) => {
    await open(page);
    if (closed) {
      await button(page, "コードを閉じる").click();
      await button(page, "ファイルの一覧をたたむ").click();
    }
    await page.route(/\/api\/projects\/shop-api\/(?:files|code|file-map)/u, (route) =>
      route.fulfill({ status: 409, json: { problem: "notAnalyzed" } }),
    );

    await page.goto(fileHash(""));
    await page.reload();

    await expect(page.getByRole("heading", { name: "使える解析の結果がありません" })).toHaveCount(1);
    await expect(button(page, "ファイルの一覧を開く")).toBeHidden();
  });
}
