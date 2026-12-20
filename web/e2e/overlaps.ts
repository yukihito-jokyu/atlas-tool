import type { Page } from "@playwright/test";

// 端数の丸めで、隣り合う箱が触れるだけの分は数えない
const touch = 0.5;
// 箱の中の文字が、枠に触れずに読める余白
const inset = 3;
const boxSelector = ":is(.map-box, .map-test, .map-fold)";
// 一覧の行（MAP-10）も同じ部品で名前を省くので除く
const inBoxSelector =
  ":is(.map-parent, .map-last, .map-file, .map-fold b, .map-size:not(:has(.map-name))):not(.place-row *)";
const aroundSelector = ":is(.map-mark, .map-hint, .map-back, .changes-heading)";

type Rect = { name: string; owner: number; left: number; right: number; top: number; bottom: number };

function apart(a: Rect, b: Rect) {
  return (
    a.right <= b.left + touch || b.right <= a.left + touch || a.bottom <= b.top + touch || b.bottom <= a.top + touch
  );
}

function sticksOut(text: Rect, box: Rect) {
  return (
    text.left < box.left + inset ||
    text.right > box.right - inset ||
    text.top < box.top + inset ||
    text.bottom > box.bottom - inset
  );
}

// 分けて測ると、間に字が届いて画面がずれたときに、ずれた分が重なりに見えるので、字を待ち、1 度に測る
async function rectsOf(page: Page, root: string, selectors: string[]) {
  return await page.evaluate(
    async ([view = "", box = "", ...rest]) => {
      await document.fonts.ready;
      const boxes = [...document.querySelectorAll(`${view} ${box}`)];
      return [box, ...rest].map((selector) =>
        [...document.querySelectorAll(`${view} ${selector}`)]
          .filter((element) => element.getClientRects().length > 0)
          .map((element): Rect => {
            const { left, right, top, bottom } = element.getBoundingClientRect();
            const inBox = element.closest(box);
            const owner = inBox === null ? -1 : boxes.indexOf(inBox);
            return { name: `${element.className} ${element.textContent}`, owner, left, right, top, bottom };
          }),
      );
    },
    [root, ...selectors],
  );
}

// 図の箱と文字の矩形を、すべての組で比べて、重なった組と、箱からはみ出した文字を返す
export async function overlapsIn(page: Page, root = ".connections-view") {
  const [boxes = [], texts = [], around = []] = await rectsOf(page, root, [boxSelector, inBoxSelector, aroundSelector]);
  const all = [...boxes, ...texts, ...around];
  const problems = texts.filter((text) => sticksOut(text, boxes[text.owner] ?? text)).map((text) => text.name);
  for (const [i, a] of all.entries()) {
    for (const [j, b] of all.slice(i + 1).entries()) {
      const textInItsBox = i === b.owner && i + 1 + j < boxes.length + texts.length;
      if (!textInItsBox && !apart(a, b)) {
        problems.push(`${a.name} / ${b.name}`);
      }
    }
  }
  return { compared: all.length, problems };
}

// root の中の文字の矩形を、すべての組で比べて、重なった組と、root か画面からはみ出した文字を返す。
// 欄の外へ送った文字と、省いた文字は、見えている分だけを測る
export async function textProblemsIn(page: Page, root: string) {
  const { outer, texts } = await page.evaluate(async (selector) => {
    await document.fonts.ready;
    const holder = document.querySelector(selector) ?? document.body;
    const { left, right } = holder.getBoundingClientRect();
    const walker = document.createTreeWalker(holder, NodeFilter.SHOW_TEXT);
    const found: Rect[] = [];
    let owner = 0;
    while (walker.nextNode()) {
      owner += 1;
      const range = document.createRange();
      range.selectNodeContents(walker.currentNode);
      const clips = [];
      for (let box = walker.currentNode.parentElement; box !== null; box = box.parentElement) {
        if (getComputedStyle(box).overflowX !== "visible") {
          clips.push(box.getBoundingClientRect());
        }
      }
      // 折り返した文字は、行ごとに測る
      for (const line of range.getClientRects()) {
        const seen = {
          name: walker.currentNode.textContent ?? "",
          owner,
          left: Math.max(line.left, ...clips.map((clip) => clip.left)),
          right: Math.min(line.right, ...clips.map((clip) => clip.right)),
          top: Math.max(line.top, ...clips.map((clip) => clip.top)),
          bottom: Math.min(line.bottom, ...clips.map((clip) => clip.bottom)),
        };
        // 支援技術にだけ伝える文字は、1px の箱に切り取ってある
        if (seen.right - seen.left > 1 && seen.bottom - seen.top > 1) {
          found.push(seen);
        }
      }
    }
    return { outer: { left, right: Math.min(right, document.documentElement.clientWidth) }, texts: found };
  }, root);
  const problems = texts
    .filter(({ left, right }) => left < outer.left - touch || right > outer.right + touch)
    .map(({ name }) => name);
  for (const [i, a] of texts.entries()) {
    for (const b of texts.slice(i + 1)) {
      // 省いた文字は、ブラウザが見える分と省いた分に分けて、同じ所に返す
      if (a.owner !== b.owner && !apart(a, b)) {
        problems.push(`${a.name} / ${b.name}`);
      }
    }
  }
  return { compared: texts.length, problems };
}
