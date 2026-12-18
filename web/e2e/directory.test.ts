import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import { serverError } from "./project-server";
import { answerPackages } from "./packages-server";
import { answer } from "./switch-server";

const order = "shop-api/internal/order";
const model = "shop-api/internal/model";
const conflict = 409;
const notFound = 404;
// 出口から共有する 24px の中ほど
const sharedPart = 12;

function box(page: Page, dir: string) {
  return page.getByRole("button", { name: new RegExp(`(^| )${dir} `, "u") });
}

function line(page: Page, from: string, to: string) {
  return page.locator(`.map-line[data-from="${from}"][data-to="${to}"]`);
}

async function open(page: Page, hash = "#/graph?project=shop-api") {
  await answer(page);
  const asked = await answerPackages(page);
  await page.goto(`/${hash}`);
  await expect(page.getByRole("heading", { name: "つながり", level: 1 })).toBeVisible();
  return asked;
}

// 選んだパッケージから、影響を受けるパッケージごとに、出す文字を決める
function marksOf(selected: string) {
  if (selected === "") {
    return new Map<string, string>();
  }
  const impacts = expected.packageImpacts.find((c) => c.from[0] === selected)?.impacts ?? [];
  return new Map([
    [selected, "選択中"],
    ...impacts.map(({ name, depth }): [string, string] => [name, depth === 1 ? "要確認" : "間接に影響"]),
  ]);
}

async function expectMarks(page: Page, selected: string) {
  const marks = marksOf(selected);
  await Promise.all(
    expected.packages.map(async (pkg) => {
      const mark = marks.get(pkg.path);
      const name = `${mark === undefined ? "" : `${mark} `}${pkg.dir} ${pkg.files}ファイル · 関数 ${pkg.functions}`;
      await expect(box(page, pkg.dir)).toHaveAccessibleName(name);
      await expect(box(page, pkg.dir)).toHaveAttribute("aria-pressed", String(pkg.path === selected));
    }),
  );
}

test("DIR-01。パッケージの図に、パッケージごとのファイルの数と関数の数と、import の線を出す", async ({ page }) => {
  await open(page);

  await expect(
    page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name: "ディレクトリ" }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator(".map-box")).toHaveCount(expected.packages.length);
  await expectMarks(page, "");
  const imports = expected.packages.flatMap((pkg) => pkg.imports.map((to) => [pkg.path, to] as const));
  await expect(page.locator(".map-line")).toHaveCount(imports.length);
  await Promise.all(
    imports.map(async ([from, to]) => await expect(line(page, from, to)).toHaveClass(/map-line-plain/u)),
  );
  await expect(page.getByText("パッケージを押すと、直したときに影響するパッケージに色が付きます。")).toBeVisible();
});

test("パッケージを押すと選び、影響する範囲の色と文字が変わり、URL に入る", async ({ page }) => {
  const asked = await open(page);
  const handler = box(page, "internal/handler");
  const before = await handler.evaluate((element) => getComputedStyle(element).backgroundColor);

  await box(page, "internal/order").click();

  await expectMarks(page, order);
  expect(new URL(page.url()).hash).toBe(`#/graph?project=shop-api&package=${encodeURIComponent(order)}`);
  expect(asked.at(-1)).toBe(order);
  expect(await handler.evaluate((element) => getComputedStyle(element).backgroundColor)).not.toBe(before);
  await expect(line(page, "shop-api/cmd/api", "shop-api/internal/handler")).toHaveClass(/map-line-impact/u);
  await expect(line(page, "shop-api/internal/handler", order)).toHaveClass(/map-line-impact/u);
  await expect(line(page, "shop-api/internal/handler", "shop-api/internal/auth")).toHaveClass(/map-line-plain/u);
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem")).toHaveText([
    "import している",
    "選択中",
    "直接に影響",
    "間接に影響",
  ]);
});

