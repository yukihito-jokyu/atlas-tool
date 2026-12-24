// 要件定義書 4.2、4.3 の移り先（#116）。表の 1 行を、移る先ごとに 1 件にする
import { expect } from "@playwright/test";
import type { Page } from "@playwright/test";

// 画面の一覧（4.1）のうち、移り方の表に出るもの。メニューと確かめの窓も、移る先として数える
export const screens = {
  launch: "コマンドで起動",
  home: "ホーム(プロジェクトなし)",
  projects: "プロジェクトの一覧",
  "project-add": "プロジェクトを追加",
  "project-menu": "プロジェクトを選ぶメニュー",
  "remove-dialog": "一覧から外すかの確かめ",
  search: "検索の候補",
  analyzing: "解析しています",
  "analyze-error": "解析できませんでした",
  directory: "つながり（ディレクトリ）",
  file: "つながり（ファイル）",
  function: "つながり（関数）",
  diff: "変更の確認",
  report: "PRに貼る報告",
  entry: "入口から見る",
  hotspot: "注意するファイル",
  tour: "読む順番",
  rules: "構造のルール",
  violation: "違反の場所",
  "project-settings": "プロジェクトの設定",
  settings: "全体の設定",
} as const;

export type Screen = keyof typeof screens;

// 4.2 の、プロジェクトを開いている間のすべての画面
const framed = new Set<Screen>([
  "analyzing",
  "analyze-error",
  "directory",
  "file",
  "function",
  "diff",
  "report",
  "entry",
  "hotspot",
  "tour",
  "rules",
  "violation",
  "project-settings",
]);

export function isFramed(screen: Screen) {
  return framed.has(screen);
}

export type Section = "4.2" | "4.3" | "4.3 の図";

// from が "framed" なら、4.2 のヘッダーと左のメニューで、プロジェクトを開いているどの画面からも移る
export type Route = { section: Section; from: Screen | "framed"; press: string; to: Screen };

function menu(press: string, to: Screen): Route {
  return { section: "4.2", from: "framed", press: `左のメニューの${press}`, to };
}

function row(from: Screen, press: string, to: Screen): Route {
  return { section: "4.3", from, press, to };
}

export const routes = {
  logo: { section: "4.2", from: "framed", press: "左上の atlas-tool", to: "projects" },
  "project-name": { section: "4.2", from: "framed", press: "ヘッダーのプロジェクト名", to: "project-menu" },
  "search-box": { section: "4.2", from: "framed", press: "ヘッダーの検索欄", to: "search" },
  "search-choose": { section: "4.2", from: "search", press: "検索の候補を選ぶ", to: "file" },
  analyze: { section: "4.2", from: "framed", press: "ヘッダーの「解析する」", to: "analyzing" },
  "menu-graph": menu("つながり", "directory"),
  "menu-diff": menu("変更の確認", "diff"),
  "menu-entry": menu("入口から見る", "entry"),
  "menu-hotspot": menu("注意するファイル", "hotspot"),
  "menu-tour": menu("読む順番", "tour"),
  "menu-rules": menu("構造のルール", "rules"),
  "menu-project-settings": menu("プロジェクトの設定", "project-settings"),
  "projects-open": row("projects", "開く", "directory"),
  "projects-watch": row("projects", "様子を見る", "analyzing"),
  "projects-reason": row("projects", "理由を見る", "analyze-error"),
  "projects-again": row("projects", "「…」のもう一度解析する", "analyzing"),
  "projects-project-settings": row("projects", "「…」のプロジェクトの設定", "project-settings"),
  "projects-remove": row("projects", "「…」の一覧から外す", "remove-dialog"),
  "projects-settings": row("projects", "全体の設定", "settings"),
  "add-cancel": row("project-add", "やめる", "projects"),
  "add-analyze": row("project-add", "解析する", "analyzing"),
  "analyzing-done": row("analyzing", "解析が終わる", "directory"),
  "analyzing-failed": row("analyzing", "解析に失敗する", "analyze-error"),
  "error-again": row("analyze-error", "もう一度解析する", "analyzing"),
  "error-previous": row("analyze-error", "前回の結果を見る", "directory"),
  "error-settings": row("analyze-error", "設定を開く", "project-settings"),
  "directory-file": row("directory", "ファイル", "file"),
  "file-function-unit": row("file", "関数単位で見る", "function"),
  "file-function-name": row("file", "関数の名前", "function"),
  "function-entry": row("function", "届く入口の名前", "entry"),
  "diff-function": row("diff", "影響する関数の名前", "function"),
  "diff-entry": row("diff", "届く入口の名前", "entry"),
  "diff-report": row("diff", "PRに貼る報告を作る", "report"),
  "report-back": row("report", "変更の確認へ戻る", "diff"),
  "entry-graph": row("entry", "つながりで見る", "file"),
  "hotspot-graph": row("hotspot", "つながりで見る", "file"),
  "tour-graph": row("tour", "つながりで見る", "file"),
  "violation-graph": row("violation", "つながりで見る", "file"),
  "rules-violation": row("rules", "違反しているルール", "violation"),
  "settings-projects": row("settings", "プロジェクトの一覧へ", "projects"),
  "launch-projects": { section: "4.3 の図", from: "launch", press: "コマンドで起動", to: "projects" },
  "launch-home": { section: "4.3 の図", from: "launch", press: "1 つもないときに起動", to: "home" },
  "home-add": { section: "4.3 の図", from: "home", press: "追加する", to: "project-add" },
  "projects-add": { section: "4.3 の図", from: "projects", press: "プロジェクトを追加", to: "project-add" },
} satisfies Record<string, Route>;

