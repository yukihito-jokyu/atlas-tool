import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { drawnLines, expectSelectedInView, fileBox, hashParams, openFile, rectOf } from "./file-map-helpers";
import { coreFile, largeFileMap, userFile } from "./large-server";
import { overlapsIn } from "./overlaps";

const direct = "使っている側 1 段目";
const fewUsers = 17;
const tests = 2;
const users = 300;
const shown = 4;
const step = 20;
const near = 1;
const secondStep = 2;
const thirdStep = 3;

function user(path: string, depth: number, links: string[]) {
  return { path, test: false, depth, links };
}

async function openCore(page: Page, count: number, params = {}) {
  await openFile(page, coreFile, params);
  await page.route("/api/projects/*/file-map*", (route) =>
    route.fulfill({ json: largeFileMap(count, new URL(route.request().url()).searchParams.get("file") ?? "") }),
  );
  await page.reload();
}

function more(page: Page) {
  return page.getByRole("button", { name: new RegExp(`^${direct} ほか `, "u") });
}

function less(page: Page) {
  return page.getByRole("button", { name: new RegExp(`^${direct} たたむ`, "u") });
}

function files(page: Page) {
  return page.locator(".map-card [data-path]");
}

test("MAP-06。ファイルの単位でも「ほか 15」を押すと開き、たたむと戻る。初めにテスト以外を出す", async ({ page }) => {
  await openCore(page, fewUsers);
  await expect(more(page)).toHaveAccessibleName(`${direct} ほか 15 押すと開く うちテスト 2`);
  await expect(files(page)).toHaveCount(shown + 1);
  await expect(page.locator(".map-card [data-path][data-test]")).toHaveCount(0);
  await more(page).scrollIntoViewIfNeeded();
  const before = await rectOf(more(page));

  await more(page).click();

  await expect(files(page)).toHaveCount(fewUsers + tests + 1);
  await expect(fileBox(page, userFile(shown))).toBeFocused();
  expect(Math.abs((await rectOf(fileBox(page, userFile(shown)))).y - before.y)).toBeLessThanOrEqual(near);
  await expectSelectedInView(page, coreFile);

  await less(page).focus();
  await page.keyboard.press("Space");
  await expect(files(page)).toHaveCount(shown + 1);
  await expect(more(page)).toBeFocused();
});

test("NFR-01。300 のファイルが使うときは 20 ずつ開き、選び直すとたたみ、「戻る」で開いた形に戻る。箱も文字も重ならない", async ({
  page,
}) => {
  await openCore(page, users);
  await more(page).click();
  await more(page).click();
  const opened = shown + step + step + 1;
  await expect(files(page)).toHaveCount(opened);
  expect((await overlapsIn(page)).problems).toStrictEqual([]);
  expect(hashParams(page).open).toBe("left1-40");

  const far = userFile(shown + step);
  await fileBox(page, far).click();
  await expect(fileBox(page, far)).toHaveAttribute("aria-pressed", "true");
  await expect(fileBox(page, far)).toBeFocused();
  await expect(fileBox(page, far)).toBeInViewport();
  expect(hashParams(page).open).toBeUndefined();

  await page.goBack();
  await expect(files(page)).toHaveCount(opened);
});

test("開いた分へ向かう線が箱の上に増えても、開いた箱は、押した「ほか」の所に出る", async ({ page }) => {
  await openCore(page, 1);
  const direct1 = Array.from({ length: 10 }, (_, i) => `d${i}.go`);
  await page.route("/api/projects/*/file-map*", (route) =>
    route.fulfill({
      json: {
        selected: coreFile,
        selectedTest: false,
        used: [],
        users: [
          ...direct1.map((path) => user(path, 1, [coreFile])),
          user("m.go", secondStep, ["d0.go"]),
          ...direct1.slice(shown).map((to, i) => user(`f${i}.go`, thirdStep, ["m.go", to])),
        ],
      },
    }),
  );
  await page.reload();
  await more(page).scrollIntoViewIfNeeded();
  const top = (await rectOf(fileBox(page, "d0.go"))).y - (await rectOf(page.locator(".map-canvas"))).y;
  const before = await rectOf(more(page));

  await more(page).click();

  await expect(fileBox(page, "d4.go")).toBeFocused();
  expect((await rectOf(fileBox(page, "d0.go"))).y - (await rectOf(page.locator(".map-canvas"))).y).toBeGreaterThan(top);
  expect(Math.abs((await rectOf(fileBox(page, "d4.go"))).y - before.y)).toBeLessThanOrEqual(near);
});

test("単位を切り替えると、開いた列を持ち越さない", async ({ page }) => {
  await openCore(page, users, { open: "left1-20" });
  await expect(files(page)).toHaveCount(shown + step + 1);

  await page.getByRole("button", { name: "ディレクトリ", exact: true }).click();
  expect(hashParams(page).open).toBeUndefined();
});

test("MAP-06。同じ段どうしの線と、戻る線も描く", async ({ page }) => {
  await openFile(page, "a.go");
  await page.route("/api/projects/*/file-map*", (route) =>
    route.fulfill({
      json: {
        selected: "a.go",
        selectedTest: false,
        users: [
          user("b.go", near, ["a.go", "d.go"]),
          user("c.go", near, ["a.go", "b.go"]),
          user("d.go", secondStep, ["b.go"]),
        ],
        used: [],
      },
    }),
  );
  await page.reload();

  await expect(files(page)).toHaveCount(shown);
  expect(await drawnLines(page)).toStrictEqual(
    ["b.go > a.go", "b.go > d.go", "c.go > a.go", "c.go > b.go", "d.go > b.go"].map(
      (line) => `${line} map-line-impact`,
    ),
  );
});
