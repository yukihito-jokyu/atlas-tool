import { expect, test } from "@playwright/test";

import { answerCode, tokensOf } from "./code-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

// NFR-01。1 万行のファイル。字句の多い行と、横に長い行を混ぜる
const lineCount = 10_000;
const scrollFrames = 150;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 80;
// 60Hz の 1 フレームは約 17ms。並んで動くほかのテストに押されても落ちないよう、6 フレーム分まで許す
const maxFrameGap = 100;
const maxTask = 100;
const longLineEvery = 97;
const longLineRepeat = 40;
const emojiLine = 5000;
const emojiRepeat = 400;
const lineHeight = 22;

const block = [
  "// PlaceOrder は注文を検証し、保存して決済する。",
  "func (s *Service) PlaceOrder(ctx context.Context, in Input) (*model.Order, error) {",
  '\tif err := Validate(in); err != nil { return nil, fmt.Errorf("validate: %w", err) }',
  '\tlog.Printf("order %s total %d", o.ID, o.Total) // 記録',
  "\treturn o, nil",
  "}",
];

function largeCode() {
  const lines = Array.from({ length: lineCount }, (_, i) => {
    if (i % longLineEvery === 0) {
      return tokensOf(`\tx := "${"長い行→…".repeat(longLineRepeat)}" + y // ${"横".repeat(longLineRepeat)}`);
    }
    return tokensOf(block[i % block.length] ?? "");
  });
  return { lines, functions: [{ fullName: "m.F", startLine: 2, endLine: lineCount }], types: 0, changed: false };
}

test("NFR-01。1 万行のコードを端までスクロールしても、行は見える分だけを描き、フレームが止まらない", async ({
  page,
}, testInfo) => {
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
  const body = largeCode();
  await answerCode(page, () => ({ status: 200, json: body }));
  await page.goto("/#/graph?project=shop-api&unit=file&file=big.go&function=m.F");
  const code = page.getByRole("region", { name: "コード" });
  const scroller = code.locator(".code-body");
  await expect(code.locator('[data-line="1"]')).toBeVisible();

  const measured = await scroller.evaluate(async (element, frames) => {
    const longTasks: number[] = [];
    const observer = new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        longTasks.push(entry.duration);
      }
    });
    observer.observe({ type: "longtask" });
    element.scrollTo({ top: 0 });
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
      rendered = Math.max(rendered, element.querySelectorAll("[data-line]").length);
    }
    observer.disconnect();
    // scrollBy の端数は切り捨てられ、送った量が少し足りなくなるので、最後は端へ送る
    element.scrollTo({ top: element.scrollHeight });
    return {
      maxGap: Math.max(...gaps),
      meanGap: gaps.reduce((sum, gap) => sum + gap, 0) / gaps.length,
      longTasks,
      rendered,
      height: element.scrollHeight,
    };
  }, scrollFrames);
  const openTasks = await page.evaluate(() =>
    (globalThis as unknown as { longTasks: Array<[number, number]> }).longTasks.map(([, duration]) => duration),
  );
  testInfo.annotations.push({ type: "scroll", description: JSON.stringify({ openTasks, ...measured }) });

  expect(measured.rendered).toBeLessThanOrEqual(maxRendered);
  expect(measured.longTasks.filter((duration) => duration >= maxTask)).toStrictEqual([]);
  expect(measured.maxGap).toBeLessThan(maxFrameGap);
  await expect(code.locator(`[data-line="${lineCount}"]`)).toBeInViewport();
});

