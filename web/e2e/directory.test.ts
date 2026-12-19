import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import type { PackagesResponse } from "../src/api-types";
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
  return page.locator(".map-card").getByRole("button", { name: new RegExp(`(^| )${dir} `, "u") });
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
  await expect(page.locator(".map-line:not(.map-line-test)")).toHaveCount(imports.length);
  await Promise.all(
    imports.map(async ([from, to]) => await expect(line(page, from, to)).toHaveClass(/map-line-plain/u)),
  );
  await expect(page.getByText("パッケージを押すと、直したときに影響するパッケージに色が付きます。")).toBeVisible();
});

// テストの箱ごとの、テストが import する線。確かめる相手のパッケージへの線も含む
const testLines = expected.packages
  .filter((pkg) => pkg.testFiles > 0)
  .flatMap((pkg) =>
    [pkg.path, ...pkg.testImports.filter((to) => to !== pkg.path)].map((to) => [pkg.path, to] as const),
  );

function testLine(page: Page, tested: string, to: string) {
  return page.locator(`.map-line-test[data-from="${tested} test"][data-to="${to}"]`);
}

function hideTests(page: Page) {
  return page.getByRole("switch", { name: "テストを隠す" });
}

test("DIR-06。テストの箱と線を出し、隠すとテストだけが消え、箱の数は変わらない。キーボードで切り替え、URL に入る", async ({
  page,
}) => {
  await open(page);
  const tested = expected.packages.filter((pkg) => pkg.testFiles > 0);
  const plain = page.locator(".map-line:not(.map-line-test)");

  await expect(page.locator(".map-test")).toHaveCount(tested.length);
  await Promise.all(
    tested.map(
      async (pkg) =>
        await expect(page.locator(".map-test").filter({ hasText: pkg.dir })).toHaveText(
          `${pkg.dir}テスト · ${pkg.testFiles}ファイル`,
        ),
    ),
  );
  await expect(page.locator(".map-line-test")).toHaveCount(testLines.length);
  await Promise.all(testLines.map(async ([from, to]) => await expect(testLine(page, from, to)).toHaveCount(1)));
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem").last()).toHaveText("テスト");
  await expect(hideTests(page)).not.toBeChecked();
  const lines = await plain.evaluateAll((paths) => paths.map((p) => `${p.dataset.from} ${p.dataset.to}`));

  await hideTests(page).focus();
  await page.keyboard.press("Space");

  await expect(hideTests(page)).toBeChecked();
  await expect(page.locator(".map-test")).toHaveCount(0);
  await expect(page.locator(".map-line-test")).toHaveCount(0);
  await expect(page.locator(".map-box")).toHaveCount(expected.packages.length);
  await expectMarks(page, "");
  expect(await plain.evaluateAll((paths) => paths.map((p) => `${p.dataset.from} ${p.dataset.to}`))).toStrictEqual(
    lines,
  );
  await expect(page.getByRole("list", { name: "凡例" }).getByRole("listitem")).not.toContainText(["テスト"]);
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api&tests=hide");

  await page.keyboard.press("Space");

  await expect(hideTests(page)).not.toBeChecked();
  await expect(page.locator(".map-test")).toHaveCount(tested.length);
});

test("NAV-03。URL でテストを隠して開くと、隠したまま選び直せ、「戻る」で隠す前に戻る", async ({ page }) => {
  await open(page, "#/graph?project=shop-api&tests=hide");

  await expect(hideTests(page)).toBeChecked();
  await expect(page.locator(".map-test")).toHaveCount(0);

  await box(page, "internal/order").click();
  await expectMarks(page, order);
  await expect(page.locator(".map-test")).toHaveCount(0);

  await hideTests(page).click();
  await expect(page.locator(".map-test")).not.toHaveCount(0);
  await page.goBack();
  await expect(page.locator(".map-test")).toHaveCount(0);
});

