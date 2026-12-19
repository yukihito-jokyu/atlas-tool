import { expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";

import { answerCode, serviceCode } from "./code-server";
import { answerPackages, sampleFileMap } from "./packages-server";
import { answer } from "./switch-server";

export const servicePath = "internal/order/service.go";
export const pricePath = "internal/order/price.go";
const ok = 200;

export function fileHash(file: string, more: Record<string, string> = {}) {
  return `/#/graph?${new URLSearchParams({ project: "shop-api", unit: "file", file, ...more }).toString()}`;
}

// 答えは、どのファイルにも service.go のコードを返す。コードの部品は code.test.ts で確かめる
export async function openFile(page: Page, file: string, more: Record<string, string> = {}) {
  await answer(page);
  await answerPackages(page);
  await answerCode(page, () => ({ status: ok, json: serviceCode() }));
  await page.goto(fileHash(file, more));
}

export function fileBox(page: Page, path: string) {
  return page.locator(`.map-card [data-path="${path}"]`);
}

export function fileLine(page: Page, from: string, to: string) {
  return page.locator(`.map-line[data-from="${from}"][data-to="${to}"]`);
}

export function impactSwitch(page: Page) {
  return page.getByRole("switch", { name: "影響範囲を色で示す" });
}

export function hashParams(page: Page) {
  return Object.fromEntries(new URLSearchParams(new URL(page.url()).hash.split("?")[1]));
}

function nameOf(path: string) {
  const cut = path.lastIndexOf("/");
  return `${path.slice(cut + 1)} ${path.slice(0, cut)}`;
}

// 選んだファイルと、expected.json の前後から、箱ごとに出す文字を決める。テストは、段に依らず「テスト」にする
export function expectedBoxes(file: string, colored = true) {
  const data = sampleFileMap(file);
  const markOf = (depth: number, test: boolean) => {
    if (test) {
      return "テスト";
    }
    if (!colored) {
      return "";
    }
    return depth === 1 ? "要確認" : "間接に影響";
  };
  return new Map([
    [file, `選択中 ${data.selectedTest ? "テスト " : ""}${nameOf(file)}`],
    ...(data.users ?? []).map(({ path, depth, test }): [string, string] => [
      path,
      `${markOf(depth, test)} ${nameOf(path)}`.trim(),
    ]),
    ...(data.used ?? []).map(({ path, test }): [string, string] => [path, `${test ? "テスト " : ""}${nameOf(path)}`]),
  ]);
}

// 線は、使っている側から 1 つ手前の段のファイルへと、選んだファイルから使われる側へ引く
export function expectedLines(file: string) {
  const data = sampleFileMap(file);
  return [
    ...(data.users ?? []).flatMap(({ path, links }) => (links ?? []).map((to) => `${path} > ${to}`)),
    ...(data.used ?? []).map(({ path }) => `${file} > ${path}`),
  ].toSorted();
}

export async function expectBoxes(page: Page, file: string, colored = true) {
  const boxes = expectedBoxes(file, colored);
  await expect(page.locator(".map-card [data-path]")).toHaveCount(boxes.size);
  await Promise.all(
    [...boxes].map(async ([path, name]) => await expect(fileBox(page, path)).toHaveAccessibleName(name)),
  );
}

export async function drawnLines(page: Page) {
  return (
    await page
      .locator(".map-line")
      .evaluateAll((paths) => paths.map((p) => `${p.dataset.from} > ${p.dataset.to} ${p.classList[1]}`))
  ).toSorted();
}

// 描いていない要素の位置は、テストの誤りなので投げる
export async function rectOf(locator: Locator) {
  const rect = await locator.boundingBox();
  if (rect === null) {
    throw new Error(`not drawn: ${locator.toString()}`);
  }
  return rect;
}

export function code(page: Page) {
  return page.getByRole("region", { name: "コード" });
}

export function tree(page: Page) {
  return page.getByRole("region", { name: "ファイルの一覧" });
}

export function button(page: Page, name: string) {
  return page.getByRole("button", { name, exact: true });
}

export async function expectSelectedInView(page: Page, path: string) {
  await expect
    .poll(async () => {
      const area = await rectOf(page.locator(".map-scroll"));
      const box = await rectOf(fileBox(page, path));
      return box.x >= area.x && box.x + box.width <= area.x + area.width;
    })
    .toBe(true);
}
