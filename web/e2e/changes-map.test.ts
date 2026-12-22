// DIF-09。「変更の確認」の、確認する場所の図
import { expect, test } from "@playwright/test";

import type { ChangedFunction } from "../src/api-types";
import {
  changedBoxes,
  drawnMap,
  moreButton,
  openMap,
  placeBox,
  placeBoxes,
  viewButton,
  wideChanges,
  widePlaces,
} from "./changes-map-helpers";
import { changePlaces, changeRows, changesOf, madePlace, sampleChanges, sampleRows } from "./changes-server";
import { hashParams } from "./file-map-helpers";
import { overlapsIn } from "./overlaps";

const secondStep = 2;
const thirdStep = 3;
const opened = 24;
// 1 段の 9 つと、入口を受け付ける 1 つの後の、2 段の関数の番号
const nearCount = 9;
const farIndex = 10;
const ids = { gone: 0, renamed: 1, moved: 2, test: 3, added: 4, same: 5, other: 6 };

function entryAt(path: string) {
  return { method: "GET", path, file: "main.go", line: 3, before: false };
}

function changed(id: number, name: string, more: Partial<ChangedFunction> = {}): ChangedFunction {
  return { id, name, status: "modified", line: id + 1, ...more };
}

test("画面案と同じに、変更した関数を右端に、影響する関数を段ごとに左へ並べる", async ({ page }) => {
  await openMap(page);

  await expect(placeBoxes(page)).toHaveCount(sampleRows);
  expect(await drawnMap(page)).toStrictEqual({
    columns: [
      { heading: "3 段 · 入口", names: ["OrderHandler.Create", "QuoteHandler.Get"] },
      { heading: "2 段", names: ["Service.PlaceOrder", "Quote"] },
      { heading: "1 段", names: ["CalcTotal"] },
      { heading: "変更した関数", names: ["applyDiscount"] },
    ],
    lines: [
      "CalcTotal > applyDiscount map-line-impact",
      "OrderHandler.Create > Service.PlaceOrder map-line-impact",
      "Quote > CalcTotal map-line-impact",
      "QuoteHandler.Get > Quote map-line-impact",
      "Service.PlaceOrder > CalcTotal map-line-impact",
    ],
  });
  await expect(placeBox(page, "CalcTotal")).toHaveAccessibleName("1 段 CalcTotal テストあり internal/order/price.go:6");
  await expect(placeBox(page, "OrderHandler.Create")).toHaveAccessibleName(
    "3 段 入口 POST /orders OrderHandler.Create テストなし internal/handler/order.go:14",
  );
  await expect(changedBoxes(page)).toContainText("order/price.go");
  await expect(changePlaces(page).getByRole("list", { name: "凡例" }).getByRole("listitem")).toHaveText([
    "変更した関数",
    "直接に影響",
    "間接に影響",
    "呼ぶ側から呼ばれる側へ",
  ]);
  await expect(changePlaces(page).locator(".place-count")).toHaveText("確認した 0 / 5 件 · 3 段まで。その先に 2 件");
});

test("列を開くと、一覧と同じ関数が、同じ段に 1 つずつ出る", async ({ page }) => {
  await openMap(page, wideChanges, "&open=left1-100.left2-100");
  await expect(placeBoxes(page)).toHaveCount(widePlaces.length);
  const drawn = await drawnMap(page);

  // 一覧は見えている行だけを描くので、すべての行が見える高さにする
  await page.addStyleTag({ content: ".changes-scroll { max-height: none }" });
  await viewButton(page, "一覧").click();
  await expect(changeRows(page)).toHaveCount(widePlaces.length);
  const listed = await changeRows(page).evaluateAll((rows) =>
    rows.map((row) => [row.querySelector("a")?.textContent, row.querySelector('[data-kind="step"]')?.textContent]),
  );

  const inMap = drawn.columns.flatMap(({ heading, names }) => names.map((name) => [name, heading]));
  expect(inMap.filter(([, heading]) => heading !== "変更した関数").toSorted()).toStrictEqual(listed.toSorted());
});

test("多い段は「ほか」にまとめ、押すと、開いた初めの箱へ移る", async ({ page }) => {
  await openMap(page, wideChanges);
  const more = moreButton(page, "影響する関数 2 段目");
  await expect(more).toHaveAccessibleName("影響する関数 2 段目 ほか 26 押すと 20 ずつ開く");
  await expect(changePlaces(page)).toContainText("すべての名前は「一覧」で見られます");
  await expect(changePlaces(page)).not.toContainText("変更した関数が多いときは、影響が広がるもの");

  await more.focus();
  await page.keyboard.press("Enter");

  await expect(placeBox(page, "far04")).toBeFocused();
  await expect(page.getByRole("link", { name: /^2 段/u })).toHaveCount(opened);
});

