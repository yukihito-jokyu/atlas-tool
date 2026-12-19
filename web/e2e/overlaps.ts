import type { Page } from "@playwright/test";

// 端数の丸めで、隣り合う箱が触れるだけの分は数えない
const touch = 0.5;
// 箱の中の文字が、枠に触れずに読める余白
const inset = 3;
const boxSelector = ":is(.map-box, .map-test, .map-fold)";
// 一覧の行（MAP-10）も同じ部品で名前を省くので除く
const inBoxSelector =
  ":is(.map-parent, .map-last, .map-file, .map-fold b, .map-size:not(:has(.map-name))):not(.place-list *)";
const aroundSelector = ":is(.map-mark, .map-hint, .map-back)";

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
async function rectsOf(page: Page, selectors: string[]) {
  return await page.evaluate(async ([box = "", ...rest]) => {
    await document.fonts.ready;
    const boxes = [...document.querySelectorAll(`.connections-view ${box}`)];
    return [box, ...rest].map((selector) =>
      [...document.querySelectorAll(`.connections-view ${selector}`)]
        .filter((element) => element.getClientRects().length > 0)
        .map((element): Rect => {
          const { left, right, top, bottom } = element.getBoundingClientRect();
          const inBox = element.closest(box);
          const owner = inBox === null ? -1 : boxes.indexOf(inBox);
          return { name: `${element.className} ${element.textContent}`, owner, left, right, top, bottom };
        }),
    );
  }, selectors);
}

// 図の箱と文字の矩形を、すべての組で比べて、重なった組と、箱からはみ出した文字を返す
export async function overlapsIn(page: Page) {
  const [boxes = [], texts = [], around = []] = await rectsOf(page, [boxSelector, inBoxSelector, aroundSelector]);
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
