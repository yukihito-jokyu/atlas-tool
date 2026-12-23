// 「読む順番」の e2e で使う、答えと場所（#12、#105）
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { ReadFileRequest, TourResponse } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

export const ok = 200;
const noContent = 204;
export const serverError = 500;
export const hash = "/#/tour?project=shop-api";
export const files = expected.tour;
// testdata/sample の読む順番（expected.json の tour）のうち、テストで移るファイル
export const main = "cmd/api/main.go";
export const order = "internal/handler/order.go";
export const service = "internal/order/service.go";
export const price = "internal/order/price.go";
export const last = "internal/payment/client.go";
export const sampleTour: TourResponse = { files, original: files };

type CodeAnswer = Parameters<typeof answerCode>[1];

// 読んだファイル（#105）を、atlas の保存先の代わりに、テストの中に覚える。ページを読み込み直しても残る。
// 送られたファイルを sent に記録する。failing が「読む」なら読めず、「送る」なら保存できない。
// held を答えるまで、held と同じメソッドの次の 1 回の答えを止める（保存は先に済ませる）
export async function answerRead(page: Page) {
  const store = {
    saved: [] as string[],
    sent: [] as string[],
    failing: "" as "" | "読む" | "送る",
    held: undefined as Held | undefined,
  };
  async function wait(method: string) {
    const held = store.held;
    if (held?.method === method) {
      store.held = undefined;
      await held.promise;
    }
  }
  await page.route("/api/projects/shop-api/tour/read", async (route) => {
    const failing = store.failing;
    if (route.request().method() === "GET") {
      const saved = [...store.saved];
      await wait("GET");
      await (failing === "読む" ? route.fulfill({ status: serverError }) : route.fulfill({ json: { files: saved } }));
      return;
    }
    const { file }: ReadFileRequest = route.request().postDataJSON();
    store.sent.push(file);
    if (failing !== "送る" && !store.saved.includes(file)) {
      store.saved.push(file);
    }
    await wait("PUT");
    await route.fulfill({ status: failing === "送る" ? serverError : noContent });
  });
  return store;
}

type Held = { method: "GET" | "PUT"; promise: Promise<void>; answer: () => void };

export function hold(method: Held["method"]): Held {
  let release: (() => void) | undefined;
  const promise = new Promise<void>((resolve) => {
    release = resolve;
  });
  return { method, promise, answer: () => release?.() };
}

export async function open(
  page: Page,
  found: TourResponse | number = sampleTour,
  more = "",
  codeAnswer: CodeAnswer = (file) => ({ status: ok, json: sampleCode(file) }),
) {
  await answer(page);
  await answerPackages(page);
  const read = await answerRead(page);
  const asked: string[] = [];
  await page.route("/api/projects/shop-api/tour", async (route) => {
    asked.push(route.request().url());
    await (typeof found === "number" ? route.fulfill({ status: found }) : route.fulfill({ json: found }));
  });
  const opened = await answerCode(page, codeAnswer);
  await page.goto(`${hash}${more}`);
  return { asked, opened, read };
}

export function list(page: Page) {
  return page.getByRole("region", { name: "shop-api を読む順番" });
}

export function row(page: Page, path: string) {
  return list(page)
    .getByRole("listitem")
    .filter({ has: page.getByText(path, { exact: true }) })
    .getByRole("button");
}

export function count(page: Page) {
  return list(page).getByText(/ファイル · 読んだ/u);
}
