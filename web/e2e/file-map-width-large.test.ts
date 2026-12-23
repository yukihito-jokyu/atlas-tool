import { expect, test } from "@playwright/test";

import { answerCode, serviceCode, tokensOf } from "./code-server";
import { code, fileHash, rectOf, servicePath } from "./file-map-helpers";
import { answerPackages, sampleFileMap } from "./packages-server";
import { answer } from "./switch-server";

// NFR-01。1 万行のファイル。横に長い行を混ぜる
const lineCount = 10_000;
const longLineEvery = 97;
const longLineRepeat = 400;
const moves = 60;
const step = 5;
const half = 2;
// 描く行は、見えている行と前後の数行だけにする
const maxRendered = 80;

function largeCode() {
  const lines = Array.from({ length: lineCount }, (_, i) =>
    tokensOf(i % longLineEvery === 0 ? `\tx := "${"長い行".repeat(longLineRepeat)}" + y` : "\treturn o, nil // 記録"),
  );
  return { lines, functions: [], types: 0, changed: false, definitions: [], uses: [] };
}

for (const { name, body } of [
  { name: "service.go", body: serviceCode() },
  { name: "1 万行のコード", body: largeCode() },
]) {
  test(`NFR-01。${name}で境目を動かし続けても、コードの行も図の箱も描き直さない`, async ({ page }, testInfo) => {
    await page.setViewportSize({ width: 1440, height: 900 });
    await answer(page);
    await answerPackages(page);
    await page.route("/api/projects/*/file-map*", (route) => route.fulfill({ json: sampleFileMap(servicePath) }));
    await answerCode(page, () => ({ status: 200, json: body }));
    await page.goto(fileHash(servicePath));
    await expect(code(page).locator('[data-line="1"]')).toBeVisible();
    await expect(page.locator(".map-card")).toBeVisible();
    const before = (await rectOf(code(page))).width;
    const { x, y, width } = await rectOf(page.getByRole("separator"));
    const from = { x: x + width / half, y: y + width };
    await page.mouse.move(from.x, from.y);
    await page.mouse.down();

    await page.evaluate(() => {
      const seen = { gaps: [] as number[], longTasks: [] as number[], changed: 0, rendered: 0, saved: 0 };
      Object.assign(globalThis, { seen });
      new PerformanceObserver((list) => {
        seen.longTasks.push(...list.getEntries().map(({ duration }) => duration));
      }).observe({ type: "longtask" });
      const observer = new MutationObserver((records) => {
        seen.changed += records.length;
      });
      for (const area of document.querySelectorAll(".code-view, .map-card")) {
        observer.observe(area, { subtree: true, childList: true, attributes: true });
      }
      let previous = performance.now();
      const frame = (now: number) => {
        seen.gaps.push(now - previous);
        previous = now;
        seen.rendered = Math.max(seen.rendered, document.querySelectorAll("[data-line]").length);
        seen.saved += localStorage.getItem("atlas-tool:graph:code-width") === null ? 0 : 1;
        requestAnimationFrame(frame);
      };
      requestAnimationFrame(frame);
    });
    await page.mouse.move(from.x + moves * step, from.y, { steps: moves });
    const seen = await page.evaluate(
      () =>
        (
          globalThis as unknown as {
            seen: { gaps: number[]; longTasks: number[]; changed: number; rendered: number; saved: number };
          }
        ).seen,
    );
    await page.mouse.up();
    testInfo.annotations.push({ type: "drag", description: JSON.stringify(seen) });

    expect((await rectOf(code(page))).width).toBe(before + moves * step);
    // 時間は機械の負荷で変わるので、ここでは、重くなる元の、描き直した数と描いた行の数で見る
    expect(seen.changed).toBe(0);
    expect(seen.rendered).toBeLessThanOrEqual(maxRendered);
    // 動かしている間は書き込まない
    expect(seen.saved).toBe(0);
  });
}
