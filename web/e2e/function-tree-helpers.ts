import type { Page } from "@playwright/test";

import type { FunctionMapResponse } from "../src/api-types";
import { answerAll, chosen, functionHash, openMade } from "./function-map-helpers";
import { answerFunctionMap, calcTotal, sampleFunctionMap } from "./function-server";

// 図の、隣の列までの幅
const stageWidth = 184;
// 送った後の行が描かれるまで待つフレームの数
const settle = 2;

export const inTree = { project: "shop-api", unit: "function", view: "tree" };

export function callTree(page: Page) {
  return page.getByRole("tree", { name: "呼び出しの木" });
}

export function callRow(page: Page, name: string) {
  return callTree(page).getByRole("treeitem", { name: new RegExp(`^${name} `, "u") });
}

export function viewButton(page: Page, name: "図" | "木") {
  return page.getByRole("group", { name: "見せ方" }).getByRole("button", { name, exact: true });
}

export function sideButton(page: Page, name: "呼んでいる側" | "呼ばれる側") {
  return page.getByRole("group", { name: "木の向き" }).getByRole("button", { name, exact: true });
}

export function toggleOf(page: Page, name: string) {
  return callRow(page, name).locator(".call-toggle");
}

export async function openTree(page: Page, data: FunctionMapResponse, more: Record<string, string> = {}) {
  return await openMade(page, data, { view: "tree", ...more });
}

// 描くのは見えている行だけなので、上から送りながら、すべての行を集める
export async function rowsOf(page: Page) {
  return await callTree(page).evaluate(async (tree, frames) => {
    const rows = new Map<number, { id: string; level: number; text: string; place: string }>();
    const step = Math.max(1, tree.clientHeight);
    for (let top = 0; top < tree.scrollHeight; top += step) {
      tree.scrollTo({ top });
      for (let frame = 0; frame < frames; frame += 1) {
        // oxlint-disable-next-line no-await-in-loop -- 送った後の行が描かれるのを待つ
        await new Promise((resolve) => {
          requestAnimationFrame(resolve);
        });
      }
      for (const row of tree.querySelectorAll<HTMLElement>('[role="treeitem"]')) {
        rows.set(Number(row.dataset.index), {
          id: row.dataset.path ?? "",
          level: Number(row.ariaLevel),
          text: [...row.querySelectorAll(".call-name, .call-badge, .call-note")]
            .map((part) => part.textContent)
            .join(" "),
          place: row.querySelector(".call-place")?.textContent ?? "",
        });
      }
    }
    return [...rows].toSorted(([a], [b]) => a - b).map(([, row]) => row);
  }, settle);
}

// 「  Create 2 段先」のように、段だけ字下げした形
export async function outline(page: Page) {
  return (await rowsOf(page)).map(({ level, text }) => `${"  ".repeat(level - 1)}${text}`);
}

// 図の箱の関数と、箱の列からわかる段。呼ばれる側は -1
export async function stagesInMap(page: Page, selected: string) {
  return await page.locator(".map-card").evaluate(
    (card, { id, width }) => {
      const boxes = [...card.querySelectorAll<HTMLElement>("[data-path]")].map((box) => ({
        id: box.dataset.path ?? "",
        left: box.offsetLeft,
      }));
      const middle = boxes.find((box) => box.id === id)?.left ?? Number.NaN;
      return Object.fromEntries(boxes.map((box) => [box.id, (middle - box.left) / width]));
    },
    { id: selected, width: stageWidth },
  );
}

export const callersOfCalcTotal = [
  "CalcTotal 選択中",
  "  Service.PlaceOrder 直接",
  "    OrderHandler.Create 2 段先",
  "      RegisterRoutes 入口 POST /orders 3 段先",
  "    TestPlaceOrder テスト 2 段先",
  "  Quote 直接",
  "    QuoteHandler.Get 2 段先",
  "      RegisterRoutes 入口 GET /quotes 3 段先",
  "  TestCalcTotal テスト 直接",
];

export async function openSampleTree(page: Page, more: Record<string, string> = {}) {
  await answerAll(page);
  await answerFunctionMap(page, ({ file, fullName, depth }) => ({ json: sampleFunctionMap(file, fullName, depth) }));
  await page.goto(functionHash({ ...chosen(calcTotal), view: "tree", ...more }));
}
