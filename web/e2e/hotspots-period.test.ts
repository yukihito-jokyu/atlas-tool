// 「注意するファイル」の期間のメニュー（#100）
import { expect, test } from "@playwright/test";
import type { Page, Route } from "@playwright/test";

import type { HotspotsResponse } from "../src/api-types";
import {
  answer,
  codeHead,
  hash,
  hotspot,
  hotspotsAPI,
  orderPath,
  pricePath,
  row,
  sampleResponse,
} from "./hotspots-server";

// HOT-03。期間ごとに変更回数の違う答え。30 日では順位が入れ替わる
const periodResponses: Record<string, HotspotsResponse> = {
  "30d": {
    period: "30d",
    hotspots: [hotspot(pricePath, "2 3 あり", "6"), hotspot(orderPath, "4 1 なし", "6")],
  },
  "90d": sampleResponse,
  "1y": {
    period: "1y",
    hotspots: [hotspot(orderPath, "4 30 なし", "180"), hotspot(pricePath, "2 40 あり", "80")],
  },
};

async function answerByPeriod(page: Page) {
  await answer(page);
  await page.unroute(hotspotsAPI);
  const asked: string[] = [];
  const held: Route[] = [];
  await page.route(hotspotsAPI, (route) => {
    const period = new URL(route.request().url()).searchParams.get("period") ?? "";
    asked.push(period);
    held.push(route);
  });
  // 次に届いた要求に、その期間の答えを返す
  async function reply() {
    await expect.poll(() => held.length).toBeGreaterThan(0);
    const route = held.shift();
    if (route) {
      const period = new URL(route.request().url()).searchParams.get("period") ?? "";
      await route.fulfill({ json: periodResponses[period] ?? sampleResponse });
    }
  }
  return { asked, reply };
}

function periodButton(page: Page) {
  return page.getByRole("button", { name: /^変更を数える期間 /u });
}

async function choosePeriod(page: Page, label: string) {
  await periodButton(page).click();
  await page.getByRole("menu", { name: "変更を数える期間" }).getByRole("menuitem", { name: label }).click();
}

test("HOT-03。期間を 30 日、90 日、1 年から選ぶと、その期間で数え直す", async ({ page }) => {
  const { asked, reply } = await answerByPeriod(page);
  await page.goto(`${hash}&file=${encodeURIComponent(orderPath)}`);
  await reply();

  await expect(periodButton(page)).toHaveText("90日");
  await expect(page.getByText("変更は、この 90 日のコミットで数えています。")).toBeVisible();
  await expect(row(page, orderPath).getByRole("cell").last()).toHaveText("54");

  await periodButton(page).click();
  const items = page.getByRole("menu", { name: "変更を数える期間" }).getByRole("menuitem");
  await expect(items).toHaveText(["30日", "90日", "1年"]);
  await expect(items.nth(1)).toHaveAttribute("aria-current", "true");
  await items.first().click();

  // 数え直す間は、数えていることを出し、ボタンは見出しの横に残す
  await expect(page.getByText("変更の回数を数えています")).toBeVisible();
  await expect(periodButton(page)).toHaveText("30日");
  await expect(periodButton(page)).toBeFocused();
  await reply();

  await expect(page).toHaveURL(/[?&]period=30d(?:&|$)/u);
  await expect(page.getByText("変更は、この 30 日のコミットで数えています。")).toBeVisible();
  await expect(row(page, orderPath).getByRole("cell")).toHaveText([
    "2",
    `${orderPath}使っているファイル 4 × 変更 1回 × テストなし 1.5`,
    "なし",
    "6",
  ]);
  // 選んだファイルは、期間を変えても変えない
  await expect(row(page, orderPath)).toHaveAttribute("data-selected", "true");
  await expect(codeHead(page)).toHaveText("internal / model / order.go");

  await choosePeriod(page, "1年");
  await reply();
  await expect(page.getByText("変更は、この 1 年のコミットで数えています。")).toBeVisible();
  await expect(row(page, orderPath).getByRole("cell").last()).toHaveText("180");

  // 期間は履歴に積むので、戻ると前の期間で数え直す
  await page.goBack();
  await reply();
  await expect(periodButton(page)).toHaveText("30日");
  await expect(row(page, orderPath).getByRole("cell").last()).toHaveText("6");
  expect(asked).toEqual(["90d", "30d", "1y", "30d"]);
});

test("HOT-03。期間は URL に入れ、開き直しても戻る。壊れた値は 90 日にする", async ({ page }) => {
  const { asked, reply } = await answerByPeriod(page);
  await page.goto(`${hash}&period=1y`);
  await reply();
  await expect(periodButton(page)).toHaveText("1年");
  await expect(page.getByText("変更は、この 1 年のコミットで数えています。")).toBeVisible();

  await page.goto(`${hash}&period=wrong`);
  await reply();
  await expect(periodButton(page)).toHaveText("90日");
  expect(asked).toEqual(["1y", "90d"]);
});

// 画面のいちばん狭い幅、よくある携帯の幅と、ボタンが見出しの左へ折り返す幅
const narrowest = 320;
const phone = 390;
const wrappedNarrow = 480;
const wrappedWide = 680;

for (const width of [narrowest, phone, wrappedNarrow, wrappedWide]) {
  test(`幅 ${width}px でも、期間のメニューは画面に収まり、選べる`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    const { reply } = await answerByPeriod(page);
    await page.goto(hash);
    await reply();

    await periodButton(page).click();
    const menu = page.getByRole("menu", { name: "変更を数える期間" });
    const box = await menu.boundingBox();
    expect(box?.x).toBeGreaterThanOrEqual(0);
    expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(width);

    await menu.getByRole("menuitem", { name: "30日" }).click();
    await reply();
    await expect(page.getByText("変更は、この 30 日のコミットで数えています。")).toBeVisible();
  });
}

test("読み込み中に開いた期間のメニューは、読み終えて URL にファイルを補っても閉じない", async ({ page }) => {
  const { reply } = await answerByPeriod(page);
  await page.goto(hash);
  await expect(page.getByText("変更の回数を数えています")).toBeVisible();

  await periodButton(page).focus();
  await page.keyboard.press("ArrowDown");
  const first = page.getByRole("menu", { name: "変更を数える期間" }).getByRole("menuitem", { name: "30日" });
  await expect(first).toBeFocused();
  await reply();

  await expect(page).toHaveURL(/[?&]file=/u);
  await expect(row(page, orderPath)).toBeVisible();
  await expect(periodButton(page)).toHaveAttribute("aria-expanded", "true");
  await expect(first).toBeFocused();
});