export type RouteId = keyof typeof routes;

// たどれない移り先と、その理由。直すには、画面案にない判断が要る
export const gaps: Partial<Record<RouteId, string>> = {
  "file-function-name":
    "ファイルの単位では、コードの名前を押しても単位を変えず、その定義を選ぶ（5.3 の MAP-11 の段落）。関数の単位へ移る関数の名前は、画面案にもない",
};

function title(page: Page, name: string) {
  return page.getByRole("heading", { name, exact: true, level: 1 });
}

function unitButton(page: Page, name: string) {
  return page.getByRole("group", { name: "表示の単位" }).getByRole("button", { name, exact: true });
}

function screenOf(page: Page) {
  return new URL(page.url()).hash.split("?")[0] ?? "";
}

async function inScreen(page: Page, hash: string, heading: string) {
  await expect(title(page, heading)).toBeVisible();
  expect(screenOf(page)).toBe(hash);
}

async function inUnit(page: Page, unit: string) {
  await expect(unitButton(page, unit)).toHaveAttribute("aria-pressed", "true");
  expect(screenOf(page)).toBe("#/graph");
}

// 着いた画面を、見出しと URL で確かめる
export const arrivals: Record<Exclude<Screen, "launch">, (page: Page) => Promise<void>> = {
  home: async (page) => await expect(title(page, "ホーム")).toBeVisible(),
  // 起動したときの # のない URL でも、一覧を出す（PRJ-04）
  projects: async (page) => {
    await expect(title(page, "プロジェクト")).toBeVisible();
    expect(["", "#/projects"]).toContain(screenOf(page));
  },
  "project-add": async (page) => await inScreen(page, "#/project-add", "プロジェクトを追加"),
  "project-menu": async (page) => await expect(page.getByRole("menu", { name: "プロジェクトを選ぶ" })).toBeVisible(),
  "remove-dialog": async (page) =>
    await expect(page.getByRole("dialog", { name: /を一覧から外しますか$/u })).toBeVisible(),
  search: async (page) => await expect(page.getByRole("listbox", { name: "検索の候補" })).toBeVisible(),
  analyzing: async (page) => await inScreen(page, "#/analyzing", "解析しています"),
  "analyze-error": async (page) => await inScreen(page, "#/analyze-error", "解析できませんでした"),
  directory: async (page) => await inUnit(page, "ディレクトリ"),
  file: async (page) => {
    await inUnit(page, "ファイル");
    await expect(page.getByRole("region", { name: "コード" })).toBeVisible();
  },
  function: async (page) => await inUnit(page, "関数"),
  diff: async (page) => await inScreen(page, "#/diff", "変更の確認"),
  report: async (page) => await inScreen(page, "#/report", "PRに貼る報告"),
  entry: async (page) => {
    await inScreen(page, "#/entry", "入口から見る");
    await expect(page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 })).toBeVisible();
  },
  hotspot: async (page) => {
    await inScreen(page, "#/hotspot", "注意するファイル");
    await expect(page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 })).toBeVisible();
  },
  tour: async (page) => {
    await inScreen(page, "#/tour", "読む順番");
    await expect(page.getByRole("region", { name: "コード" }).getByRole("heading", { level: 2 })).toBeVisible();
  },
  rules: async (page) => await inScreen(page, "#/rules", "構造のルール"),
  violation: async (page) => {
    await inScreen(page, "#/rules", "構造のルール");
    await expect(
      page.getByRole("region", { name: "コード" }).getByText(/行目の import が、ルールに違反しています。/u),
    ).toBeVisible();
  },
  "project-settings": async (page) => await inScreen(page, "#/project-settings", "プロジェクトの設定"),
  settings: async (page) => await inScreen(page, "#/settings", "全体の設定"),
};

const graphUnits = new Set<Screen>(["directory", "file", "function"]);

// NAV-08。「つながり」のほかで左にコードを出していれば、そのファイルを選んだ「つながり」へのリンクがある
export async function expectGraphLink(page: Page, at: Screen) {
  const code = page.getByRole("region", { name: "コード" });
  if (graphUnits.has(at) || (await code.count()) === 0) {
    return;
  }
  const shown = (await code.getByRole("heading", { level: 2 }).textContent())?.replaceAll(" / ", "/");
  const href = (await page.getByRole("link", { name: "つながりで見る", exact: true }).getAttribute("href")) ?? "";
  const params = new URLSearchParams(href.split("?")[1]);

  expect(href.split("?")[0]).toBe("#/graph");
  expect({ unit: params.get("unit"), file: params.get("file") }).toStrictEqual({ unit: "file", file: shown });
}
