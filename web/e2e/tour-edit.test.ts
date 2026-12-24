// 「読む順番」の順番を変える（#106）。画面案 Fin-TourEdit
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { code } from "./file-map-helpers";
import { count, files, hold, last, list, main, open, order, price, row, sampleTour, service } from "./tour-helpers";

const paths = files.map(({ path }) => path);
const model = "internal/model/order.go";
const half = 2;
// つまみで動かす先。3 番目の行の下の端の、少し内側
const third = 2;
const inside = 4;
const dragSteps = 8;
// 1 番目を下へ動かした後も、3 番目からは変わらない
const unmoved = 2;
// 狭い画面でも、ファイルの名前が読める幅
const narrow = { width: 320, height: 800 };
const readable = 100;

function editor(page: Page) {
  return page.getByRole("region", { name: "順番を変える" });
}

function rows(page: Page) {
  return editor(page).getByRole("listitem");
}

function listed(page: Page) {
  return list(page).getByRole("listitem").locator("b");
}

async function startEditing(page: Page) {
  await list(page).getByRole("button", { name: "順番を変える" }).click();
  await expect(editor(page).getByRole("heading", { name: "順番を変える" })).toBeFocused();
}

// TUR-05。キーボードだけで並べ替えて外し、支援技術に知らせる
test("キーボードで並べ替えて外し、保存すると、その順番で読む", async ({ page }) => {
  const { arranged } = await open(page);
  await startEditing(page);
  await expect(rows(page)).toHaveText(paths.map((path, i) => `${i + 1}. ${path}↑↓×`));
  await expect(editor(page).getByRole("button", { name: `${main} を上へ` })).toHaveAttribute("aria-disabled", "true");

  const down = editor(page).getByRole("button", { name: `${main} を下へ` });
  await down.focus();
  await page.keyboard.press("Enter");
  await expect(down).toBeFocused();
  await expect(editor(page).getByText(`${main} を 2 番目に移しました`)).toBeAttached();
  // つまみでは、上下の矢印キーで動かす
  await editor(page)
    .getByRole("button", { name: `${service} を動かす` })
    .focus();
  await page.keyboard.press("ArrowUp");
  await page.keyboard.press("ArrowUp");
  await expect(editor(page).getByRole("button", { name: `${service} を動かす` })).toBeFocused();
  await editor(page)
    .getByRole("button", { name: `${price} を外す` })
    .focus();
  await page.keyboard.press("Enter");
  await expect(editor(page).getByText(`${price} を外しました`)).toBeAttached();
  // 外した後は、次の行の「外す」に移り、続けて操作できる
  await expect(editor(page).getByRole("button", { name: `${model} を外す` })).toBeFocused();

  const want = [service, order, main, model, last];
  await expect(rows(page)).toHaveText(want.map((path, i) => `${i + 1}. ${path}↑↓×`));
  await editor(page).getByRole("button", { name: "保存する" }).click();

  await expect(editor(page)).toHaveCount(0);
  await expect(list(page).getByRole("button", { name: "順番を変える" })).toBeFocused();
  expect(arranged.sent).toStrictEqual([want]);
  expect(arranged.removed).toStrictEqual([[price]]);
  await expect(listed(page)).toHaveText(want);
  await expect(count(page)).toHaveText(`${want.length}ファイル · 読んだ 0 / ${want.length}`);
  // 開いていたファイルは、移った位置で開いたまま
  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(page.locator(".tour-step-text")).toHaveText(`3 / ${want.length} · ${files[0]?.reason}`);

  // TUR-06。読み込み直しても、変えた順番で読む
  await page.reload();
  await expect(listed(page)).toHaveText(want);
});

