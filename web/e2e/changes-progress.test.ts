// DIF-16。「変更の確認」で、変える前と後のコードを解析している間
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import {
  answerChanges,
  branchButton,
  changeRows,
  changesAnalyzing,
  changesHash,
  changesIn,
  openChanges,
  sampleChanges,
  sampleRows,
} from "./changes-server";
import { textProblemsIn } from "./overlaps";

// 一覧と、初めのファイルの差分
const reads = 2;
const widths = { 広い: 1440, 差分の下に置く: 1024, スマートフォンの: 390 };

function sides(page: Page) {
  return page.getByRole("list", { name: "変える前と後のコードの解析" }).getByRole("listitem");
}

function bar(page: Page) {
  return page.getByRole("progressbar", { name: "解析の進み具合" });
}

async function expectPercent(page: Page, percent: string) {
  await expect(bar(page)).toHaveJSProperty("value", Number(percent));
}

function announced(page: Page) {
  return page.getByRole("region", { name: "変更の確認" }).getByRole("status").filter({ hasText: /./u });
}

test("前と後の進み具合を 1 つの割合で出し、残り時間は見込めるときだけ出す", async ({ page }) => {
  const state = { answer: changesAnalyzing() };
  await answerChanges(page, () => state.answer);
  await page.goto(changesHash);

  await expect(sides(page)).toHaveText([
    /変える前のコード\s*ファイルを読む（1\/4）$/u,
    /変えた後のコード\s*待っています$/u,
  ]);
  await expect(bar(page)).toHaveCount(0);
  await expect(announced(page)).toHaveText("変える前のコード：ファイルを読む");

  state.answer = changesAnalyzing({ stage: "traceCalls", percent: 37 });
  await expectPercent(page, "37");
  await expect(page.getByRole("heading", { name: "37%", level: 2 })).toBeVisible();
  await expect(page.getByText(/^(あと|もうすぐ)/u)).toHaveCount(0);

  state.answer = changesAnalyzing({ end: "after", last: true, stage: "traceCalls", percent: 87, remaining: 8 });
  await expect(sides(page)).toHaveText([/変える前のコード\s*済み$/u, /変えた後のコード\s*つながりを調べる（3\/4）$/u]);
  await expect(page.getByText("あと10秒ほど")).toBeVisible();
  await expect(announced(page)).toHaveText("変えた後のコード：つながりを調べる");

  state.answer = changesAnalyzing({ end: "after", last: true, stage: "matchTests", percent: 99, remaining: 1 });
  await expect(page.getByText("もうすぐ", { exact: true })).toBeVisible();

  state.answer = sampleChanges;
  await expect(changeRows(page)).toHaveCount(sampleRows);
  await expect(sides(page)).toHaveCount(0);
});

test("後のコードを解析し終えていれば、前だけを解析していると出す", async ({ page }) => {
  await openChanges(page, changesAnalyzing({ last: true, stage: "traceCalls", percent: 60, remaining: 30 }));

  await expect(sides(page)).toHaveText([/つながりを調べる（3\/4）$/u, /変えた後のコード\s*済み$/u]);
  await expect(page.getByText("あと30秒ほど")).toBeVisible();
});

test("ほかの解析を待つ間は、待っていると出し、割合は前の側の分を残す", async ({ page }) => {
  await openChanges(page, changesAnalyzing({ end: "after", last: true, stage: "waiting", percent: 50 }));

  await expect(sides(page)).toHaveText([/済み$/u, /変えた後のコード\s*ほかの解析が終わるのを待っています$/u]);
  await expectPercent(page, "50");
  await expect(announced(page)).toHaveText("ほかの解析が終わるのを待っています");
});