test("入口が別の段にもあれば、その段の見出しと、受け付ける箱に出す。多い段でも、初めに出す", async ({ page }) => {
  await openMap(
    page,
    changesOf(
      [
        ...Array.from({ length: nearCount }, (_, i) => madePlace(`near${i}`)),
        madePlace("zHandle", { entries: [0, 1] }),
        madePlace("far", { depth: 2 }),
        madePlace("last", { depth: 3, callees: [farIndex], entries: [0] }),
      ],
      { entries: [entryAt("/a"), entryAt("/b")] },
    ),
  );

  await expect(placeBox(page, "zHandle").locator(".map-mark")).toHaveText("入口 GET /a ほか 1");
  await expect(placeBox(page, "zHandle")).toHaveAccessibleName("1 段 入口 GET /a、GET /b zHandle テストなし m/m.go:1");
  const { columns } = await drawnMap(page);
  expect(columns.map(({ heading }) => heading)).toStrictEqual(["3 段 · 入口", "2 段", "1 段 · 入口", "変更した関数"]);
});

test("変える前のコードで見つけた関数と線は、文字と線の形で見分けられる", async ({ page }) => {
  const entry = { method: "GET", path: "/old", file: "main.go", line: 3, before: true };
  await openMap(
    page,
    changesOf([madePlace("Now"), madePlace("Was", { before: true, entries: [0] })], { entries: [entry] }),
  );

  await expect(placeBox(page, "Was").locator(".map-mark")).toHaveText("変える前 · 入口 GET /old（変える前の登録）");
  expect((await drawnMap(page)).lines).toStrictEqual([
    "Now > applyDiscount map-line-impact",
    "Was > applyDiscount map-line-before",
  ]);
  const dashed = await page.locator(".map-line-before").evaluate((line) => getComputedStyle(line).strokeDasharray);
  expect(dashed).not.toBe("none");
  await expect(changePlaces(page)).toContainText("変える前のコードの呼び出し");
  await expect(changePlaces(page)).toContainText("「変える前」の箱と点線は、変える前のコードで見つけた場所です。");
});

// 1 つの列では、影響が広がる関数を先に出す。移した関数は 2 つのファイルにあるが、1 つの箱にする
test("変更した関数は、どう変えたかを付けて 1 つずつ出し、テストは出さない", async ({ page }) => {
  await openMap(
    page,
    changesOf(
      [madePlace("Use", { callees: [ids.same, ids.other] }), madePlace("init"), madePlace("init", { line: 9 })],
      {
        counts: { changed: 6, impacts: 3, untested: 3, entries: 0 },
        functions: [
          {
            file: "a/a.go",
            functions: [
              changed(ids.gone, "Gone", { status: "deleted", line: undefined, oldLine: 4 }),
              changed(ids.renamed, "T.New", { status: "renamed", oldName: "T.Old" }),
              changed(ids.moved, "Moved", { line: undefined, oldLine: 4, otherFile: "a/b.go" }),
              changed(ids.test, "TestA", { test: true }),
            ],
          },
          {
            file: "a/b.go",
            functions: [
              changed(ids.moved, "Moved", { otherFile: "a/a.go" }),
              changed(ids.added, "Added", { status: "added" }),
              changed(ids.same, "Same"),
              changed(ids.other, "Same"),
            ],
          },
        ],
      },
    ),
    "&open=right0-20",
  );

  await expect(changedBoxes(page).locator(".visually-hidden")).toHaveText([
    "変更した関数 Gone 削除 a/a.go:4",
    "変更した関数 Same a/b.go:6",
    "変更した関数 Same a/b.go:7",
    "変更した関数 T.New T.Old から変更 a/a.go:2",
    "変更した関数 Moved a/a.go から移した a/b.go:3",
    "変更した関数 Added 追加 a/b.go:5",
  ]);
  // 名前が同じ箱は、行で見分ける
  await expect(changedBoxes(page).filter({ hasText: "Same" }).locator(".map-size")).toHaveText([
    "a/b.go:6",
    "a/b.go:7",
  ]);
  await expect(placeBoxes(page).filter({ hasText: "init" })).toHaveCount(secondStep);
  await expect(
    placeBoxes(page).filter({ hasText: "init" }).locator(".map-size").filter({ hasText: "m.go" }),
  ).toHaveText(["m/m.go:1", "m/m.go:9"]);
});