// TUR-05。「やめる」で、変える前の順番に戻り、保存しない
test("「やめる」で、変える前の順番に戻し、何も送らない", async ({ page }) => {
  const { arranged } = await open(page);
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${main} を下へ` })
    .click();
  await editor(page)
    .getByRole("button", { name: `${last} を外す` })
    .click();
  await expect(rows(page)).toHaveCount(paths.length - 1);

  await editor(page).getByRole("button", { name: "やめる" }).click();

  await expect(editor(page)).toHaveCount(0);
  await expect(list(page).getByRole("button", { name: "順番を変える" })).toBeFocused();
  await expect(listed(page)).toHaveText(paths);
  expect(arranged.sent).toStrictEqual([]);
  // 開き直しても、変える前の順番のまま
  await startEditing(page);
  await expect(rows(page)).toHaveCount(paths.length);
  await page.reload();
  await expect(listed(page)).toHaveText(paths);
  expect(arranged.sent).toStrictEqual([]);
});

test("つまみを押したまま動かすと、その位置へ移る", async ({ page }) => {
  await open(page);
  await startEditing(page);
  const handle = editor(page).getByRole("button", { name: `${main} を動かす` });
  const target = rows(page).nth(third);
  const from = await handle.boundingBox();
  const to = await target.boundingBox();
  if (from === null || to === null) {
    throw new Error("rows are not shown");
  }

  await page.mouse.move(from.x + from.width / half, from.y + from.height / half);
  await page.mouse.down();
  await page.mouse.move(from.x + from.width / half, to.y + to.height - inside, { steps: dragSteps });
  await page.mouse.up();

  await expect(rows(page).locator(".tour-edit-file")).toHaveText(
    [order, service, main, price, model, last].map((path, i) => `${i + 1}. ${path}`),
  );
  // キーボードで続けて動かせるよう、動かした行のつまみに移る
  await expect(handle).toBeFocused();
});

test("窓の外でボタンを離して、ボタンを押さずに戻ってきたら、動かすのを終える", async ({ page }) => {
  await open(page);
  await startEditing(page);
  const handle = editor(page).getByRole("button", { name: `${main} を動かす` });
  const from = await handle.boundingBox();
  const to = await rows(page).nth(third).boundingBox();
  if (from === null || to === null) {
    throw new Error("rows are not shown");
  }
  await page.mouse.move(from.x + from.width / half, from.y + from.height / half);
  await page.mouse.down();

  // 窓の外で離すと pointerup が届かず、戻ってきたときの動きは、ボタンを押していない
  await page.evaluate(
    (y) => globalThis.dispatchEvent(new PointerEvent("pointermove", { buttons: 0, clientY: y })),
    to.y + to.height - inside,
  );
  await page.mouse.move(from.x + from.width / half, to.y + to.height - inside, { steps: dragSteps });
  await page.mouse.up();

  await expect(rows(page).locator(".tour-edit-file")).toHaveText(paths.map((path, i) => `${i + 1}. ${path}`));
});

test("保存した順番も、「初めの順番に戻す」で、解析した順番に戻せる", async ({ page }) => {
  const { arranged } = await open(page);
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${order} を外す` })
    .click();
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(listed(page)).toHaveText(paths.filter((path) => path !== order));

  await startEditing(page);
  await expect(rows(page)).toHaveCount(paths.length - 1);
  await editor(page).getByRole("button", { name: "初めの順番に戻す" }).click();
  await expect(rows(page)).toHaveCount(paths.length);
  await editor(page).getByRole("button", { name: "保存する" }).click();

  await expect(listed(page)).toHaveText(paths);
  expect(arranged.sent.at(-1)).toStrictEqual(paths);
});

test("最後の 1 つは外せない", async ({ page }) => {
  await open(page);
  await startEditing(page);
  for (const path of paths.slice(1)) {
    // oxlint-disable-next-line no-await-in-loop -- 外すたびに行が詰まるので、1 つずつ押す
    await editor(page)
      .getByRole("button", { name: `${path} を外す` })
      .click();
  }
  const remove = editor(page).getByRole("button", { name: `${main} を外す` });
  await expect(remove).toHaveAttribute("aria-disabled", "true");
  // Playwright は aria-disabled のボタンを押さないので、キーボードで押す
  await remove.focus();
  await page.keyboard.press("Enter");
  await expect(rows(page)).toHaveCount(1);
});

test("開いているファイルを外して保存すると、1 番目のファイルを開き、読んだ印も残す", async ({ page }) => {
  const { read } = await open(page);
  await page.getByRole("button", { name: "次へ" }).click();
  await expect(row(page, order)).toHaveAttribute("aria-current", "step");
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${order} を外す` })
    .click();
  await editor(page).getByRole("button", { name: "保存する" }).click();

  await expect(row(page, main)).toHaveAttribute("aria-current", "step");
  await expect(code(page).getByRole("heading")).toHaveText("cmd / api / main.go");
  await expect.poll(() => read.sent).toStrictEqual([main, order]);
  await expect(count(page)).toHaveText(`${paths.length - 1}ファイル · 読んだ 1 / ${paths.length - 1}`);
  await expect(page.getByRole("alert")).toHaveCount(0);
});

test("保存できなければ、変えている順番のまま、保存できなかったことを出す", async ({ page }) => {
  const { arranged } = await open(page);
  arranged.failing = true;
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${main} を下へ` })
    .click();
  await editor(page).getByRole("button", { name: "保存する" }).click();

  await expect(editor(page).getByRole("alert")).toHaveText(
    "順番を保存できませんでした。atlas が動いているかを確かめて、もう一度保存してください。",
  );
  await expect(rows(page).first()).toContainText(order);

  arranged.failing = false;
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(editor(page)).toHaveCount(0);
  await expect(listed(page).first()).toHaveText(order);
});

