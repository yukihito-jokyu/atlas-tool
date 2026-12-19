import type { Page } from "@playwright/test";

import type { FunctionMapResponse, MapFunction } from "../src/api-types";
import { answerCode, sampleCode } from "./code-server";
import { answerFunctionMap, functionOf } from "./function-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const ok = 200;

export function functionHash(more: Record<string, string> = {}) {
  return `/#/graph?${new URLSearchParams({ project: "shop-api", unit: "function", ...more }).toString()}`;
}

export function chosen(fullName: string) {
  const { file, line } = functionOf(fullName);
  return { file, function: fullName, line: String(line) };
}

export async function answerAll(page: Page) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, (file) => ({ status: ok, json: sampleCode(file) }));
}

// 後に足した route が先に当たるので、どの関数を選んでも data を返す
export async function openMade(page: Page, data: FunctionMapResponse, more: Record<string, string> = {}) {
  await answerAll(page);
  const asked = await answerFunctionMap(page, () => ({ json: data }));
  await page.goto(functionHash(more));
  return asked;
}

export function idOf({ file, fullName, line }: MapFunction) {
  return `${file} ${fullName} ${line}`;
}

export function functionBox(page: Page, fn: MapFunction) {
  return page.locator(`.map-card [data-path="${idOf(fn)}"]`);
}

export function counts(page: Page) {
  return page.getByRole("region", { name: "つながる関数の数" });
}

export function entries(page: Page) {
  return page.getByRole("region", { name: "届く入口" });
}

export function depthButton(page: Page) {
  return page.getByRole("button", { name: /^たどる深さ /u });
}

export function depthMenu(page: Page) {
  return page.getByRole("menu", { name: "たどる深さ" });
}

export async function chooseDepth(page: Page, label: string) {
  await depthButton(page).click();
  await depthMenu(page)
    .getByRole("menuitem", { name: new RegExp(`^${label}`, "u") })
    .click();
}

export function unitButton(page: Page, name: string) {
  return page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name, exact: true });
}
