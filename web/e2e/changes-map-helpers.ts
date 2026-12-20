// 「変更の確認」の図（#89）の、箱と線
import type { Page } from "@playwright/test";

import type { ChangePlace, ChangesResponse } from "../src/api-types";
import { changePlaces, changesHash, changesOf, madePlace, openChanges } from "./changes-server";

export function viewButton(page: Page, name: "一覧" | "図") {
  return changePlaces(page).getByRole("button", { name, exact: true });
}

export async function openMap(page: Page, data?: ChangesResponse, more = "") {
  const asked = await openChanges(page, data);
  await page.goto(`${changesHash}&view=map${more}`);
  return asked;
}

// 影響する関数の箱
export function placeBox(page: Page, name: string) {
  return changePlaces(page).getByRole("link", {
    name: new RegExp(` ${name.replaceAll(".", String.raw`\.`)} テスト`, "u"),
  });
}

export function placeBoxes(page: Page) {
  return page.locator("a.changes-box");
}

export function changedBoxes(page: Page) {
  return page.locator("div.changes-box");
}

export function moreButton(page: Page, column: string) {
  return page.getByRole("button", { name: new RegExp(`^${column} ほか `, "u") });
}

// 見えている、箱の名前、列の見出し、「呼ぶ側 > 呼ばれる側 種類」の線を、1 度に読む
export async function drawnMap(page: Page) {
  return await page.locator(".changes-map").evaluate((map) => {
    const nameOf = (id = "") => map.querySelector(`[data-path="${CSS.escape(id)}"] .map-name`)?.textContent ?? "ほか";
    const boxes = [...map.querySelectorAll<HTMLElement>("[data-path]")];
    const headings = [...map.querySelectorAll(".changes-heading")];
    const left = new Map(
      [...boxes, ...headings].map((element: Element): [Element, number] => [
        element,
        Math.round(element.getBoundingClientRect().left),
      ]),
    );
    return {
      columns: headings
        .toSorted((a, b) => (left.get(a) ?? 0) - (left.get(b) ?? 0))
        .map((heading) => ({
          heading: heading.textContent,
          names: boxes.filter((box) => left.get(box) === left.get(heading)).map((box) => nameOf(box.dataset.path)),
        })),
      lines: [...map.querySelectorAll<SVGElement>(".map-line")]
        .map(({ dataset, classList }) => `${nameOf(dataset.from)} > ${nameOf(dataset.to)} ${classList[1]}`)
        .toSorted(),
    };
  });
}

const secondStep = 2;
const digits = 2;
const firstColumn = 12;
const secondColumn = 30;

// 1 段に 12、2 段に 30 の関数。2 段の i 番目は、1 段の i を 12 で割った余りの番目を呼ぶ
export const widePlaces: ChangePlace[] = [
  ...Array.from({ length: firstColumn }, (_, i) => madePlace(`near${String(i).padStart(digits, "0")}`)),
  ...Array.from({ length: secondColumn }, (_, i) =>
    madePlace(`far${String(i).padStart(digits, "0")}`, { depth: secondStep, callees: [i % firstColumn] }),
  ),
];
export const wideChanges = changesOf(widePlaces);
