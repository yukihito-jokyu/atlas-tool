import type { Page } from "@playwright/test";

// 送った後の行が描かれるまで待つフレームの数
const settle = 2;

export function placeList(page: Page) {
  return page.getByRole("region", { name: /を直したら見る場所$/u });
}

export function placeRows(page: Page) {
  return placeList(page).getByRole("treeitem");
}

// 見出しの右の、件数
export function placeCount(page: Page) {
  return placeList(page).locator(".place-count");
}

// 描くのは見えている行だけなので、上から送りながら、すべての行を集める
export async function placesOf(page: Page) {
  await placeRows(page).first().waitFor();
  return await placeList(page)
    .getByRole("tree")
    .evaluate(async (tree, frames) => {
      const rows = new Map<number, { id: string; text: string }>();
      for (let top = 0; top < tree.scrollHeight; top += Math.max(1, tree.clientHeight)) {
        tree.scrollTo({ top });
        for (let frame = 0; frame < frames; frame += 1) {
          // oxlint-disable-next-line no-await-in-loop -- 送った後の行が描かれるのを待つ
          await new Promise((resolve) => {
            requestAnimationFrame(resolve);
          });
        }
        for (const row of tree.querySelectorAll<HTMLElement>('[role="treeitem"]')) {
          const text = [...row.children].map((part) => part.textContent).join(" ");
          rows.set(Number(row.dataset.index), { id: row.dataset.path ?? "", text });
        }
      }
      tree.scrollTo({ top: 0 });
      return [...rows].toSorted(([a], [b]) => a - b).map(([, row]) => row);
    }, settle);
}
