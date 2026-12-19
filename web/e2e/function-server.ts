import type { Page } from "@playwright/test";

import expected from "../../testdata/sample/expected.json" with { type: "json" };
import type { FunctionMapResponse, MapFunction } from "../src/api-types";

export const calcTotal = "shop-api/internal/order.CalcTotal";
export const placeOrder = "(*shop-api/internal/order.Service).PlaceOrder";
const depth = 3;
// たどる深さ（FUN-03）の値と、expected.json の functionMaps の limit
const limits = new Map([
  ["1", 1],
  ["3", depth],
  ["all", 0],
]);

const functions = new Map(expected.functions.map((fn) => [fn.fullName, fn]));

export function functionOf(fullName: string, at = 0): MapFunction {
  const fn = functions.get(fullName);
  if (fn === undefined) {
    throw new Error(`not in expected.json: ${fullName}`);
  }
  const receiver = fn.receiver.replace("*", "");
  const name = receiver === "" ? fn.name : `${receiver}.${fn.name}`;
  return { fullName, name, file: fn.file, line: fn.startLine, test: fn.file.endsWith("_test.go"), depth: at };
}

const nothing: FunctionMapResponse = {
  functions: [],
  calls: [],
  depth,
  counts: { callers: 0, tests: 0, callees: 0 },
  entries: [],
};

function selectedOf(file: string, fullName: string) {
  if (file === "" && fullName === "") {
    return expected.firstFunction;
  }
  return expected.functions.find((fn) => fn.file === file && (fullName === "" || fn.fullName === fullName))?.fullName;
}

// testdata/sample を解析した答え。図は expected.json の functionMaps にある関数と深さだけで、ほかは、前後を空にする。
// fullName が空なら、file の初めの関数を、file も空なら firstFunction を選ぶ
export function sampleFunctionMap(file: string, fullName: string, deep = "3"): FunctionMapResponse {
  const selected = selectedOf(file, fullName);
  if (selected === undefined) {
    return nothing;
  }
  const limit = limits.get(deep) ?? Number.NaN;
  const alone = { callers: 0, tests: 0, callees: 0, functions: [{ name: selected, depth: 0 }], links: [] };
  const { links, ...known } =
    expected.functionMaps.find((map) => map.from === selected && map.limit === limit) ?? alone;
  const names = known.functions.map(({ name }) => name);
  // 「呼ぶ関数 > 呼ばれる関数 行,行 POST /orders」の形
  const drawn = links.map((link: string) => {
    const [from = "", , to = "", lines = "", ...entry] = link.split(" ");
    return { from, to, lines: lines.split(",").map(Number), entry: entry.join(" ") };
  });
  const reached = new Map(Object.entries<string[]>(expected.reachedEntries)).get(selected) ?? [];
  return {
    functions: known.functions.map((fn) => functionOf(fn.name, fn.depth)),
    calls: drawn.map(({ from, to, lines }) => ({ from: names.indexOf(from), to: names.indexOf(to), lines })),
    depth: limit,
    counts: { callers: known.callers, tests: known.tests, callees: known.callees },
    entries: expected.entries
      .filter((entry) => reached.includes(`${entry.method} ${entry.path}`))
      .map(({ method, path, file: registered, line }) => ({
        method,
        path,
        file: registered,
        line,
        calls: drawn.flatMap(({ entry }, i) => (entry === `${method} ${path}` ? [i] : [])),
      })),
  };
}

export type Asked = { file: string; fullName: string; line: string; depth: string };

// 答えを差し替え、問い合わせた条件を記録する
export async function answerFunctionMap(page: Page, answer: (asked: Asked) => { status?: number; json: unknown }) {
  const asked: Asked[] = [];
  await page.route("/api/projects/*/function-map*", async (route) => {
    const query = new URL(route.request().url()).searchParams;
    const choice = {
      file: query.get("file") ?? "",
      fullName: query.get("function") ?? "",
      line: query.get("line") ?? "",
      depth: query.get("depth") ?? "",
    };
    asked.push(choice);
    await route.fulfill(answer(choice));
  });
  return asked;
}

type Drawn = { name: string; file?: string; line?: number; depth: number };

// 手で書いた関数と、「a > b」の形の呼び出しから答えを作る。初めの関数を選んだものとする
export function functionMapOf(drawn: Drawn[], calls: string[], entries: FunctionMapResponse["entries"] = []) {
  const names = drawn.map(({ name }) => name);
  const pairs = calls.map((call) => call.split(" > ").map((name) => names.indexOf(name)));
  const made = drawn.map(({ name, file = "m/m.go", line, depth: at }, i): MapFunction => {
    const test = file.endsWith("_test.go");
    return { fullName: `app/${name}`, name, file, line: line ?? i + 1, test, depth: at };
  });
  const isTest = (i: number) => made[i]?.test ?? false;
  const callers = pairs.filter(([from = 0, to]) => to === 0 && from !== 0).map(([from = 0]) => from);
  return {
    functions: made,
    calls: pairs.map(([from = 0, to = 0], i) => ({ from, to, lines: [i + 1] })),
    depth,
    counts: {
      callers: callers.filter((i) => !isTest(i)).length,
      tests: callers.filter((i) => isTest(i)).length,
      callees: pairs.filter(([from, to]) => from === 0 && to !== 0).length,
    },
    entries,
  };
}
