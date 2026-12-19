import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { NamesResponse } from "../src/api-types";
import { answerAll } from "./function-map-helpers";
import { functionOf } from "./function-server";

// testdata/sample を解析した答え
export function sampleNames(): NamesResponse {
  return {
    files: expected.files.map((path) => ({ path, test: path.endsWith("_test.go") })),
    functions: expected.functions.map(({ fullName }) => {
      const { name, file, line, test } = functionOf(fullName);
      return { fullName, name, file, line, test };
    }),
  };
}

// 「m.go:3 Name」の形から作る
export function madeNames(functions: string[], files: string[] = []): NamesResponse {
  return {
    files: files.map((path) => ({ path, test: path.endsWith("_test.go") })),
    functions: functions.map((made) => {
      const [place = "", name = ""] = made.split(" ");
      const [file = "", line] = place.split(":");
      return { fullName: `m.${name}`, name, file, line: Number(line), test: file.endsWith("_test.go") };
    }),
  };
}

// 後に足した route が先に当たる。問い合わせたプロジェクトを記録する
export async function answerNames(page: Page, names: NamesResponse = sampleNames()) {
  await answerAll(page);
  const asked: string[] = [];
  await page.route("/api/projects/*/names", async (route) => {
    asked.push(new URL(route.request().url()).pathname);
    await route.fulfill({ json: names });
  });
  return asked;
}

export function searchBox(page: Page) {
  return page.getByRole("banner").getByRole("combobox", { name: "ファイルや関数を探す" });
}

export function candidates(page: Page) {
  return page.getByRole("listbox", { name: "検索の候補" });
}

export function options(page: Page) {
  return candidates(page).getByRole("option");
}

// 種類の見出しの「関数 2」と、その中の候補の名前
export function group(page: Page, name: string) {
  return candidates(page).getByRole("group", { name, exact: true });
}

export function activeOption(page: Page) {
  return candidates(page).getByRole("option", { selected: true });
}

// 画面の # から後ろの、画面と条件
export function placeOf(page: Page) {
  const [screen = "", query = ""] = new URL(page.url()).hash.split("?");
  return { screen, ...Object.fromEntries(new URLSearchParams(query)) };
}
