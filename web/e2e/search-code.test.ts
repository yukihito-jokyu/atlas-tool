import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import { serverError } from "./project-server";
import {
  activeOption,
  answerNames,
  answerSearch,
  candidates,
  group,
  madeHits,
  madeNames,
  noHits,
  options,
  searchBox,
} from "./search-helpers";
import { switchButton, switchMenu } from "./switch-server";

const graph = "/#/graph?project=shop-api";
const longest = 200;
// 打ち終わりを待つ長さと、それより短い長さ
const waited = 200;
const beforeWait = 190;
const aSecond = 1000;

// testdata/sample で Calc を含む行。API がこの行を返すことは、Go のテストで確かめる
const calcLines = [
  "internal/order/price.go:5 // CalcTotal は明細の合計金額を返す(税込み)。",
  "internal/order/price.go:6 func CalcTotal(items []model.Item) int {",
  "internal/order/quote.go:41 Total: CalcTotal(lines),",
  "internal/order/service.go:23 o.Total = CalcTotal(o.Items)",
  "internal/order/price_test.go:9 func TestCalcTotal(t *testing.T) {",
  "internal/order/price_test.go:25 if got := CalcTotal(tc.items); got != tc.want {",
];

function status(page: Page) {
  return page.getByRole("banner").locator(".search").getByRole("status");
}

// 答えを止めて、後で返す
async function holdSearch(page: Page) {
  const held: Route[] = [];
  const asked = await answerSearch(page, (route) => {
    held.push(route);
    return Promise.resolve();
  });
  return { held, asked };
}

test("SCH-01。言葉を含む行を、ファイルと行番号を付けて、名前の候補の下に出す", async ({ page }) => {
  await answerNames(page);
  const shown = calcLines.slice(0, -1);
  const asked = await answerSearch(page, (route) => route.fulfill({ json: madeHits(shown, calcLines.length) }));
  await page.goto(graph);

  await searchBox(page).fill(" Calc ");

  await expect(group(page, "コードの中 6").getByRole("option")).toHaveText([
    "// CalcTotal は明細の合計金額を返す(税込み)。internal/order/price.go:5",
    "func CalcTotal(items []model.Item) int {internal/order/price.go:6",
    "Total: CalcTotal(lines),internal/order/quote.go:41",
    "o.Total = CalcTotal(o.Items)internal/order/service.go:23",
    "func TestCalcTotal(t *testing.T) {テストinternal/order/price_test.go:9",
  ]);
  await expect(candidates(page).getByRole("group").last()).toContainText("ほか 1 件");
  await expect(candidates(page).getByRole("group")).toHaveText([/^関数 2/u, /^コードの中 6/u]);
  await expect(status(page)).toHaveText("関数 2 件、コードの中 6 件");
  expect(asked).toStrictEqual([["Calc"]]);
});

test("続けて打つ間は探さず、打ち終わって 200ms たってから 1 度だけ探す", async ({ page }) => {
  await page.clock.install();
  await answerNames(page);
  const asked = await answerSearch(page, (route, text) => route.fulfill({ json: madeHits([`a.go:1 ${text}`]) }));
  await page.goto(graph);
  await searchBox(page).fill("o");
  await expect(options(page).last()).toHaveText("oa.go:1");

  // 時計を止めて進めるので、ほかのテストに押されても、打つ間の長さは変わらない
  await page.clock.pauseAt((await page.evaluate(() => Date.now())) + aSecond);
  for (const text of ["or", "ord", "order"]) {
    // oxlint-disable-next-line no-await-in-loop
    await searchBox(page).fill(text);
    // oxlint-disable-next-line no-await-in-loop
    await page.clock.runFor(beforeWait);
  }
  expect(asked).toStrictEqual([["o"]]);
  await page.clock.runFor(waited - beforeWait);

  await expect(options(page).last()).toHaveText("ordera.go:1");
  expect(asked).toStrictEqual([["o"], ["order"]]);
});

test("次の文字を打つと、前の探しをやめ、遅れて届いた答えも出さない", async ({ page }) => {
  await answerNames(page, madeNames([]));
  const { held } = await holdSearch(page);
  await page.goto(graph);
  await searchBox(page).fill("ab");
  await expect.poll(() => held.length).toBe(1);
  const canceled = page.waitForEvent("requestfailed");

  await searchBox(page).fill("abc");

  expect(new URL((await canceled).url()).searchParams.get("text")).toBe("ab");
  await expect.poll(() => held.length).toBe(1 + 1);
  await held[1]?.fulfill({ json: madeHits(["new.go:2 abc"]) });
  await expect(options(page)).toHaveText(["abcnew.go:2"]);

  // 打ち直すと、前の文字の行をすぐに消す
  await searchBox(page).fill("abcd");
  await expect(candidates(page)).toHaveCount(0);
  await expect(status(page)).toHaveText("関数とファイルの名前にはありません。コードの中を探しています。");
});