// 本体の関数をテストのファイルへ移すと、変える前の本体から呼んでいた
test("影響する関数が呼んでいたものは、テストに変わっていても、箱と線を出す", async ({ page }) => {
  const otherFile = "a/save.go";
  await openMap(
    page,
    changesOf([madePlace("Use", { before: true, callees: [1] })], {
      functions: [
        { file: "a/a.go", functions: [changed(0, "Version")] },
        { file: "a/save_test.go", functions: [changed(1, "Store.Save", { test: true, otherFile })] },
      ],
    }),
  );

  await expect(changedBoxes(page)).toHaveCount(secondStep);
  expect((await drawnMap(page)).lines).toStrictEqual(["Use > Store.Save map-line-before"]);
});

test("変更した関数だけが多いときは、そのことだけを書く。一覧にはないので、一覧で見られるとは書かない", async ({
  page,
}) => {
  const functions = Array.from({ length: nearCount }, (_, i) => changed(i, `Changed${i}`));
  await openMap(page, changesOf([madePlace("Use", { callees: [0] })], { functions: [{ file: "a/a.go", functions }] }));

  await expect(changePlaces(page)).toContainText("変更した関数が多いときは、影響が広がるものを先に出し");
  await expect(changePlaces(page)).not.toContainText("すべての名前は「一覧」で見られます");
});

// 前と後のコードで段の小さいほうを採ると、1 つ手前の段より先の関数を呼ぶことがある
test("列を飛ばす線も、途中の列の箱と見出しを保ったまま描く", async ({ page }) => {
  await openMap(
    page,
    changesOf([
      madePlace("near"),
      madePlace("middle", { depth: secondStep }),
      madePlace("far", { depth: thirdStep, before: true, callees: [0, 1] }),
    ]),
  );

  expect(await drawnMap(page)).toStrictEqual({
    columns: [
      { heading: "3 段", names: ["far"] },
      { heading: "2 段", names: ["middle"] },
      { heading: "1 段", names: ["near"] },
      { heading: "変更した関数", names: ["applyDiscount"] },
    ],
    lines: [
      "far > middle map-line-before",
      "far > near map-line-before",
      "middle > near map-line-impact",
      "near > applyDiscount map-line-impact",
    ],
  });
  const { compared, problems } = await overlapsIn(page, ".changes-map");
  expect(compared).toBeGreaterThan(0);
  expect(problems).toStrictEqual([]);
});

test("NAV-06。影響する関数がなければ、図でも理由を出す", async ({ page }) => {
  await openMap(page, changesOf([]));

  await expect(changePlaces(page)).toContainText("呼んでいるほかの関数は、見つかりませんでした");
  await expect(viewButton(page, "図")).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".map-card")).toHaveCount(0);
});

test("箱を押すと、一覧の名前を押したときと同じ「つながり」へ移り、「戻る」で図に戻る", async ({ page }) => {
  await openMap(page, { ...sampleChanges, current: false });
  await expect(changePlaces(page)).toContainText("作業中のフォルダを解析した結果です");
  await viewButton(page, "一覧").click();
  const inList = await changePlaces(page).getByRole("link", { name: "Service.PlaceOrder" }).getAttribute("href");
  await viewButton(page, "図").click();
  await expect(placeBox(page, "Service.PlaceOrder")).toHaveAttribute("href", inList ?? "");

  await placeBox(page, "Service.PlaceOrder").focus();
  await page.keyboard.press("Enter");

  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("Service.PlaceOrder");
  expect(hashParams(page).line).toBe("18");
  await page.goBack();
  await expect(placeBoxes(page)).toHaveCount(sampleRows);
});

test("キーボードだけで、図に切り替え、左の箱から順に選べる", async ({ page }) => {
  await openMap(page);
  await viewButton(page, "一覧").click();
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await viewButton(page, "図").focus();
  await page.keyboard.press("Enter");
  await expect(placeBoxes(page)).toHaveCount(sampleRows);

  // 深さのメニューを越える
  for (let i = 0; i < thirdStep; i += 1) {
    // oxlint-disable-next-line no-await-in-loop
    await page.keyboard.press("Tab");
  }
  await expect(page.getByRole("link", { name: /^3 段/u }).last()).toBeFocused();
});
