import { expect, test } from "@playwright/test";

import type { FileItem } from "../src/api-types";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

// NFR-01。1 つのフォルダに 5000 ファイル、ほかに 100 フォルダ × 10 ファイル
const bigFolder = 5000;
const smallFolders = 100;
const perSmallFolder = 10;
const scrollFrames = 150;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 60;
// 60Hz の 1 フレームは約 17ms。並んで動くほかのテストに押されても落ちないよう、6 フレーム分まで許す。
// すべての行を描くと、フォルダを開くときに 200ms ほどのタスクになった
const maxFrameGap = 100;
const maxTask = 100;

// ファイルの名前の順と、数の順をそろえる
const digits = 4;

function pad(n: number) {
  return String(n).padStart(digits, "0");
}

function largeFiles(): FileItem[] {
  const big = Array.from({ length: bigFolder }, (_, i) => `internal/big/f${pad(i)}.go`);
  const small = Array.from({ length: smallFolders * perSmallFolder }, (_, i) => {
    const folder = pad(Math.floor(i / perSmallFolder));
    return `pkg/p${folder}/f${pad(i % perSmallFolder)}.go`;
  });
  return [...big, ...small].toSorted().map((path) => ({ path, test: false, functions: 1 }));
}

test("NFR-01。6000 ファイルの木を端までスクロールしても、行は見える分だけを描き、フレームが止まらない", async ({
  page,
}, testInfo) => {
  // 長いタスク（50ms を超えるもの）を、開いたときから記録する
  await page.addInitScript(() => {
    const tasks: Array<[number, number]> = [];
    Object.assign(globalThis, { longTasks: tasks });
    new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        tasks.push([entry.startTime, entry.duration]);
      }
    }).observe({ type: "longtask" });
  });
  await answer(page);
  await answerPackages(page);
  const files = largeFiles();
  await page.route("/api/projects/*/files", (route) => route.fulfill({ json: { files } }));
  await page.goto("/#/graph?project=shop-api");
  const tree = page.getByRole("tree", { name: "フォルダとファイル" });

  // internal は big だけを持つので 1 行にまとめ、pkg はフォルダだけを持つので、開いて出す
  await expect(tree.getByRole("treeitem", { name: /^p0000 /u })).toBeVisible();
  const beforeOpen = await page.evaluate(() => performance.now());
  await tree.getByRole("treeitem", { name: /^internal\/big /u }).click();
  await expect(tree.getByRole("treeitem", { name: /^f0000\.go /u })).toBeVisible();
  const openTasks = await page.evaluate(
    (since) =>
      (globalThis as unknown as { longTasks: Array<[number, number]> }).longTasks
        .filter(([start]) => start >= since)
        .map(([, duration]) => duration),
    beforeOpen,
  );

  // 毎フレーム、全体の 1/150 ずつ下へ送り、フレームの間隔、長いタスク、描いた行の数を記録する
  const measured = await tree.evaluate(async (element, frames) => {
    const longTasks: number[] = [];
    const observer = new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        longTasks.push(entry.duration);
      }
    });
    observer.observe({ type: "longtask" });
    const step = (element.scrollHeight - element.clientHeight) / frames;
    const gaps: number[] = [];
    let rendered = 0;
    let previous = await new Promise<number>((resolve) => {
      requestAnimationFrame(resolve);
    });
    for (let i = 0; i < frames; i += 1) {
      element.scrollBy({ top: step });
      // oxlint-disable-next-line no-await-in-loop -- フレームを 1 つずつ待って測る
      const now = await new Promise<number>((resolve) => {
        requestAnimationFrame(resolve);
      });
      gaps.push(now - previous);
      previous = now;
      rendered = Math.max(rendered, element.querySelectorAll('[role="treeitem"]').length);
    }
    observer.disconnect();
    return {
      maxGap: Math.max(...gaps),
      meanGap: gaps.reduce((sum, gap) => sum + gap, 0) / gaps.length,
      longTasks,
      rendered,
      rows: element.scrollHeight,
    };
  }, scrollFrames);
  testInfo.annotations.push({ type: "scroll", description: JSON.stringify({ openTasks, ...measured }) });

  expect(measured.rendered).toBeLessThanOrEqual(maxRendered);
  expect([...openTasks, ...measured.longTasks].filter((duration) => duration >= maxTask)).toStrictEqual([]);
  expect(measured.maxGap).toBeLessThan(maxFrameGap);
  await expect(tree.getByRole("treeitem", { name: /^p0099 /u })).toBeVisible();
});

test("NAV-07。ホイールで離れても、もう一度 End を押すと、末尾の行へスクロールする", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const files = largeFiles();
  await page.route("/api/projects/*/files", (route) => route.fulfill({ json: { files } }));
  await page.goto("/#/graph?project=shop-api");
  const tree = page.getByRole("tree", { name: "フォルダとファイル" });
  await tree.getByRole("treeitem", { name: /^internal\/big /u }).click();
  await tree.focus();
  const last = tree.getByRole("treeitem", { name: /^p0099 /u });

  await page.keyboard.press("End");
  await expect(last).toBeInViewport();
  await tree.evaluate((element) => {
    element.scrollTo({ top: 0 });
  });
  await expect(last).not.toBeInViewport();
  await page.keyboard.press("End");
  await expect(last).toBeInViewport();
});
