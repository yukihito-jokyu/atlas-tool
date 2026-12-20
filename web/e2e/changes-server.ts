// 「変更の確認」（#8）の答え
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { ChangePlace, ChangesResponse } from "../src/api-types";
import { answerAll } from "./function-map-helpers";

const accepted = 202;

// at は「ファイル:始まる行」、call は「呼んでいる行 呼ぶ関数」
function place(name: string, at: string, call: string): ChangePlace {
  const [file = "", line] = at.split(":");
  const [callLine, callee = ""] = call.split(" ");
  return {
    fullName: `shop-api/${name}`,
    name,
    file,
    line: Number(line),
    depth: 1,
    tested: false,
    before: false,
    calls: [{ file, line: Number(callLine), name: callee }],
    entries: [],
  };
}

const deeper = 2;

// testdata/sample の applyDiscount を変えたときの答え。cmd/atlas/changes_test.go で、本物の API の答えと確かめたものと同じ
export const sampleChanges: ChangesResponse = {
  state: "analyzed",
  branch: "feature/bulk-discount",
  base: "main",
  problem: "",
  uncommitted: false,
  depth: 3,
  counts: { changed: 1, impacts: 5, untested: 3, entries: 2 },
  deeper,
  places: [
    {
      ...place("CalcTotal", "internal/order/price.go:6", "11 applyDiscount"),
      fullName: "shop-api/internal/order.CalcTotal",
      tested: true,
    },
    {
      ...place("Service.PlaceOrder", "internal/order/service.go:18", "23 CalcTotal"),
      fullName: "(*shop-api/internal/order.Service).PlaceOrder",
      depth: 2,
      tested: true,
    },
    {
      ...place("Quote", "internal/order/quote.go:38", "41 CalcTotal"),
      fullName: "shop-api/internal/order.Quote",
      depth: 2,
    },
    {
      ...place("OrderHandler.Create", "internal/handler/order.go:14", "20 Service.PlaceOrder"),
      fullName: "(*shop-api/internal/handler.OrderHandler).Create",
      depth: 3,
      entries: [0],
    },
    {
      ...place("QuoteHandler.Get", "internal/handler/quote.go:12", "22 Quote"),
      fullName: "(*shop-api/internal/handler.QuoteHandler).Get",
      depth: 3,
      entries: [1],
    },
  ],
  entries: [
    { method: "POST", path: "/orders", file: "cmd/api/main.go", line: 18, before: false },
    { method: "GET", path: "/quotes", file: "cmd/api/main.go", line: 19, before: false },
  ],
  unread: [],
  unreadable: [],
  missing: [],
};

// 結果のない答え
export function changesIn(state: string, more: Partial<ChangesResponse> = {}): ChangesResponse {
  const counts = { changed: 0, impacts: 0, untested: 0, entries: 0 };
  return { ...sampleChanges, state, counts, deeper: 0, places: [], entries: [], ...more };
}

// 手で書いた 1 件。呼んでいる行は、関数の次の行
export function madePlace(name: string, more: Partial<ChangePlace> = {}): ChangePlace {
  return { ...place(name, "m/m.go:1", "2 Changed"), ...more };
}

export function changesOf(places: ChangePlace[], more: Partial<ChangesResponse> = {}): ChangesResponse {
  const untested = places.filter(({ tested }) => !tested).length;
  const entries = more.entries ?? [];
  const counts = { changed: 1, impacts: places.length, untested, entries: entries.length };
  return { ...sampleChanges, counts, deeper: 0, places, entries, ...more };
}

type Answer = ChangesResponse | number;

// 本物の atlas には解析させない。GET には get の答えを、POST には解析中と返し、頼まれた順を記録する
export async function answerChanges(page: Page, get: (depth: string) => Answer | Promise<Answer>) {
  await answerAll(page);
  const asked: string[] = [];
  await page.route("/api/projects/*/git", (route) => route.fulfill({ json: { problem: "" } }));
  await page.route("/api/projects/*/changes*", async (route) => {
    const depth = new URL(route.request().url()).searchParams.get("depth") ?? "";
    const isPost = route.request().method() === "POST";
    asked.push(isPost ? "POST" : `GET ${depth}`);
    if (isPost) {
      await route.fulfill({ status: accepted, json: changesIn("analyzing") });
      return;
    }
    const found = await get(depth);
    await route.fulfill(typeof found === "number" ? { status: found } : { json: found });
  });
  return asked;
}

export const changesHash = "/#/diff?project=shop-api";

export async function openChanges(page: Page, found: ChangesResponse = sampleChanges) {
  const asked = await answerChanges(page, () => found);
  await page.goto(changesHash);
  await expect(page.getByRole("heading", { name: "変更の確認", level: 1 })).toBeVisible();
  return asked;
}

export function changePlaces(page: Page) {
  return page.getByRole("region", { name: "確認する場所" });
}

export const sampleRows = sampleChanges.places?.length ?? 0;

export function changeRows(page: Page) {
  return changePlaces(page).getByRole("listitem");
}

export function changeCounts(page: Page) {
  return page.getByRole("list", { name: "変更の数" });
}
