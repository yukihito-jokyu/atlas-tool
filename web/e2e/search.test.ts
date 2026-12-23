import { expect, test } from "@playwright/test";

import { calcTotal } from "./function-server";
import { chosen } from "./function-map-helpers";
import {
  activeOption,
  answerNames,
  candidates,
  group,
  madeNames,
  options,
  placeOf,
  sampleNames,
  searchBox,
} from "./search-helpers";

const graph = "/#/graph?project=shop-api";

test("名前の一部を入れると、種類ごとに、件数と、名前と場所が出る", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);

  await searchBox(page).fill("Calc");

  await expect(group(page, "関数 2").getByRole("option")).toHaveText([
    "CalcTotalinternal/order/price.go:6",
    "TestCalcTotalテストinternal/order/price_test.go:9",
  ]);
  await expect(candidates(page).getByRole("group")).toHaveCount(1);

  await searchBox(page).fill("price");

  await expect(group(page, "ファイル 2").getByRole("option")).toHaveText([
    "price.gointernal/order/price.go",
    "price_test.goテストinternal/order/price_test.go",
  ]);
});

for (const query of ["order", "SERVICE", "t"]) {
  test(`「${query}」の件数が、expected.json の名前から数えたものと同じになる`, async ({ page }) => {
    await answerNames(page);
    await page.goto(graph);
    const pattern = new RegExp(query, "iu");
    const { files, functions } = sampleNames();
    const found = {
      関数: functions?.filter(({ name }) => pattern.test(name)).length ?? 0,
      ファイル: files?.filter(({ path }) => pattern.test(path.split("/").at(-1) ?? "")).length ?? 0,
    };

    await searchBox(page).fill(query);

    for (const [kind, count] of Object.entries(found)) {
      // oxlint-disable-next-line no-await-in-loop
      await expect(group(page, `${kind} ${count}`)).toHaveCount(count === 0 ? 0 : 1);
    }
    expect(found.関数 + found.ファイル).toBeGreaterThan(0);
    await expect(page.getByRole("banner").locator(".search").getByRole("status")).toHaveText(
      Object.entries(found)
        .filter(([, count]) => count > 0)
        .map(([kind, count]) => `${kind} ${count} 件`)
        .join("、"),
    );
  });
}

test("5 件まで出して残りの件数を添え、同じ名前、初めが同じ名前、テストでないものを先に並べる", async ({ page }) => {
  const names = [
    "b/b.go:9 Save",
    "a/a.go:30 Save",
    "a/a.go:4 Save",
    "a/a.go:5 Store.Save",
    "a/a.go:6 SaveAll",
    "a/a.go:7 autosave",
    "a/a_test.go:8 Save",
    "a/a_test.go:9 TestSave",
  ];
  const sorted = ["Savea/a.go:4", "Savea/a.go:30", "Saveb/b.go:9", "Store.Savea/a.go:5", "Saveテストa/a_test.go:8"];
  await answerNames(page, madeNames(names));
  await page.goto(graph);

  await searchBox(page).fill("save");
  await expect(group(page, "関数 8").getByRole("option")).toHaveText(sorted);
  await expect(candidates(page)).toContainText("ほか 3 件");

  // 答えの並びが違っても、同じ順にする
  await answerNames(page, madeNames(names.toReversed()));
  await page.reload();
  await searchBox(page).fill("save");
  await expect(options(page)).toHaveText(sorted);
});

test("残りがなければ、残りの件数を出さない", async ({ page }) => {
  const names = ["a.go:1 Xa", "a.go:2 Xb", "a.go:3 Xc", "a.go:4 Xd", "a.go:5 Xe"];
  await answerNames(page, madeNames(names));
  await page.goto(graph);

  await searchBox(page).fill("x");

  await expect(group(page, "関数 5").getByRole("option")).toHaveCount(names.length);
  await expect(candidates(page)).not.toContainText("ほか");
});

test("大文字と小文字と前後の空白を区別せず、記号をそのまま探す", async ({ page }) => {
  const files = ["a/(x).go", "が/注文.go"];
  // 濁点を別の文字で持つ、macOS のファイルの名前
  await answerNames(
    page,
    madeNames(["a/a.go:1 注文の合計", "a/a.go:2 List.Len", "a/a.go:3 Πίεση"], [...files, "a/か\u3099く.go"]),
  );
  await page.goto(graph);
  const found = async (query: string) => {
    await searchBox(page).fill(query);
    return expect(options(page));
  };

  await (await found("  list.LEN　")).toHaveText(["List.Lena/a.go:2"]);
  // 小文字の Σ は、語の終わりでだけ形が変わる
  await (await found("ΠΊΕΣ")).toHaveText(["Πίεσηa/a.go:3"]);
  await (await found("の合")).toHaveText(["注文の合計a/a.go:1"]);
  await (await found("(x)")).toHaveText(["(x).goa/(x).go"]);
  await (await found("がく")).toHaveText([/^か\u3099く\.go/u]);
  await (await found(".*")).toHaveCount(0);
  await (await found("   ")).toHaveCount(0);
  await expect(searchBox(page)).toHaveAttribute("aria-expanded", "false");
});