// もう一度保存するときは、前の失敗の知らせを消してから、保存していることと、また失敗したことを知らせ直す
test("保存できなかった後は保存中と知らせず、もう一度保存すると知らせ直す", async ({ page }) => {
  const { arranged } = await open(page);
  arranged.failing = true;
  await startEditing(page);
  const live = editor(page).locator("[aria-live]");
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(editor(page).getByRole("alert")).toBeVisible();
  await expect(live).toHaveText("");

  const held = hold("PUT");
  arranged.held = held;
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(live).toHaveText("順番を保存しています");
  await expect(editor(page).getByRole("alert")).toHaveCount(0);
  held.answer();
  await expect(editor(page).getByRole("alert")).toBeVisible();
  await expect(live).toHaveText("");
});

// 幅 320px でも、ボタンを次の段に送り、ファイルの名前を読める幅で出し、ボタンをカードに収める
test("狭い画面でも、ファイルの名前が読め、ボタンがカードに収まる", async ({ page }) => {
  await page.setViewportSize(narrow);
  await open(page);
  await startEditing(page);
  const card = await editor(page).boundingBox();
  if (card === null) {
    throw new Error("editor is not shown");
  }
  for (const item of await rows(page).all()) {
    // oxlint-disable-next-line no-await-in-loop -- 行ごとに確かめる
    const name = await item.locator(".tour-edit-file").boundingBox();
    // oxlint-disable-next-line no-await-in-loop -- 同上
    const remove = await item.getByRole("button", { name: /を外す$/u }).boundingBox();
    if (name === null || remove === null) {
      throw new Error("row is not shown");
    }
    expect(name.width).toBeGreaterThanOrEqual(readable);
    expect(remove.x + remove.width).toBeLessThanOrEqual(card.x + card.width);
  }
});

// 外したファイルは画面が送る。前に外したファイルは送り直し、欄を開いた後に増えたファイルは外さない
test("前に外したファイルは外したまま、欄を開いた後に増えたファイルは外さずに保存する", async ({ page }) => {
  const { arranged } = await open(page);
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${price} を外す` })
    .click();
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(listed(page)).toHaveText(paths.filter((path) => path !== price));

  await startEditing(page);
  // 欄を開いた後に、ほかのタブで解析し直してファイルが増える
  const added = { path: "internal/order/added.go", reason: "増えたファイル" };
  arranged.tour = { files: [], original: [...(sampleTour.files ?? []), added] };
  await editor(page)
    .getByRole("button", { name: `${main} を下へ` })
    .click();
  await editor(page).getByRole("button", { name: "保存する" }).click();

  // 押しただけでは、まだ要求がモックに届いていないことがある
  await expect.poll(() => arranged.removed).toStrictEqual([[price], [price]]);
  const kept = [order, main, ...paths.slice(unmoved).filter((path) => path !== price)];
  await expect(listed(page)).toHaveText([...kept, added.path]);
});

// 保存の答えを待つ間は、遅れて届いた答えと食い違わないよう、並べ替えも「やめる」も受け付けない
test("保存の答えを待つ間は、並べ替えも「やめる」もできず、保存していることを知らせる", async ({ page }) => {
  const { arranged } = await open(page);
  const held = hold("PUT");
  arranged.held = held;
  await startEditing(page);
  await editor(page)
    .getByRole("button", { name: `${main} を下へ` })
    .click();
  const want = [order, main, ...paths.slice(unmoved)];
  await editor(page).getByRole("button", { name: "保存する" }).click();
  await expect(editor(page).getByText("順番を保存しています")).toBeAttached();

  // Playwright は aria-disabled のボタンを押さないので、キーボードで押す
  for (const name of [`${last} を外す`, `${order} を下へ`, "初めの順番に戻す", "やめる"]) {
    const button = editor(page).getByRole("button", { name });
    // oxlint-disable-next-line no-await-in-loop -- 1 つずつ押して、どれも受け付けないことを確かめる
    await expect(button).toHaveAttribute("aria-disabled", "true");
    // oxlint-disable-next-line no-await-in-loop -- 同上
    await button.focus();
    // oxlint-disable-next-line no-await-in-loop -- 同上
    await page.keyboard.press("Enter");
  }
  await expect(editor(page)).toBeVisible();
  await expect(rows(page).locator(".tour-edit-file")).toHaveText(want.map((path, i) => `${i + 1}. ${path}`));

  held.answer();
  await expect(editor(page)).toHaveCount(0);
  await expect(listed(page)).toHaveText(want);
  expect(arranged.sent).toStrictEqual([want]);
});