test("MAP-07。影響の線と通常の線が同じ区間を通るときは、影響の色が上に見える", async ({ page }) => {
  await open(page, `#/graph?project=shop-api&package=${encodeURIComponent(model)}`);
  const impact = line(page, order, model);
  await expect(impact).toHaveClass(/map-line-impact/u);
  await expect(line(page, order, "shop-api/internal/payment")).toHaveClass(/map-line-plain/u);

  // order の出口からの横の線分は、payment へ行く線と同じ所を通る
  const top = await impact.evaluate((path, length) => {
    if (!(path instanceof SVGPathElement)) {
      throw new TypeError("not a path");
    }
    const point = path.getPointAtLength(length);
    const svg = path.closest("svg")?.getBoundingClientRect() ?? new DOMRect();
    const [x, y] = [svg.left + point.x, svg.top + point.y];
    const hit = document.elementFromPoint(x, y);
    const seen = hit === null ? "" : getComputedStyle(hit).stroke;
    return {
      inView: x >= 0 && y >= 0 && x <= innerWidth && y <= innerHeight,
      seen,
      impact: getComputedStyle(path).stroke,
    };
  }, sharedPart);

  expect(top.inView).toBe(true);
  expect(top.seen).toBe(top.impact);
});

test("MAP-09。図の箱を押すと選び直し、「戻る」で前に選んでいたものに戻る", async ({ page }) => {
  await open(page, `#/graph?project=shop-api&package=${encodeURIComponent(order)}`);
  await expectMarks(page, order);

  await box(page, "internal/model").click();
  await expectMarks(page, model);

  await page.goBack();
  await expectMarks(page, order);
});

test("配置は選んでも変わらない", async ({ page }) => {
  await open(page);
  const where = () => page.locator(".map-box").evaluateAll((boxes) => boxes.map((b) => b.getAttribute("style")));
  const before = await where();

  await box(page, "internal/order").click();
  await expectMarks(page, order);

  expect(await where()).toStrictEqual(before);
});

test("NAV-03。URL のパッケージが解析結果にないときは、選ばずに図を出す", async ({ page }) => {
  await open(page, "#/graph?project=shop-api&package=shop-api%2Fmissing");

  await expect(page.locator(".map-box")).toHaveCount(expected.packages.length);
  await expect(page.locator(".map-box[aria-pressed=true]")).toHaveCount(0);
});

test("MAP-09。長い名前は親のフォルダの側から省き、最後のフォルダの名前と、指したときの全部の名前を出す", async ({
  page,
}) => {
  await answer(page);
  const packages = ["internal/adapter/gosource", "internal/adapter/store"].map((dir) => ({
    path: `example.com/atlas/${dir}`,
    dir,
    files: 1,
    functions: 1,
    testFiles: 0,
    testImports: [],
  }));
  await page.route("/api/projects/*/packages*", (route) =>
    route.fulfill({ json: { packages, imports: [], selected: "", impacts: [] } }),
  );
  await page.goto("/#/graph?project=shop-api");

  await Promise.all(
    packages.map(async ({ path, dir }) => {
      const named = box(page, dir);
      await expect(named).toHaveAttribute("title", path);
      const last = named.locator(".map-last");
      await expect(last).toHaveText(dir.split("/").at(-1) ?? "");
      expect(await last.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
      const parent = named.locator(".map-parent");
      expect(await parent.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(true);
    }),
  );
});

test("ファイルと関数の単位は、まだないことを出す", async ({ page }) => {
  await open(page);

  await page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name: "ファイル" }).click();

  await expect(page.getByRole("heading", { name: "この単位はまだありません", level: 2 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api&unit=file");
});

// NAV-04 の振り分けの後に、解析の結果が使えなくなったときと、プロジェクトが外れたとき
for (const { status, json, title } of [
  { status: conflict, json: { problem: "notAnalyzed" }, title: "使える解析の結果がありません" },
  { status: notFound, json: {}, title: "プロジェクトが見つかりません" },
]) {
  test(`図を読んで ${status} が返ったときは、「${title}」と出す`, async ({ page }) => {
    await answer(page);
    await page.route("/api/projects/*/packages*", (route) => route.fulfill({ status, json }));
    await page.goto("/#/graph?project=shop-api");

    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
  });
}

test("図を読めないときは、理由を出し、読み直せる", async ({ page }) => {
  await answer(page);
  await answerPackages(page);
  // 後から足した route が先に答える
  let fail = true;
  await page.route("/api/projects/*/packages*", async (route) => {
    if (fail) {
      await route.fulfill({ status: serverError });
      return;
    }
    await route.fallback();
  });
  await page.goto("/#/graph?project=shop-api");

  await expect(
    page.getByRole("alert").getByRole("heading", { name: "パッケージの図を読み込めませんでした" }),
  ).toBeVisible();

  fail = false;
  await page.getByRole("button", { name: "もう一度読み込む" }).click();

  await expect(page.locator(".map-box")).toHaveCount(expected.packages.length);
});