test("候補を閉じると、探すのをやめ、開き直すと探し直す", async ({ page }) => {
  await answerNames(page, madeNames([]));
  const { held } = await holdSearch(page);
  await page.goto(graph);
  await searchBox(page).fill("ab");
  await expect.poll(() => held.length).toBe(1);
  const canceled = page.waitForEvent("requestfailed");

  await page.keyboard.press("Escape");
  await canceled;
  await page.keyboard.press("ArrowDown");

  await expect.poll(() => held.length).toBe(1 + 1);
  await held[1]?.fulfill({ json: madeHits(["a.go:2 ab"]) });
  await expect(options(page)).toHaveText(["aba.go:2"]);
});

test("名前の候補はすぐ出し、後から届いた行で、選んでいる候補も、名前の場所も変えない", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 Item", "a.go:2 ItemList"], ["item.go"]));
  const { held } = await holdSearch(page);
  await page.goto(graph);
  await searchBox(page).fill("item");
  await expect(options(page)).toHaveText(["Itema.go:1", "ItemLista.go:2", "item.goitem.go"]);
  await expect(candidates(page).locator("xpath=..")).toContainText("コードの中を探しています。");
  // 端から反対の端へ移る。行が足されても、番号でなく、この候補を選んだままにする
  await page.keyboard.press("ArrowUp");
  await expect(activeOption(page)).toHaveText("item.goitem.go");
  // フォントが届くと、行の高さが変わる
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  const before = await options(page).last().boundingBox();

  await expect.poll(() => held.length).toBe(1);
  await held[0]?.fulfill({ json: madeHits(["a.go:1 type Item", "a.go:2 type ItemList"]) });

  await expect(group(page, "コードの中 2")).toBeVisible();
  await expect(activeOption(page)).toHaveText("item.goitem.go");
  expect(await group(page, "ファイル 1").getByRole("option").boundingBox()).toStrictEqual(before);
  await expect(candidates(page).locator("xpath=..")).not.toContainText("探しています");
  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toHaveText("type Itema.go:1");
});

test("候補を閉じて開き直すと、初めの候補を選び、後から届いた行で変えない", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 Item"]));
  await answerSearch(page, (route) => route.fulfill({ json: madeHits(["a.go:3 item"]) }));
  await page.goto(graph);
  await searchBox(page).fill("item");
  await expect(options(page)).toHaveCount(1 + 1);
  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toContainText("a.go:3");

  const { held } = await holdSearch(page);
  await page.keyboard.press("Escape");
  await page.keyboard.press("ArrowDown");
  await expect(activeOption(page)).toContainText("a.go:1");
  await expect.poll(() => held.length).toBe(1);
  await held[0]?.fulfill({ json: madeHits(["a.go:3 item"]) });

  await expect(options(page)).toHaveCount(1 + 1);
  await expect(activeOption(page)).toContainText("a.go:1");
});

test("名前を読み終わるまで、コードの行を先に出さない", async ({ page }) => {
  await answerNames(page);
  const names: Route[] = [];
  await page.route("/api/projects/*/names", (route) => {
    names.push(route);
  });
  const asked = await answerSearch(page, (route) => route.fulfill({ json: madeHits(["a.go:9 Item"]) }));
  await page.goto(graph);
  await searchBox(page).fill("item");
  await expect(status(page)).toHaveText("探す名前を読み込んでいます。");
  expect(asked).toStrictEqual([]);

  await Promise.all(names.map((route) => route.fulfill({ json: madeNames(["a.go:1 Item"]) })));

  await expect(options(page)).toHaveText(["Itema.go:1", "Itema.go:9"]);
});

test("行だけが当たれば、その行を選んだ状態で出し、コードの空白をそのまま見せる", async ({ page }) => {
  await answerNames(page, madeNames([]));
  await answerSearch(page, (route) => route.fulfill({ json: madeHits(["a.go:3 repo    Repository"]) }));
  await page.goto(graph);

  await searchBox(page).fill("repo  ");

  await expect(activeOption(page)).toContainText("a.go:3");
  expect(await activeOption(page).locator("b").innerText()).toBe("repo    Repository");
});