// 1 秒ごとに読み上げさせない
test("割合だけが変わっても、支援技術には知らせない", async ({ page }) => {
  const state = { percent: 30 };
  await answerChanges(page, () => {
    state.percent += 1;
    return changesAnalyzing({ stage: "traceCalls", percent: state.percent });
  });
  await page.goto(changesHash);
  await expect(announced(page)).toHaveText("変える前のコード：つながりを調べる");
  const first = await bar(page).evaluate((element: HTMLProgressElement) => element.value);
  await page.evaluate(() => {
    const seen = new MutationObserver((records) => {
      document.body.dataset["spoken"] = String(records.length);
    });
    for (const status of document.querySelectorAll("output, [aria-live], [role=status], [role=alert]")) {
      seen.observe(status, { subtree: true, childList: true, characterData: true });
    }
  });

  await expect
    .poll(() => bar(page).evaluate((element: HTMLProgressElement) => element.value))
    .toBeGreaterThan(first + 1);
  expect(await page.evaluate(() => document.body.dataset["spoken"])).toBeUndefined();
});

// 1 秒も続かない解析で、進み具合を一瞬だけ出さない
test("頼んですぐに終わる解析では、進み具合を出さない", async ({ page }) => {
  const asked = await answerChanges(page, () => (asked.includes("POST") ? sampleChanges : changesIn("notAnalyzed")));
  await page.addInitScript(() => {
    new MutationObserver(() => {
      if (document.querySelector(".analyzing-card") !== null) {
        document.documentElement.dataset["flashed"] = "yes";
      }
    }).observe(document, { subtree: true, childList: true });
  });
  await page.goto(changesHash);

  await expect(changeRows(page)).toHaveCount(sampleRows);
  expect(await page.evaluate(() => document.documentElement.dataset["flashed"])).toBeUndefined();
});

test("聞き直している間、変更したファイルと差分を読み直さない", async ({ page }) => {
  const state = { percent: 30 };
  const asked = await answerChanges(page, () => {
    state.percent += 1;
    return changesAnalyzing({ stage: "traceCalls", percent: state.percent });
  });
  const read: string[] = [];
  page.on("request", (request) => {
    const { pathname } = new URL(request.url());
    if (/\/changes\/(?:files|diff)$/u.test(pathname)) {
      read.push(pathname);
    }
  });
  await page.goto(changesHash);
  await expect(page.getByRole("region", { name: "変更の差分" }).getByRole("heading").first()).toBeVisible();
  await expect.poll(() => read.length).toBe(reads);

  const before = asked.length;
  await expect.poll(() => asked.length).toBeGreaterThan(before + reads);
  expect(read).toHaveLength(reads);
});

test("ブランチを替えて戻っても、前のブランチの進み具合を出さない", async ({ page }) => {
  const state = { answer: changesAnalyzing({ end: "after", last: true, stage: "traceCalls", percent: 80 }) };
  await answerChanges(page, (_, { branch }) =>
    branch === "" ? state.answer : changesAnalyzing({ stage: "findFunctions" }),
  );
  await page.goto(changesHash);
  await expectPercent(page, "80");

  await branchButton(page).click();
  await page.getByRole("menuitem", { name: /^fix\/quote-rounding/u }).click();
  await expect(sides(page)).toHaveText([/関数を見つける（2\/4）$/u, /待っています$/u]);
  await expect(bar(page)).toHaveCount(0);

  state.answer = changesIn("notAnalyzed");
  await page.goBack();
  await expect(page.getByRole("heading", { name: "解析が途中で止まりました", level: 2 })).toBeVisible();
  await expect(sides(page)).toHaveCount(0);
});

for (const [name, width] of Object.entries(widths)) {
  test(`${name}幅で、進み具合の文字が重ならず、はみ出さない`, async ({ page }) => {
    await page.setViewportSize({ width, height: 900 });
    await openChanges(page, changesAnalyzing({ stage: "waiting", percent: 50 }));
    await expect(bar(page)).toBeVisible();
    await page.evaluate(() => document.fonts.ready);

    const lines = await sides(page)
      .locator(".analyzing-stage-name")
      .evaluateAll((names) =>
        names.map((label) => {
          const range = document.createRange();
          range.selectNodeContents(label);
          return range.getClientRects().length;
        }),
      );
    expect(lines).toStrictEqual([1, 1]);
    const { compared, problems } = await textProblemsIn(page, ".changes-body");
    expect(compared).toBeGreaterThan(0);
    expect(problems).toStrictEqual([]);
  });
}