test("DIR-06。テストのファイルだけのパッケージは、それ自体をテストとして出し、隠すと消える", async ({ page }) => {
  await answer(page);
  const json: PackagesResponse = {
    packages: [
      { path: "m/api", dir: "api", files: 2, functions: 2, testFiles: 1, testImports: [] },
      { path: "m/e2e", dir: "e2e", files: 3, functions: 0, testFiles: 3, testImports: ["m/api"] },
    ],
    imports: [],
    selected: "",
    impacts: [],
  };
  await page.route("/api/projects/*/packages*", (route) => route.fulfill({ json }));
  await page.goto("/#/graph?project=shop-api");

  await expect(box(page, "e2e")).toHaveAttribute("data-test", "");
  await expect(box(page, "e2e")).toHaveAccessibleName("テスト e2e 3ファイル · 関数 0");
  await expect(page.locator(".map-test")).toHaveCount(1);
  await expect(page.locator('.map-line-test[data-from="m/e2e"][data-to="m/api"]')).toHaveCount(1);

  await hideTests(page).click();

  await expect(page.locator(".map-box")).toHaveCount(1);
  await expect(box(page, "api")).toHaveAccessibleName("api 2ファイル · 関数 2");
  await expect(page.locator(".map-test, .map-line-test")).toHaveCount(0);
});

for (const look of [
  { colorScheme: "light", soft: "rgb(223, 245, 241)", strong: "rgb(0, 120, 106)" },
  { colorScheme: "dark", soft: "rgb(11, 45, 41)", strong: "rgb(53, 214, 190)" },
] as const) {
  test.describe(`${look.colorScheme} の OS 設定`, () => {
    test.use({ colorScheme: look.colorScheme });

    test("MAP-07。テストの箱と線と凡例は、テストの色で出す", async ({ page }) => {
      await open(page);
      const testBox = page.locator(".map-test").first();
      const style = await testBox.evaluate((element) => {
        const css = getComputedStyle(element);
        return { background: css.backgroundColor, border: css.borderTopColor };
      });
      expect(style).toStrictEqual({ background: look.soft, border: look.strong });
      expect(
        await page
          .locator(".map-line-test")
          .first()
          .evaluate((path) => getComputedStyle(path).stroke),
      ).toBe(look.strong);
      const legend = page.getByRole("list", { name: "凡例" }).getByRole("listitem").last().locator(".legend-box");
      expect(await legend.evaluate((element) => getComputedStyle(element).backgroundColor)).toBe(look.soft);
    });
  });
}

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
    "影響が伝わる",
    "選択中",
    "直接に影響",
    "間接に影響",
    "テスト",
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
  // 見出しは図より先に出るので、図を描き終えてから位置を読む
  await expect(page.locator(".map-box")).toHaveCount(expected.packages.length);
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

test("MAP-09。長い名前は親のフォルダの側から省き、最後のフォルダの名前と、指したときに出す全部の名前を置く", async ({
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
      await expect(named.locator(".map-full")).toBeHidden();
      await expect(named.locator(".map-full")).toHaveText(path);
      const last = named.locator(".map-last");
      await expect(last).toHaveText(dir.split("/").at(-1) ?? "");
      expect(await last.evaluate((element) => element.scrollWidth <= element.clientWidth)).toBe(true);
      const parent = named.locator(".map-parent");
      expect(await parent.evaluate((element) => element.scrollWidth > element.clientWidth)).toBe(true);
    }),
  );
});

test("関数の単位は、まだないことを出す", async ({ page }) => {
  await open(page);

  await page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name: "関数" }).click();

  await expect(page.getByRole("heading", { name: "この単位はまだありません", level: 2 })).toBeVisible();
  expect(new URL(page.url()).hash).toBe("#/graph?project=shop-api&unit=function");
});

// NAV-04 の振り分けの後に、解析の結果が使えなくなったときと、プロジェクトが外れたとき
for (const { status, json, title } of [
  { status: conflict, json: { problem: "notAnalyzed" }, title: "使える解析の結果がありません" },
  { status: notFound, json: {}, title: "プロジェクトが見つかりません" },
]) {
  test(`図を読んで ${status} が返ったときは、「${title}」と出す`, async ({ page }) => {
    await answer(page);
    await page.route("/api/projects/*/packages*", (route) => route.fulfill({ status, json }));
    await page.route("/api/projects/*/files", (route) => route.fulfill({ status, json }));
    await page.goto("/#/graph?project=shop-api");

    await expect(page.getByRole("heading", { name: title, level: 2 })).toBeVisible();
    // 理由は図の側に出すので、空のファイルの一覧は出さない
    await expect(page.getByRole("region", { name: "ファイルの一覧" })).toBeHidden();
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
