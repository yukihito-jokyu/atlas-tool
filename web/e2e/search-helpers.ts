import type { Page, Route } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { NamesResponse, SearchHit, SearchResponse } from "../src/api-types";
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

export const noHits: SearchResponse = { hits: [], count: 0, unread: 0 };

// 「m.go:3 コード」の形から作る。count は、5 件に入らない行も含めた数
export function madeHits(made: string[], count = made.length, unread = 0): SearchResponse {
  const hits = made.map((hit): SearchHit => {
    const [, file = "", line, text = ""] = /^(.+?):(\d+) (.*)$/u.exec(hit) ?? [];
    return { file, line: Number(line), text, test: file.endsWith("_test.go") };
  });
  return { hits, count, unread };
}

export function textsOf(route: Route) {
  return new URL(route.request().url()).searchParams.getAll("text");
}

// コードの中からの答えを差し替え、問い合わせた言葉を記録する
export async function answerSearch(page: Page, respond: (route: Route, text: string) => Promise<void>) {
  const asked: string[][] = [];
  await page.route("/api/projects/*/search?*", async (route) => {
    const texts = textsOf(route);
    asked.push(texts);
    await respond(route, texts[0] ?? "");
  });
  return asked;
}

// 後に足した route が先に当たる。コードの中には何もないものとする。問い合わせたプロジェクトを記録する
export async function answerNames(page: Page, names: NamesResponse = sampleNames()) {
  await answerAll(page);
  await answerSearch(page, (route) => route.fulfill({ json: noHits }));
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