test("コードの中を探せなくても、名前の候補を出し、文字を入れ直すと探し直す", async ({ page }) => {
  await answerNames(page, madeNames(["a.go:1 Item"]));
  await answerSearch(page, (route) => route.fulfill({ status: serverError }));
  await page.goto(graph);
  const failed = "コードの中は探せませんでした。atlas が動いているかを確かめて、文字を入れ直してください。";

  await searchBox(page).fill("item");
  await expect(status(page)).toHaveText(`関数 1 件。${failed}`);
  await expect(candidates(page).locator("xpath=..")).toContainText(failed);

  await searchBox(page).fill("other");
  await expect(status(page)).toHaveText(`「other」を名前に含む関数とファイルはありません。${failed}`);

  // 同じ言葉を入れ直したときに、前の失敗を出さない
  const { held } = await holdSearch(page);
  await searchBox(page).fill("");
  await searchBox(page).fill("other");
  await expect(status(page)).toHaveText("関数とファイルの名前にはありません。コードの中を探しています。");
  await expect.poll(() => held.length).toBe(1);
  await expect(status(page)).toHaveText("関数とファイルの名前にはありません。コードの中を探しています。");

  await answerSearch(page, (route) => route.fulfill({ json: madeHits(["a.go:3 item"]) }));
  await searchBox(page).fill("item");
  await expect(options(page)).toHaveText(["Itema.go:1", "itema.go:3"]);
});

test("読めないファイルがあれば、当たりがあってもなくても、探していない数を出す", async ({ page }) => {
  await answerNames(page, madeNames([]));
  await answerSearch(page, (route, text) =>
    route.fulfill({ json: text === "ab" ? madeHits(["a.go:3 ab"], 1, 1 + 1) : { ...noHits, unread: 1200 } }),
  );
  await page.goto(graph);

  await searchBox(page).fill("ab");
  await expect(status(page)).toHaveText(
    "コードの中 1 件。読めないか、4MB より大きい 2 個のファイルの中は、探していません。",
  );
  await expect(candidates(page).locator("xpath=..")).toContainText("2 個のファイルの中は、探していません");

  await searchBox(page).fill("none");
  await expect(status(page)).toContainText("コードの行もありません");
  await expect(status(page)).toContainText("1,200 個のファイルの中は、探していません");
});

test("長すぎる言葉は、コードの中では探さずに、そう出す", async ({ page }) => {
  await answerNames(page, madeNames([]));
  const asked = await answerSearch(page, (route) => route.fulfill({ json: noHits }));
  await page.goto(graph);

  await searchBox(page).fill("a".repeat(longest + 1));
  await expect(status(page)).toContainText("コードの中は、200 文字までの言葉で探せます。");

  // JavaScript の length は、𠮷 を 2 と数える
  await searchBox(page).fill("𠮷".repeat(longest));
  await expect(status(page)).toContainText("コードの行もありません");
  expect(asked).toStrictEqual([["𠮷".repeat(longest)]]);
});

test("濁点を 1 つの文字で打っても、別の文字で持つ書き方も探す", async ({ page }) => {
  await answerNames(page, madeNames([]));
  const asked = await answerSearch(page, (route) => route.fulfill({ json: madeHits(["a.go:1 // か\u3099く"]) }));
  await page.goto(graph);

  await searchBox(page).fill("がく");

  await expect(options(page)).toHaveCount(1);
  expect(asked).toStrictEqual([["がく", "か\u3099く"]]);
});

test("プロジェクトを切り替えると、前のプロジェクトを探すのをやめ、同じ言葉でも次のプロジェクトを探す", async ({
  page,
}) => {
  await answerNames(page, madeNames([]));
  const projects: string[] = [];
  await answerSearch(page, async (route) => {
    const [, project = ""] = /projects\/([^/]+)\/search/u.exec(route.request().url()) ?? [];
    projects.push(project);
    // 前のプロジェクトには、答えない
    if (project === "market-api") {
      await route.fulfill({ json: madeHits(["m.go:1 save"]) });
    }
  });
  await page.goto(graph);
  await searchBox(page).fill("save");
  await expect.poll(() => projects).toStrictEqual(["shop-api"]);
  const canceled = page.waitForEvent("requestfailed");

  await switchButton(page).click();
  await switchMenu(page)
    .getByRole("menuitem", { name: /market-api/u })
    .click();
  await canceled;
  await expect(searchBox(page)).toHaveValue("");
  await searchBox(page).fill("save");

  await expect(options(page)).toHaveText(["savem.go:1"]);
  expect(projects).toStrictEqual(["shop-api", "market-api"]);
});
