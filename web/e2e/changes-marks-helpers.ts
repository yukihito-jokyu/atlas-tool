// 確認した印（#91、#236）の e2e で使う、場所と、止めたり失敗させたりする印の API
import type { Page, Request } from "@playwright/test";

import type { MarkRequest } from "../src/api-types";
import { changePlaces, keepMark, marksOf, sampleChanges } from "./changes-server";

export const calcTotal = "shop-api/internal/order.CalcTotal";
export const quote = "shop-api/internal/order.Quote";
export const noContent = 204;
export const serverError = 500;
export function check(page: Page, name: string) {
  return changePlaces(page).getByRole("checkbox", { name: `${name} を確認した`, exact: true });
}

export function progress(page: Page) {
  return changePlaces(page).locator(".place-count");
}

export function digestOf(fullName: string) {
  return sampleChanges.places?.find((place) => place.fullName === fullName)?.digest ?? "";
}

// 印の API。held が真の要求は、release を呼ぶまで答えない。止めた PUT は、failing なら 500 を返す
export async function holdMarks(page: Page, held: (method: string, name: string) => boolean, failing = false) {
  const saved = new Map<string, Map<string, string>>();
  const sent: string[] = [];
  let release: (() => void) | undefined;
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("/api/projects/*/marks*", async (route) => {
    const request = route.request();
    const branch = new URL(request.url()).searchParams.get("branch") ?? "";
    const marked = saved.get(branch) ?? new Map<string, string>();
    saved.set(branch, marked);
    if (request.method() === "GET") {
      await (held("GET", "") && released);
      await route.fulfill({ json: { functions: marksOf(marked) } });
      return;
    }
    const mark: MarkRequest = request.postDataJSON();
    const isHeld = held("PUT", mark.function);
    await (isHeld && released);
    sent.push(`${mark.function} ${mark.checked ? "付ける" : "外す"}`);
    if (isHeld && failing) {
      await route.fulfill({ status: serverError });
      return;
    }
    keepMark(marked, mark);
    await route.fulfill({ status: noContent });
  });
  return { saved, sent, release: () => release?.() };
}

export function isPut(name: string, checked: boolean) {
  return (request: Request) =>
    request.method() === "PUT" &&
    JSON.stringify(request.postDataJSON()) === JSON.stringify({ function: name, checked, digest: digestOf(name) });
}

// 1 秒のうちに送れば真。前の PUT が終わるまで送らないときは、待ちきって偽を返す
export async function isSentWithin(page: Page, predicate: (request: Request) => boolean) {
  try {
    await page.waitForRequest(predicate, { timeout: 1000 });
  } catch {
    return false;
  }
  return true;
}