test("横に長い行でも、選んだ関数の行の色は、横に送った先まで付く", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const body = largeCode();
  await answerCode(page, () => ({ status: 200, json: body }));
  await page.goto("/#/graph?project=shop-api&unit=file&file=big.go&function=m.F");
  const code = page.getByRole("region", { name: "コード" });
  const scroller = code.locator(".code-body");
  await expect(code.locator('[data-line="1"]')).toBeVisible();

  // 1 行目が横に長い行。文字の右端が、色を付ける行の右端を越えない
  const widths = await scroller.evaluate((element) => {
    const row = element.querySelector<HTMLElement>('[data-line="1"]');
    const text = row?.querySelector(".code-text");
    const range = document.createRange();
    if (text) {
      range.selectNodeContents(text);
    }
    return {
      scroll: element.scrollWidth,
      client: element.clientWidth,
      row: row?.getBoundingClientRect().right ?? 0,
      text: range.getBoundingClientRect().right,
    };
  });

  expect(widths.scroll).toBeGreaterThan(widths.client);
  expect(widths.text).toBeLessThanOrEqual(widths.row);
});

test("描いていない行が最も長く、等幅でない文字を含んでも、選んだ関数の行の色はその行の端まで付く", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  const body = largeCode();
  // 絵文字は、半角の倍ほどの幅で描かれる
  body.lines[emojiLine - 1] = tokensOf(`\tx := "${"✅".repeat(emojiRepeat)}"`);
  await answerCode(page, () => ({ status: 200, json: body }));
  await page.goto("/#/graph?project=shop-api&unit=file&file=big.go&function=m.F");
  const code = page.getByRole("region", { name: "コード" });
  await expect(code.locator('[data-line="1"]')).toBeVisible();

  const scroller = code.locator(".code-body");
  await scroller.evaluate((element, { n, height }) => element.scrollTo({ top: (n - 1) * height }), {
    n: emojiLine,
    height: lineHeight,
  });
  const row = code.locator(`[data-line="${emojiLine}"]`);
  await expect(row).toBeAttached();
  const widths = await row.evaluate((element) => {
    const range = document.createRange();
    range.selectNodeContents(element.querySelector(".code-text") ?? element);
    return { row: element.getBoundingClientRect().right, text: range.getBoundingClientRect().right };
  });

  expect(widths.text).toBeLessThanOrEqual(widths.row);
});

// 上限 4MiB に近い、Go の cmd/compile/internal/ssa/opGen.go（約 3.8MiB、11 万 7 千行）に似た形
const nearLimitLines = 117_000;
const maxOpenTask = 200;
const opGen = [
  "\t{",
  '\t\tname:         "ADDSS",',
  "\t\targLen:       2,",
  "\t\tresultInArg0: true,",
  "\t\tasm:          x86.AADDSS,",
  "\t\treg: regInfo{",
  "\t\t\tinputs: []inputInfo{",
  "\t\t\t\t{0, 2147418112}, // X0 X1 X2 X3 X4 X5 X6 X7 X8 X9 X10 X11 X12 X13 X14",
  "\t\t\t},",
  "\t\t},",
  "\t},",
];

test("NFR-01。上限に近い大きさのファイルを開いても、画面を長く止めない", async ({ page }) => {
  await page.addInitScript(() => {
    const tasks: number[] = [];
    Object.assign(globalThis, { longTasks: tasks });
    new PerformanceObserver((list) => {
      for (const entry of list.getEntries()) {
        tasks.push(entry.duration);
      }
    }).observe({ type: "longtask" });
  });
  await answer(page);
  await answerPackages(page);
  const lines = Array.from({ length: nearLimitLines }, (_, i) => tokensOf(opGen[i % opGen.length] ?? ""));
  const body = {
    lines,
    functions: [{ fullName: "m.F", startLine: 2, endLine: nearLimitLines }],
    types: 0,
    changed: false,
  };
  await answerCode(page, () => ({ status: 200, json: body }));
  await page.goto("/#/graph?project=shop-api&unit=file&file=big.go&function=m.F");
  const code = page.getByRole("region", { name: "コード" });
  await expect(code.locator('[data-line="1"]')).toBeVisible();
  const tasks = await page.evaluate(() => (globalThis as unknown as { longTasks: number[] }).longTasks);

  expect(tasks.filter((duration) => duration >= maxOpenTask)).toStrictEqual([]);
});
