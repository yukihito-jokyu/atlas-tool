// 「注意するファイル」の e2e が使う答え
import type { Page } from "@playwright/test";

import type { AnalysisResponse, HotspotItem, HotspotsResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";

const analyzed: AnalysisResponse = {
  state: "analyzed",
  stage: "",
  branch: "",
  started: "",
  reason: "",
  failed: "",
  previous: "",
  files: 21,
  functions: 31,
  calls: 38,
  percent: 0,
  remaining: 0,
};

// counts は「使っているファイルの数 変更回数 テスト」
export function hotspot(path: string, counts: string, score: string): HotspotItem {
  const [users, changes, tests] = counts.split(" ");
  return { path, users: Number(users), changes: Number(changes), tested: tests === "あり", score };
}

export const orderPath = "internal/model/order.go";
export const pricePath = "internal/order/price.go";
const fillers = 44;
export const fillerPath = (n: number) => `internal/gen/f${n}.go`;

// testdata/sample に画面案の変更回数を渡したときの注意度（要件定義書の 5.10）と、半端な注意度の行と、注意度 0 の行
const sampleHotspots: HotspotItem[] = [
  hotspot(orderPath, "4 9 なし", "54"),
  hotspot(pricePath, "2 14 あり", "28"),
  hotspot("internal/order/service.go", "2 11 あり", "22"),
  hotspot("internal/handler/quote.go", "2 6 なし", "18"),
  hotspot("internal/order/quote.go", "1 8 なし", "12"),
  hotspot("internal/order/discount.go", "1 7 なし", "10.5"),
  ...Array.from({ length: fillers }, (_, i) => hotspot(fillerPath(i + 1), "0 0 なし", "0")),
];
export const total = sampleHotspots.length;
export const hash = "/#/hotspot?project=shop-api";
export const hotspotsAPI = /\/api\/projects\/shop-api\/hotspots\?/u;

export const sampleResponse: HotspotsResponse = { period: "90d", hotspots: sampleHotspots };

export async function answer(page: Page, found: HotspotsResponse | number = sampleResponse) {
  await page.route("/api/projects/shop-api/analysis", (route) => route.fulfill({ json: analyzed }));
  await page.route("/api/projects/shop-api/git", (route) => route.fulfill({ json: { problem: "" } }));
  const asked: string[] = [];
  await page.route(hotspotsAPI, async (route) => {
    asked.push(route.request().url());
    await (typeof found === "number" ? route.fulfill({ status: found }) : route.fulfill({ json: found }));
  });
  const code = await answerCode(page, (file) => ({ status: 200, json: sampleCode(file) }));
  return { asked, code };
}

export function rows(page: Page) {
  return page.getByRole("table").locator("tbody tr");
}

export function row(page: Page, path: string) {
  return rows(page).filter({ has: page.getByRole("button", { name: path, exact: true }) });
}

export function codeHead(page: Page) {
  return page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 });
}