test("ファイルは名前だけで探し、/ を入れるとフォルダも含めて探す", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);
  const orders = sampleNames().files?.filter(({ path }) => path.startsWith("internal/order/")) ?? [];

  await searchBox(page).fill("internal");
  await expect(page.getByRole("banner").locator(".search").getByRole("status")).toContainText("ありません");

  await searchBox(page).fill("Internal/Order/");
  await expect(group(page, `ファイル ${orders.length}`)).toBeVisible();
  await searchBox(page).fill("order/price.go");
  await expect(options(page)).toHaveText(["price.gointernal/order/price.go"]);
});

test("上下のキーで種類をまたいで選び、端では反対の端へ移る", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 Item", "a.go:2 ItemList"], ["item.go"]));
  await page.goto(graph);
  await searchBox(page).fill("item");
  await expect(activeOption(page)).toHaveText("Itema.go:1");

  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toHaveText("item.goitem.go");
  const active = await activeOption(page).getAttribute("id");
  await expect(searchBox(page)).toHaveAttribute("aria-activedescendant", active ?? "");
  await expect(searchBox(page)).toBeFocused();

  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toHaveText("Itema.go:1");
  await page.keyboard.press("ArrowUp");
  await expect(activeOption(page)).toHaveText("item.goitem.go");

  // 打ち直すと、選んでいたものは別の候補になるので、初めに戻す
  await searchBox(page).fill("ite");
  await expect(activeOption(page)).toHaveText("Itema.go:1");
});

test("Enter で、選んだ関数を関数の単位で開き、検索欄を空にして残る", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);

  await searchBox(page).fill("calc");
  await expect(activeOption(page)).toContainText("CalcTotal");
  await page.keyboard.press("Enter");

  await expect
    .poll(() => placeOf(page))
    .toStrictEqual({ screen: "#/graph", project: "shop-api", unit: "function", ...chosen(calcTotal) });
  await expect(page.locator('.map-box[aria-pressed="true"]')).toContainText("CalcTotal");
  await expect(candidates(page)).toHaveCount(0);
  await expect(searchBox(page)).toHaveValue("");
  await expect(searchBox(page)).toBeFocused();
});

test("Esc で閉じ、もう一度で文字を消す。下のキーで開き直せる", async ({ page }) => {
  await answerNames(page);
  await page.goto(graph);
  await searchBox(page).fill("calc");
  await expect(candidates(page)).toBeVisible();

  await page.keyboard.press("Escape");
  await expect(candidates(page)).toHaveCount(0);
  await expect(searchBox(page)).toHaveAttribute("aria-expanded", "false");
  await expect(searchBox(page)).toHaveValue("calc");
  await page.keyboard.press("Enter");

  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toContainText("CalcTotal");
  // 閉じている間の Enter で、移っていない
  expect(await page.evaluate(() => globalThis.location.hash)).toBe("#/graph?project=shop-api");

  await page.keyboard.press("Escape");
  await page.keyboard.press("Escape");
  await expect(searchBox(page)).toHaveValue("");
});

test("日本語を変換している間は、Enter、上下、Esc を変換に使わせる", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 注文", "a.go:2 注文する"]));
  await page.goto(graph);
  await searchBox(page).fill("注文");
  await expect(activeOption(page)).toHaveText("注文a.go:1");

  // keyCode の 229 だけが付くのは、変換を確定した Enter を、変換が終わった後に届ける Safari
  const prevented = await searchBox(page).evaluate((input) => {
    const press = (init: KeyboardEventInit) =>
      !input.dispatchEvent(new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init }));
    const keys = ["ArrowDown", "Enter", "Escape"];
    return [
      ...keys.map((key) => press({ key, isComposing: true })),
      ...keys.map((key) => press({ key, keyCode: 229 })),
    ];
  });

  expect(prevented).not.toContain(true);
  await expect(activeOption(page)).toHaveText("注文a.go:1");
  expect(await page.evaluate(() => globalThis.location.hash)).toBe("#/graph?project=shop-api");
});
