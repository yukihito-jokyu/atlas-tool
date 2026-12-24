// 4.2、4.3 の移り先を、最初に開いた後は押すことだけでたどる道筋（#116）
import type { Page } from "@playwright/test";

import type { AnalysisResponse } from "../src/api-types";
import { changePlaces } from "./changes-server";
import type { RouteId, Screen } from "./navigation-routes";
import { analyzed, failed, listed } from "./navigation-world";
import type { World } from "./navigation-world";
import { menu, moreButton, row } from "./project-server";
import { options, searchBox } from "./search-helpers";
import { switchButton } from "./switch-server";

type Act = (page: Page, world: World) => Promise<void>;

// route は表の移り先。表にない移り方（「戻る」、窓を閉じる、画面の中で選び直す）は、移る先の画面 to を書く
export type Step = { route: RouteId; act: Act } | { to: Screen; act: Act };

export type Journey = {
  name: string;
  projects: Record<string, AnalysisResponse>;
  steps: Step[];
};

function link(name: string): Act {
  return async (page) => await page.getByRole("link", { name, exact: true }).click();
}

function button(name: string): Act {
  return async (page) => await page.getByRole("button", { name, exact: true }).click();
}

function inRegion(region: string): Act {
  return async (page) => await page.getByRole("region", { name: region }).getByRole("link").first().click();
}

function inMenu(name: string): Act {
  return async (page) =>
    await page.getByRole("navigation", { name: "機能" }).getByRole("link", { name, exact: true }).click();
}

function inRow(project: string, action: string): Act {
  return async (page) => await row(page, project).getByRole("link", { name: action, exact: true }).click();
}

function inRowMenu(project: string, item: RegExp): Act {
  return async (page) => {
    await moreButton(page, project).click();
    await menu(page, project).getByRole("menuitem", { name: item }).click();
  };
}

function settle(project: string, analysis: AnalysisResponse): Act {
  return async (_, world) => {
    world.set(project, analysis);
    return await Promise.resolve();
  };
}

const back: Act = async (page) => {
  await page.goBack();
};

const logo = { route: "logo", act: link("プロジェクトの一覧へ") } as const;
const toGraph = { act: link("つながりで見る") };

async function openFile(page: Page) {
  const tree = page.getByRole("tree", { name: "フォルダとファイル" });
  await tree.getByRole("treeitem", { name: /^order /u }).click();
  await tree.getByRole("treeitem", { name: /^service\.go /u }).click();
}

async function addProject(page: Page) {
  await page.getByRole("textbox", { name: "リポジトリの場所" }).fill("~/work/shop-api");
  await page.getByRole("button", { name: "解析する" }).click();
}

export const journeys: Journey[] = [
  {
    name: "1 つもないところから追加して解析し、つながりと、コードを左に出す画面を行き来する",
    projects: {},
    steps: [
      { route: "launch-home", act: async (page) => void (await page.goto("/")) },
      { route: "home-add", act: link("追加する") },
      { route: "add-analyze", act: addProject },
      { route: "analyzing-done", act: settle("shop-api", analyzed) },
      { route: "directory-file", act: openFile },
      // 4.3 の「関数の名前」は、ファイルの単位ではコードの名前で、押しても単位を変えない（gaps）
      {
        to: "file",
        act: async (page) =>
          await page
            .getByRole("region", { name: "コード" })
            .getByRole("link", { name: "CalcTotal", exact: true })
            .click(),
      },
      { route: "file-function-unit", act: link("関数単位で見る") },
      { route: "function-entry", act: inRegion("届く入口") },
      { route: "entry-graph", ...toGraph },
      { route: "menu-hotspot", act: inMenu("注意するファイル") },
      { route: "hotspot-graph", ...toGraph },
      { route: "menu-tour", act: inMenu("読む順番") },
      { route: "tour-graph", ...toGraph },
      { route: "menu-rules", act: inMenu("構造のルール") },
      {
        route: "rules-violation",
        act: async (page) =>
          await page
            .getByRole("list", { name: /の違反の場所$/u })
            .getByRole("link")
            .first()
            .click(),
      },
      { route: "violation-graph", ...toGraph },
      logo,
      { route: "projects-add", act: link("プロジェクトを追加") },
      { route: "add-cancel", act: link("やめる") },
    ],
  },
  {
    name: "一覧から、全体の設定、解析の様子、失敗の理由、プロジェクトごとの操作へ移る",
    projects: listed,
    steps: [
      { route: "launch-projects", act: async (page) => void (await page.goto("/")) },
      { route: "projects-settings", act: link("全体の設定") },
      { route: "settings-projects", act: link("プロジェクトの一覧へ") },
      { route: "projects-watch", act: inRow("shop-batch", "様子を見る") },
      { route: "analyzing-failed", act: settle("shop-batch", failed) },
      { route: "error-previous", act: link("前回の結果を見る") },
      { to: "analyze-error", act: back },
      { route: "error-settings", act: link("設定を開く") },
      { to: "analyze-error", act: back },
      { route: "error-again", act: button("もう一度解析する") },
      logo,
      { route: "projects-reason", act: inRow("mail-worker", "理由を見る") },
      logo,
      { route: "projects-open", act: inRow("shop-api", "開く") },
      logo,
      { route: "projects-project-settings", act: inRowMenu("shop-api", /^プロジェクトの設定$/u) },
      logo,
      { route: "projects-remove", act: inRowMenu("shop-api", /一覧から外す/u) },
      { to: "projects", act: button("キャンセル") },
      { route: "projects-again", act: inRowMenu("shop-api", /^もう一度解析する$/u) },
    ],
  },
  {
    name: "つながりと変更の確認を行き来し、ヘッダーと左のメニューで移る",
    projects: listed,
    steps: [
      { to: "directory", act: async (page) => void (await page.goto("/#/graph?project=shop-api")) },
      { route: "menu-diff", act: inMenu("変更の確認") },
      { route: "diff-function", act: async (page) => await changePlaces(page).getByRole("link").first().click() },
      { to: "diff", act: back },
      {
        route: "diff-entry",
        act: async (page) => await page.getByRole("list", { name: "変更の数" }).getByRole("link").first().click(),
      },
      { to: "diff", act: back },
      { route: "diff-report", act: link("PRに貼る報告を作る") },
      { route: "report-back", act: link("変更の確認へ戻る") },
      { route: "menu-entry", act: inMenu("入口から見る") },
      { route: "menu-graph", act: inMenu("つながり") },
      { route: "menu-project-settings", act: inMenu("プロジェクトの設定") },
      { route: "project-name", act: async (page) => await switchButton(page).click() },
      { to: "project-settings", act: async (page) => await page.keyboard.press("Escape") },
      { route: "search-box", act: async (page) => await searchBox(page).fill("price.go") },
      { route: "search-choose", act: async (page) => await options(page).first().click() },
      { route: "analyze", act: button("解析する") },
    ],
  },
];
