// 関数の図（#6）に描く箱と線を、関数の前後から決める
import type { FunctionMapResponse, MapFunction } from "./api-types";
import type { MapEdge, MapNode } from "./map-fold";
import type { Kind } from "./map-model";

// place は、箱の 2 行目に出す、ファイルの場所
export type FunctionNode = MapNode & { fn: MapFunction; depth: number; place: string };

const shownFolders = 2;

// 同じファイルに init をいくつも書けるので、行も入れる
export function idOf({ file, fullName, line }: MapFunction) {
  return `${file} ${fullName} ${line}`;
}

export function shortPlace({ file }: { file: string }) {
  return file.split("/").slice(-shownFolders).join("/");
}

function kindOf(from: MapFunction, index: number): Kind {
  if (index === 0) {
    return "plain";
  }
  return from.test ? "test" : "impact";
}

export function functionGraph(data: FunctionMapResponse) {
  const functions = data.functions ?? [];
  const labels = functions.map((fn) => `${fn.name}\n${shortPlace(fn)}`);
  const seen = new Set<string>();
  const repeated = new Set(labels.filter((label) => seen.size === seen.add(label).size));
  const nodes = functions.map((fn, i): FunctionNode => ({
    id: idOf(fn),
    test: fn.test,
    column: fn.depth < 0 ? 1 : -fn.depth,
    fn,
    depth: fn.depth,
    // 名前とフォルダが同じ関数は、場所の全部と行で見分ける
    place: repeated.has(labels[i] ?? "") ? `${fn.file}:${fn.line}` : shortPlace(fn),
  }));
  const edges = (data.calls ?? []).flatMap(({ from, to }): MapEdge[] => {
    const [caller, callee] = [functions[from], functions[to]];
    return caller && callee ? [{ from: idOf(caller), to: idOf(callee), kind: kindOf(caller, from) }] : [];
  });
  return { nodes, edges };
}

// FUN-06。コードの下から移る、選んだ関数を呼んでいるファイルの関数。ほかのファイルの、テスト以外のものを先に選ぶ
export function callerToOpen({ functions, calls }: FunctionMapResponse) {
  const all = functions ?? [];
  const callers = (calls ?? []).filter(({ from, to }) => to === 0 && from !== 0).flatMap(({ from }) => all[from] ?? []);
  const others = callers.filter(({ file }) => file !== all[0]?.file);
  return others.find(({ test }) => !test) ?? callers.find(({ test }) => !test) ?? callers[0];
}
