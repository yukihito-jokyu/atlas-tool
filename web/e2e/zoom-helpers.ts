import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

import { fileBox, openFile, servicePath } from "./file-map-helpers";
import { coreFile, largeFileMap } from "./large-server";

const half = 2;
// coreFile を使うファイルの数
const users = 300;
// すべて開く、URL の open
export const allOpen = "left1-400";

export function zoomText(page: Page) {
  return page.getByRole("status", { name: "図の倍率" });
}

export async function zoomOf(page: Page) {
  return Number((await zoomText(page).textContent())?.replace("%", ""));
}

type Rect = { left: number; right: number; top: number; bottom: number };

// 分けて測ると、間に字が届いて動くので、字を待ち、1 度に測る
export async function measure(page: Page) {
  return await page.evaluate(async () => {
    await document.fonts.ready;
    const rects = [".map-scroll", ".map-canvas", ".map-zoom", ".map-canvas [data-path]"].map((selector) =>
      [...document.querySelectorAll<HTMLElement>(selector)].map((element) => {
        const { left, right, top, bottom } = element.getBoundingClientRect();
        return { path: element.dataset.path ?? "", left, right, top, bottom };
      }),
    );
    const [[area] = [], [canvas] = [], [controls] = [], boxes = []] = rects;
    const scroll = document.querySelector(".map-scroll");
    if (area === undefined || canvas === undefined || controls === undefined || scroll === null) {
      throw new Error("not drawn");
    }
    return {
      boxes: Object.fromEntries(boxes.map((box) => [box.path, box])),
      canvas,
      controls,
      // 送りの棒を除いた、図の見える所
      area: {
        left: area.left,
        top: area.top,
        right: area.left + scroll.clientWidth,
        bottom: area.top + scroll.clientHeight,
      },
      window: {
        left: 0,
        top: 0,
        right: document.documentElement.clientWidth,
        bottom: document.documentElement.clientHeight,
      },
      scrollY: globalThis.scrollY,
    };
  });
}

export type Measured = Awaited<ReturnType<typeof measure>>;

export function boxIn(measured: Measured, path: string) {
  const box = measured.boxes[path];
  if (box === undefined) {
    throw new Error(`not drawn: ${path}`);
  }
  return box;
}

export function centerOf({ left, right, top, bottom }: Rect) {
  return { x: (left + right) / half, y: (top + bottom) / half };
}

export function isInside(inner: Rect, outer: Rect, slack = 1) {
  return (
    inner.left >= outer.left - slack &&
    inner.right <= outer.right + slack &&
    inner.top >= outer.top - slack &&
    inner.bottom <= outer.bottom + slack
  );
}

export function isApart(a: Rect, b: Rect) {
  return a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top;
}

export async function press(page: Page, name: string, times = 1) {
  for (let i = 0; i < times; i += 1) {
    // oxlint-disable-next-line no-await-in-loop
    await page.getByRole("button", { name, exact: true }).click();
  }
}

// 端まで拡大か縮小をする
export async function pressToEnd(page: Page, name: string) {
  const target = page.getByRole("button", { name, exact: true });
  // oxlint-disable-next-line no-await-in-loop
  while ((await target.getAttribute("aria-disabled")) === "false") {
    // oxlint-disable-next-line no-await-in-loop
    await target.click();
  }
}

export async function openService(page: Page) {
  await openFile(page, servicePath);
  await expect(fileBox(page, servicePath)).toBeVisible();
}

export async function openCoreFile(page: Page, params = {}) {
  await openFile(page, coreFile, params);
  await page.route("/api/projects/*/file-map*", (route) =>
    route.fulfill({ json: largeFileMap(users, new URL(route.request().url()).searchParams.get("file") ?? "") }),
  );
  await page.reload();
  await expect(fileBox(page, coreFile)).toBeVisible();
}
